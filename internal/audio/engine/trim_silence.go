package engine

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"fileforge-desktop/internal/platform/ffmpegex"
)

const (
	// Silence trimming defaults and bounds.
	DefaultTrimThresholdDb     = -50.0
	MinTrimThresholdDb         = -60.0
	MaxTrimThresholdDb         = -20.0
	DefaultTrimMinSilence      = 0.5
	MinTrimMinSilence          = 0.05
	MaxTrimMinSilence          = 10.0
	DefaultTrimPaddingSeconds  = 0.1
	MinTrimPaddingSeconds      = 0.0
	MaxTrimPaddingSeconds      = 2.0
	MaxTrimSegments            = 500
	MaxTrimSilenceDetections   = 10000
	trimBoundaryEpsilonSeconds = 0.0001
)

// TrimSilenceOptions controls silence detection and how much silence is kept
// around audible passages.
type TrimSilenceOptions struct {
	ThresholdDb       float64
	MinSilenceSeconds float64
	PaddingSeconds    float64
}

// DefaultTrimSilenceOptions returns the documented defaults.
func DefaultTrimSilenceOptions() TrimSilenceOptions {
	return TrimSilenceOptions{
		ThresholdDb:       DefaultTrimThresholdDb,
		MinSilenceSeconds: DefaultTrimMinSilence,
		PaddingSeconds:    DefaultTrimPaddingSeconds,
	}
}

// ResolveTrimSilenceOptions parses and validates the raw request options.
func ResolveTrimSilenceOptions(raw map[string]any) (TrimSilenceOptions, *AudioError) {
	options := DefaultTrimSilenceOptions()

	var err *AudioError
	if value, present := raw["thresholdDb"]; present && value != nil {
		options.ThresholdDb, err = trimSilenceFloatOption(value, "thresholdDb")
		if err != nil {
			return options, err
		}
	}
	if value, present := raw["minSilenceSeconds"]; present && value != nil {
		options.MinSilenceSeconds, err = trimSilenceFloatOption(value, "minSilenceSeconds")
		if err != nil {
			return options, err
		}
	}
	if value, present := raw["paddingSeconds"]; present && value != nil {
		options.PaddingSeconds, err = trimSilenceFloatOption(value, "paddingSeconds")
		if err != nil {
			return options, err
		}
	}

	return NormalizeTrimSilenceOptions(options)
}

func trimSilenceFloatOption(value any, key string) (float64, *AudioError) {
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
			return 0, &AudioError{Code: ErrorCodeTrimSilenceOptionInvalid, Message: fmt.Sprintf("%s must be numeric", key)}
		}
		return parsed, nil
	default:
		return 0, &AudioError{Code: ErrorCodeTrimSilenceOptionInvalid, Message: fmt.Sprintf("%s must be numeric", key)}
	}
}

// NormalizeTrimSilenceOptions validates the documented ranges.
func NormalizeTrimSilenceOptions(options TrimSilenceOptions) (TrimSilenceOptions, *AudioError) {
	if math.IsNaN(options.ThresholdDb) || math.IsInf(options.ThresholdDb, 0) || options.ThresholdDb < MinTrimThresholdDb || options.ThresholdDb > MaxTrimThresholdDb {
		return options, &AudioError{
			Code:    ErrorCodeTrimSilenceOptionInvalid,
			Message: fmt.Sprintf("thresholdDb must be between %.0f and %.0f", MinTrimThresholdDb, MaxTrimThresholdDb),
		}
	}
	if math.IsNaN(options.MinSilenceSeconds) || math.IsInf(options.MinSilenceSeconds, 0) || options.MinSilenceSeconds < MinTrimMinSilence || options.MinSilenceSeconds > MaxTrimMinSilence {
		return options, &AudioError{
			Code:    ErrorCodeTrimSilenceOptionInvalid,
			Message: fmt.Sprintf("minSilenceSeconds must be between %.2f and %.0f", MinTrimMinSilence, MaxTrimMinSilence),
		}
	}
	if math.IsNaN(options.PaddingSeconds) || math.IsInf(options.PaddingSeconds, 0) || options.PaddingSeconds < MinTrimPaddingSeconds || options.PaddingSeconds > MaxTrimPaddingSeconds {
		return options, &AudioError{
			Code:    ErrorCodeTrimSilenceOptionInvalid,
			Message: fmt.Sprintf("paddingSeconds must be between %.0f and %.0f", MinTrimPaddingSeconds, MaxTrimPaddingSeconds),
		}
	}

	return options, nil
}

// TrimSegment is one audible range kept in the output timeline.
type TrimSegment struct {
	StartSeconds float64
	EndSeconds   float64
}

// Duration reports the segment length in seconds.
func (s TrimSegment) Duration() float64 {
	return s.EndSeconds - s.StartSeconds
}

// TrimPlan is the result of converting detected silences into kept segments.
// Trimmed is false when no silence could be removed; the caller then emits a
// re-encoded copy and the documented no_silence_removed warning.
type TrimPlan struct {
	Segments       []TrimSegment
	KeptSeconds    float64
	RemovedSeconds float64
	Trimmed        bool
}

// BuildTrimPlan computes the kept ranges from detected silences. Leading and
// trailing silence are removed up to the padding that stays next to speech;
// interior pauses keep padding on both sides. A fully silent file has no kept
// segments and returns AUDIO_TRIM_SILENCE_NO_SPEECH.
func BuildTrimPlan(silences []Silence, duration, padding float64) (TrimPlan, *AudioError) {
	if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
		return TrimPlan{}, &AudioError{Code: ErrorCodeTrimSilenceDurationUnavailable, Message: "the audio duration could not be determined"}
	}
	if math.IsNaN(padding) || math.IsInf(padding, 0) || padding < MinTrimPaddingSeconds || padding > MaxTrimPaddingSeconds {
		return TrimPlan{}, &AudioError{
			Code:    ErrorCodeTrimSilenceOptionInvalid,
			Message: fmt.Sprintf("paddingSeconds must be between %.0f and %.0f", MinTrimPaddingSeconds, MaxTrimPaddingSeconds),
		}
	}

	type removal struct {
		start float64
		end   float64
	}
	removals := make([]removal, 0, len(silences))
	for _, silence := range silences {
		start := silence.Start
		end := silence.End
		if math.IsNaN(start) || math.IsInf(start, 0) {
			continue
		}
		if start < 0 {
			start = 0
		}
		if start >= duration {
			continue
		}

		openEnd := silence.Open || math.IsNaN(end) || math.IsInf(end, 0) || end <= start
		if !openEnd && end > duration {
			end = duration
		}

		touchesStart := start <= trimBoundaryEpsilonSeconds
		touchesEnd := openEnd || end >= duration-trimBoundaryEpsilonSeconds

		switch {
		case touchesStart && touchesEnd:
			removals = append(removals, removal{start: 0, end: duration})
		case touchesStart:
			removalEnd := end - padding
			if removalEnd > 0 {
				if removalEnd > duration {
					removalEnd = duration
				}
				removals = append(removals, removal{start: 0, end: removalEnd})
			}
		case touchesEnd:
			removalStart := start + padding
			if removalStart < duration {
				if removalStart < 0 {
					removalStart = 0
				}
				removals = append(removals, removal{start: removalStart, end: duration})
			}
		default:
			removalStart := start + padding
			removalEnd := end - padding
			if removalEnd > removalStart {
				removals = append(removals, removal{start: removalStart, end: removalEnd})
			}
		}
	}

	if len(removals) == 0 {
		return TrimPlan{
			Segments:    []TrimSegment{{StartSeconds: 0, EndSeconds: duration}},
			KeptSeconds: duration,
			Trimmed:     false,
		}, nil
	}

	sort.SliceStable(removals, func(i, j int) bool {
		return removals[i].start < removals[j].start
	})
	merged := make([]removal, 0, len(removals))
	for _, item := range removals {
		if item.end <= item.start {
			continue
		}
		if len(merged) == 0 || item.start > merged[len(merged)-1].end+trimBoundaryEpsilonSeconds {
			merged = append(merged, item)
			continue
		}
		if item.end > merged[len(merged)-1].end {
			merged[len(merged)-1].end = item.end
		}
	}

	segments := make([]TrimSegment, 0, len(merged)+1)
	cursor := 0.0
	for _, item := range merged {
		if item.start > cursor+trimBoundaryEpsilonSeconds {
			segments = append(segments, TrimSegment{
				StartSeconds: roundTrimSeconds(cursor),
				EndSeconds:   roundTrimSeconds(item.start),
			})
		}
		if item.end > cursor {
			cursor = item.end
		}
	}
	if duration > cursor+trimBoundaryEpsilonSeconds {
		segments = append(segments, TrimSegment{
			StartSeconds: roundTrimSeconds(cursor),
			EndSeconds:   roundTrimSeconds(duration),
		})
	}

	valid := segments[:0]
	for _, segment := range segments {
		if segment.EndSeconds > segment.StartSeconds {
			valid = append(valid, segment)
		}
	}
	segments = valid

	if len(segments) == 0 {
		return TrimPlan{}, &AudioError{
			Code:    ErrorCodeTrimSilenceNoSpeech,
			Message: "no audible section was found; the whole file is below the silence threshold",
		}
	}
	if len(segments) > MaxTrimSegments {
		return TrimPlan{}, &AudioError{
			Code:    ErrorCodeTrimSilenceLimit,
			Message: fmt.Sprintf("silence trimming would create %d segments; the cap is %d. Raise minSilenceSeconds or the threshold.", len(segments), MaxTrimSegments),
		}
	}

	kept := 0.0
	for _, segment := range segments {
		kept += segment.Duration()
	}
	removed := duration - kept
	if removed < 0 {
		removed = 0
	}

	return TrimPlan{
		Segments:       segments,
		KeptSeconds:    kept,
		RemovedSeconds: removed,
		Trimmed:        removed > 0.001,
	}, nil
}

func roundTrimSeconds(value float64) float64 {
	return math.Round(value*1_000_000) / 1_000_000
}

// DetectTrimPlan detects silences and converts them into kept segments. It is
// the plan half of the tool; execute uses those exact segments so preview and
// output cannot disagree.
func DetectTrimPlan(ctx context.Context, path string, duration float64, options TrimSilenceOptions) (TrimPlan, *AudioError) {
	if _, err := NormalizeTrimSilenceOptions(options); err != nil {
		return TrimPlan{}, err
	}
	if math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 {
		return TrimPlan{}, &AudioError{Code: ErrorCodeTrimSilenceDurationUnavailable, Message: "the audio duration could not be determined"}
	}
	if duration > MaxAudioDurationSeconds {
		return TrimPlan{}, &AudioError{
			Code:    ErrorCodeTrimSilenceDurationLimit,
			Message: fmt.Sprintf("silence trimming is capped at %d hours per file", MaxAudioDurationSeconds/3600),
		}
	}

	silences, detectErr := DetectSilences(ctx, strings.TrimSpace(path), options.ThresholdDb, options.MinSilenceSeconds, MaxTrimSilenceDetections)
	if detectErr != nil {
		return TrimPlan{}, translateTrimSilenceError(detectErr)
	}

	return BuildTrimPlan(silences, duration, options.PaddingSeconds)
}

func translateTrimSilenceError(err *AudioError) *AudioError {
	if err == nil {
		return nil
	}
	switch err.Code {
	case ErrorCodeCancelled:
		return &AudioError{Code: ErrorCodeTrimSilenceCancelled, Message: "silence detection canceled", Cause: err}
	case ErrorCodeChapterDetectionLimit:
		return &AudioError{
			Code:    ErrorCodeTrimSilenceLimit,
			Message: fmt.Sprintf("silence detection found more than %d pauses", MaxTrimSilenceDetections),
			Cause:   err,
		}
	case ErrorCodeExecutionFailed:
		return &AudioError{Code: ErrorCodeTrimSilenceFailed, Message: "silence detection failed", Cause: err}
	case ErrorCodeInputOpenFailed:
		return &AudioError{Code: ErrorCodeTrimSilenceInputOpenFailed, Message: "ffmpeg could not read the input file", Cause: err}
	default:
		return err
	}
}

// TrimSilenceRequest describes one re-encoded trim. Segments are the kept
// ranges produced by BuildTrimPlan or DetectTrimPlan.
type TrimSilenceRequest struct {
	InputPath  string
	OutputPath string
	Format     string
	Segments   []TrimSegment
}

// ValidateTrimSilenceRequest checks paths, format, input container and segments.
func ValidateTrimSilenceRequest(req TrimSilenceRequest) *AudioError {
	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return &AudioError{Code: ErrorCodeInputRequired, Message: "inputPath is required"}
	}
	if !IsAudioInputExtension(ExtensionOf(inputPath)) {
		return &AudioError{
			Code:    ErrorCodeTrimSilenceInputUnsupported,
			Message: fmt.Sprintf("silence trimming does not support .%s input; use an audio file", ExtensionOf(inputPath)),
		}
	}
	if _, formatErr := FormatByName(req.Format); formatErr != nil {
		return formatErr
	}
	if len(req.Segments) == 0 {
		return &AudioError{Code: ErrorCodeTrimSilenceOptionInvalid, Message: "at least one kept segment is required"}
	}
	if len(req.Segments) > MaxTrimSegments {
		return &AudioError{
			Code:    ErrorCodeTrimSilenceLimit,
			Message: fmt.Sprintf("silence trimming supports at most %d segments", MaxTrimSegments),
		}
	}
	for index, segment := range req.Segments {
		if math.IsNaN(segment.StartSeconds) || math.IsInf(segment.StartSeconds, 0) ||
			math.IsNaN(segment.EndSeconds) || math.IsInf(segment.EndSeconds, 0) ||
			segment.StartSeconds < 0 || segment.EndSeconds <= segment.StartSeconds {
			return &AudioError{
				Code:    ErrorCodeTrimSilenceOptionInvalid,
				Message: fmt.Sprintf("segment %d must have 0 <= start < end", index+1),
			}
		}
	}

	return validateAudioProcessPaths(inputPath, req.OutputPath, req.Format)
}

// TrimSilenceRequiredFilters lists the filters used by the deterministic trim
// graph for the given segment count.
func TrimSilenceRequiredFilters(segments []TrimSegment) []string {
	if len(segments) > 1 {
		return []string{"atrim", "asetpts", "concat"}
	}

	return []string{"atrim", "asetpts"}
}

// BuildTrimSilenceGraph builds the filter_complex graph: each segment is
// trimmed from the source stream, its timestamps reset, and the kept ranges
// are concatenated in order.
func BuildTrimSilenceGraph(segments []TrimSegment) string {
	if len(segments) == 1 {
		segment := segments[0]
		return fmt.Sprintf(
			"[0:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS[aout]",
			formatSeconds(segment.StartSeconds),
			formatSeconds(segment.EndSeconds),
		)
	}

	parts := make([]string, 0, len(segments)+1)
	labels := make([]string, 0, len(segments))
	for index, segment := range segments {
		label := fmt.Sprintf("a%d", index)
		labels = append(labels, "["+label+"]")
		parts = append(parts, fmt.Sprintf(
			"[0:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS[%s]",
			formatSeconds(segment.StartSeconds),
			formatSeconds(segment.EndSeconds),
			label,
		))
	}
	parts = append(parts, fmt.Sprintf(
		"%sconcat=n=%d:v=0:a=1[aout]",
		strings.Join(labels, ""),
		len(segments),
	))

	return strings.Join(parts, ";")
}

// BuildTrimSilenceArgs builds the ffmpeg arguments for one trim encode.
func BuildTrimSilenceArgs(req TrimSilenceRequest) ([]string, *AudioError) {
	if err := ValidateTrimSilenceRequest(req); err != nil {
		return nil, err
	}
	format, formatErr := FormatByName(req.Format)
	if formatErr != nil {
		return nil, formatErr
	}

	args := []string{
		"-y",
		"-i", strings.TrimSpace(req.InputPath),
		"-filter_complex", BuildTrimSilenceGraph(req.Segments),
		"-map", "[aout]",
	}
	args = appendAudioEncodeArgs(args, format, 0)
	args = ffmpegex.WithGlobalArgs(args)

	return append(args, strings.TrimSpace(req.OutputPath)), nil
}

var trimSilenceProcessErrors = processErrorCodes{
	Failed:             ErrorCodeTrimSilenceFailed,
	Cancelled:          ErrorCodeTrimSilenceCancelled,
	OutputWriteFailed:  ErrorCodeTrimSilenceOutputWriteFailed,
	InputOpenFailed:    ErrorCodeTrimSilenceInputOpenFailed,
	EncoderUnavailable: ErrorCodeTrimSilenceEncoderUnavailable,
	FilterUnavailable:  ErrorCodeTrimSilenceFilterUnavailable,
}

// TrimSilence renders the kept segments, verifies the staged output against the
// expected kept duration and publishes it atomically.
func TrimSilence(ctx context.Context, probe RuntimeProbe, filters *FilterProbe, runner ffmpegex.CommandRunner, req TrimSilenceRequest, onProgress func(percent float64, message string)) *AudioError {
	probe = resolveRuntimeProbe(probe)
	if runtimeErr := probe.Check(ctx); runtimeErr != nil {
		return &AudioError{Code: runtimeErrorCode(runtimeErr), Message: runtimeErrorMessage(runtimeErr), Cause: runtimeErr}
	}
	if runner == nil {
		runner = &ffmpegex.ExecCommandRunner{}
	}
	if validationErr := ValidateTrimSilenceRequest(req); validationErr != nil {
		return validationErr
	}
	format, formatErr := FormatByName(req.Format)
	if formatErr != nil {
		return formatErr
	}

	if filterErr := ensureAudioFilters(ctx, filters, TrimSilenceRequiredFilters(req.Segments), ErrorCodeTrimSilenceFilterUnavailable); filterErr != nil {
		return filterErr
	}

	expectedSeconds := 0.0
	for _, segment := range req.Segments {
		expectedSeconds += segment.Duration()
	}
	tolerance := audioDurationTolerance(expectedSeconds)
	sourceSeconds := probeSourceDuration(ctx, req.InputPath)
	if sourceSeconds > 0 && expectedSeconds > sourceSeconds+audioDurationTolerance(sourceSeconds) {
		return &AudioError{
			Code:    ErrorCodeTrimSilenceVerifyFailed,
			Message: fmt.Sprintf("kept segments total %.2fs, longer than the %.2fs source", expectedSeconds, sourceSeconds),
		}
	}

	tempPath, tempErr := ffmpegex.TempOutputPath(req.OutputPath)
	if tempErr != nil {
		return &AudioError{Code: ErrorCodeTrimSilenceOutputWriteFailed, Message: "trimmed output could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			ffmpegex.RemoveTempOutput(tempPath)
		}
	}()

	tempRequest := req
	tempRequest.OutputPath = tempPath
	args, argsErr := BuildTrimSilenceArgs(tempRequest)
	if argsErr != nil {
		return argsErr
	}

	if runErr := ffmpegex.RunWithProgress(ctx, runner, args, expectedSeconds, onProgress); runErr != nil {
		return mapProcessExecutionError(runErr, "silence trimming", trimSilenceProcessErrors)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return mapProcessExecutionError(ctxErr, "silence trimming", trimSilenceProcessErrors)
	}

	if verifyErr := verifyProcessedAudio(ctx, tempPath, format, expectedSeconds, tolerance, ErrorCodeTrimSilenceVerifyFailed); verifyErr != nil {
		return verifyErr
	}

	if publishErr := ffmpegex.PublishOutput(tempPath, req.OutputPath); publishErr != nil {
		return &AudioError{Code: ErrorCodeTrimSilenceOutputWriteFailed, Message: "trimmed output could not be published", Cause: publishErr}
	}
	published = true

	return nil
}
