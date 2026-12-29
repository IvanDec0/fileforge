package image

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/platform/execx"
)

// Local face restoration runs the pinned YuNet detector and the pinned
// RestoreFormer++ ONNX model inside the shared managed ONNX virtual
// environment. One interpreter handles a whole same-format chunk so the models
// load once; the embedded bridge reports JSON lines and the engine validates
// and publishes every output atomically.
const (
	RestoreCodeRuntimeUnavailable  = "IMAGE_RESTORE_RUNTIME_UNAVAILABLE"
	RestoreCodeModelUnavailable    = "IMAGE_RESTORE_MODEL_UNAVAILABLE"
	RestoreCodeDetectorUnavailable = "IMAGE_RESTORE_DETECTOR_UNAVAILABLE"
	RestoreCodeInvalidInput        = "IMAGE_RESTORE_INPUT_INVALID"
	RestoreCodeInputNotFound       = "IMAGE_RESTORE_INPUT_NOT_FOUND"
	RestoreCodeInputUnsupported    = "IMAGE_RESTORE_INPUT_UNSUPPORTED"
	RestoreCodeInputTooLarge       = "IMAGE_RESTORE_INPUT_TOO_LARGE"
	RestoreCodeInvalidOption       = "IMAGE_RESTORE_OPTION_INVALID"
	RestoreCodeOutputInvalid       = "IMAGE_RESTORE_OUTPUT_INVALID"
	RestoreCodeOutputExists        = "IMAGE_RESTORE_OUTPUT_ALREADY_EXISTS"
	RestoreCodeProcessFailed       = "IMAGE_RESTORE_PROCESS_FAILED"
	RestoreCodeVerifyFailed        = "IMAGE_RESTORE_VERIFY_FAILED"
	RestoreCodePublishFailed       = "IMAGE_RESTORE_PUBLISH_FAILED"
	RestoreCodeBatchFailed         = "IMAGE_RESTORE_BATCH_FAILED"
	RestoreCodeCancelled           = "IMAGE_RESTORE_CANCELLED"
)

const (
	restoreTempDirPattern  = "fileforge-restore-*"
	restoreTempFilePattern = ".fileforge-restore-*.tmp"
	restoreBridgeFileName  = "restore_bridge.py"

	// restoreMinimumModelBytes rejects empty or truncated ONNX files before an
	// interpreter starts. The toolchain installer verifies the exact pinned
	// sizes and SHA-256; the engine only needs a plausibility floor.
	restoreMinimumModelBytes int64 = 64 << 10

	// restoreDefaultQuality is the JPEG/WebP encoder quality. PNG is lossless.
	restoreDefaultQuality = 92
)

// restoreMaxImagePixels bounds the in-memory canvas the bridge allocates.
// Restoration keeps the input dimensions, so this is both the input and the
// output cap. It matches the upscale output limit. It is a variable so tests
// can exercise the limit with a small fixture.
var restoreMaxImagePixels int64 = 64_000_000

// restoreInputExtensions is the exact input and output surface of face
// restoration. GIF, BMP and TIFF are deliberately excluded: the bridge writes
// only PNG, JPEG or WebP and preserving the source extension keeps plans clear.
var restoreInputExtensions = []string{"jpg", "jpeg", "png", "webp"}

// restoreBridgeSource is the Python bridge written to the workspace on every
// run.
//
//go:embed restore_bridge.py
var restoreBridgeSource []byte

// RestoreOptions describes one face-restoration pass.
type RestoreOptions struct {
	BlendPercent int
}

// RestoreItem is one input/output pair. Outputs are planned paths.
type RestoreItem struct {
	InputPath  string
	OutputPath string
}

// RestoreOutcome reports one published image, its pixel size and the number of
// faces blended into it.
type RestoreOutcome struct {
	OutputPath string
	Width      int
	Height     int
	Faces      int
}

// RestoreItemFailure is one per-item failure reported by the bridge or by
// publication. Message is user-facing; Cause keeps the raw error.
type RestoreItemFailure struct {
	Index      int
	InputPath  string
	OutputPath string
	Code       string
	Message    string
	Cause      error
}

// RestoreError is a typed failure with a stable IMAGE_RESTORE_* code. A batch
// with some failed items also carries Failures.
type RestoreError struct {
	Code     string
	Message  string
	Details  map[string]any
	Cause    error
	Failures []RestoreItemFailure
}

func (e *RestoreError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *RestoreError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Cause
}

// RestoreCommandRunner runs the bridge and streams its stdout lines. The
// engine owns parsing, validation and publication; the runner only executes
// Python.
//
// Contract: onLine is invoked serially from a single goroutine, never
// concurrently. RunRestore must return only after the last callback completed
// and the process is fully drained.
type RestoreCommandRunner interface {
	RunRestore(ctx context.Context, dir, pythonPath string, args []string, env []string, onLine func(string)) error
}

// RestoreCommandError keeps the bounded stderr tail next to the process error.
type RestoreCommandError struct {
	Err    error
	Stderr string
}

func (e *RestoreCommandError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Err.Error()
	}

	return e.Stderr
}

func (e *RestoreCommandError) Unwrap() error {
	if e == nil {
		return nil
	}

	return e.Err
}

// ExecRestoreCommandRunner runs real interpreters with execx, so context
// cancellation kills the process tree and the model stops loading.
type ExecRestoreCommandRunner struct{}

func (r *ExecRestoreCommandRunner) RunRestore(ctx context.Context, dir, pythonPath string, args []string, env []string, onLine func(string)) error {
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
		return &RestoreCommandError{Err: err, Stderr: result.Stderr}
	}

	return nil
}

// restoreBridgeEvent is one JSON line emitted by restore_bridge.py.
type restoreBridgeEvent struct {
	Event   string `json:"event"`
	Index   int    `json:"index"`
	Total   int    `json:"total"`
	Output  string `json:"output"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	Faces   int    `json:"faces"`
	Message string `json:"message"`
}

// restoreItemState tracks what the bridge reported for one planned item.
type restoreItemState struct {
	reported   bool
	outcome    RestoreOutcome
	failure    *RestoreItemFailure
	expectedW  int
	expectedH  int
	format     string
	outputPath string
	inputPath  string
}

// NormalizeRestoreOptions validates one restoration pass.
func NormalizeRestoreOptions(opts RestoreOptions) (RestoreOptions, *RestoreError) {
	if opts.BlendPercent < 0 || opts.BlendPercent > 100 {
		return RestoreOptions{}, &RestoreError{
			Code:    RestoreCodeInvalidOption,
			Message: "blendPercent must be between 0 and 100",
			Details: map[string]any{"blendPercent": opts.BlendPercent},
		}
	}

	return opts, nil
}

// RestoreImages validates the managed models and the batch, splits the batch
// into same-format bridge chunks and publishes each validated image atomically.
//
// Publication policy: an item is published only after its file exists, decodes,
// matches the input dimensions and matches the requested format. A destination
// is never overwritten. Any per-item failure, process failure or cancellation
// removes every output published by this call, so a failed or cancelled job
// leaves no partial results.
func RestoreImages(
	ctx context.Context,
	runner RestoreCommandRunner,
	pythonPath, detectorModelPath, restoreModelPath, workingDir string,
	items []RestoreItem,
	opts RestoreOptions,
	onProgress func(current, total int),
) ([]RestoreOutcome, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return nil, newRestoreCancelled(ctx.Err())
	}
	if runner == nil {
		runner = &ExecRestoreCommandRunner{}
	}

	normalized, optionErr := NormalizeRestoreOptions(opts)
	if optionErr != nil {
		return nil, optionErr
	}

	resolvedPython, pythonErr := validateRestorePythonPath(pythonPath)
	if pythonErr != nil {
		return nil, pythonErr
	}
	resolvedDetector, detectorErr := validateRestoreDetectorPath(detectorModelPath)
	if detectorErr != nil {
		return nil, detectorErr
	}
	resolvedModel, modelErr := validateRestoreModelPath(restoreModelPath)
	if modelErr != nil {
		return nil, modelErr
	}

	if len(items) == 0 {
		return nil, &RestoreError{
			Code:    RestoreCodeInvalidInput,
			Message: "at least one input image is required",
		}
	}
	if preflightErr := preflightRestoreItems(items); preflightErr != nil {
		return nil, preflightErr
	}

	workspace, workspaceErr := os.MkdirTemp(strings.TrimSpace(workingDir), restoreTempDirPattern)
	if workspaceErr != nil {
		return nil, &RestoreError{
			Code:    RestoreCodeProcessFailed,
			Message: "could not create the face restoration workspace",
			Cause:   workspaceErr,
		}
	}
	defer func() {
		_ = os.RemoveAll(workspace)
	}()
	if absolute, absErr := filepath.Abs(workspace); absErr == nil {
		workspace = absolute
	}

	bridgePath := filepath.Join(workspace, restoreBridgeFileName)
	if writeErr := os.WriteFile(bridgePath, restoreBridgeSource, 0o644); writeErr != nil {
		return nil, &RestoreError{
			Code:    RestoreCodeProcessFailed,
			Message: "could not write the face restoration bridge",
			Cause:   writeErr,
		}
	}

	env := restoreChildEnv(resolvedPython)

	states := make([]restoreItemState, len(items))
	formats := make([]string, len(items))
	for index, item := range items {
		meta, metaErr := readPlanImageMeta(item.InputPath)
		if metaErr != nil {
			return nil, &RestoreError{
				Code:    RestoreCodeInvalidInput,
				Message: fmt.Sprintf("%s is not a readable image.", filepath.Base(item.InputPath)),
				Details: map[string]any{"inputPath": item.InputPath},
				Cause:   metaErr,
			}
		}
		format, _ := restoreFormatForInput(item.InputPath)
		formats[index] = format
		states[index] = restoreItemState{
			inputPath:  item.InputPath,
			outputPath: item.OutputPath,
			expectedW:  meta.Width,
			expectedH:  meta.Height,
			format:     format,
		}
	}

	published := make([]string, 0, len(items))
	chunks := restoreItemChunks(items, formats)

	var processDetails map[string]any
	lastProgress := 0
	failed := false

	for chunkIndex, chunk := range chunks {
		if failed {
			break
		}

		chunkOutDir := filepath.Join(workspace, fmt.Sprintf("out-%d", chunkIndex))
		if mkdirErr := os.Mkdir(chunkOutDir, 0o755); mkdirErr != nil {
			chunkErr := &RestoreError{
				Code:    RestoreCodeProcessFailed,
				Message: "could not create the face restoration workspace output folder",
				Cause:   mkdirErr,
			}

			return nil, restoreErrorWithCleanup(chunkErr, published)
		}

		chunkInputs := make([]string, 0, chunk.end-chunk.start)
		for index := chunk.start; index < chunk.end; index++ {
			chunkInputs = append(chunkInputs, absoluteImagePath(strings.TrimSpace(items[index].InputPath)))
		}

		chunkFormat := formats[chunk.start]
		args := []string{
			bridgePath,
			"--detector-model", resolvedDetector,
			"--restore-model", resolvedModel,
			"--blend", strconv.Itoa(normalized.BlendPercent),
			"--format", chunkFormat,
			"--quality", strconv.Itoa(restoreDefaultQuality),
			"--threads", strconv.Itoa(rembgThreadCount()),
			"--out-dir", chunkOutDir,
		}
		args = append(args, chunkInputs...)

		chunkItemCount := chunk.end - chunk.start
		onLine := func(rawLine string) {
			line := strings.TrimSpace(rawLine)
			if line == "" || !strings.HasPrefix(line, "{") {
				return
			}

			var event restoreBridgeEvent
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

				width, height, faces, verifyErr := verifyRestoreBridgeOutput(event, chunkOutDir, *state)
				if verifyErr != nil {
					state.failure = &RestoreItemFailure{
						Index:      globalIndex,
						InputPath:  item.InputPath,
						OutputPath: item.OutputPath,
						Code:       RestoreCodeVerifyFailed,
						Message:    fmt.Sprintf("The face restoration engine produced an invalid image for %s.", filepath.Base(item.InputPath)),
						Cause:      verifyErr,
					}
					return
				}

				if publishErr := publishRestoreOutput(event.Output, item.OutputPath); publishErr != nil {
					state.failure = &RestoreItemFailure{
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
				state.outcome = RestoreOutcome{
					OutputPath: item.OutputPath,
					Width:      width,
					Height:     height,
					Faces:      faces,
				}
			case "error":
				if state.reported {
					return
				}
				state.reported = true
				state.failure = &RestoreItemFailure{
					Index:      globalIndex,
					InputPath:  item.InputPath,
					OutputPath: item.OutputPath,
					Code:       RestoreCodeProcessFailed,
					Message:    fmt.Sprintf("Could not restore faces in %s.", filepath.Base(item.InputPath)),
					Cause:      errors.New(rembgBoundMessage(event.Message, rembgMaxCauseRunes)),
				}
			}
		}

		runErr := runner.RunRestore(ctx, workspace, resolvedPython, args, env, onLine)

		if cancelledBy, cancelled := restoreCancellationCause(ctx, runErr); cancelled {
			cancelledErr := newRestoreCancelled(cancelledBy)

			return nil, restoreErrorWithCleanup(cancelledErr, published)
		}

		if runErr != nil && errors.Is(runErr, exec.ErrNotFound) {
			runtimeErr := &RestoreError{
				Code:    RestoreCodeRuntimeUnavailable,
				Message: fmt.Sprintf("the face restoration Python interpreter could not run: %s", resolvedPython),
				Details: map[string]any{"pythonPath": resolvedPython},
				Cause:   runErr,
			}

			return nil, restoreErrorWithCleanup(runtimeErr, published)
		}

		var processCause error
		if runErr != nil {
			processCause = runErr
			details := map[string]any{"pythonPath": resolvedPython}
			var commandErr *RestoreCommandError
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
				state.failure = &RestoreItemFailure{
					Index:      index,
					InputPath:  items[index].InputPath,
					OutputPath: items[index].OutputPath,
					Code:       RestoreCodeProcessFailed,
					Message:    fmt.Sprintf("The face restoration engine produced no result for %s.", filepath.Base(items[index].InputPath)),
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
		cleanupErrors := removePublishedRestoreOutputs(published)
		details := restoreCloneDetails(processDetails)
		if len(cleanupErrors) > 0 {
			details["cleanupErrors"] = cleanupErrors
		}

		return nil, restoreItemFailuresError(restoreRollbackFailures(items, states), len(items), details)
	}

	outcomes := make([]RestoreOutcome, 0, len(items))
	for _, state := range states {
		if state.outcome.OutputPath != "" {
			outcomes = append(outcomes, state.outcome)
		}
	}

	return outcomes, nil
}

// restoreItemChunk is one contiguous global item range handled by one bridge
// process. A chunk never mixes output formats because the bridge saves every
// item in the format passed on its command line.
type restoreItemChunk struct {
	start int
	end   int
}

// restoreItemChunks splits items into argv-sized same-format chunks. A single
// path longer than the budget still gets its own chunk.
func restoreItemChunks(items []RestoreItem, formats []string) []restoreItemChunk {
	chunks := make([]restoreItemChunk, 0, len(items)/rembgChunkMaxItems+1)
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

		chunks = append(chunks, restoreItemChunk{start: start, end: end})
		start = end
	}

	return chunks
}

// restoreRollbackFailures reports every item after a job-wide rollback.
func restoreRollbackFailures(items []RestoreItem, states []restoreItemState) []RestoreItemFailure {
	failures := make([]RestoreItemFailure, 0, len(items))
	for index, item := range items {
		state := states[index]
		if state.failure != nil {
			failures = append(failures, *state.failure)
			continue
		}

		message := "Not processed because the batch failed."
		if state.outcome.OutputPath != "" {
			message = "Not kept because the batch failed."
		}
		failures = append(failures, RestoreItemFailure{
			Index:      index,
			InputPath:  item.InputPath,
			OutputPath: item.OutputPath,
			Code:       RestoreCodeBatchFailed,
			Message:    message,
		})
	}

	return failures
}

// ValidateRestoreInput checks that inputPath is an existing regular image with
// a supported extension. It never decodes pixels.
func ValidateRestoreInput(inputPath string) *RestoreError {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return &RestoreError{
			Code:    RestoreCodeInvalidInput,
			Message: "inputPath is required",
		}
	}

	info, statErr := os.Stat(trimmed)
	if statErr != nil {
		message := fmt.Sprintf("%s cannot be read.", filepath.Base(trimmed))
		if errors.Is(statErr, os.ErrNotExist) {
			message = fmt.Sprintf("%s was not found.", filepath.Base(trimmed))
		}

		return &RestoreError{
			Code:    RestoreCodeInputNotFound,
			Message: message,
			Details: map[string]any{"inputPath": trimmed},
			Cause:   statErr,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return &RestoreError{
			Code:    RestoreCodeInputUnsupported,
			Message: fmt.Sprintf("%s is not a regular image file.", filepath.Base(trimmed)),
			Details: map[string]any{"inputPath": trimmed},
		}
	}

	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(trimmed), "."))
	if !restoreSupportsInputExtension(extension) {
		return &RestoreError{
			Code:    RestoreCodeInputUnsupported,
			Message: fmt.Sprintf("%s is not a supported image. Use %s.", filepath.Base(trimmed), strings.Join(restoreInputExtensions, ", ")),
			Details: map[string]any{"inputPath": trimmed, "extension": extension},
		}
	}

	return nil
}

// preflightRestoreItems validates every item before Python starts.
func preflightRestoreItems(items []RestoreItem) *RestoreError {
	inputKeys := make(map[string]int, len(items))
	for index, item := range items {
		inputPath := strings.TrimSpace(item.InputPath)
		if inputErr := ValidateRestoreInput(inputPath); inputErr != nil {
			return restoreWithIndex(inputErr, index)
		}

		meta, metaErr := readPlanImageMeta(inputPath)
		if metaErr != nil {
			return restoreWithIndex(&RestoreError{
				Code:    RestoreCodeInvalidInput,
				Message: fmt.Sprintf("%s is not a readable image.", filepath.Base(inputPath)),
				Details: map[string]any{"inputPath": inputPath},
				Cause:   metaErr,
			}, index)
		}
		pixels := int64(meta.Width) * int64(meta.Height)
		if pixels > restoreMaxImagePixels {
			return restoreWithIndex(&RestoreError{
				Code: RestoreCodeInputTooLarge,
				Message: fmt.Sprintf(
					"%s is %d×%d px (%.1f MP). The limit is %.0f MP; choose a smaller image.",
					filepath.Base(inputPath), meta.Width, meta.Height,
					float64(pixels)/1_000_000,
					float64(restoreMaxImagePixels)/1_000_000,
				),
				Details: map[string]any{
					"inputPath": inputPath,
					"width":     meta.Width,
					"height":    meta.Height,
					"pixels":    pixels,
					"maxPixels": restoreMaxImagePixels,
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
			return &RestoreError{
				Code:    RestoreCodeOutputInvalid,
				Message: "outputPath is required",
				Details: map[string]any{"index": index, "inputPath": item.InputPath},
			}
		}

		format, expectedExtension := restoreFormatForInput(item.InputPath)
		if format == "" {
			return restoreWithIndex(&RestoreError{
				Code:    RestoreCodeInputUnsupported,
				Message: fmt.Sprintf("%s is not a supported image. Use %s.", filepath.Base(item.InputPath), strings.Join(restoreInputExtensions, ", ")),
				Details: map[string]any{"inputPath": item.InputPath},
			}, index)
		}
		if !strings.EqualFold(filepath.Ext(outputPath), "."+expectedExtension) {
			return &RestoreError{
				Code:    RestoreCodeOutputInvalid,
				Message: fmt.Sprintf("outputPath must use the .%s extension", expectedExtension),
				Details: map[string]any{"index": index, "outputPath": outputPath, "format": format},
			}
		}

		key := rembgPathKey(outputPath)
		if inputIndex, collides := inputKeys[key]; collides {
			return &RestoreError{
				Code:    RestoreCodeOutputInvalid,
				Message: fmt.Sprintf("output path collides with input %s.", filepath.Base(items[inputIndex].InputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath, "inputIndex": inputIndex},
			}
		}
		if otherIndex, duplicate := outputKeys[key]; duplicate {
			return &RestoreError{
				Code:    RestoreCodeOutputInvalid,
				Message: fmt.Sprintf("output path is planned twice: %s.", filepath.Base(outputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath, "duplicateIndex": otherIndex},
			}
		}
		outputKeys[key] = index

		if _, statErr := os.Stat(outputPath); statErr == nil {
			return &RestoreError{
				Code:    RestoreCodeOutputExists,
				Message: fmt.Sprintf("%s already exists. Choose another name.", filepath.Base(outputPath)),
				Details: map[string]any{"index": index, "outputPath": outputPath},
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return &RestoreError{
				Code:    RestoreCodeOutputInvalid,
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
			return restoreFromBackgroundError(dirErr)
		}
	}

	return nil
}

func validateRestorePythonPath(pythonPath string) (string, *RestoreError) {
	trimmed := strings.TrimSpace(pythonPath)
	if trimmed == "" {
		return "", &RestoreError{
			Code:    RestoreCodeRuntimeUnavailable,
			Message: "the face restoration Python interpreter is not configured",
		}
	}

	resolved := absoluteImagePath(trimmed)
	info, statErr := os.Stat(resolved)
	if statErr != nil {
		return "", &RestoreError{
			Code:    RestoreCodeRuntimeUnavailable,
			Message: fmt.Sprintf("the face restoration Python interpreter was not found: %s", resolved),
			Details: map[string]any{"pythonPath": resolved},
			Cause:   statErr,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return "", &RestoreError{
			Code:    RestoreCodeRuntimeUnavailable,
			Message: fmt.Sprintf("the face restoration Python interpreter is not a file: %s", resolved),
			Details: map[string]any{"pythonPath": resolved},
		}
	}

	return resolved, nil
}

func validateRestoreDetectorPath(detectorPath string) (string, *RestoreError) {
	trimmed := strings.TrimSpace(detectorPath)
	if trimmed == "" {
		return "", &RestoreError{
			Code:    RestoreCodeDetectorUnavailable,
			Message: "the face detection model is not configured",
		}
	}

	resolved := absoluteImagePath(trimmed)
	info, statErr := os.Stat(resolved)
	if statErr != nil {
		return "", &RestoreError{
			Code:    RestoreCodeDetectorUnavailable,
			Message: fmt.Sprintf("the face detection model was not found: %s", resolved),
			Details: map[string]any{"detectorPath": resolved},
			Cause:   statErr,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return "", &RestoreError{
			Code:    RestoreCodeDetectorUnavailable,
			Message: fmt.Sprintf("the face detection model is not a file: %s", resolved),
			Details: map[string]any{"detectorPath": resolved},
		}
	}
	if info.Size() < restoreMinimumModelBytes {
		return "", &RestoreError{
			Code:    RestoreCodeDetectorUnavailable,
			Message: fmt.Sprintf("the face detection model is incomplete: %s", resolved),
			Details: map[string]any{"detectorPath": resolved, "sizeBytes": info.Size()},
		}
	}

	return resolved, nil
}

func validateRestoreModelPath(modelPath string) (string, *RestoreError) {
	trimmed := strings.TrimSpace(modelPath)
	if trimmed == "" {
		return "", &RestoreError{
			Code:    RestoreCodeModelUnavailable,
			Message: "the face restoration model is not configured",
		}
	}

	resolved := absoluteImagePath(trimmed)
	info, statErr := os.Stat(resolved)
	if statErr != nil {
		return "", &RestoreError{
			Code:    RestoreCodeModelUnavailable,
			Message: fmt.Sprintf("the face restoration model was not found: %s", resolved),
			Details: map[string]any{"modelPath": resolved},
			Cause:   statErr,
		}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return "", &RestoreError{
			Code:    RestoreCodeModelUnavailable,
			Message: fmt.Sprintf("the face restoration model is not a file: %s", resolved),
			Details: map[string]any{"modelPath": resolved},
		}
	}
	if info.Size() < restoreMinimumModelBytes {
		return "", &RestoreError{
			Code:    RestoreCodeModelUnavailable,
			Message: fmt.Sprintf("the face restoration model is incomplete: %s", resolved),
			Details: map[string]any{"modelPath": resolved, "sizeBytes": info.Size()},
		}
	}

	return resolved, nil
}

// verifyRestoreBridgeOutput validates one bridge output before publication:
// the file must live in the workspace output folder, decode with the requested
// format and match the input dimensions exactly.
func verifyRestoreBridgeOutput(event restoreBridgeEvent, outDir string, state restoreItemState) (int, int, int, error) {
	outputPath := strings.TrimSpace(event.Output)
	if outputPath == "" {
		return 0, 0, 0, errors.New("the bridge reported an empty output path")
	}

	resolved := absoluteImagePath(outputPath)
	if rembgPathKey(filepath.Dir(resolved)) != rembgPathKey(outDir) {
		return 0, 0, 0, fmt.Errorf("the bridge wrote outside the workspace output folder: %s", outputPath)
	}
	if !strings.EqualFold(filepath.Ext(resolved), "."+restoreOutputExtension(state.format)) {
		return 0, 0, 0, fmt.Errorf("the bridge output does not use the .%s extension: %s", restoreOutputExtension(state.format), outputPath)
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
	if event.Faces < 0 {
		return 0, 0, 0, fmt.Errorf("the bridge reported an invalid face count: %d", event.Faces)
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

	return meta.Width, meta.Height, event.Faces, nil
}

// publishRestoreOutput writes the validated workspace file next to its
// destination, refuses an existing file and renames atomically.
func publishRestoreOutput(sourcePath, destinationPath string) *RestoreError {
	failure := publishOutput(sourcePath, destinationPath, restoreTempFilePattern)
	if failure == nil {
		return nil
	}
	baseName := filepath.Base(destinationPath)
	switch {
	case failure.sourceRead:
		return &RestoreError{
			Code:    RestoreCodePublishFailed,
			Message: fmt.Sprintf("Could not read the generated image for %s.", baseName),
			Cause:   failure.cause,
		}
	case failure.exists:
		return &RestoreError{
			Code:    RestoreCodeOutputExists,
			Message: fmt.Sprintf("%s already exists. Choose another name.", baseName),
		}
	default:
		return &RestoreError{
			Code:    RestoreCodePublishFailed,
			Message: fmt.Sprintf("Could not save %s.", baseName),
			Cause:   failure.cause,
		}
	}
}

func removePublishedRestoreOutputs(paths []string) []string {
	cleanupErrors := make([]string, 0)
	for _, path := range paths {
		if err := rembgRemoveFile(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			cleanupErrors = append(cleanupErrors, fmt.Sprintf("%s: %v", path, err))
		}
	}

	return cleanupErrors
}

// restoreErrorWithCleanup rolls back every output published by this call and
// adds the rollback failures to a whole-call error.
func restoreErrorWithCleanup(err *RestoreError, published []string) *RestoreError {
	cleanupErrors := removePublishedRestoreOutputs(published)
	if len(cleanupErrors) == 0 {
		return err
	}

	if err.Details == nil {
		err.Details = make(map[string]any, 1)
	}
	err.Details["cleanupErrors"] = cleanupErrors

	return err
}

func restoreCloneDetails(details map[string]any) map[string]any {
	cloned := make(map[string]any, len(details)+1)
	for key, value := range details {
		cloned[key] = value
	}

	return cloned
}

// restoreChildEnv builds the child environment from os.Environ(), dropping
// Python's ambient import hooks and bounding CPU threads.
func restoreChildEnv(pythonPath string) []string {
	isManaged := func(key string) bool {
		switch strings.ToUpper(key) {
		case "PYTHONNOUSERSITE", "OMP_NUM_THREADS", "PATH", "PYTHONPATH", "PYTHONHOME", "PYTHONSTARTUP":
			return true
		default:
			return false
		}
	}

	env := make([]string, 0, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		key, _, found := strings.Cut(entry, "=")
		if !found || isManaged(key) {
			continue
		}
		env = append(env, entry)
	}

	pathValue := filepath.Dir(pythonPath)
	if inherited := os.Getenv("PATH"); inherited != "" {
		pathValue += string(os.PathListSeparator) + inherited
	}

	return append(env,
		"PYTHONNOUSERSITE=1",
		"OMP_NUM_THREADS="+strconv.Itoa(rembgThreadCount()),
		"PATH="+pathValue,
	)
}

func restoreSupportsInputExtension(extension string) bool {
	for _, supported := range restoreInputExtensions {
		if supported == extension {
			return true
		}
	}

	return false
}

// restoreFormatForInput maps an input extension to the bridge encoding and the
// expected output extension. The input extension is preserved in the output.
func restoreFormatForInput(inputPath string) (string, string) {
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

func restoreOutputExtension(format string) string {
	if format == "jpeg" {
		return "jpg"
	}

	return format
}

func restoreItemFailuresError(failures []RestoreItemFailure, total int, details map[string]any) *RestoreError {
	if len(failures) == 1 && total == 1 {
		failure := failures[0]

		return &RestoreError{
			Code:     failure.Code,
			Message:  failure.Message,
			Details:  details,
			Cause:    failure.Cause,
			Failures: failures,
		}
	}

	return &RestoreError{
		Code:     RestoreCodeBatchFailed,
		Message:  fmt.Sprintf("%d of %d images could not be processed.", len(failures), total),
		Details:  details,
		Failures: failures,
	}
}

func newRestoreCancelled(cause error) *RestoreError {
	return &RestoreError{
		Code:    RestoreCodeCancelled,
		Message: "face restoration was canceled",
		Cause:   cause,
	}
}

// restoreCancellationCause reports whether a failed run was cancelled. A nil
// run error is a successful run even when the context was cancelled afterwards.
func restoreCancellationCause(ctx context.Context, runErr error) (error, bool) {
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

// restoreWithIndex adds the batch position to an item-level error.
func restoreWithIndex(err *RestoreError, index int) *RestoreError {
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

// restoreFromBackgroundError adapts a shared output-directory failure.
func restoreFromBackgroundError(err *BackgroundRemoveError) *RestoreError {
	if err == nil {
		return nil
	}
	code := RestoreCodeOutputInvalid
	if err.Code == BackgroundRemoveCodeOutputExists {
		code = RestoreCodeOutputExists
	}

	return &RestoreError{
		Code:    code,
		Message: err.Message,
		Details: err.Details,
		Cause:   err.Cause,
	}
}
