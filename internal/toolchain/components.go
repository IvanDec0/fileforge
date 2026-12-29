package toolchain

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
)

func (s *Service) preferredModel() string {
	s.mu.Lock()
	model := s.state.model
	s.mu.Unlock()

	if model != "" {
		return model
	}

	if manifest, err := readManifest(manifestFilePath(s.root)); err == nil {
		if normalized, normalizeErr := NormalizeModel(manifest.Model); normalizeErr == nil {
			return normalized
		}
	}

	return DefaultModel
}

func (s *Service) preferredLanguages() []string {
	s.mu.Lock()
	languages := append([]string{}, s.state.ocrLanguages...)
	s.mu.Unlock()

	if len(languages) > 0 {
		return languages
	}

	if manifest, err := readManifest(manifestFilePath(s.root)); err == nil && len(manifest.OCRLanguages) > 0 {
		if normalized, normalizeErr := NormalizeOCRLanguages(manifest.OCRLanguages); normalizeErr == nil {
			return normalized
		}
	}

	return SupportedOCRLanguages()
}

type managedBinarySpec struct {
	id       string
	label    string
	names    []string
	required bool
	detail   string
}

var managedBinarySpecs = []managedBinarySpec{
	{id: "ffmpeg", label: "FFmpeg", names: []string{"ffmpeg"}, required: true, detail: "Video conversion, trimming and merging"},
	{id: "ffprobe", label: "FFprobe", names: []string{"ffprobe"}, required: true, detail: "Video metadata and durations"},
	{id: "tesseract", label: "Tesseract", names: []string{"tesseract"}, required: true, detail: "Local OCR engine"},
	{id: "pdftoppm", label: "pdftoppm", names: []string{"pdftoppm"}, required: true, detail: "OCR page rasterizer"},
	{id: "pdftotext", label: "pdftotext", names: []string{"pdftotext"}, required: false, detail: "PDF text layer extraction"},
	{id: "ghostscript", label: "Ghostscript", names: []string{"gs", "gswin64c", "gswin32c"}, required: false, detail: "PDF compression for target sizes"},
	{id: "yt-dlp", label: "yt-dlp", names: []string{"yt-dlp"}, required: false, detail: "Media downloader for URL sources"},
	{id: "deno", label: "Deno", names: []string{"deno"}, required: false, detail: "JavaScript runtime for YouTube challenge solving"},
}

var versionArgsByComponent = map[string][]string{
	"micromamba":  {"--version"},
	"ffmpeg":      {"-version"},
	"tesseract":   {"--version"},
	"ghostscript": {"--version"},
	"yt-dlp":      {"--version"},
	"deno":        {"--version"},
}

func (s *Service) buildComponents(model string, languages []string, probeVersions bool) []models.ToolchainComponent {
	components := make([]models.ToolchainComponent, 0, len(managedBinarySpecs)+8)

	micromamba := micromambaPath(s.root, s.platform)
	micromambaComponent := models.ToolchainComponent{
		ID:       "micromamba",
		Label:    "micromamba",
		Ready:    fileWithContent(micromamba),
		Required: false,
		Detail:   "Portable package manager",
	}
	if micromambaComponent.Ready {
		micromambaComponent.Path = micromamba
		if probeVersions {
			micromambaComponent.Version = s.versionFor("micromamba", micromamba)
		}
	}
	components = append(components, micromambaComponent)

	for _, spec := range managedBinarySpecs {
		component := models.ToolchainComponent{
			ID:       spec.id,
			Label:    spec.label,
			Required: spec.required,
			Detail:   spec.detail,
		}
		if path, found := managedBinaryPath(s.root, s.platform.OS, spec.names); found {
			component.Ready = true
			component.Path = path
			if probeVersions {
				component.Version = s.versionFor(spec.id, path)
			}
		}
		components = append(components, component)
	}

	cliPath := whisperCLIPath(s.root, s.platform)
	cliReady, cliDetail := whisperRuntimeState(s.root, s.platform)
	cliComponent := models.ToolchainComponent{
		ID:       "whisper-cli",
		Label:    "Whisper runtime",
		Ready:    cliReady,
		Required: true,
		Detail:   cliDetail,
	}
	if cliComponent.Ready {
		cliComponent.Path = cliPath
	}
	components = append(components, cliComponent)

	modelPath := modelFilePath(s.root, model)
	modelComponent := models.ToolchainComponent{
		ID:       "whisper-model",
		Label:    "Whisper model",
		Ready:    fileWithContent(modelPath),
		Required: true,
		Path:     modelPath,
		Detail:   fmt.Sprintf("Whisper %s model", model),
	}
	components = append(components, modelComponent)

	for _, language := range SupportedOCRLanguages() {
		path := tessdataFilePath(s.root, language)
		components = append(components, models.ToolchainComponent{
			ID:       "tesseract-" + language,
			Label:    "Tesseract " + language,
			Ready:    fileWithContent(path),
			Required: containsLanguage(languages, language),
			Path:     path,
			Detail:   fmt.Sprintf("Tesseract %s language data", language),
		})
	}

	pdfAssetsReady, pdfAssetsDetail := tessdataPDFAssetsState(tessdataDir(s.root))
	pdfAssetsComponent := models.ToolchainComponent{
		ID:       "tesseract-pdf",
		Label:    "Tesseract PDF output",
		Ready:    pdfAssetsReady,
		Required: len(languages) > 0,
		Detail:   pdfAssetsDetail,
	}
	if pdfAssetsReady {
		pdfAssetsComponent.Path = filepath.Join(tessdataDir(s.root), "pdf.ttf")
	}
	components = append(components, pdfAssetsComponent)

	// The PDF to DOCX engine is optional: a missing virtual environment must not
	// block the rest of the application.
	venvPython := pdf2docxVenvPythonPath(s.root, s.platform.OS)
	venvBinary := pdf2docxVenvBinaryPath(s.root, s.platform.OS)
	pdf2docxReady := fileWithContent(venvPython) && fileWithContent(venvBinary)
	pdf2docxDetail := "PDF to DOCX engine is not installed. Run Install / repair."
	if pdf2docxReady {
		pdf2docxDetail = "Local PDF to DOCX conversion engine"
	}
	pdf2docxComponent := models.ToolchainComponent{
		ID:       "pdf2docx",
		Label:    "PDF to DOCX engine",
		Ready:    pdf2docxReady,
		Required: false,
		Detail:   pdf2docxDetail,
	}
	if pdf2docxReady {
		pdf2docxComponent.Path = venvPython
	}
	components = append(components, pdf2docxComponent)

	// The background removal engine and the upscale engine share one ONNX
	// virtual environment. Each engine keeps its own component so the UI can
	// report it separately, and neither gates the rest of the application. A
	// failure recorded during an install is attached to the component.
	rembgReady, rembgDetail := rembgRuntimeState(s.root, s.platform.OS)
	rembgComponent := models.ToolchainComponent{
		ID:       "rembg",
		Label:    "Background removal engine",
		Ready:    rembgReady,
		Required: false,
		Detail:   rembgDetail,
		Error:    s.componentFailure("rembg"),
	}
	if rembgReady {
		rembgComponent.Path = onnxVenvPythonPath(s.root, s.platform.OS)
	}
	components = append(components, rembgComponent)

	rembgModelReady, rembgModelDetail := rembgModelState(s.root)
	rembgModelComponent := models.ToolchainComponent{
		ID:       "rembg-model",
		Label:    "Background removal model",
		Ready:    rembgModelReady,
		Required: false,
		Detail:   rembgModelDetail,
		Error:    s.componentFailure("rembg-model"),
	}
	if rembgModelReady {
		rembgModelComponent.Path = rembgModelPath(s.root, rembgModelSpec.Model)
	}
	components = append(components, rembgModelComponent)

	// The upscale engine and both pinned models are part of the standard
	// install set. They are not Required: a failed download degrades these
	// tools instead of blocking startup.
	upscaleReady, upscaleDetail := upscaleRuntimeState(s.root, s.platform.OS)
	upscaleComponent := models.ToolchainComponent{
		ID:       "upscale",
		Label:    "Upscale engine",
		Ready:    upscaleReady,
		Required: false,
		Standard: true,
		Detail:   upscaleDetail,
		Error:    s.componentFailure("upscale"),
	}
	if upscaleReady {
		upscaleComponent.Path = onnxVenvPythonPath(s.root, s.platform.OS)
	}
	components = append(components, upscaleComponent)

	upscaleModelReady, upscaleModelDetail := upscaleModelState(s.root)
	upscaleModelComponent := models.ToolchainComponent{
		ID:       "upscale-model",
		Label:    "Photo upscale model",
		Ready:    upscaleModelReady,
		Required: false,
		Standard: true,
		Detail:   upscaleModelDetail,
		Error:    s.componentFailure("upscale-model"),
	}
	if upscaleModelReady {
		upscaleModelComponent.Path = upscaleModelONNXPath(s.root)
	}
	components = append(components, upscaleModelComponent)

	upscaleAnimeModelReady, upscaleAnimeModelDetail := upscaleAnimeModelState(s.root)
	upscaleAnimeModelComponent := models.ToolchainComponent{
		ID:       "upscale-anime-model",
		Label:    "Illustration upscale model",
		Ready:    upscaleAnimeModelReady,
		Required: false,
		Standard: true,
		Detail:   upscaleAnimeModelDetail,
		Error:    s.componentFailure("upscale-anime-model"),
	}
	if upscaleAnimeModelReady {
		upscaleAnimeModelComponent.Path = upscaleAnimeModelPath(s.root)
	}
	components = append(components, upscaleAnimeModelComponent)

	// The face detection engine runs on the same shared ONNX environment, and
	// its pinned model is part of the standard install. Neither blocks startup.
	anonymizeReady, anonymizeDetail := anonymizeRuntimeState(s.root, s.platform.OS)
	anonymizeComponent := models.ToolchainComponent{
		ID:       "anonymize",
		Label:    "Face detection engine",
		Ready:    anonymizeReady,
		Required: false,
		Standard: true,
		Detail:   anonymizeDetail,
		Error:    s.componentFailure("anonymize"),
	}
	if anonymizeReady {
		anonymizeComponent.Path = onnxVenvPythonPath(s.root, s.platform.OS)
	}
	components = append(components, anonymizeComponent)

	anonymizeModelReady, anonymizeModelDetail := anonymizeModelReadyState(s.root)
	anonymizeModelComponent := models.ToolchainComponent{
		ID:       "anonymize-model",
		Label:    "Face detection model",
		Ready:    anonymizeModelReady,
		Required: false,
		Standard: true,
		Detail:   anonymizeModelDetail,
		Error:    s.componentFailure("anonymize-model"),
	}
	if anonymizeModelReady {
		anonymizeModelComponent.Path = anonymizeModelPath(s.root)
	}
	components = append(components, anonymizeModelComponent)

	// The face restoration engine runs on the same shared ONNX environment,
	// and its pinned model is part of the standard install. It also reuses the
	// face detection model above to locate faces. None of them gate startup.
	restoreReady, restoreDetail := restoreRuntimeState(s.root, s.platform.OS)
	restoreComponent := models.ToolchainComponent{
		ID:       "restore",
		Label:    "Face restoration engine",
		Ready:    restoreReady,
		Required: false,
		Standard: true,
		Detail:   restoreDetail,
		Error:    s.componentFailure("restore"),
	}
	if restoreReady {
		restoreComponent.Path = onnxVenvPythonPath(s.root, s.platform.OS)
	}
	components = append(components, restoreComponent)

	restoreModelReady, restoreModelDetail := restoreModelReadyState(s.root)
	restoreModelComponent := models.ToolchainComponent{
		ID:       "restore-model",
		Label:    "Face restoration model",
		Ready:    restoreModelReady,
		Required: false,
		Standard: true,
		Detail:   restoreModelDetail,
		Error:    s.componentFailure("restore-model"),
	}
	if restoreModelReady {
		restoreModelComponent.Path = restoreModelPath(s.root)
	}
	components = append(components, restoreModelComponent)

	// The object erase engine runs on the same shared ONNX environment, and its
	// pinned inpainting model is part of the standard install. Neither gates
	// startup.
	eraseReady, eraseDetail := eraseRuntimeState(s.root, s.platform.OS)
	eraseComponent := models.ToolchainComponent{
		ID:       "erase",
		Label:    "Object erase engine",
		Ready:    eraseReady,
		Required: false,
		Standard: true,
		Detail:   eraseDetail,
		Error:    s.componentFailure("erase"),
	}
	if eraseReady {
		eraseComponent.Path = onnxVenvPythonPath(s.root, s.platform.OS)
	}
	components = append(components, eraseComponent)

	eraseModelReady, eraseModelDetail := eraseModelReadyState(s.root)
	eraseModelComponent := models.ToolchainComponent{
		ID:       "erase-model",
		Label:    "Object erase model",
		Ready:    eraseModelReady,
		Required: false,
		Standard: true,
		Detail:   eraseModelDetail,
		Error:    s.componentFailure("erase-model"),
	}
	if eraseModelReady {
		eraseModelComponent.Path = eraseModelPath(s.root)
	}
	components = append(components, eraseModelComponent)

	return components
}

// versionFor probes a component version with a short timeout and caches the
// result. A failed probe is reported as an empty version, never as an error.
func (s *Service) versionFor(componentID, path string) string {
	args, known := versionArgsByComponent[componentID]
	if !known || strings.TrimSpace(path) == "" {
		return ""
	}

	s.versionsMu.Lock()
	cached, cachedOK := s.versions[path]
	s.versionsMu.Unlock()
	if cachedOK {
		return cached
	}

	ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
	defer cancel()

	output, err := s.runner.Run(ctx, path, args, nil)
	if err != nil {
		return ""
	}

	version := firstNonEmptyLine(string(output))
	if version == "" {
		return ""
	}

	s.versionsMu.Lock()
	s.versions[path] = version
	s.versionsMu.Unlock()

	return version
}

func firstNonEmptyLine(value string) string {
	for _, line := range strings.Split(value, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			return trimmed
		}
	}

	return ""
}

func containsLanguage(languages []string, target string) bool {
	for _, language := range languages {
		if language == target {
			return true
		}
	}

	return false
}

func missingComponentSummary(components []models.ToolchainComponent) string {
	missing := make([]string, 0, len(components))
	for _, component := range components {
		if component.Required && !component.Ready {
			missing = append(missing, component.Label)
		}
	}
	if len(missing) == 0 {
		return "unknown component"
	}

	return strings.Join(missing, ", ")
}
