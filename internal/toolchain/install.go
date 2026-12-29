package toolchain

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

// pdf2docxPins is the validated package set installed into the dedicated PDF to
// DOCX virtual environment. These versions are tested together, so they are
// pinned instead of resolved at install time.
var pdf2docxPins = []string{
	"numpy==1.26.4",
	"opencv-python-headless==4.10.0.84",
	"PyMuPDF==1.26.7",
	"python-docx==1.1.2",
	"fonttools==4.53.1",
	"pdf2docx==0.5.13",
}

// rembgPins is the validated package set installed into the shared ONNX
// virtual environment. rembg pulls onnxruntime for CPU inference, so the
// runtime, the array/image stack and its transitive pins are fixed rather than
// resolved at install time. The upscale engine imports onnxruntime, numpy and
// Pillow; all three appear here with the exact versions upscalePins pins, so
// one environment serves both engines.
var rembgPins = []string{
	"rembg[cpu]==2.0.87",
	"onnxruntime==1.32.0",
	"numpy==2.3.5",
	"scipy==1.16.3",
	"pillow==12.3.0",
	"numba==0.68.1",
	"llvmlite==0.50.0",
	"scikit-image==0.26.0",
	"pymatting==1.1.16",
	"pooch==1.9.0",
	"tqdm==4.70.1",
	"jsonschema==4.26.0",
}

// downloaderPins is the package set installed into the managed conda Python
// environment for URL downloads. yt-dlp is deliberately unpinned: YouTube
// extraction changes constantly and an older release stops returning every
// format, so the installer always asks pip for the current release. The "deno"
// extra installs the yt-dlp-ejs challenge scripts and the Deno JavaScript
// runtime that yt-dlp >= 2025.11 needs; without it YouTube formats are
// truncated to low resolutions.
var downloaderPins = []string{
	"yt-dlp[default,deno]",
}

func (s *Service) installMicromamba(ctx context.Context, staging string, force bool) error {
	target := micromambaPath(s.root, s.platform)
	if !force && fileWithContent(target) {
		s.progress(PhaseMicromamba, micromambaDownloadEndPercent, "micromamba is already installed.", false)

		return nil
	}

	s.progress(PhaseMicromamba, micromambaDownloadStartPercent, "Downloading micromamba…", false)
	tempPath := filepath.Join(staging, "micromamba-download")
	if err := s.downloader.DownloadArtifact(ctx, s.platform.MicromambaArtifact(), tempPath, s.progressRange(
		PhaseMicromamba, "Downloading micromamba…",
		micromambaDownloadStartPercent, micromambaDownloadEndPercent,
	)); err != nil {
		return fmt.Errorf("download micromamba: %w", err)
	}

	if err := os.Chmod(tempPath, 0o755); err != nil {
		return fmt.Errorf("prepare micromamba: %w", err)
	}
	if err := fsx.EnsureDir(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("install micromamba: %w", err)
	}
	if err := fsx.ReplaceFile(tempPath, target); err != nil {
		return fmt.Errorf("install micromamba: %w", err)
	}

	s.progress(PhaseMicromamba, micromambaDownloadEndPercent, "micromamba installed.", false)

	return nil
}

func (s *Service) installEnvironment(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.progress(PhaseEnvironment, micromambaDownloadEndPercent, condaPackagesMessage, true)

	micromamba := micromambaPath(s.root, s.platform)
	if !fsx.IsRegularFile(micromamba) {
		return fmt.Errorf("micromamba is missing at %s", micromamba)
	}

	prefix := envDir(s.root)
	if force {
		// A forced reinstall recreates the prefix so a corrupted environment is
		// repaired from scratch instead of patched. The virtual environments are
		// derived from this prefix, so they are recreated too. The RemBG model
		// folder is kept: re-downloading ~179 MB on every repair is wasteful.
		if err := os.RemoveAll(prefix); err != nil {
			return fmt.Errorf("replace the conda environment: %w", err)
		}
		if err := os.RemoveAll(pdf2docxVenvDir(s.root)); err != nil {
			return fmt.Errorf("replace the PDF to DOCX environment: %w", err)
		}
		if err := os.RemoveAll(onnxVenvDir(s.root)); err != nil {
			return fmt.Errorf("replace the shared ONNX environment: %w", err)
		}
		if err := os.Remove(onnxReadyFilePath(s.root)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("reset the shared ONNX readiness marker: %w", err)
		}
		s.removeLegacyVenvs()
	}
	action := "create"
	if directoryExists(filepath.Join(prefix, "conda-meta")) {
		// A previous run created the prefix: install repairs missing packages
		// instead of recreating the environment from scratch.
		action = "install"
	}

	args := []string{
		action,
		"-y",
		"-p", prefix,
		"-c", "conda-forge",
		"ffmpeg", "tesseract", "poppler", "ghostscript", "python=3.11", "pip",
	}
	environment := withEnvironment(os.Environ(), map[string]string{
		"MAMBA_ROOT_PREFIX": mambaRootDir(s.root),
	})

	if _, err := s.runRegistryCommand(ctx, condaRegistryHost, micromamba, args, environment); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		return fmt.Errorf("micromamba %s failed: %w", action, err)
	}

	s.progress(PhaseEnvironment, environmentEndPercent, "FFmpeg, Tesseract, Poppler, Ghostscript and Python installed.", false)

	return nil
}

// installDownloader installs yt-dlp with its JavaScript runtime into the
// managed conda Python environment. The packages live in that prefix on
// purpose: the downloader tool resolves them through the managed PATH, and the
// prefix is recreated on a forced install, which also upgrades the unpinned
// yt-dlp release.
func (s *Service) installDownloader(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	basePython := managedBasePythonPath(s.root, s.platform.OS)
	if !fileWithContent(basePython) {
		return fmt.Errorf("the managed Python is missing; reinstall the toolchain")
	}

	binaries := []string{"yt-dlp", "deno"}
	if !force && len(missingManagedBinaries(s.root, s.platform.OS, binaries)) == 0 {
		s.progress(PhaseDownloader, downloaderEndPercent, "The media downloader is already installed.", false)

		return nil
	}

	environment := withEnvironment(os.Environ(), map[string]string{
		"PATH": prependPath(os.Getenv("PATH"), managedPathDirs(s.root, s.platform.OS), pathListSeparatorFor(s.platform.OS)),
	})

	s.progress(PhaseDownloader, downloaderStartPercent, "Installing the media downloader…", false)
	pipArgs := append([]string{"-m", "pip", "install", "--no-cache-dir", "--disable-pip-version-check", "--upgrade"}, downloaderPins...)
	if _, err := s.runRegistryCommand(ctx, pypiRegistryHost, basePython, pipArgs, environment); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		return fmt.Errorf("install the media downloader: %w", err)
	}

	// yt-dlp and Deno are installed by the same pip run, but each one is a
	// separate managed binary. Name the missing side so a partial install
	// explains exactly what broke instead of a generic failure.
	if missing := missingManagedBinaries(s.root, s.platform.OS, binaries); len(missing) > 0 {
		return fmt.Errorf("the media downloader did not install correctly: missing %s", strings.Join(missing, " and "))
	}

	s.progress(PhaseDownloader, downloaderEndPercent, "Media downloader is ready.", false)

	return nil
}

// missingManagedBinaries returns the requested names that do not resolve in the
// managed prefix binary folders, preserving the caller's order.
func missingManagedBinaries(root, goos string, names []string) []string {
	missing := make([]string, 0, len(names))
	for _, name := range names {
		if _, found := managedBinaryPath(root, goos, []string{name}); !found {
			missing = append(missing, name)
		}
	}

	return missing
}

func (s *Service) installWhisper(ctx context.Context, staging string, force bool) error {
	targetDir := whisperDir(s.root)
	if !force && whisperRuntimeReadyInDir(targetDir, s.platform) {
		s.progress(PhaseWhisper, whisperEndPercent, "whisper.cpp is already installed.", false)

		return nil
	}

	s.progress(PhaseWhisper, whisperDownloadStartPercent, "Downloading whisper.cpp…", false)
	archivePath := filepath.Join(staging, "whisper-archive")
	if err := s.downloader.DownloadArtifact(ctx, s.platform.WhisperArtifact(), archivePath, s.progressRange(
		PhaseWhisper, "Downloading whisper.cpp…",
		whisperDownloadStartPercent, whisperDownloadEndPercent,
	)); err != nil {
		return fmt.Errorf("download whisper.cpp: %w", err)
	}

	s.progress(PhaseWhisper, whisperDownloadEndPercent, "Extracting whisper.cpp…", false)
	extractDir := filepath.Join(staging, "whisper-extract")
	if err := ExtractArchive(archivePath, extractDir, s.platform.WhisperArchive); err != nil {
		return err
	}

	newDir := targetDir + ".new"
	_ = os.RemoveAll(newDir)
	if err := FlattenSingleRoot(extractDir, newDir); err != nil {
		_ = os.RemoveAll(newDir)

		return err
	}
	if !whisperRuntimeReadyInDir(newDir, s.platform) {
		_ = os.RemoveAll(newDir)

		return fmt.Errorf("the whisper.cpp archive did not contain a usable runtime (%s and its shared libraries)", s.platform.WhisperCLIName())
	}
	if err := os.RemoveAll(targetDir); err != nil {
		_ = os.RemoveAll(newDir)

		return fmt.Errorf("replace whisper.cpp: %w", err)
	}
	if err := os.Rename(newDir, targetDir); err != nil {
		_ = os.RemoveAll(newDir)

		return fmt.Errorf("install whisper.cpp: %w", err)
	}

	s.progress(PhaseWhisper, whisperEndPercent, "whisper.cpp installed.", false)

	return nil
}

func (s *Service) installModel(ctx context.Context, staging, model string, force bool) error {
	target := modelFilePath(s.root, model)
	if !force && fileWithContent(target) {
		s.progress(PhaseModel, modelDownloadEndPercent, "The Whisper model is already installed.", false)

		return nil
	}

	artifact, err := ModelArtifact(model)
	if err != nil {
		return err
	}

	s.progress(PhaseModel, modelDownloadStartPercent, "Downloading the Whisper model…", false)
	tempPath := filepath.Join(staging, artifact.FileName)
	if err := s.downloader.DownloadArtifact(ctx, artifact, tempPath, s.progressRange(
		PhaseModel, "Downloading the Whisper model…",
		modelDownloadStartPercent, modelDownloadEndPercent,
	)); err != nil {
		return fmt.Errorf("download the Whisper model: %w", err)
	}

	if err := fsx.EnsureDir(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("install the Whisper model: %w", err)
	}
	if err := fsx.ReplaceFile(tempPath, target); err != nil {
		return fmt.Errorf("install the Whisper model: %w", err)
	}

	s.progress(PhaseModel, modelDownloadEndPercent, "The Whisper model is installed.", false)

	return nil
}

func (s *Service) installTessdata(ctx context.Context, staging string, languages []string, force bool) error {
	if len(languages) == 0 {
		return fmt.Errorf("at least one OCR language is required")
	}

	for index, language := range languages {
		if err := ctx.Err(); err != nil {
			return err
		}

		startPercent := tessdataStartPercent + (index*(tessdataEndPercent-tessdataStartPercent))/len(languages)
		endPercent := tessdataStartPercent + ((index+1)*(tessdataEndPercent-tessdataStartPercent))/len(languages)
		message := fmt.Sprintf("Downloading Tesseract language data (%s)…", language)

		target := tessdataFilePath(s.root, language)
		if !force && fileWithContent(target) {
			s.progress(PhaseTessdata, endPercent, fmt.Sprintf("Tesseract language data (%s) is already installed.", language), false)

			continue
		}

		artifact, err := TessdataArtifact(language)
		if err != nil {
			return err
		}

		s.progress(PhaseTessdata, startPercent, message, false)
		tempPath := filepath.Join(staging, artifact.FileName)
		if err := s.downloader.DownloadArtifact(ctx, artifact, tempPath, s.progressRange(
			PhaseTessdata, message, startPercent, endPercent,
		)); err != nil {
			return fmt.Errorf("download Tesseract language data (%s): %w", language, err)
		}

		if err := fsx.EnsureDir(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("install Tesseract language data (%s): %w", language, err)
		}
		if err := fsx.ReplaceFile(tempPath, target); err != nil {
			return fmt.Errorf("install Tesseract language data (%s): %w", language, err)
		}

		s.progress(PhaseTessdata, endPercent, fmt.Sprintf("Tesseract language data (%s) is installed.", language), false)
	}

	return s.installTessdataPDFAssets(force)
}

// installTessdataPDFAssets writes the embedded Tesseract PDF config and font
// into the managed tessdata folder. Without them tesseract exits successfully
// but writes no searchable PDF, and the OCR pipeline later fails while merging
// the missing page files.
//
// The assets are embedded because the conda-forge win-64 tesseract package
// omits pdf.ttf; relying on the conda prefix made Windows installs fail.
func (s *Service) installTessdataPDFAssets(force bool) error {
	targetDir := tessdataDir(s.root)

	for _, relative := range tessdataPDFAssets {
		target := filepath.Join(targetDir, relative)
		if !force && fileWithContent(target) {
			continue
		}

		assetPath := "assets/" + filepath.ToSlash(relative)
		payload, err := tessdataPDFAssetsFS.ReadFile(assetPath)
		if err != nil {
			return fmt.Errorf("read embedded Tesseract PDF asset %s: %w", relative, err)
		}
		if err := fsx.WriteAtomic(target, payload, 0o644); err != nil {
			return fmt.Errorf("install Tesseract PDF support (%s): %w", relative, err)
		}
	}

	s.progress(PhaseTessdata, tessdataEndPercent, "Tesseract PDF support is installed.", false)

	return nil
}

// installPdf2Docx creates the dedicated virtual environment for the PDF to DOCX
// engine and installs the pinned package set into it. The conda prefix only
// contributes the base interpreter: installing these packages there would
// upgrade shared libraries used by the rest of the toolchain.
func (s *Service) installPdf2Docx(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	basePython := managedBasePythonPath(s.root, s.platform.OS)
	if !fileWithContent(basePython) {
		return fmt.Errorf("the managed Python is missing; reinstall the toolchain")
	}

	venv := pdf2docxVenvDir(s.root)
	venvPython := pdf2docxVenvPythonPath(s.root, s.platform.OS)
	venvBinary := pdf2docxVenvBinaryPath(s.root, s.platform.OS)
	if !force && fileWithContent(venvPython) && fileWithContent(venvBinary) {
		s.progress(PhasePdf2Docx, pdf2docxEndPercent, "The PDF to DOCX engine is already installed.", false)

		return nil
	}

	if err := os.RemoveAll(venv); err != nil {
		return fmt.Errorf("replace the PDF to DOCX environment: %w", err)
	}

	environment := withEnvironment(os.Environ(), map[string]string{
		"PATH": prependPath(os.Getenv("PATH"), managedPathDirs(s.root, s.platform.OS), pathListSeparatorFor(s.platform.OS)),
	})

	s.progress(PhasePdf2Docx, pdf2docxStartPercent, "Creating the PDF to DOCX environment…", false)
	if _, err := s.runner.Run(ctx, basePython, []string{"-m", "venv", venv}, environment); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		return fmt.Errorf("create the PDF to DOCX environment: %w", err)
	}

	s.progress(PhasePdf2Docx, pdf2docxInstallPercent, "Installing the PDF to DOCX engine…", false)
	pipArgs := append([]string{"-m", "pip", "install", "--no-cache-dir", "--disable-pip-version-check"}, pdf2docxPins...)
	if _, err := s.runRegistryCommand(ctx, pypiRegistryHost, venvPython, pipArgs, environment); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		return fmt.Errorf("install the PDF to DOCX engine: %w", err)
	}

	if !fileWithContent(venvPython) || !fileWithContent(venvBinary) {
		return fmt.Errorf("the PDF to DOCX engine did not install correctly: the virtual environment is incomplete")
	}

	s.progress(PhasePdf2Docx, pdf2docxEndPercent, "PDF to DOCX engine is ready.", false)

	return nil
}

// componentIDsONNXVenv lists the components that depend on the shared ONNX
// virtual environment. A venv failure is recorded against all of them.
var componentIDsONNXVenv = []string{"rembg", "upscale", "anonymize", "restore", "erase"}

// installONNXPacks creates the shared ONNX environment once and installs the
// pinned models for both engines. Each engine and each model is an independent
// component: a failure is recorded against the affected ids and the install
// continues, so one broken download never blocks the rest of the toolchain.
func (s *Service) installONNXPacks(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := s.ensureONNXVenv(ctx, force); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.recordComponentFailure(err.Error(), componentIDsONNXVenv...)

		return nil
	}
	s.clearComponentFailure(componentIDsONNXVenv...)

	if err := s.installRembgModel(ctx, force); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.recordComponentFailure(err.Error(), "rembg-model")
	} else {
		s.clearComponentFailure("rembg-model")
	}

	if err := s.installUpscaleModel(ctx, force); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.recordComponentFailure(err.Error(), "upscale-model")
	} else {
		s.clearComponentFailure("upscale-model")
	}

	if err := s.installUpscaleAnimeModel(ctx, force); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.recordComponentFailure(err.Error(), "upscale-anime-model")
	} else {
		s.clearComponentFailure("upscale-anime-model")
	}

	if err := s.installFaceModel(ctx, force); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.recordComponentFailure(err.Error(), "anonymize-model")
	} else {
		s.clearComponentFailure("anonymize-model")
	}

	if err := s.installRestoreModel(ctx, force); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.recordComponentFailure(err.Error(), "restore-model")
	} else {
		s.clearComponentFailure("restore-model")
	}

	if err := s.installEraseModel(ctx, force); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		s.recordComponentFailure(err.Error(), "erase-model")
	} else {
		s.clearComponentFailure("erase-model")
	}

	return nil
}

// ensureONNXVenv creates the virtual environment shared by background removal
// and upscaling, installs the pinned package set and verifies it with one real
// import. Both engines import the same ONNX stack, so a second venv would only
// duplicate 150–200 MB. The weights live outside the venv, so repairing the
// engine never discards downloaded models.
func (s *Service) ensureONNXVenv(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	basePython := managedBasePythonPath(s.root, s.platform.OS)
	if !fileWithContent(basePython) {
		return fmt.Errorf("the managed Python is missing; reinstall the toolchain")
	}

	venv := onnxVenvDir(s.root)
	venvPython := onnxVenvPythonPath(s.root, s.platform.OS)
	readyMarker := onnxReadyFilePath(s.root)
	if !force && fileWithContent(venvPython) && fileWithContent(readyMarker) && onnxPackagesInstalled(s.root, s.platform.OS) {
		s.progress(PhaseONNX, onnxVenvEndPercent, "The shared ONNX engine is already installed.", false)
		s.removeLegacyVenvs()

		return nil
	}

	if err := os.RemoveAll(venv); err != nil {
		return fmt.Errorf("replace the shared ONNX environment: %w", err)
	}
	// A rebuilt venv must prove itself again: leaving the old marker behind
	// would let a failed pip or import hide behind a stale success.
	if err := os.Remove(readyMarker); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reset the shared ONNX readiness marker: %w", err)
	}
	s.removeLegacyVenvs()

	environment := withEnvironment(os.Environ(), map[string]string{
		"PATH": prependPath(os.Getenv("PATH"), managedPathDirs(s.root, s.platform.OS), pathListSeparatorFor(s.platform.OS)),
	})

	s.progress(PhaseONNX, onnxVenvStartPercent, "Creating the shared ONNX engine…", false)
	if _, err := s.runner.Run(ctx, basePython, []string{"-m", "venv", venv}, environment); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		return fmt.Errorf("create the shared ONNX environment: %w", err)
	}

	s.progress(PhaseONNX, onnxVenvInstallPercent, "Installing the shared ONNX engine…", false)
	pipArgs := append([]string{"-m", "pip", "install", "--no-cache-dir", "--disable-pip-version-check"}, rembgPins...)
	if _, err := s.runRegistryCommand(ctx, pypiRegistryHost, venvPython, pipArgs, environment); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		return fmt.Errorf("install the shared ONNX engine: %w", err)
	}

	if !fileWithContent(venvPython) || !onnxPackagesInstalled(s.root, s.platform.OS) {
		return fmt.Errorf("the shared ONNX engine did not install correctly: the virtual environment is incomplete")
	}

	// The marker is written only after a real import succeeds, so a venv with
	// missing shared libraries is never reported as ready. The import covers
	// both engines: rembg for background removal, onnxruntime/numpy/PIL for
	// upscaling.
	importContext, cancel := context.WithTimeout(ctx, rembgImportTimeout)
	_, importErr := s.runner.Run(importContext, venvPython, []string{"-c", "import rembg, onnxruntime, numpy, PIL"}, environment)
	cancel()
	if importErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		return fmt.Errorf("the shared ONNX engine could not be imported: %w", importErr)
	}

	if err := os.MkdirAll(rembgHomeDir(s.root), 0o755); err != nil {
		return fmt.Errorf("create the background removal home: %w", err)
	}
	if err := os.MkdirAll(upscaleHomeDir(s.root), 0o755); err != nil {
		return fmt.Errorf("create the upscale home: %w", err)
	}
	if err := os.WriteFile(readyMarker, []byte("onnxruntime 1.32.0\n"), 0o644); err != nil {
		return fmt.Errorf("mark the shared ONNX engine as ready: %w", err)
	}

	s.progress(PhaseONNX, onnxVenvEndPercent, "The shared ONNX engine is verified.", false)

	return nil
}

// removeLegacyVenvs deletes the per-engine virtual environments used before the
// shared ONNX venv existed. It reclaims 150 MB or more on upgraded installs;
// the downloaded models live elsewhere and are kept.
func (s *Service) removeLegacyVenvs() {
	for _, legacy := range []string{"rembg-venv", "upscale-venv"} {
		_ = os.RemoveAll(filepath.Join(s.root, legacy))
	}
}

// recordComponentFailure stores the failure of standard components so Status
// can report each one and the UI can offer a targeted retry.
func (s *Service) recordComponentFailure(message string, ids ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.state.componentErrors == nil {
		s.state.componentErrors = make(map[string]string, len(ids))
	}
	for _, id := range ids {
		s.state.componentErrors[id] = message
	}
}

func (s *Service) clearComponentFailure(ids ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, id := range ids {
		delete(s.state.componentErrors, id)
	}
}

func (s *Service) componentFailure(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.state.componentErrors[id]
}

// installRembgModel downloads the pinned model with size and checksum
// verification. A failed download or a bad checksum leaves the previous model
// untouched, so a botched repair never destroys a working installation.
func (s *Service) installRembgModel(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	spec := rembgModelSpec
	target := rembgModelPath(s.root, spec.Model)
	if fileHasExactSize(target, spec.SizeBytes) && (!force || verifyRembgModel(target, spec) == nil) {
		s.progress(PhaseRembg, rembgModelEndPercent, "The background removal model is already installed.", false)

		return nil
	}

	s.progress(PhaseRembg, rembgModelStartPercent, "Downloading the background removal model…", false)
	modelDir := filepath.Dir(target)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return fmt.Errorf("create the background removal model folder: %w", err)
	}

	tempFile, err := os.CreateTemp(modelDir, ".fileforge-rembg-model-*")
	if err != nil {
		return fmt.Errorf("create a temporary background removal model file: %w", err)
	}
	tempPath := tempFile.Name()
	_ = tempFile.Close()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	if err := s.downloader.DownloadArtifact(ctx, RembgModelArtifact(), tempPath, s.progressRange(
		PhaseRembg, "Downloading the background removal model…",
		rembgModelStartPercent, rembgModelEndPercent,
	)); err != nil {
		return fmt.Errorf("download the background removal model: %w", err)
	}

	if err := verifyRembgModel(tempPath, spec); err != nil {
		return fmt.Errorf("verify the background removal model: %w", err)
	}
	if err := fsx.ReplaceFile(tempPath, target); err != nil {
		return fmt.Errorf("install the background removal model: %w", err)
	}

	s.progress(PhaseRembg, rembgModelEndPercent, "The background removal model is installed.", false)

	return nil
}

// verifyRembgModel checks the exact size and SHA-256 of a downloaded model file.
// The shared downloader verifies pinned artifacts too; this local check keeps
// the model contract explicit because the rembg spec is mutable in tests and
// status reports readiness from the same pinned size.
func verifyRembgModel(path string, spec RembgModelSpec) error {
	artifact := Artifact{
		URL:       spec.URL,
		SHA256:    spec.SHA256,
		SizeBytes: spec.SizeBytes,
		FileName:  spec.FileName,
	}

	return artifact.Verify(path)
}

// installUpscaleModel downloads the pinned photo model archive with size and
// checksum verification, extracts the graph and its external weights, verifies
// each file and publishes the model folder atomically. A failed download or a
// bad checksum leaves the previous model untouched.
func (s *Service) installUpscaleModel(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	spec := upscaleModelSpec
	if !force && upscaleModelFilesMatch(s.root) {
		s.progress(PhaseUpscale, upscaleModelEndPercent, "The photo upscale model is already installed.", false)

		return nil
	}

	s.progress(PhaseUpscale, upscaleModelStartPercent, "Downloading the photo upscale model…", false)

	modelsParent := filepath.Dir(upscaleModelDir(s.root))
	if err := os.MkdirAll(modelsParent, 0o755); err != nil {
		return fmt.Errorf("create the upscale model folder: %w", err)
	}

	tempDir, err := os.MkdirTemp(modelsParent, ".fileforge-upscale-model-*")
	if err != nil {
		return fmt.Errorf("create a temporary upscale model folder: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(tempDir)
	}()

	archivePath := filepath.Join(tempDir, spec.ArchiveName)
	if err := s.downloader.DownloadArtifact(ctx, UpscaleModelArtifact(), archivePath, s.progressRange(
		PhaseUpscale, "Downloading the photo upscale model…",
		upscaleModelStartPercent, upscaleModelEndPercent,
	)); err != nil {
		return fmt.Errorf("download the upscale model: %w", err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	extractDir := filepath.Join(tempDir, "extract")
	if err := ExtractZip(archivePath, extractDir); err != nil {
		return fmt.Errorf("extract the upscale model: %w", err)
	}

	sourceDir := filepath.Join(extractDir, filepath.FromSlash(spec.ArchiveDir))
	stagedDir := filepath.Join(tempDir, "model")
	if err := os.MkdirAll(stagedDir, 0o755); err != nil {
		return fmt.Errorf("stage the upscale model: %w", err)
	}
	for _, file := range spec.Files {
		source := filepath.Join(sourceDir, file.Name)
		if err := (Artifact{SHA256: file.SHA256, SizeBytes: file.SizeBytes}).Verify(source); err != nil {
			return fmt.Errorf("verify the upscale model file %s: %w", file.Name, err)
		}
		if err := fsx.ReplaceFile(source, filepath.Join(stagedDir, file.Name)); err != nil {
			return fmt.Errorf("stage the upscale model file %s: %w", file.Name, err)
		}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	targetDir := upscaleModelDir(s.root)
	if err := os.RemoveAll(targetDir); err != nil {
		return fmt.Errorf("replace the upscale model: %w", err)
	}
	if err := os.Rename(stagedDir, targetDir); err != nil {
		return fmt.Errorf("install the upscale model: %w", err)
	}

	s.progress(PhaseUpscale, upscaleModelEndPercent, "The photo upscale model is installed.", false)

	return nil
}

// installFaceModel downloads the pinned YuNet face detection model with size
// and checksum verification. It stages the download next to its destination and
// publishes it atomically, so a failed download or a bad checksum leaves the
// previous model untouched.
func (s *Service) installFaceModel(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	spec := faceModelSpec
	target := anonymizeModelPath(s.root)
	if !force && anonymizeModelState(s.root) {
		s.progress(PhaseAnonymize, anonymizeModelEndPercent, "The face detection model is already installed.", false)

		return nil
	}

	s.progress(PhaseAnonymize, anonymizeModelStartPercent, "Downloading the face detection model…", false)

	modelDir := anonymizeHomeDir(s.root)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return fmt.Errorf("create the face detection model folder: %w", err)
	}

	tempFile, err := os.CreateTemp(modelDir, ".fileforge-face-model-*")
	if err != nil {
		return fmt.Errorf("create a temporary face detection model file: %w", err)
	}
	tempPath := tempFile.Name()
	_ = tempFile.Close()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	if err := s.downloader.DownloadArtifact(ctx, FaceModelArtifact(), tempPath, s.progressRange(
		PhaseAnonymize, "Downloading the face detection model…",
		anonymizeModelStartPercent, anonymizeModelEndPercent,
	)); err != nil {
		return fmt.Errorf("download the face detection model: %w", err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	artifact := Artifact{FileName: spec.FileName, SHA256: spec.SHA256, SizeBytes: spec.SizeBytes}
	if err := artifact.Verify(tempPath); err != nil {
		return fmt.Errorf("verify the face detection model: %w", err)
	}
	if err := fsx.ReplaceFile(tempPath, target); err != nil {
		return fmt.Errorf("install the face detection model: %w", err)
	}

	s.progress(PhaseAnonymize, anonymizeModelEndPercent, "The face detection model is installed.", false)

	return nil
}

// installRestoreModel downloads the pinned face-restoration model with size and
// checksum verification. It stages the download next to its destination and
// publishes it atomically, so a failed download or a bad checksum leaves the
// previous model untouched.
func (s *Service) installRestoreModel(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	spec := restoreModelSpec
	target := restoreModelPath(s.root)
	if !force && restoreModelState(s.root) {
		s.progress(PhaseRestore, restoreModelEndPercent, "The face restoration model is already installed.", false)

		return nil
	}

	s.progress(PhaseRestore, restoreModelStartPercent, "Downloading the face restoration model…", false)

	modelDir := restoreHomeDir(s.root)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return fmt.Errorf("create the face restoration model folder: %w", err)
	}

	tempFile, err := os.CreateTemp(modelDir, ".fileforge-restore-model-*")
	if err != nil {
		return fmt.Errorf("create a temporary face restoration model file: %w", err)
	}
	tempPath := tempFile.Name()
	_ = tempFile.Close()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	if err := s.downloader.DownloadArtifact(ctx, RestoreModelArtifact(), tempPath, s.progressRange(
		PhaseRestore, "Downloading the face restoration model…",
		restoreModelStartPercent, restoreModelEndPercent,
	)); err != nil {
		return fmt.Errorf("download the face restoration model: %w", err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	artifact := Artifact{FileName: spec.FileName, SHA256: spec.SHA256, SizeBytes: spec.SizeBytes}
	if err := artifact.Verify(tempPath); err != nil {
		return fmt.Errorf("verify the face restoration model: %w", err)
	}
	if err := fsx.ReplaceFile(tempPath, target); err != nil {
		return fmt.Errorf("install the face restoration model: %w", err)
	}

	s.progress(PhaseRestore, restoreModelEndPercent, "The face restoration model is installed.", false)

	return nil
}

// installEraseModel downloads the pinned object-erase model with size and
// checksum verification. It stages the download next to its destination and
// publishes it atomically, so a failed download or a bad checksum leaves the
// previous model untouched.
func (s *Service) installEraseModel(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	spec := eraseModelSpec
	target := eraseModelPath(s.root)
	if !force && eraseModelState(s.root) {
		s.progress(PhaseErase, eraseModelEndPercent, "The object erase model is already installed.", false)

		return nil
	}

	s.progress(PhaseErase, eraseModelStartPercent, "Downloading the object erase model…", false)

	modelDir := eraseHomeDir(s.root)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return fmt.Errorf("create the object erase model folder: %w", err)
	}

	tempFile, err := os.CreateTemp(modelDir, ".fileforge-erase-model-*")
	if err != nil {
		return fmt.Errorf("create a temporary object erase model file: %w", err)
	}
	tempPath := tempFile.Name()
	_ = tempFile.Close()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	if err := s.downloader.DownloadArtifact(ctx, EraseModelArtifact(), tempPath, s.progressRange(
		PhaseErase, "Downloading the object erase model…",
		eraseModelStartPercent, eraseModelEndPercent,
	)); err != nil {
		return fmt.Errorf("download the object erase model: %w", err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	artifact := Artifact{FileName: spec.FileName, SHA256: spec.SHA256, SizeBytes: spec.SizeBytes}
	if err := artifact.Verify(tempPath); err != nil {
		return fmt.Errorf("verify the object erase model: %w", err)
	}
	if err := fsx.ReplaceFile(tempPath, target); err != nil {
		return fmt.Errorf("install the object erase model: %w", err)
	}

	s.progress(PhaseErase, eraseModelEndPercent, "The object erase model is installed.", false)

	return nil
}

// installUpscaleAnimeModel downloads the pinned illustration model file with
// size and checksum verification. It stages the download next to its
// destination and publishes it atomically, so a failed download or a bad
// checksum leaves the previous model untouched.
func (s *Service) installUpscaleAnimeModel(ctx context.Context, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	spec := upscaleAnimeModelSpec
	target := upscaleAnimeModelPath(s.root)
	if !force && upscaleAnimeModelFilesMatch(s.root) {
		s.progress(PhaseUpscale, upscaleAnimeModelEndPercent, "The illustration upscale model is already installed.", false)

		return nil
	}

	s.progress(PhaseUpscale, upscaleAnimeModelStartPercent, "Downloading the illustration upscale model…", false)

	modelDir := upscaleAnimeModelDir(s.root)
	if err := os.MkdirAll(modelDir, 0o755); err != nil {
		return fmt.Errorf("create the illustration upscale model folder: %w", err)
	}

	tempFile, err := os.CreateTemp(modelDir, ".fileforge-upscale-anime-model-*")
	if err != nil {
		return fmt.Errorf("create a temporary illustration upscale model file: %w", err)
	}
	tempPath := tempFile.Name()
	_ = tempFile.Close()
	defer func() {
		_ = os.Remove(tempPath)
	}()

	if err := s.downloader.DownloadArtifact(ctx, UpscaleAnimeModelArtifact(), tempPath, s.progressRange(
		PhaseUpscale, "Downloading the illustration upscale model…",
		upscaleAnimeModelStartPercent, upscaleAnimeModelEndPercent,
	)); err != nil {
		return fmt.Errorf("download the illustration upscale model: %w", err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}

	artifact := Artifact{FileName: spec.FileName, SHA256: spec.SHA256, SizeBytes: spec.SizeBytes}
	if err := artifact.Verify(tempPath); err != nil {
		return fmt.Errorf("verify the illustration upscale model: %w", err)
	}
	if err := fsx.ReplaceFile(tempPath, target); err != nil {
		return fmt.Errorf("install the illustration upscale model: %w", err)
	}

	s.progress(PhaseUpscale, upscaleAnimeModelEndPercent, "The illustration upscale model is installed.", false)

	return nil
}

func (s *Service) finalize(model string, languages []string) error {
	s.progress(PhaseFinalize, readyPercent, "Applying the local toolchain…", true)

	if err := s.ApplyEnvironment(); err != nil {
		return fmt.Errorf("apply the managed environment: %w", err)
	}

	status := s.Status()
	if !status.Ready {
		return fmt.Errorf("the toolchain verification failed: %s", missingComponentSummary(status.Components))
	}

	// The manifest is informational; status verifies the files directly.
	_ = writeManifest(s.root, model, languages, status.Components)

	return nil
}

// finishSuccess clears the install state, emits the terminal event and releases
// the install context.
func (s *Service) finishSuccess(model string, languages []string) {
	s.mu.Lock()
	s.state.installing = false
	s.state.cancelling = false
	s.state.percent = readyPercent
	s.state.phase = PhaseReady
	s.state.detail = "Local tools are ready."
	s.state.err = ""
	s.state.model = model
	s.state.ocrLanguages = append([]string{}, languages...)
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	s.emitEvent(models.ToolchainInstallEvent{
		Phase:   PhaseReady,
		Percent: readyPercent,
		Message: "Local tools are ready.",
		Done:    true,
	})
}

// finishError records the failure and emits a terminal event with the error.
// Components installed before the failure stay available for a retry.
func (s *Service) finishError(installErr error) {
	message := "The local toolchain could not be installed."
	if installErr != nil && strings.TrimSpace(installErr.Error()) != "" {
		message = installErr.Error()
	}

	s.mu.Lock()
	s.state.installing = false
	s.state.cancelling = false
	s.state.err = message
	phase := s.state.phase
	percent := s.state.percent
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	s.emitEvent(models.ToolchainInstallEvent{
		Phase:   phase,
		Percent: percent,
		Message: "The local toolchain could not be installed.",
		Done:    true,
		Error:   message,
	})
}

// finishCancelled records a cancelled install. It is not an error, but the
// toolchain is never marked ready.
func (s *Service) finishCancelled() {
	s.mu.Lock()
	s.state.installing = false
	s.state.cancelling = false
	s.state.phase = PhaseCancelled
	s.state.detail = "Installation cancelled."
	s.state.err = ""
	percent := s.state.percent
	cancel := s.cancel
	s.cancel = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	s.emitEvent(models.ToolchainInstallEvent{
		Phase:   PhaseCancelled,
		Percent: percent,
		Message: "Installation cancelled.",
		Done:    true,
	})
}
