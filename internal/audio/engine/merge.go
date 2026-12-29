package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/platform/ffmpegex"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	// Merge modes. Concat plays inputs in order; mix overlays them.
	MergeModeConcat = "concat"
	MergeModeMix    = "mix"

	DefaultMergeMode    = MergeModeConcat
	MinMergeInputs      = 2
	MaxMergeInputs      = 64
	MaxMergeFadeSeconds = 60.0
)

// MergeOptions controls how multiple inputs are combined and faded.
type MergeOptions struct {
	Mode           string
	FadeInSeconds  float64
	FadeOutSeconds float64
}

// DefaultMergeOptions returns the documented merge defaults.
func DefaultMergeOptions() MergeOptions {
	return MergeOptions{Mode: DefaultMergeMode}
}

// ResolveMergeOptions parses and validates the raw request options.
func ResolveMergeOptions(raw map[string]any) (MergeOptions, *AudioError) {
	options := DefaultMergeOptions()

	if value, present := raw["mode"]; present && value != nil {
		text, ok := value.(string)
		if !ok {
			return options, &AudioError{Code: ErrorCodeMergeOptionInvalid, Message: "mode must be concat or mix"}
		}
		if strings.TrimSpace(text) != "" {
			options.Mode = strings.ToLower(strings.TrimSpace(text))
		}
	}
	var err *AudioError
	if value, present := raw["fadeInSeconds"]; present && value != nil {
		options.FadeInSeconds, err = mergeFloatOption(value, "fadeInSeconds")
		if err != nil {
			return options, err
		}
	}
	if value, present := raw["fadeOutSeconds"]; present && value != nil {
		options.FadeOutSeconds, err = mergeFloatOption(value, "fadeOutSeconds")
		if err != nil {
			return options, err
		}
	}

	return NormalizeMergeOptions(options)
}

func mergeFloatOption(value any, key string) (float64, *AudioError) {
	switch typed := value.(type) {
	case float64:
		return typed, nil
	case float32:
		return float64(typed), nil
	case int:
		return float64(typed), nil
	case int32:
		return float64(typed), nil
	case int64:
		return float64(typed), nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err != nil {
			return 0, &AudioError{Code: ErrorCodeMergeOptionInvalid, Message: fmt.Sprintf("%s must be numeric", key)}
		}
		return parsed, nil
	default:
		return 0, &AudioError{Code: ErrorCodeMergeOptionInvalid, Message: fmt.Sprintf("%s must be numeric", key)}
	}
}

// NormalizeMergeOptions resolves defaults and validates mode and fade bounds.
func NormalizeMergeOptions(options MergeOptions) (MergeOptions, *AudioError) {
	options.Mode = strings.ToLower(strings.TrimSpace(options.Mode))
	if options.Mode == "" {
		options.Mode = DefaultMergeMode
	}
	if options.Mode != MergeModeConcat && options.Mode != MergeModeMix {
		return options, &AudioError{Code: ErrorCodeMergeOptionInvalid, Message: "mode must be concat or mix"}
	}
	if math.IsNaN(options.FadeInSeconds) || math.IsInf(options.FadeInSeconds, 0) || options.FadeInSeconds < 0 || options.FadeInSeconds > MaxMergeFadeSeconds {
		return options, &AudioError{
			Code:    ErrorCodeMergeOptionInvalid,
			Message: fmt.Sprintf("fadeInSeconds must be between 0 and %.0f", MaxMergeFadeSeconds),
		}
	}
	if math.IsNaN(options.FadeOutSeconds) || math.IsInf(options.FadeOutSeconds, 0) || options.FadeOutSeconds < 0 || options.FadeOutSeconds > MaxMergeFadeSeconds {
		return options, &AudioError{
			Code:    ErrorCodeMergeOptionInvalid,
			Message: fmt.Sprintf("fadeOutSeconds must be between 0 and %.0f", MaxMergeFadeSeconds),
		}
	}

	return options, nil
}

// MergeRequiredFilters lists the filters the mode and fades need.
func MergeRequiredFilters(options MergeOptions) []string {
	normalized, err := NormalizeMergeOptions(options)
	if err != nil {
		return nil
	}
	filters := []string{"concat"}
	if normalized.Mode == MergeModeMix {
		filters = []string{"amix"}
	}
	if normalized.FadeInSeconds > 0 || normalized.FadeOutSeconds > 0 {
		filters = append(filters, "afade")
	}

	return filters
}

// MergeExpectedDuration returns the duration a merge should produce: the sum
// for concat and the longest input for mix.
func MergeExpectedDuration(mode string, durations []float64) float64 {
	if len(durations) == 0 {
		return 0
	}
	if strings.EqualFold(strings.TrimSpace(mode), MergeModeMix) {
		longest := 0.0
		for _, duration := range durations {
			if duration > longest {
				longest = duration
			}
		}
		return longest
	}

	total := 0.0
	for _, duration := range durations {
		total += duration
	}

	return total
}

// MergeRequest describes one multi-input merge. InputDurations may be supplied
// by the plan so execution does not re-probe; when omitted, Merge probes them.
type MergeRequest struct {
	InputPaths     []string
	OutputPath     string
	Format         string
	Options        MergeOptions
	InputDurations []float64
}

// ValidateMergeRequest checks input count, paths, format, options and — when
// durations are provided — the duration cap and fade bounds.
func ValidateMergeRequest(req MergeRequest) *AudioError {
	options, optionsErr := NormalizeMergeOptions(req.Options)
	if optionsErr != nil {
		return optionsErr
	}
	if _, formatErr := FormatByName(req.Format); formatErr != nil {
		return formatErr
	}
	if len(req.InputPaths) < MinMergeInputs {
		return &AudioError{Code: ErrorCodeMergeInputRequired, Message: "at least 2 input audio files are required"}
	}
	if len(req.InputPaths) > MaxMergeInputs {
		return &AudioError{
			Code:    ErrorCodeMergeInputLimit,
			Message: fmt.Sprintf("one merge supports at most %d input files", MaxMergeInputs),
		}
	}

	inputs := make([]string, 0, len(req.InputPaths))
	for _, rawInputPath := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInputPath)
		if inputPath == "" {
			return &AudioError{Code: ErrorCodeMergeInputRequired, Message: "inputPaths must not contain empty values"}
		}
		if !IsAudioInputExtension(ExtensionOf(inputPath)) {
			return &AudioError{
				Code:    ErrorCodeMergeInputUnsupported,
				Message: fmt.Sprintf("merge does not support .%s input; use audio files", ExtensionOf(inputPath)),
			}
		}
		inputs = append(inputs, inputPath)
	}

	outputKey := fsx.NormalizePathKey(strings.TrimSpace(req.OutputPath))
	for _, inputPath := range inputs {
		if fsx.NormalizePathKey(inputPath) == outputKey {
			return &AudioError{Code: ErrorCodeOutputCollidesInput, Message: "outputPath collides with an input file"}
		}
	}
	if pathErr := validateAudioProcessPaths(inputs[0], req.OutputPath, req.Format); pathErr != nil {
		return pathErr
	}
	for _, inputPath := range inputs[1:] {
		if _, err := os.Stat(inputPath); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return &AudioError{Code: ErrorCodeInputNotFound, Message: fmt.Sprintf("input does not exist: %s", inputPath), Cause: err}
			}
			return &AudioError{Code: ErrorCodeInputNotFound, Message: fmt.Sprintf("input is not accessible: %s", inputPath), Cause: err}
		}
	}

	if len(req.InputDurations) > 0 {
		if len(req.InputDurations) != len(inputs) {
			return &AudioError{Code: ErrorCodeMergeOptionInvalid, Message: "input durations must match the input count"}
		}
		for _, duration := range req.InputDurations {
			if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
				return &AudioError{Code: ErrorCodeMergeDurationUnavailable, Message: "every input needs a positive readable duration"}
			}
		}
		expected := MergeExpectedDuration(options.Mode, req.InputDurations)
		if expected > MaxAudioDurationSeconds {
			return &AudioError{
				Code:    ErrorCodeMergeDurationLimit,
				Message: fmt.Sprintf("the merged output would exceed the %d hour cap", MaxAudioDurationSeconds/3600),
			}
		}
		if options.FadeInSeconds+options.FadeOutSeconds > expected+trimBoundaryEpsilonSeconds {
			return &AudioError{
				Code:    ErrorCodeMergeOptionInvalid,
				Message: fmt.Sprintf("fade in plus fade out (%.2fs) cannot exceed the %.2fs output", options.FadeInSeconds+options.FadeOutSeconds, expected),
			}
		}
	}

	return nil
}

// BuildMergeArgs builds the filter_complex graph: concat in input order or
// amix with duration=longest and no automatic normalization, followed by
// optional fade-in and fade-out on the merged stream.
func BuildMergeArgs(req MergeRequest) ([]string, *AudioError) {
	if err := ValidateMergeRequest(req); err != nil {
		return nil, err
	}
	options, optionsErr := NormalizeMergeOptions(req.Options)
	if optionsErr != nil {
		return nil, optionsErr
	}
	format, formatErr := FormatByName(req.Format)
	if formatErr != nil {
		return nil, formatErr
	}

	total := MergeExpectedDuration(options.Mode, req.InputDurations)
	if options.FadeOutSeconds > 0 {
		if total <= 0 {
			return nil, &AudioError{Code: ErrorCodeMergeDurationUnavailable, Message: "fadeOutSeconds needs input durations to place the fade-out"}
		}
		if options.FadeInSeconds+options.FadeOutSeconds > total+trimBoundaryEpsilonSeconds {
			return nil, &AudioError{Code: ErrorCodeMergeOptionInvalid, Message: "fade in plus fade out cannot exceed the output duration"}
		}
	}

	inputs := make([]string, 0, len(req.InputPaths)+4)
	inputs = append(inputs, "-y")
	labels := make([]string, 0, len(req.InputPaths))
	for index, rawInputPath := range req.InputPaths {
		inputs = append(inputs, "-i", strings.TrimSpace(rawInputPath))
		labels = append(labels, fmt.Sprintf("[%d:a]", index))
	}

	var core string
	if options.Mode == MergeModeMix {
		core = fmt.Sprintf("%samix=inputs=%d:duration=longest:normalize=0", strings.Join(labels, ""), len(labels))
	} else {
		core = fmt.Sprintf("%sconcat=n=%d:v=0:a=1", strings.Join(labels, ""), len(labels))
	}

	fades := make([]string, 0, 2)
	if options.FadeInSeconds > 0 {
		fades = append(fades, fmt.Sprintf("afade=t=in:st=0:d=%s", formatSeconds(options.FadeInSeconds)))
	}
	if options.FadeOutSeconds > 0 {
		start := total - options.FadeOutSeconds
		if start < 0 {
			start = 0
		}
		fades = append(fades, fmt.Sprintf("afade=t=out:st=%s:d=%s", formatSeconds(start), formatSeconds(options.FadeOutSeconds)))
	}

	var graph string
	if len(fades) == 0 {
		graph = core + "[aout]"
	} else {
		graph = core + "[merged];[merged]" + strings.Join(fades, ",") + "[aout]"
	}

	args := append(inputs, "-filter_complex", graph, "-map", "[aout]")
	args = appendAudioEncodeArgs(args, format, 0)
	args = ffmpegex.WithGlobalArgs(args)

	return append(args, strings.TrimSpace(req.OutputPath)), nil
}

var mergeProcessErrors = processErrorCodes{
	Failed:             ErrorCodeMergeFailed,
	Cancelled:          ErrorCodeMergeCancelled,
	OutputWriteFailed:  ErrorCodeMergeOutputWriteFailed,
	InputOpenFailed:    ErrorCodeMergeInputOpenFailed,
	EncoderUnavailable: ErrorCodeMergeEncoderUnavailable,
	FilterUnavailable:  ErrorCodeMergeFilterUnavailable,
}

// Merge combines inputs into one staged output, verifies codec and duration
// against the mode's expectation and publishes it atomically.
func Merge(ctx context.Context, probe RuntimeProbe, filters *FilterProbe, runner ffmpegex.CommandRunner, req MergeRequest, onProgress func(percent float64, message string)) *AudioError {
	probe = resolveRuntimeProbe(probe)
	if runtimeErr := probe.Check(ctx); runtimeErr != nil {
		return &AudioError{Code: runtimeErrorCode(runtimeErr), Message: runtimeErrorMessage(runtimeErr), Cause: runtimeErr}
	}
	if runner == nil {
		runner = &ffmpegex.ExecCommandRunner{}
	}
	if validationErr := ValidateMergeRequest(req); validationErr != nil {
		return validationErr
	}
	options, optionsErr := NormalizeMergeOptions(req.Options)
	if optionsErr != nil {
		return optionsErr
	}
	format, formatErr := FormatByName(req.Format)
	if formatErr != nil {
		return formatErr
	}

	durations := req.InputDurations
	if !validMergeDurations(durations, len(req.InputPaths)) {
		durations = make([]float64, len(req.InputPaths))
		for index, inputPath := range req.InputPaths {
			duration := probeSourceDuration(ctx, strings.TrimSpace(inputPath))
			if duration <= 0 {
				return &AudioError{
					Code:    ErrorCodeMergeDurationUnavailable,
					Message: fmt.Sprintf("the duration of %s could not be read", filepath.Base(strings.TrimSpace(inputPath))),
				}
			}
			durations[index] = duration
		}
		req.InputDurations = durations
		if validationErr := ValidateMergeRequest(req); validationErr != nil {
			return validationErr
		}
	}

	if filterErr := ensureAudioFilters(ctx, filters, MergeRequiredFilters(options), ErrorCodeMergeFilterUnavailable); filterErr != nil {
		return filterErr
	}

	expectedSeconds := MergeExpectedDuration(options.Mode, durations)

	tempPath, tempErr := ffmpegex.TempOutputPath(req.OutputPath)
	if tempErr != nil {
		return &AudioError{Code: ErrorCodeMergeOutputWriteFailed, Message: "merged output could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			ffmpegex.RemoveTempOutput(tempPath)
		}
	}()

	tempRequest := req
	tempRequest.OutputPath = tempPath
	args, argsErr := BuildMergeArgs(tempRequest)
	if argsErr != nil {
		return argsErr
	}

	if runErr := ffmpegex.RunWithProgress(ctx, runner, args, expectedSeconds, onProgress); runErr != nil {
		return mapProcessExecutionError(runErr, "audio merge", mergeProcessErrors)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return mapProcessExecutionError(ctxErr, "audio merge", mergeProcessErrors)
	}

	if verifyErr := verifyProcessedAudio(ctx, tempPath, format, expectedSeconds, audioDurationTolerance(expectedSeconds), ErrorCodeMergeVerifyFailed); verifyErr != nil {
		return verifyErr
	}

	if publishErr := ffmpegex.PublishOutput(tempPath, req.OutputPath); publishErr != nil {
		return &AudioError{Code: ErrorCodeMergeOutputWriteFailed, Message: "merged output could not be published", Cause: publishErr}
	}
	published = true

	return nil
}

func validMergeDurations(durations []float64, inputCount int) bool {
	if len(durations) != inputCount {
		return false
	}
	for _, duration := range durations {
		if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
			return false
		}
	}

	return true
}
