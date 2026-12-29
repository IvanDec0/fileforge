package toolchain

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fileforge-desktop/internal/models"
)

// InstallEventName is the Wails event emitted while the toolchain installs.
const InstallEventName = "toolchain/install"

// Install phases reported in status snapshots and progress events.
const (
	PhaseStarting    = "starting"
	PhaseMicromamba  = "micromamba"
	PhaseEnvironment = "environment"
	PhaseDownloader  = "downloader"
	PhaseWhisper     = "whisper"
	PhaseModel       = "model"
	PhaseTessdata    = "tessdata"
	PhasePdf2Docx    = "pdf2docx"
	PhaseONNX        = "onnx"
	PhaseRembg       = "rembg"
	PhaseUpscale     = "upscale"
	PhaseAnonymize   = "anonymize"
	PhaseRestore     = "restore"
	PhaseErase       = "erase"
	PhaseFinalize    = "finalize"
	PhaseReady       = "ready"
	PhaseCancelled   = "cancelled"
	PhaseIdle        = "idle"
)

// Percent ranges partition the install progress bar. Each phase starts where the
// previous one ends so the reported percent never goes backwards.
const (
	micromambaDownloadStartPercent = 0
	micromambaDownloadEndPercent   = 5
	environmentEndPercent          = 37
	downloaderStartPercent         = 37
	downloaderEndPercent           = 38
	whisperDownloadStartPercent    = 38
	whisperDownloadEndPercent      = 45
	whisperEndPercent              = 48
	modelDownloadStartPercent      = 48
	modelDownloadEndPercent        = 88
	tessdataStartPercent           = 88
	tessdataEndPercent             = 90
	pdf2docxStartPercent           = 90
	pdf2docxInstallPercent         = 91
	pdf2docxEndPercent             = 93
	onnxVenvStartPercent           = 93
	onnxVenvInstallPercent         = 93
	onnxVenvEndPercent             = 94
	rembgModelStartPercent         = 94
	rembgModelEndPercent           = 95
	upscaleModelStartPercent       = 95
	upscaleModelEndPercent         = 96
	upscaleAnimeModelStartPercent  = 96
	upscaleAnimeModelEndPercent    = 97
	anonymizeModelStartPercent     = 97
	anonymizeModelEndPercent       = 98
	restoreModelStartPercent       = 98
	restoreModelEndPercent         = 99
	eraseModelStartPercent         = 99
	eraseModelEndPercent           = 100
	readyPercent                   = 100

	condaPackagesMessage = "Installing FFmpeg, Tesseract, Poppler, Ghostscript and Python…"
	versionProbeTimeout  = 1500 * time.Millisecond

	// rembgImportTimeout bounds the import smoke test. Importing onnxruntime is
	// the slowest step, so a generous but finite timeout catches a broken venv.
	rembgImportTimeout = 90 * time.Second
)

// Service owns the managed toolchain: status verification, environment
// application and the cancelable install state machine. All state is guarded
// by a mutex; Status is safe to poll while an install runs.
type Service struct {
	dataDir    string
	root       string
	platform   Platform
	downloader Downloader
	runner     CommandRunner
	emit       func(models.ToolchainInstallEvent)

	mu     sync.Mutex
	state  installState
	cancel context.CancelFunc

	versionsMu sync.Mutex
	versions   map[string]string
}

// installState is the mutable install snapshot merged into every status
// response.
type installState struct {
	installing   bool
	cancelling   bool
	percent      int
	phase        string
	detail       string
	err          string
	model        string
	ocrLanguages []string

	// componentErrors holds the failure of a standard component (the ONNX
	// engine and its models) so a partial install can surface the exact
	// component instead of an opaque setup failure.
	componentErrors map[string]string
}

// NewService builds the installer for one application data directory and
// platform. A nil downloader or runner uses the real implementations; a nil
// emitter disables events.
func NewService(dataDir string, platform Platform, downloader Downloader, runner CommandRunner, emit func(models.ToolchainInstallEvent)) *Service {
	if downloader == nil {
		downloader = &HTTPDownloader{}
	}
	if runner == nil {
		runner = &ExecCommandRunner{}
	}

	trimmedDataDir := strings.TrimSpace(dataDir)
	root := ""
	if trimmedDataDir != "" {
		root = ToolchainDir(filepath.Clean(trimmedDataDir))
	}

	return &Service{
		dataDir:    trimmedDataDir,
		root:       root,
		platform:   platform,
		downloader: downloader,
		runner:     runner,
		emit:       emit,
		versions:   make(map[string]string),
	}
}

// Root returns the managed toolchain directory.
func (s *Service) Root() string {
	if s == nil {
		return ""
	}

	return s.root
}

// Status verifies every managed component on disk and merges the current
// install state. Version probes are best-effort and never fail the status.
func (s *Service) Status() models.ToolchainStatus {
	if s == nil {
		return models.ToolchainStatus{
			Success: false,
			Message: "The toolchain installer is not configured.",
		}
	}

	return s.statusSnapshot(true)
}

// statusSnapshot builds the status. Version probes are skipped on hot paths
// (startup readiness, install verification, start/cancel responses) because
// they spawn processes; the UI-facing Status fills them in.
func (s *Service) statusSnapshot(probeVersions bool) models.ToolchainStatus {
	if s == nil || strings.TrimSpace(s.root) == "" {
		return models.ToolchainStatus{
			Success: false,
			Message: "The toolchain installer is not configured.",
		}
	}

	s.mu.Lock()
	installing := s.state.installing
	cancelling := s.state.cancelling
	percent := s.state.percent
	phase := s.state.phase
	detail := s.state.detail
	errText := s.state.err
	s.mu.Unlock()

	model := s.preferredModel()
	languages := s.preferredLanguages()
	components := s.buildComponents(model, languages, probeVersions)

	ready := len(components) > 0
	for _, component := range components {
		if component.Required && !component.Ready {
			ready = false
			break
		}
	}

	status := models.ToolchainStatus{
		Success:      true,
		Message:      "Local tools are ready.",
		Ready:        ready,
		Installing:   installing,
		Cancelling:   cancelling,
		Percent:      percent,
		Phase:        phase,
		Detail:       detail,
		Error:        errText,
		StorageDir:   s.root,
		Components:   components,
		Model:        model,
		ModelPath:    modelFilePath(s.root, model),
		OCRLanguages: languages,
	}

	switch {
	case installing:
		status.Message = "Local tools are being installed."
	case ready:
		status.Percent = readyPercent
		status.Phase = PhaseReady
		status.Detail = "Local tools are ready."
		status.Error = ""
		status.Success = true
		status.Message = "Local tools are ready."
	case errText != "":
		status.Success = false
		status.Message = errText
	case len(status.Components) == 0:
		status.Success = false
		status.Message = "The toolchain installer is not configured."
	case !s.platform.Supported:
		status.Message = s.platform.Reason
		status.Detail = s.platform.Reason
		if status.Phase == "" {
			status.Phase = PhaseIdle
		}
	case phase == PhaseCancelled:
		status.Message = "The local toolchain install was cancelled."
	default:
		status.Message = "Local tools are not installed."
		if status.Phase == "" {
			status.Phase = PhaseIdle
			status.Detail = "Local tools are not installed."
		}
	}

	return status
}

// ApplyEnvironment prepends the managed binaries to this process PATH and
// points TESSDATA_PREFIX at the managed Tesseract data. It is idempotent and
// never touches the system environment.
func (s *Service) ApplyEnvironment() error {
	if s == nil || strings.TrimSpace(s.root) == "" {
		return fmt.Errorf("the toolchain directory is not configured")
	}

	return applyManagedEnvironment(s.root, s.platform.OS, os.Getenv, os.Setenv)
}

// StartIfNeeded installs the default toolchain when it is not ready yet. It
// returns immediately: the install runs in the background and reports through
// events and Status.
func (s *Service) StartIfNeeded(ctx context.Context) {
	if s == nil || !s.platform.Supported {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if s.toolchainReady() {
		return
	}

	s.Start(ctx, models.ToolchainInstallOptions{})
}

// toolchainReady verifies the required components without spawning version
// probes, so startup stays fast.
func (s *Service) toolchainReady() bool {
	if s == nil || strings.TrimSpace(s.root) == "" {
		return false
	}

	components := s.buildComponents(s.preferredModel(), s.preferredLanguages(), false)
	if len(components) == 0 {
		return false
	}
	for _, component := range components {
		if component.Required && !component.Ready {
			return false
		}
	}

	return true
}

// Start validates the options and launches the install in one background
// goroutine. A second call while installing returns the current snapshot
// without starting a duplicate.
func (s *Service) Start(ctx context.Context, options models.ToolchainInstallOptions) models.ToolchainStatus {
	if s == nil {
		return models.ToolchainStatus{Success: false, Message: "The toolchain installer is not configured."}
	}

	model, modelErr := NormalizeModel(options.Model)
	if modelErr != nil {
		return s.failureStatus(modelErr.Error())
	}
	languages, languagesErr := NormalizeOCRLanguages(options.OCRLanguages)
	if languagesErr != nil {
		return s.failureStatus(languagesErr.Error())
	}
	if !s.platform.Supported {
		reason := s.platform.Reason
		if strings.TrimSpace(reason) == "" {
			reason = "The managed toolchain is not supported on this platform."
		}

		return s.failureStatus(reason)
	}
	if strings.TrimSpace(s.dataDir) == "" {
		return s.failureStatus("The application data directory is not configured.")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	s.mu.Lock()
	if s.state.installing {
		s.mu.Unlock()

		return s.statusSnapshot(false)
	}

	installContext, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.state = installState{
		installing:      true,
		percent:         0,
		phase:           PhaseStarting,
		detail:          "Preparing the local toolchain…",
		model:           model,
		ocrLanguages:    append([]string{}, languages...),
		componentErrors: make(map[string]string),
	}
	s.mu.Unlock()

	s.emitEvent(models.ToolchainInstallEvent{
		Phase:   PhaseStarting,
		Percent: 0,
		Message: "Preparing the local toolchain…",
	})

	go s.runInstall(installContext, model, languages, options.Force)

	return s.statusSnapshot(false)
}

// Cancel stops the active install or download. The install goroutine cleans the
// staging files and finishes with a cancelled state that is not ready.
func (s *Service) Cancel() models.ToolchainStatus {
	if s == nil {
		return models.ToolchainStatus{Success: false, Message: "The toolchain installer is not configured."}
	}

	s.mu.Lock()
	if !s.state.installing {
		s.mu.Unlock()

		return s.statusSnapshot(false)
	}

	firstRequest := !s.state.cancelling
	s.state.cancelling = true
	if firstRequest {
		s.state.phase = "cancelling"
		s.state.detail = "Cancelling the installation…"
	}
	cancel := s.cancel
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if firstRequest {
		s.emitEvent(models.ToolchainInstallEvent{
			Phase:         "cancelling",
			Percent:       s.currentPercent(),
			Indeterminate: true,
			Message:       "Cancelling the installation…",
		})
	}

	return s.statusSnapshot(false)
}

// runInstall is the single install goroutine. It never panics: a panic becomes a
// terminal error state.
func (s *Service) runInstall(ctx context.Context, model string, languages []string, force bool) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.finishError(fmt.Errorf("the toolchain install stopped unexpectedly: %v", recovered))
		}
	}()

	if err := s.install(ctx, model, languages, force); err != nil {
		if ctx.Err() != nil {
			s.finishCancelled()
			return
		}
		s.finishError(err)

		return
	}

	s.finishSuccess(model, languages)
}

func (s *Service) install(ctx context.Context, model string, languages []string, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return fmt.Errorf("create the toolchain folder: %w", err)
	}

	staging := stagingDir(s.root)
	_ = os.RemoveAll(staging)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return fmt.Errorf("create the staging folder: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(staging)
	}()

	if err := s.installMicromamba(ctx, staging, force); err != nil {
		return err
	}
	if err := s.installEnvironment(ctx, force); err != nil {
		return err
	}
	if err := s.installDownloader(ctx, force); err != nil {
		return err
	}
	if err := s.installWhisper(ctx, staging, force); err != nil {
		return err
	}
	if err := s.installModel(ctx, staging, model, force); err != nil {
		return err
	}
	if err := s.installTessdata(ctx, staging, languages, force); err != nil {
		return err
	}
	if err := s.installPdf2Docx(ctx, force); err != nil {
		return err
	}

	// The ONNX engine and its models are part of the standard install, but each
	// one is an independent component: a failure is recorded against it and the
	// rest of the toolchain still finishes, so the app starts degraded instead
	// of failing as a whole.
	if err := s.installONNXPacks(ctx, force); err != nil {
		return err
	}

	return s.finalize(model, languages)
}
