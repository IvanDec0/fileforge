package image

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/platform/execx"
)

// Local object erase (inpainting) runs the pinned LaMa ONNX model inside the
// shared managed ONNX virtual environment. One interpreter handles a same
// format chunk so the model loads once; the embedded bridge reports JSON lines
// and the engine validates and publishes every output atomically.
const (
	EraseCodeRuntimeUnavailable = "IMAGE_ERASE_RUNTIME_UNAVAILABLE"
	EraseCodeModelUnavailable   = "IMAGE_ERASE_MODEL_UNAVAILABLE"
	EraseCodeInvalidInput       = "IMAGE_ERASE_INPUT_INVALID"
	EraseCodeInputNotFound      = "IMAGE_ERASE_INPUT_NOT_FOUND"
	EraseCodeInputUnsupported   = "IMAGE_ERASE_INPUT_UNSUPPORTED"
	EraseCodeInputTooLarge      = "IMAGE_ERASE_INPUT_TOO_LARGE"
	EraseCodeInvalidOption      = "IMAGE_ERASE_OPTION_INVALID"
	EraseCodeRegionsInvalid     = "IMAGE_ERASE_REGIONS_INVALID"
	EraseCodeOutputInvalid      = "IMAGE_ERASE_OUTPUT_INVALID"
	EraseCodeOutputExists       = "IMAGE_ERASE_OUTPUT_ALREADY_EXISTS"
	EraseCodeProcessFailed      = "IMAGE_ERASE_PROCESS_FAILED"
	EraseCodeVerifyFailed       = "IMAGE_ERASE_VERIFY_FAILED"
	EraseCodePublishFailed      = "IMAGE_ERASE_PUBLISH_FAILED"
	EraseCodeBatchFailed        = "IMAGE_ERASE_BATCH_FAILED"
	EraseCodeCancelled          = "IMAGE_ERASE_CANCELLED"
)

const (
	eraseTempDirPattern  = "fileforge-erase-*"
	eraseTempFilePattern = ".fileforge-erase-*.tmp"
	eraseBridgeFileName  = "erase_bridge.py"

	// eraseMinimumModelBytes rejects empty or truncated ONNX files before an
	// interpreter starts. The toolchain installer verifies the exact pinned
	// size and SHA-256; the engine only needs a plausibility floor.
	eraseMinimumModelBytes int64 = 64 << 10

	// eraseDefaultQuality is the JPEG/WebP encoder quality. PNG is lossless.
	eraseDefaultQuality = 92

	// eraseMaxRegions and eraseMaxRegionsJSONBytes bound the normalized region
	// payload accepted for one image. The bridge validates the same limits.
	eraseMaxRegions           = 20
	eraseMaxRegionsJSONBytes  = 4096
	eraseRegionBoundsEpsilon  = 1e-6
	eraseOutputSuffix         = "_erased"
	eraseInputExtensionsLabel = "jpg, jpeg, png, webp"
)

// eraseMaxImagePixels bounds the in-memory canvas the bridge allocates.
// Erasing keeps the input dimensions, so this is both the input and the output
// cap. It matches the restore limit. It is a variable so tests can exercise the
// limit with a small fixture.
var eraseMaxImagePixels int64 = 64_000_000

// eraseInputExtensions is the exact input and output surface of object erase.
// GIF, BMP and TIFF are deliberately excluded: the bridge writes only PNG,
// JPEG or WebP and preserving the source extension keeps plans clear.
var eraseInputExtensions = []string{"jpg", "jpeg", "png", "webp"}

// eraseBridgeSource is the Python bridge written to the workspace on every
// run.
//
//go:embed erase_bridge.py
var eraseBridgeSource []byte

// EraseRegion is one normalized rectangle relative to the image dimensions.
// Values are in 0..1; w and h are strictly positive and stay inside the image.
type EraseRegion struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// eraseRegionWire is the strict decode shape for the options.regions JSON:
// pointers let a missing field or an explicit null be rejected instead of
// silently decoding as zero.
type eraseRegionWire struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
	W *float64 `json:"w"`
	H *float64 `json:"h"`
}

// EraseOptions describes one object-erase pass.
type EraseOptions struct {
	Regions []EraseRegion
}

// EraseItem is one input/output pair. Outputs are planned paths.
type EraseItem struct {
	InputPath  string
	OutputPath string
}

// EraseOutcome reports one published image, its pixel size and the number of
// regions processed into it.
type EraseOutcome struct {
	OutputPath string
	Width      int
	Height     int
	Regions    int
}

// EraseItemFailure is one per-item failure reported by the bridge or by
// publication. Message is user-facing; Cause keeps the raw error.
type EraseItemFailure struct {
	Index      int
	InputPath  string
	OutputPath string
	Code       string
	Message    string
	Cause      error
}

// EraseError is a typed failure with a stable IMAGE_ERASE_* code. A batch with
// some failed items also carries Failures.
type EraseError struct {
	Code     string
	Message  string
	Details  map[string]any
	Cause    error
	Failures []EraseItemFailure
}

func (e *EraseError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *EraseError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

// EraseCommandRunner runs the bridge and streams its stdout lines. The engine
// owns parsing, validation and publication; the runner only executes Python.
//
// Contract: onLine is invoked serially from a single goroutine, never
// concurrently. RunErase must return only after the last callback completed
// and the process is fully drained.
type EraseCommandRunner interface {
	RunErase(ctx context.Context, dir, pythonPath string, args []string, env []string, onLine func(string)) error
}

// EraseCommandError keeps the bounded stderr tail next to the process error.
type EraseCommandError struct {
	Err    error
	Stderr string
}

func (e *EraseCommandError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Err.Error()
	}

	return e.Stderr
}

func (e *EraseCommandError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

// ExecEraseCommandRunner runs real interpreters with execx, so context
// cancellation kills the process tree and the model stops loading.
type ExecEraseCommandRunner struct{}

func (r *ExecEraseCommandRunner) RunErase(ctx context.Context, dir, pythonPath string, args []string, env []string, onLine func(string)) error {
	result, err := execx.Run(ctx, execx.Command{
		Path:            pythonPath,
		Args:            args,
		Dir:             dir,
		Env:             env,
		Stdout:          onLine,
		StderrTailLines: rembgStderrMaxLines,
		StderrTailBytes: rembgStderrMaxBytes,
		ScanMaxToken:    rembgScannerMaxBytes,
	})
	if err != nil {
		return &EraseCommandError{Err: err, Stderr: result.Stderr}
	}

	return nil
}

// eraseBridgeEvent is one JSON line emitted by erase_bridge.py.
type eraseBridgeEvent struct {
	Event   string `json:"event"`
	Index   int    `json:"index"`
	Total   int    `json:"total"`
	Output  string `json:"output"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Regions int    `json:"regions"`
	Message string `json:"message"`
}

// eraseItemState tracks what the bridge reported for one planned item.
type eraseItemState struct {
	reported   bool
	outcome    EraseOutcome
	failure    *EraseItemFailure
	expectedW  int
	expectedH  int
	format     string
	outputPath string
	inputPath  string
}

// NormalizeEraseOptions validates one erase pass: between 1 and 20 normalized
// rectangles that stay inside the image.
func NormalizeEraseOptions(opts EraseOptions) (EraseOptions, *EraseError) {
	if len(opts.Regions) == 0 {
		return EraseOptions{}, &EraseError{
			Code:    EraseCodeRegionsInvalid,
			Message: "at least one erase region is required",
		}
	}
	if len(opts.Regions) > eraseMaxRegions {
		return EraseOptions{}, &EraseError{
			Code:    EraseCodeRegionsInvalid,
			Message: fmt.Sprintf("at most %d erase regions are supported", eraseMaxRegions),
			Details: map[string]any{"count": len(opts.Regions), "maxRegions": eraseMaxRegions},
		}
	}

	normalized := make([]EraseRegion, 0, len(opts.Regions))
	for index, region := range opts.Regions {
		if math.IsNaN(region.X) || math.IsInf(region.X, 0) ||
			math.IsNaN(region.Y) || math.IsInf(region.Y, 0) ||
			math.IsNaN(region.W) || math.IsInf(region.W, 0) ||
			math.IsNaN(region.H) || math.IsInf(region.H, 0) {
			return EraseOptions{}, eraseRegionError(index, region, "each erase region coordinate must be a finite number")
		}
		if region.X < 0 || region.Y < 0 || region.X > 1 || region.Y > 1 ||
			region.W <= 0 || region.H <= 0 || region.W > 1 || region.H > 1 {
			return EraseOptions{}, eraseRegionError(index, region, "each erase region must have x and y between 0 and 1 and w and h greater than 0")
		}
		if region.X+region.W > 1+eraseRegionBoundsEpsilon || region.Y+region.H > 1+eraseRegionBoundsEpsilon {
			return EraseOptions{}, eraseRegionError(index, region, "each erase region must stay inside the image (x + w <= 1 and y + h <= 1)")
		}
		normalized = append(normalized, region)
	}

	return EraseOptions{Regions: normalized}, nil
}

func eraseRegionError(index int, region EraseRegion, message string) *EraseError {
	return &EraseError{
		Code:    EraseCodeRegionsInvalid,
		Message: message,
		Details: map[string]any{"index": index, "region": region},
	}
}

// ParseEraseRegionsJSON parses the strict options.regions JSON string: an
// array of at most 20 objects with exactly x, y, w and h normalized numbers.
func ParseEraseRegionsJSON(raw string) ([]EraseRegion, *EraseError) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, &EraseError{
			Code:    EraseCodeRegionsInvalid,
			Message: "options.regions is required",
		}
	}
	if len(raw) > eraseMaxRegionsJSONBytes {
		return nil, &EraseError{
			Code:    EraseCodeRegionsInvalid,
			Message: fmt.Sprintf("options.regions JSON must be at most %d bytes", eraseMaxRegionsJSONBytes),
			Details: map[string]any{"bytes": len(raw), "maxBytes": eraseMaxRegionsJSONBytes},
		}
	}

	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	var wire []eraseRegionWire
	if err := decoder.Decode(&wire); err != nil {
		return nil, &EraseError{
			Code:    EraseCodeRegionsInvalid,
			Message: "options.regions must be a JSON array of {x, y, w, h} normalized rectangles",
			Cause:   err,
		}
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			err = errors.New("unexpected trailing JSON value")
		}

		return nil, &EraseError{
			Code:    EraseCodeRegionsInvalid,
			Message: "options.regions must contain a single JSON array",
			Cause:   err,
		}
	}

	regions := make([]EraseRegion, 0, len(wire))
	for index, item := range wire {
		if item.X == nil || item.Y == nil || item.W == nil || item.H == nil {
			return nil, &EraseError{
				Code:    EraseCodeRegionsInvalid,
				Message: fmt.Sprintf("region %d must contain numeric x, y, w and h values", index),
				Details: map[string]any{"index": index},
			}
		}
		regions = append(regions, EraseRegion{X: *item.X, Y: *item.Y, W: *item.W, H: *item.H})
	}

	normalized, optionErr := NormalizeEraseOptions(EraseOptions{Regions: regions})
	if optionErr != nil {
		return nil, optionErr
	}

	return normalized.Regions, nil
}

// EncodeEraseRegions encodes validated regions as the compact JSON the bridge
// receives and the plan exposes.
func EncodeEraseRegions(regions []EraseRegion) (string, error) {
	payload, err := json.Marshal(regions)
	if err != nil {
		return "", err
	}

	return string(payload), nil
}

// EraseImages validates the managed model and the batch, splits the batch into
// same-format bridge chunks and publishes each validated image atomically.
//
// Publication policy: an item is published only after its file exists, decodes,
// matches the input dimensions and matches the requested format. A destination
// is never overwritten. Any per-item failure, process failure or cancellation
// removes every output published by this call, so a failed or cancelled job
// leaves no partial results.
func EraseImages(
	ctx context.Context,
	runner EraseCommandRunner,
	pythonPath, modelPath, workingDir string,
	items []EraseItem,
	opts EraseOptions,
	onProgress func(current, total int),
) ([]EraseOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return nil, newEraseCancelled(ctx.Err())
	}
	if runner == nil {
		runner = &ExecEraseCommandRunner{}
	}

	normalized, optionErr := NormalizeEraseOptions(opts)
	if optionErr != nil {
		return nil, optionErr
	}
	regionsJSON, encodeErr := EncodeEraseRegions(normalized.Regions)
	if encodeErr != nil {
		return nil, &EraseError{
			Code:    EraseCodeInvalidOption,
			Message: "could not encode the erase regions",
			Cause:   encodeErr,
		}
	}

	resolvedPython, pythonErr := validateErasePythonPath(pythonPath)
	if pythonErr != nil {
		return nil, pythonErr
	}
	resolvedModel, modelErr := validateEraseModelPath(modelPath)
	if modelErr != nil {
		return nil, modelErr
	}

	if len(items) == 0 {
		return nil, &EraseError{
			Code:    EraseCodeInvalidInput,
			Message: "at least one input image is required",
		}
	}
	if preflightErr := preflightEraseItems(items); preflightErr != nil {
		return nil, preflightErr
	}

	workspace, workspaceErr := os.MkdirTemp(strings.TrimSpace(workingDir), eraseTempDirPattern)
	if workspaceErr != nil {
		return nil, &EraseError{
			Code:    EraseCodeProcessFailed,
			Message: "could not create the object erase workspace",
			Cause:   workspaceErr,
		}
	}
	defer func() {
		_ = os.RemoveAll(workspace)
	}()
	if absolute, absErr := filepath.Abs(workspace); absErr == nil {
		workspace = absolute
	}

	bridgePath := filepath.Join(workspace, eraseBridgeFileName)
	if writeErr := os.WriteFile(bridgePath, eraseBridgeSource, 0o644); writeErr != nil {
		return nil, &EraseError{
			Code:    EraseCodeProcessFailed,
			Message: "could not write the object erase bridge",
			Cause:   writeErr,
		}
	}

	env := eraseChildEnv(resolvedPython)

	states := make([]eraseItemState, len(items))
	formats := make([]string, len(items))
	for index, item := range items {
		meta, metaErr := readPlanImageMeta(item.InputPath)
		if metaErr != nil {
			return nil, &EraseError{
				Code:    EraseCodeInvalidInput,
				Message: fmt.Sprintf("%s is not a readable image.", filepath.Base(item.InputPath)),
				Details: map[string]any{"inputPath": item.InputPath},
				Cause:   metaErr,
			}
		}
		format, _ := eraseFormatForInput(item.InputPath)
		formats[index] = format
		states[index] = eraseItemState{
			inputPath:  item.InputPath,
			outputPath: item.OutputPath,
			expectedW:  meta.Width,
			expectedH:  meta.Height,
			format:     format,
		}
	}

	published := make([]string, 0, len(items))
	chunks := eraseItemChunks(items, formats)

	var processDetails map[string]any
	lastProgress := 0
	failed := false

	for chunkIndex, chunk := range chunks {
		if failed {
			break
		}

		chunkOutDir := filepath.Join(workspace, fmt.Sprintf("out-%d", chunkIndex))
		if mkdirErr := os.Mkdir(chunkOutDir, 0o755); mkdirErr != nil {
			chunkErr := &EraseError{
				Code:    EraseCodeProcessFailed,
				Message: "could not create the object erase workspace output folder",
				Cause:   mkdirErr,
			}

			return nil, eraseErrorWithCleanup(chunkErr, published)
		}

		chunkInputs := make([]string, 0, chunk.end-chunk.start)
		for index := chunk.start; index < chunk.end; index++ {
			chunkInputs = append(chunkInputs, absoluteImagePath(strings.TrimSpace(items[index].InputPath)))
		}

		chunkFormat := formats[chunk.start]
		args := []string{
			bridgePath,
			"--model", resolvedModel,
			"--format", chunkFormat,
			"--quality", strconv.Itoa(eraseDefaultQuality),
			"--threads", strconv.Itoa(rembgThreadCount()),
			"--regions-json", regionsJSON,
			"--out-dir", chunkOutDir,
		}
		args = append(args, chunkInputs...)

		chunkItemCount := chunk.end - chunk.start
		onLine := func(rawLine string) {
			line := strings.TrimSpace(rawLine)
			if line == "" || !strings.HasPrefix(line, "{") {
				return
			}

			var event eraseBridgeEvent
			if unmarshalErr := json.Unmarshal([]byte(line), &event); unmarshalErr != nil {
				return
			}
			if event.Index < 0 || event.Index >= chunkItemCount {
				return
			}

			globalIndex := chunk.start + event.Index
			state := &states[globalIndex]
			item := items[globalIndex]

			switch event.Event {
			case "progress":
				current := globalIndex + 1
				if current <= lastProgress {
					return
				}
				lastProgress = current
				if onProgress != nil {
					onProgress(current, len(items))
				}
			case "done":
				if state.reported {
					return
				}
				state.reported = true

				width, height, regionCount, verifyErr := verifyEraseBridgeOutput(event, chunkOutDir, *state)
				if verifyErr != nil {
					state.failure = &EraseItemFailure{
						Index:      globalIndex,
						InputPath:  item.InputPath,
						OutputPath: item.OutputPath,
						Code:       EraseCodeVerifyFailed,
						Message:    fmt.Sprintf("The object erase engine produced an invalid image for %s.", filepath.Base(item.InputPath)),
						Cause:      verifyErr,
					}
					return
				}

				if publishErr := publishEraseOutput(event.Output, item.OutputPath); publishErr != nil {
					state.failure = &EraseItemFailure{
						Index:      globalIndex,
						InputPath:  item.InputPath,
						OutputPath: item.OutputPath,
						Code:       publishErr.Code,
						Message:    publishErr.Message,
						Cause:      publishErr.Cause,
					}
					return
				}

				published = append(published, item.OutputPath)
				state.outcome = EraseOutcome{
					OutputPath: item.OutputPath,
					Width:      width,
					Height:     height,
					Regions:    regionCount,
				}
			case "error":
				if state.reported {
					return
				}
				state.reported = true
				state.failure = &EraseItemFailure{
					Index:      globalIndex,
					InputPath:  item.InputPath,
					OutputPath: item.OutputPath,
					Code:       EraseCodeProcessFailed,
					Message:    fmt.Sprintf("Could not erase objects in %s.", filepath.Base(item.InputPath)),
					Cause:      errors.New(rembgBoundMessage(event.Message, rembgMaxCauseRunes)),
				}
			}
		}

		runErr := runner.RunErase(ctx, workspace, resolvedPython, args, env, onLine)

		if cancelledBy, cancelled := eraseCancellationCause(ctx, runErr); cancelled {
			cancelledErr := newEraseCancelled(cancelledBy)

			return nil, eraseErrorWithCleanup(cancelledErr, published)
		}

		if runErr != nil && errors.Is(runErr, exec.ErrNotFound) {
			runtimeErr := &EraseError{
				Code:    EraseCodeRuntimeUnavailable,
				Message: fmt.Sprintf("the object erase Python interpreter could not run: %s", resolvedPython),
				Details: map[string]any{"pythonPath": resolvedPython},
				Cause:   runErr,
			}

			return nil, eraseErrorWithCleanup(runtimeErr, published)
		}

		var processCause error
		if runErr != nil {
			processCause = runErr
			details := map[string]any{"pythonPath": resolvedPython}
			var commandErr *EraseCommandError
			if errors.As(runErr, &commandErr) && strings.TrimSpace(commandErr.Stderr) != "" {
				details["stderr"] = commandErr.Stderr
			}
			processDetails = details
		}

		chunkFailed := false
		for index := chunk.start; index < chunk.end; index++ {
			state := &states[index]
			switch {
			case state.failure != nil:
				chunkFailed = true
			case state.outcome.OutputPath != "":
				// Validated and published.
			default:
				state.failure = &EraseItemFailure{
					Index:      index,
					InputPath:  items[index].InputPath,
					OutputPath: items[index].OutputPath,
					Code:       EraseCodeProcessFailed,
					Message:    fmt.Sprintf("The object erase engine produced no result for %s.", filepath.Base(items[index].InputPath)),
					Cause:      processCause,
				}
				chunkFailed = true
			}
		}
		if chunkFailed {
			failed = true
		}
	}

	if failed {
		cleanupErrors := removePublishedEraseOutputs(published)
		details := eraseCloneDetails(processDetails)
		if len(cleanupErrors) > 0 {
			details["cleanupErrors"] = cleanupErrors
		}

		return nil, eraseItemFailuresError(eraseRollbackFailures(items, states), len(items), details)
	}

	outcomes := make([]EraseOutcome, 0, len(items))
	for _, state := range states {
		if state.outcome.OutputPath != "" {
			outcomes = append(outcomes, state.outcome)
		}
	}

	return outcomes, nil
}

// eraseItemChunk is one contiguous global item range handled by one bridge
// process. A chunk never mixes output formats because the bridge saves every
// item in the format passed on its command line.
type eraseItemChunk struct {
	start int
	end   int
}

// eraseItemChunks splits items into argv-sized same-format chunks. A single
// path longer than the budget still gets its own chunk.
func eraseItemChunks(items []EraseItem, formats []string) []eraseItemChunk {
	chunks := make([]eraseItemChunk, 0, len(items)/rembgChunkMaxItems+1)
	for start := 0; start < len(items); {
		end := start
		chars := 0
		format := formats[start]
		for end < len(items) && end-start < rembgChunkMaxItems && formats[end] == format {
			length := len(strings.TrimSpace(items[end].InputPath))
			if end > start && chars+length > rembgChunkMaxChars {
				break
			}
			chars += length
			end++
		}
		if end == start {
			end = start + 1
		}

		chunks = append(chunks, eraseItemChunk{start: start, end: end})
		start = end
	}

	return chunks
}

// eraseRollbackFailures reports every item after a job-wide rollback.
func eraseRollbackFailures(items []EraseItem, states []eraseItemState) []EraseItemFailure {
	failures := make([]EraseItemFailure, 0, len(items))
	for index, item := range items {
		state := states[index]
		if state.failure != nil {
			failures = append(failures, *state.failure)
			continue
		}

		message := "Not processed because the job failed."
		if state.outcome.OutputPath != "" {
			message = "Not kept because the job failed."
		}
		failures = append(failures, EraseItemFailure{
			Index:      index,
			InputPath:  item.InputPath,
			OutputPath: item.OutputPath,
			Code:       EraseCodeBatchFailed,
			Message:    message,
		})
	}

	return failures
}

// ValidateEraseInput checks that inputPath is an existing regular image with a
// supported extension. It never decodes pixels.
func ValidateEraseInput(inputPath string) *EraseError {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return &EraseError{
			Code:    EraseCodeInvalidInput,
			Message: "inputPath is required",
		}
	}

	info, statErr := os.Stat(trimmed)
	if statErr != nil {
		message := fmt.Sprintf("%s cannot be read.", filepath.Base(trimmed))
		if errors.Is(statErr, os.ErrNotExist) {
			message = fmt.Sprintf("%s was not found.", filepath.Base(trimmed))
		}

		return &EraseError{
			Code:    EraseCodeInputNotFound,
			Message: message,
			Details: map[string]any{"inputPath": trimmed},
			Cause:   statErr,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return &EraseError{
			Code:    EraseCodeInputUnsupported,
			Message: fmt.Sprintf("%s is not a regular image file.", filepath.Base(trimmed)),
			Details: map[string]any{"inputPath": trimmed},
		}
	}

	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(trimmed), "."))
	if !eraseSupportsInputExtension(extension) {
		return &EraseError{
			Code:    EraseCodeInputUnsupported,
			Message: fmt.Sprintf("%s is not a supported image. Use %s.", filepath.Base(trimmed), eraseInputExtensionsLabel),
			Details: map[string]any{"inputPath": trimmed, "extension": extension},
		}
	}

	return nil
}

// preflightEraseItems validates every item before Python starts.
func preflightEraseItems(items []EraseItem) *EraseError {
	inputKeys := make(map[string]int, len(items))
	for index, item := range items {
		inputPath := strings.TrimSpace(item.InputPath)
		if inputErr := ValidateEraseInput(inputPath); inputErr != nil {
			return eraseWithIndex(inputErr, index)
		}

		meta, metaErr := readPlanImageMeta(inputPath)
		if metaErr != nil {
			return eraseWithIndex(&EraseError{
				Code:    EraseCodeInvalidInput,
				Message: fmt.Sprintf("%s is not a readable image.", filepath.Base(inputPath)),
				Details: map[string]any{"inputPath": inputPath},
				Cause:   metaErr,
			}, index)
		}
		pixels := int64(meta.Width) * int64(meta.Height)
		if pixels > eraseMaxImagePixels {
			return eraseWithIndex(&EraseError{
				Code: EraseCodeInputTooLarge,
				Message: fmt.Sprintf(
					"%s is %d×%d px (%.1f MP). The limit is %.0f MP; choose a smaller image.",
					filepath.Base(inputPath), meta.Width, meta.Height,
					float64(pixels)/1_000_000,
					float64(eraseMaxImagePixels)/1_000_000,
				),
				Details: map[string]any{
					"inputPath": inputPath,
					"width":     meta.Width,
					"height":    meta.Height,
					"pixels":    pixels,
					"maxPixels": eraseMaxImagePixels,
				},
			}, index)
		}

		inputKeys[rembgPathKey(inputPath)] = index
	}

	outputKeys := make(map[string]int, len(items))
	checkedDirs := make(map[string]struct{}, len(items))
	for index, item := range items {
		outputPath := strings.TrimSpace(item.OutputPath)
		if outputPath == "" {
			return &EraseError{
				Code:    EraseCodeOutputInvalid,
				Message: "outputPath is required",
				Details: map[string]any{"index": index, "inputPath": item.InputPath},
			}
		}

		format, expectedExtension := eraseFormatForInput(item.InputPath)
		if format == "" {
			return eraseWithIndex(&EraseError{
				Code:    EraseCodeInputUnsupported,
				Message: fmt.Sprintf("%s is not a supported image. Use %s.", filepath.Base(item.InputPath), eraseInputExtensionsLabel),
				Details: map[string]any{"inputPath": item.InputPath},
			}, index)
		}
		if !strings.EqualFold(filepath.Ext(outputPath), "."+expectedExtension) {
			return &EraseError{
				Code:    EraseCodeOutputInvalid,
				Message: fmt.Sprintf("outputPath must use the .%s extension", expectedExtension),
				Details: map[string]any{"index": index, "outputPath": outputPath, "format": format},
			}
		}

		key := rembgPathKey(outputPath)
		if inputIndex, collides := inputKeys[key]; collides {
			return &EraseError{
				Code:    EraseCodeOutputInvalid,
				Message: fmt.Sprintf("output path collides with input %s.", filepath.Base(items[inputIndex].InputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath, "inputIndex": inputIndex},
			}
		}
		if otherIndex, duplicate := outputKeys[key]; duplicate {
			return &EraseError{
				Code:    EraseCodeOutputInvalid,
				Message: fmt.Sprintf("output path is planned twice: %s.", filepath.Base(outputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath, "duplicateIndex": otherIndex},
			}
		}
		outputKeys[key] = index

		if _, statErr := os.Stat(outputPath); statErr == nil {
			return &EraseError{
				Code:    EraseCodeOutputExists,
				Message: fmt.Sprintf("%s already exists. Choose another name.", filepath.Base(outputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath},
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return &EraseError{
				Code:    EraseCodeOutputInvalid,
				Message: fmt.Sprintf("%s cannot be accessed.", filepath.Base(outputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath},
				Cause:   statErr,
			}
		}

		dir := filepath.Dir(outputPath)
		if _, checked := checkedDirs[dir]; checked {
			continue
		}
		checkedDirs[dir] = struct{}{}
		if dirErr := validateRembgOutputDir(dir); dirErr != nil {
			dirErr.Details = map[string]any{"index": index, "outputDir": dir}
			return eraseFromBackgroundError(dirErr)
		}
	}

	return nil
}

func validateErasePythonPath(pythonPath string) (string, *EraseError) {
	trimmed := strings.TrimSpace(pythonPath)
	if trimmed == "" {
		return "", &EraseError{
			Code:    EraseCodeRuntimeUnavailable,
			Message: "the object erase Python interpreter is not configured",
		}
	}

	resolved := absoluteImagePath(trimmed)
	info, statErr := os.Stat(resolved)
	if statErr != nil {
		return "", &EraseError{
			Code:    EraseCodeRuntimeUnavailable,
			Message: fmt.Sprintf("the object erase Python interpreter was not found: %s", resolved),
			Details: map[string]any{"pythonPath": resolved},
			Cause:   statErr,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return "", &EraseError{
			Code:    EraseCodeRuntimeUnavailable,
			Message: fmt.Sprintf("the object erase Python interpreter is not a file: %s", resolved),
			Details: map[string]any{"pythonPath": resolved},
		}
	}

	return resolved, nil
}

func validateEraseModelPath(modelPath string) (string, *EraseError) {
	trimmed := strings.TrimSpace(modelPath)
	if trimmed == "" {
		return "", &EraseError{
			Code:    EraseCodeModelUnavailable,
			Message: "the object erase model is not configured",
		}
	}

	resolved := absoluteImagePath(trimmed)
	info, statErr := os.Stat(resolved)
	if statErr != nil {
		return "", &EraseError{
			Code:    EraseCodeModelUnavailable,
			Message: fmt.Sprintf("the object erase model was not found: %s", resolved),
			Details: map[string]any{"modelPath": resolved},
			Cause:   statErr,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return "", &EraseError{
			Code:    EraseCodeModelUnavailable,
			Message: fmt.Sprintf("the object erase model is not a file: %s", resolved),
			Details: map[string]any{"modelPath": resolved},
		}
	}
	if info.Size() < eraseMinimumModelBytes {
		return "", &EraseError{
			Code:    EraseCodeModelUnavailable,
			Message: fmt.Sprintf("the object erase model is incomplete: %s", resolved),
			Details: map[string]any{"modelPath": resolved, "sizeBytes": info.Size()},
		}
	}

	return resolved, nil
}

// verifyEraseBridgeOutput validates one bridge output before publication:
// the file must live in the workspace output folder, decode with the requested
// format and match the input dimensions exactly.
func verifyEraseBridgeOutput(event eraseBridgeEvent, outDir string, state eraseItemState) (int, int, int, error) {
	outputPath := strings.TrimSpace(event.Output)
	if outputPath == "" {
		return 0, 0, 0, errors.New("the bridge reported an empty output path")
	}

	resolved := absoluteImagePath(outputPath)
	if rembgPathKey(filepath.Dir(resolved)) != rembgPathKey(outDir) {
		return 0, 0, 0, fmt.Errorf("the bridge wrote outside the workspace output folder: %s", outputPath)
	}
	if !strings.EqualFold(filepath.Ext(resolved), "."+eraseOutputExtension(state.format)) {
		return 0, 0, 0, fmt.Errorf("the bridge output does not use the .%s extension: %s", eraseOutputExtension(state.format), outputPath)
	}

	info, statErr := os.Stat(resolved)
	if statErr != nil {
		return 0, 0, 0, statErr
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, 0, 0, fmt.Errorf("the bridge output is empty: %s", outputPath)
	}
	if event.Width <= 0 || event.Height <= 0 {
		return 0, 0, 0, fmt.Errorf("the bridge reported invalid dimensions: %dx%d", event.Width, event.Height)
	}
	if event.Regions < 1 || event.Regions > eraseMaxRegions {
		return 0, 0, 0, fmt.Errorf("the bridge reported an invalid region count: %d", event.Regions)
	}

	meta, metaErr := readPlanImageMeta(resolved)
	if metaErr != nil {
		return 0, 0, 0, fmt.Errorf("decode the bridge output: %w", metaErr)
	}
	if meta.Format != state.format {
		return 0, 0, 0, fmt.Errorf("the bridge output is %s, want %s", meta.Format, state.format)
	}
	if meta.Width != state.expectedW || meta.Height != state.expectedH {
		return 0, 0, 0, fmt.Errorf(
			"the bridge output is %dx%d, want %dx%d (input size)",
			meta.Width, meta.Height, state.expectedW, state.expectedH,
		)
	}
	if event.Width != meta.Width || event.Height != meta.Height {
		return 0, 0, 0, fmt.Errorf("the bridge reported %dx%d but the file is %dx%d", event.Width, event.Height, meta.Width, meta.Height)
	}

	return meta.Width, meta.Height, event.Regions, nil
}

// publishEraseOutput writes the validated workspace file next to its
// destination, refuses an existing file and renames atomically.
func publishEraseOutput(sourcePath, destinationPath string) *EraseError {
	failure := publishOutput(sourcePath, destinationPath, eraseTempFilePattern)
	if failure == nil {
		return nil
	}
	baseName := filepath.Base(destinationPath)
	switch {
	case failure.sourceRead:
		return &EraseError{
			Code:    EraseCodePublishFailed,
			Message: fmt.Sprintf("Could not read the generated image for %s.", baseName),
			Cause:   failure.cause,
		}
	case failure.exists:
		return &EraseError{
			Code:    EraseCodeOutputExists,
			Message: fmt.Sprintf("%s already exists. Choose another name.", baseName),
		}
	default:
		return &EraseError{
			Code:    EraseCodePublishFailed,
			Message: fmt.Sprintf("Could not save %s.", baseName),
			Cause:   failure.cause,
		}
	}
}

func removePublishedEraseOutputs(paths []string) []string {
	cleanupErrors := make([]string, 0)
	for _, path := range paths {
		if err := rembgRemoveFile(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErrors = append(cleanupErrors, fmt.Sprintf("%s: %v", path, err))
		}
	}

	return cleanupErrors
}

// eraseErrorWithCleanup rolls back every output published by this call and
// adds the rollback failures to a whole-call error.
func eraseErrorWithCleanup(err *EraseError, published []string) *EraseError {
	cleanupErrors := removePublishedEraseOutputs(published)
	if len(cleanupErrors) == 0 {
		return err
	}

	if err.Details == nil {
		err.Details = make(map[string]any, 1)
	}
	err.Details["cleanupErrors"] = cleanupErrors

	return err
}

func eraseCloneDetails(details map[string]any) map[string]any {
	cloned := make(map[string]any, len(details)+1)
	for key, value := range details {
		cloned[key] = value
	}

	return cloned
}

// eraseChildEnv builds the child environment from os.Environ(), dropping
// Python's ambient import hooks and bounding CPU threads. It reuses the shared
// ONNX bridge sanitization of the face restoration engine.
func eraseChildEnv(pythonPath string) []string {
	return restoreChildEnv(pythonPath)
}

func eraseSupportsInputExtension(extension string) bool {
	for _, supported := range eraseInputExtensions {
		if supported == extension {
			return true
		}
	}

	return false
}

// eraseFormatForInput maps an input extension to the bridge encoding and the
// expected output extension. The input extension is preserved in the output.
func eraseFormatForInput(inputPath string) (string, string) {
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(inputPath)), "."))
	switch extension {
	case "jpg", "jpeg":
		return "jpeg", extension
	case "png":
		return "png", "png"
	case "webp":
		return "webp", "webp"
	default:
		return "", extension
	}
}

func eraseOutputExtension(format string) string {
	if format == "jpeg" {
		return "jpg"
	}

	return format
}

func eraseItemFailuresError(failures []EraseItemFailure, total int, details map[string]any) *EraseError {
	if len(failures) == 1 && total == 1 {
		failure := failures[0]

		return &EraseError{
			Code:     failure.Code,
			Message:  failure.Message,
			Details:  details,
			Cause:    failure.Cause,
			Failures: failures,
		}
	}

	return &EraseError{
		Code:     EraseCodeBatchFailed,
		Message:  fmt.Sprintf("%d of %d images could not be processed.", len(failures), total),
		Details:  details,
		Failures: failures,
	}
}

func newEraseCancelled(cause error) *EraseError {
	return &EraseError{
		Code:    EraseCodeCancelled,
		Message: "object erase was canceled",
		Cause:   cause,
	}
}

// eraseCancellationCause reports whether a failed run was cancelled. A nil
// run error is a successful run even when the context was cancelled afterwards.
func eraseCancellationCause(ctx context.Context, runErr error) (error, bool) {
	if runErr == nil {
		return nil, false
	}
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err(), true
	}
	if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
		return runErr, true
	}

	return nil, false
}

// eraseWithIndex adds the item position to an item-level error.
func eraseWithIndex(err *EraseError, index int) *EraseError {
	if err == nil {
		return nil
	}

	details := make(map[string]any, len(err.Details)+1)
	for key, value := range err.Details {
		details[key] = value
	}
	details["index"] = index
	err.Details = details

	return err
}

// eraseFromBackgroundError adapts a shared output-directory failure.
func eraseFromBackgroundError(err *BackgroundRemoveError) *EraseError {
	if err == nil {
		return nil
	}
	code := EraseCodeOutputInvalid
	if err.Code == BackgroundRemoveCodeOutputExists {
		code = EraseCodeOutputExists
	}

	return &EraseError{
		Code:    code,
		Message: err.Message,
		Details: err.Details,
		Cause:   err.Cause,
	}
}
