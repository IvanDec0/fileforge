package engine

import (
	"context"
	"fmt"
	"math"
	"strings"

	"fileforge-desktop/internal/platform/ffmpegex"
)

const (
	// Cleanup presets. Each preset maps to a documented filter chain.
	CleanupPresetLight   = "light"
	CleanupPresetVoice   = "voice"
	CleanupPresetPodcast = "podcast"
	CleanupPresetCustom  = "custom"

	DefaultCleanupPreset = CleanupPresetVoice

	HumFrequencyOff = "off"
	HumFrequency50  = "50"
	HumFrequency60  = "60"

	MinCleanupStrength     = 1
	MaxCleanupStrength     = 100
	DefaultCleanupStrength = 50
)

// CleanupOptions is the resolved cleanup filter selection. Preset presets use
// fixed chains; only preset=custom reads Denoise/DenoiseStrength/HumFrequency/
// NoiseGate/Declick.
type CleanupOptions struct {
	Preset          string
	Denoise         bool
	DenoiseStrength int
	HumFrequency    string
	NoiseGate       bool
	Declick         bool
}

// DefaultCleanupOptions returns the documented cleanup default (voice).
func DefaultCleanupOptions() CleanupOptions {
	return CleanupOptions{Preset: DefaultCleanupPreset, HumFrequency: HumFrequencyOff}
}

// ResolveCleanupOptions parses and strictly validates the raw request options.
// Custom-only keys are rejected for preset chains instead of being ignored.
func ResolveCleanupOptions(raw map[string]any) (CleanupOptions, *AudioError) {
	options := DefaultCleanupOptions()
	if value, ok := raw["preset"]; ok && value != nil {
		text, isString := value.(string)
		if !isString {
			return options, &AudioError{
				Code:    ErrorCodeCleanupOptionInvalid,
				Message: "preset must be light, voice, podcast or custom",
			}
		}
		preset := strings.ToLower(strings.TrimSpace(text))
		if preset != "" {
			options.Preset = preset
		}
	}

	if !isCleanupPreset(options.Preset) {
		return options, &AudioError{
			Code:    ErrorCodeCleanupOptionInvalid,
			Message: "preset must be light, voice, podcast or custom",
		}
	}

	customKeys := []string{"denoise", "denoiseStrength", "humFrequency", "noiseGate", "declick"}
	if options.Preset != CleanupPresetCustom {
		for _, key := range customKeys {
			if value, present := raw[key]; present && value != nil {
				return options, &AudioError{
					Code:    ErrorCodeCleanupOptionInvalid,
					Message: fmt.Sprintf("%s only applies to preset=custom", key),
				}
			}
		}
		return NormalizeCleanupOptions(options)
	}

	if value, present := raw["denoise"]; present && value != nil {
		flag, ok := value.(bool)
		if !ok {
			return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "denoise must be true or false"}
		}
		options.Denoise = flag
	}

	strengthSupplied := false
	if value, present := raw["denoiseStrength"]; present && value != nil {
		strengthSupplied = true
		strength, ok := cleanupInteger(value)
		if !ok {
			return options, &AudioError{Code: ErrorCodeCleanupStrengthInvalid, Message: "denoiseStrength must be an integer between 1 and 100"}
		}
		options.DenoiseStrength = strength
	}
	if strengthSupplied && (options.DenoiseStrength < MinCleanupStrength || options.DenoiseStrength > MaxCleanupStrength) {
		return options, &AudioError{Code: ErrorCodeCleanupStrengthInvalid, Message: "denoiseStrength must be between 1 and 100"}
	}
	if !options.Denoise && strengthSupplied {
		return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "denoiseStrength requires denoise=true"}
	}

	if value, present := raw["humFrequency"]; present && value != nil {
		text, ok := value.(string)
		if !ok {
			return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "humFrequency must be off, 50 or 60"}
		}
		options.HumFrequency = strings.ToLower(strings.TrimSpace(text))
		if options.HumFrequency == "" {
			options.HumFrequency = HumFrequencyOff
		}
	}

	if value, present := raw["noiseGate"]; present && value != nil {
		flag, ok := value.(bool)
		if !ok {
			return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "noiseGate must be true or false"}
		}
		options.NoiseGate = flag
	}

	if value, present := raw["declick"]; present && value != nil {
		flag, ok := value.(bool)
		if !ok {
			return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "declick must be true or false"}
		}
		options.Declick = flag
	}

	return NormalizeCleanupOptions(options)
}

// NormalizeCleanupOptions resolves defaults and rejects invalid combinations.
func NormalizeCleanupOptions(options CleanupOptions) (CleanupOptions, *AudioError) {
	options.Preset = strings.ToLower(strings.TrimSpace(options.Preset))
	if options.Preset == "" {
		options.Preset = DefaultCleanupPreset
	}
	if !isCleanupPreset(options.Preset) {
		return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "preset must be light, voice, podcast or custom"}
	}

	options.HumFrequency = strings.ToLower(strings.TrimSpace(options.HumFrequency))
	if options.HumFrequency == "" {
		options.HumFrequency = HumFrequencyOff
	}
	if options.HumFrequency != HumFrequencyOff && options.HumFrequency != HumFrequency50 && options.HumFrequency != HumFrequency60 {
		return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "humFrequency must be off, 50 or 60"}
	}

	if options.Preset != CleanupPresetCustom {
		if options.Denoise || options.DenoiseStrength != 0 || options.NoiseGate || options.Declick || options.HumFrequency != HumFrequencyOff {
			return options, &AudioError{
				Code:    ErrorCodeCleanupOptionInvalid,
				Message: fmt.Sprintf("%s uses a fixed filter chain; choose preset=custom to set individual filters", options.Preset),
			}
		}
		options.DenoiseStrength = 0
		return options, nil
	}

	if options.Denoise {
		if options.DenoiseStrength == 0 {
			options.DenoiseStrength = DefaultCleanupStrength
		}
		if options.DenoiseStrength < MinCleanupStrength || options.DenoiseStrength > MaxCleanupStrength {
			return options, &AudioError{Code: ErrorCodeCleanupStrengthInvalid, Message: "denoiseStrength must be between 1 and 100"}
		}
	} else if options.DenoiseStrength != 0 {
		return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "denoiseStrength requires denoise=true"}
	}

	if !options.Denoise && !options.NoiseGate && !options.Declick && options.HumFrequency == HumFrequencyOff {
		return options, &AudioError{Code: ErrorCodeCleanupOptionInvalid, Message: "preset=custom needs at least one of denoise, humFrequency, noiseGate or declick"}
	}

	return options, nil
}

// ValidateCleanupOptions validates options without returning the normalized
// value.
func ValidateCleanupOptions(options CleanupOptions) *AudioError {
	_, err := NormalizeCleanupOptions(options)
	return err
}

func isCleanupPreset(preset string) bool {
	switch preset {
	case CleanupPresetLight, CleanupPresetVoice, CleanupPresetPodcast, CleanupPresetCustom:
		return true
	default:
		return false
	}
}

func cleanupInteger(value any) (int, bool) {
	switch typed := value.(type) {
	case int:
		return typed, true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case float32:
		converted := float64(typed)
		if math.IsNaN(converted) || math.IsInf(converted, 0) || converted != float64(int(converted)) {
			return 0, false
		}
		return int(converted), true
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != float64(int(typed)) {
			return 0, false
		}
		return int(typed), true
	default:
		return 0, false
	}
}

// CleanupDenoiseNR maps a 1..100 strength onto afftdn's noise reduction in dB
// (1.0..30.0, rendered with one decimal).
func CleanupDenoiseNR(strength int) float64 {
	if strength < MinCleanupStrength {
		strength = MinCleanupStrength
	}
	if strength > MaxCleanupStrength {
		strength = MaxCleanupStrength
	}

	return 1 + float64(strength-1)*29/99
}

// CleanupRequiredFilters lists the ffmpeg filters the preset or custom chain
// needs, in chain order. The tool probes these before running.
func CleanupRequiredFilters(options CleanupOptions) []string {
	normalized, err := NormalizeCleanupOptions(options)
	if err != nil {
		return nil
	}

	switch normalized.Preset {
	case CleanupPresetLight:
		return []string{"afftdn"}
	case CleanupPresetVoice:
		return []string{"highpass", "afftdn", "acompressor"}
	case CleanupPresetPodcast:
		return []string{"highpass", "afftdn", "agate", "acompressor"}
	}

	filters := make([]string, 0, 4)
	if normalized.Declick {
		filters = append(filters, "adeclick")
	}
	if normalized.HumFrequency != HumFrequencyOff {
		filters = append(filters, "bandreject")
	}
	if normalized.Denoise {
		filters = append(filters, "afftdn")
	}
	if normalized.NoiseGate {
		filters = append(filters, "agate")
	}

	return filters
}

// BuildCleanupFilters builds the ordered ffmpeg audio filter chain.
func BuildCleanupFilters(options CleanupOptions) ([]string, *AudioError) {
	normalized, err := NormalizeCleanupOptions(options)
	if err != nil {
		return nil, err
	}

	switch normalized.Preset {
	case CleanupPresetLight:
		return []string{fmt.Sprintf("afftdn=nr=%.1f:nf=-50", 6.0)}, nil
	case CleanupPresetVoice:
		return []string{
			"highpass=f=80",
			fmt.Sprintf("afftdn=nr=%.1f:nf=-50", 12.0),
			"acompressor=threshold=0.089:ratio=3:attack=5:release=100:makeup=1",
		}, nil
	case CleanupPresetPodcast:
		return []string{
			"highpass=f=80",
			fmt.Sprintf("afftdn=nr=%.1f:nf=-50", 18.0),
			"agate=threshold=0.02:ratio=2:attack=20:release=250",
			"acompressor=threshold=0.089:ratio=3:attack=5:release=100:makeup=1",
		}, nil
	}

	filters := make([]string, 0, 4)
	if normalized.Declick {
		filters = append(filters, "adeclick")
	}
	switch normalized.HumFrequency {
	case HumFrequency50:
		filters = append(filters, "bandreject=f=50:t=h:w=2")
	case HumFrequency60:
		filters = append(filters, "bandreject=f=60:t=h:w=2")
	}
	if normalized.Denoise {
		filters = append(filters, fmt.Sprintf("afftdn=nr=%.1f:nf=-50", CleanupDenoiseNR(normalized.DenoiseStrength)))
	}
	if normalized.NoiseGate {
		filters = append(filters, "agate=threshold=0.02:ratio=2:attack=20:release=250")
	}

	return filters, nil
}

// CleanupRequest describes one noise/voice cleanup encode. The output is always
// re-encoded because every filter changes the samples.
type CleanupRequest struct {
	InputPath  string
	OutputPath string
	Format     string
	Options    CleanupOptions
}

// ValidateCleanupRequest checks paths, format, input container and options.
func ValidateCleanupRequest(req CleanupRequest) *AudioError {
	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return &AudioError{Code: ErrorCodeInputRequired, Message: "inputPath is required"}
	}
	if !IsAudioInputExtension(ExtensionOf(inputPath)) {
		return &AudioError{
			Code:    ErrorCodeCleanupInputUnsupported,
			Message: fmt.Sprintf("cleanup does not support .%s input; use an audio file", ExtensionOf(inputPath)),
		}
	}
	if _, formatErr := FormatByName(req.Format); formatErr != nil {
		return formatErr
	}
	if optionsErr := ValidateCleanupOptions(req.Options); optionsErr != nil {
		return optionsErr
	}

	return validateAudioProcessPaths(inputPath, req.OutputPath, req.Format)
}

// BuildCleanupArgs builds the ffmpeg arguments for one cleanup encode.
func BuildCleanupArgs(req CleanupRequest) ([]string, *AudioError) {
	if err := ValidateCleanupRequest(req); err != nil {
		return nil, err
	}
	format, formatErr := FormatByName(req.Format)
	if formatErr != nil {
		return nil, formatErr
	}
	filters, filtersErr := BuildCleanupFilters(req.Options)
	if filtersErr != nil {
		return nil, filtersErr
	}

	args := []string{
		"-y",
		"-i", strings.TrimSpace(req.InputPath),
		"-af", strings.Join(filters, ","),
	}
	args = appendAudioEncodeArgs(args, format, 0)
	args = ffmpegex.WithGlobalArgs(args)

	return append(args, strings.TrimSpace(req.OutputPath)), nil
}

var cleanupProcessErrors = processErrorCodes{
	Failed:             ErrorCodeCleanupFailed,
	Cancelled:          ErrorCodeCleanupCancelled,
	OutputWriteFailed:  ErrorCodeCleanupOutputWriteFailed,
	InputOpenFailed:    ErrorCodeCleanupInputOpenFailed,
	EncoderUnavailable: ErrorCodeCleanupEncoderUnavailable,
	FilterUnavailable:  ErrorCodeCleanupFilterUnavailable,
}

// Cleanup applies the configured filter chain, verifies the staged output with
// ffprobe and publishes it atomically. The input is never modified.
func Cleanup(ctx context.Context, probe RuntimeProbe, filters *FilterProbe, runner ffmpegex.CommandRunner, req CleanupRequest, onProgress func(percent float64, message string)) *AudioError {
	probe = resolveRuntimeProbe(probe)
	if runtimeErr := probe.Check(ctx); runtimeErr != nil {
		return &AudioError{Code: runtimeErrorCode(runtimeErr), Message: runtimeErrorMessage(runtimeErr), Cause: runtimeErr}
	}
	if runner == nil {
		runner = &ffmpegex.ExecCommandRunner{}
	}
	if validationErr := ValidateCleanupRequest(req); validationErr != nil {
		return validationErr
	}
	normalized, optionsErr := NormalizeCleanupOptions(req.Options)
	if optionsErr != nil {
		return optionsErr
	}
	format, formatErr := FormatByName(req.Format)
	if formatErr != nil {
		return formatErr
	}

	if filterErr := ensureAudioFilters(ctx, filters, CleanupRequiredFilters(normalized), ErrorCodeCleanupFilterUnavailable); filterErr != nil {
		return filterErr
	}

	durationSeconds := probeSourceDuration(ctx, req.InputPath)

	tempPath, tempErr := ffmpegex.TempOutputPath(req.OutputPath)
	if tempErr != nil {
		return &AudioError{Code: ErrorCodeCleanupOutputWriteFailed, Message: "cleanup output could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			ffmpegex.RemoveTempOutput(tempPath)
		}
	}()

	tempRequest := req
	tempRequest.OutputPath = tempPath
	args, argsErr := BuildCleanupArgs(tempRequest)
	if argsErr != nil {
		return argsErr
	}

	if runErr := ffmpegex.RunWithProgress(ctx, runner, args, durationSeconds, onProgress); runErr != nil {
		return mapProcessExecutionError(runErr, "audio cleanup", cleanupProcessErrors)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return mapProcessExecutionError(ctxErr, "audio cleanup", cleanupProcessErrors)
	}

	if verifyErr := verifyProcessedAudio(ctx, tempPath, format, durationSeconds, audioDurationTolerance(durationSeconds), ErrorCodeCleanupVerifyFailed); verifyErr != nil {
		return verifyErr
	}

	if publishErr := ffmpegex.PublishOutput(tempPath, req.OutputPath); publishErr != nil {
		return &AudioError{Code: ErrorCodeCleanupOutputWriteFailed, Message: "cleanup output could not be published", Cause: publishErr}
	}
	published = true

	return nil
}
