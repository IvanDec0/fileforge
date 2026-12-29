package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	EnhancePresetPhoneShaky = "phone-shaky"
	EnhancePresetLowLight   = "low-light"
	EnhancePresetOldTape    = "old-tape"
	EnhancePresetBanding    = "banding"
	EnhancePresetCustom     = "custom"

	DefaultEnhancePreset = EnhancePresetPhoneShaky

	EnhanceDenoiseOff    = "off"
	EnhanceDenoiseLight  = "light"
	EnhanceDenoiseMedium = "medium"
	EnhanceDenoiseStrong = "strong"

	EnhanceDefaultShakiness = 5
	EnhanceMinShakiness     = 1
	EnhanceMaxShakiness     = 10

	EnhanceDefaultSmoothing = 15
	EnhanceMinSmoothing     = 0
	EnhanceMaxSmoothing     = 1000

	// EnhanceVidstabAccuracy is the vidstabdetect search accuracy. It must be
	// >= shakiness; the maximum is the safest default for 1..10 shakiness.
	EnhanceVidstabAccuracy = 15

	// EnhanceQualityPreset is the single quality tier used by enhancement; the
	// task only exposes enhancement controls, not a quality selector.
	EnhanceQualityPreset = QualityPresetMedium

	// Enhancement caps match the existing video anonymisation limits: at most
	// ten minutes and an orientation-agnostic 1920x1080 frame budget.
	EnhanceMaxDurationSeconds = 10 * 60
	EnhanceMaxWidth           = 1920
	EnhanceMaxHeight          = 1080
	EnhanceMaxPixels          = 1920 * 1080

	enhanceTempDirPattern = "fileforge-enhance-*"
	enhanceTransformFile  = "transforms.trf"

	ErrorCodeVideoEnhanceValidation            = "VIDEO_ENHANCE_VALIDATION_ERROR"
	ErrorCodeVideoEnhanceOptionInvalid         = "VIDEO_ENHANCE_OPTION_INVALID"
	ErrorCodeVideoEnhancePresetInvalid         = "VIDEO_ENHANCE_PRESET_INVALID"
	ErrorCodeVideoEnhanceInputUnsupported      = "VIDEO_ENHANCE_INPUT_UNSUPPORTED"
	ErrorCodeVideoEnhanceFormatMismatch        = "VIDEO_ENHANCE_FORMAT_MISMATCH"
	ErrorCodeVideoEnhanceFilterUnavailable     = "VIDEO_ENHANCE_FILTER_UNAVAILABLE"
	ErrorCodeVideoEnhanceEncoderUnavailable    = "VIDEO_ENHANCE_ENCODER_UNAVAILABLE"
	ErrorCodeVideoEnhanceDurationUnavailable   = "VIDEO_ENHANCE_DURATION_UNAVAILABLE"
	ErrorCodeVideoEnhanceDurationLimit         = "VIDEO_ENHANCE_DURATION_LIMIT"
	ErrorCodeVideoEnhanceResolutionLimit       = "VIDEO_ENHANCE_RESOLUTION_LIMIT"
	ErrorCodeVideoEnhanceFailed                = "VIDEO_ENHANCE_FAILED"
	ErrorCodeVideoEnhanceVerifyFailed          = "VIDEO_ENHANCE_VERIFY_FAILED"
	ErrorCodeVideoEnhanceCancelled             = "VIDEO_ENHANCE_CANCELLED"
	ErrorCodeVideoEnhanceInputOpenFailed       = "VIDEO_ENHANCE_INPUT_OPEN_FAILED"
	ErrorCodeVideoEnhanceOutputWriteFailed     = "VIDEO_ENHANCE_OUTPUT_WRITE_FAILED"
	ErrorCodeVideoEnhanceOutputExists          = "VIDEO_ENHANCE_OUTPUT_EXISTS"
	ErrorCodeVideoEnhanceOutputCollides        = "VIDEO_ENHANCE_OUTPUT_COLLIDES_INPUT"
	ErrorCodeVideoEnhanceOutputDirNotFound     = "VIDEO_ENHANCE_OUTPUT_DIR_NOT_FOUND"
	ErrorCodeVideoEnhanceOutputDirNotDirectory = "VIDEO_ENHANCE_OUTPUT_DIR_NOT_DIRECTORY"
	ErrorCodeVideoEnhanceOutputDirNotWritable  = "VIDEO_ENHANCE_OUTPUT_DIR_NOT_WRITABLE"
)

var enhanceInputExtensions = map[string]struct{}{
	"mp4":  {},
	"mov":  {},
	"mkv":  {},
	"webm": {},
}

var enhanceCustomKeys = []string{
	"stabilize",
	"shakiness",
	"smoothing",
	"denoise",
	"deband",
	"deflicker",
	"deinterlace",
}

// EnhanceOptions is the resolved enhancement selection. Fixed presets map to
// documented filter chains; only preset=custom reads the individual effects.
type EnhanceOptions struct {
	Preset      string
	Stabilize   bool
	Shakiness   int
	Smoothing   int
	Denoise     string
	Deband      bool
	Deflicker   bool
	Deinterlace bool
}

// EnhanceEffects is the normalized effect set used to build filters. Presets
// expand to a fixed effect set so the planner and the engine agree.
type EnhanceEffects struct {
	Stabilize   bool
	Shakiness   int
	Smoothing   int
	Denoise     string
	Deband      bool
	Deflicker   bool
	Deinterlace bool
}

// EnhanceRequest describes one enhancement run. TargetFormat follows the input
// container helper (WebM stays WebM; MP4/MOV/MKV become MP4). HasAudio and
// AudioCodec are filled from the source probe before the encode; empty values
// re-encode audio with the shared encoder defaults.
type EnhanceRequest struct {
	InputPath     string
	OutputPath    string
	TargetFormat  string
	QualityPreset string
	Options       EnhanceOptions
	HasAudio      bool
	AudioCodec    string
}

// EnhanceProgressEvent is one enhancement progress update. Stage is one of
// enhance.prepare, enhance.detect, enhance.encode or enhance.done.
type EnhanceProgressEvent struct {
	Percent float64
	Stage   string
	Message string
}

// EnhanceMediaProbe reads source and output metadata. It is a package variable
// so tests can verify the pipeline without invoking ffprobe.
var EnhanceMediaProbe = inspect.ProbeVideoMetadata

// DefaultEnhanceOptions returns the documented default preset.
func DefaultEnhanceOptions() EnhanceOptions {
	return EnhanceOptions{
		Preset:  DefaultEnhancePreset,
		Denoise: EnhanceDenoiseOff,
	}
}

// EnhanceInputExtensions returns the accepted video containers in a stable
// order.
func EnhanceInputExtensions() []string {
	return []string{"mp4", "mov", "mkv", "webm"}
}

// IsEnhanceInputExtension reports whether the extension is a supported video
// container for enhancement.
func IsEnhanceInputExtension(extension string) bool {
	_, ok := enhanceInputExtensions[strings.TrimPrefix(strings.ToLower(strings.TrimSpace(extension)), ".")]
	return ok
}

// OutputFormatForInput follows the input container with the formats the shared
// video encoder helpers support: WebM stays WebM, everything else becomes MP4.
func OutputFormatForInput(inputPath string) string {
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(inputPath))), ".")
	if extension == TargetFormatWebM {
		return TargetFormatWebM
	}

	return TargetFormatMP4
}

// ResolveEnhanceOptions parses and strictly validates the raw request options.
// Unknown keys and custom-only keys on fixed presets are rejected.
func ResolveEnhanceOptions(raw map[string]any) (EnhanceOptions, *VideoError) {
	for key := range raw {
		if key == "outputDir" {
			continue
		}
		if !isEnhanceOptionKey(key) {
			return DefaultEnhanceOptions(), &VideoError{
				Code:    ErrorCodeVideoEnhanceOptionInvalid,
				Message: fmt.Sprintf("options.%s is not supported", key),
			}
		}
	}

	options := DefaultEnhanceOptions()
	if value, supplied := enhanceOptionValue(raw, "preset"); supplied {
		text, ok := value.(string)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoEnhancePresetInvalid, Message: "preset must be phone-shaky, low-light, old-tape, banding or custom"}
		}
		preset := strings.ToLower(strings.TrimSpace(text))
		if preset != "" {
			options.Preset = preset
		}
	}
	if !isEnhancePreset(options.Preset) {
		return options, &VideoError{Code: ErrorCodeVideoEnhancePresetInvalid, Message: "preset must be phone-shaky, low-light, old-tape, banding or custom"}
	}

	if options.Preset != EnhancePresetCustom {
		for _, key := range enhanceCustomKeys {
			if _, supplied := enhanceOptionValue(raw, key); supplied {
				return options, &VideoError{
					Code:    ErrorCodeVideoEnhanceOptionInvalid,
					Message: fmt.Sprintf("%s only applies to preset=custom", key),
				}
			}
		}

		return NormalizeEnhanceOptions(options)
	}

	if value, supplied := enhanceOptionValue(raw, "stabilize"); supplied {
		flag, ok := value.(bool)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "stabilize must be true or false"}
		}
		options.Stabilize = flag
	}

	shakinessSupplied := false
	if value, supplied := enhanceOptionValue(raw, "shakiness"); supplied {
		shakinessSupplied = true
		shakiness, ok := enhanceInteger(value)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "shakiness must be an integer between 1 and 10"}
		}
		options.Shakiness = shakiness
	}
	if shakinessSupplied && !options.Stabilize {
		return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "shakiness requires stabilize=true"}
	}
	if options.Stabilize {
		if !shakinessSupplied {
			options.Shakiness = EnhanceDefaultShakiness
		}
		if options.Shakiness < EnhanceMinShakiness || options.Shakiness > EnhanceMaxShakiness {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "shakiness must be between 1 and 10"}
		}
	}

	smoothingSupplied := false
	if value, supplied := enhanceOptionValue(raw, "smoothing"); supplied {
		smoothingSupplied = true
		smoothing, ok := enhanceInteger(value)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "smoothing must be an integer between 0 and 1000"}
		}
		options.Smoothing = smoothing
	}
	if smoothingSupplied && !options.Stabilize {
		return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "smoothing requires stabilize=true"}
	}
	if options.Stabilize {
		if !smoothingSupplied {
			options.Smoothing = EnhanceDefaultSmoothing
		}
		if options.Smoothing < EnhanceMinSmoothing || options.Smoothing > EnhanceMaxSmoothing {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "smoothing must be between 0 and 1000"}
		}
	}

	if value, supplied := enhanceOptionValue(raw, "denoise"); supplied {
		text, ok := value.(string)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "denoise must be off, light, medium or strong"}
		}
		level := strings.ToLower(strings.TrimSpace(text))
		if level != "" {
			options.Denoise = level
		}
	}

	if value, supplied := enhanceOptionValue(raw, "deband"); supplied {
		flag, ok := value.(bool)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "deband must be true or false"}
		}
		options.Deband = flag
	}
	if value, supplied := enhanceOptionValue(raw, "deflicker"); supplied {
		flag, ok := value.(bool)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "deflicker must be true or false"}
		}
		options.Deflicker = flag
	}
	if value, supplied := enhanceOptionValue(raw, "deinterlace"); supplied {
		flag, ok := value.(bool)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "deinterlace must be true or false"}
		}
		options.Deinterlace = flag
	}

	return NormalizeEnhanceOptions(options)
}

func isEnhanceOptionKey(key string) bool {
	switch key {
	case "preset":
		return true
	}
	for _, candidate := range enhanceCustomKeys {
		if key == candidate {
			return true
		}
	}

	return false
}

func enhanceOptionValue(options map[string]any, key string) (any, bool) {
	if options == nil {
		return nil, false
	}
	value, ok := options[key]
	return value, ok && value != nil
}

// NormalizeEnhanceOptions resolves defaults and rejects invalid combinations.
func NormalizeEnhanceOptions(options EnhanceOptions) (EnhanceOptions, *VideoError) {
	options.Preset = strings.ToLower(strings.TrimSpace(options.Preset))
	if options.Preset == "" {
		options.Preset = DefaultEnhancePreset
	}
	if !isEnhancePreset(options.Preset) {
		return options, &VideoError{Code: ErrorCodeVideoEnhancePresetInvalid, Message: "preset must be phone-shaky, low-light, old-tape, banding or custom"}
	}

	options.Denoise = strings.ToLower(strings.TrimSpace(options.Denoise))
	if options.Denoise == "" {
		options.Denoise = EnhanceDenoiseOff
	}
	if !isEnhanceDenoise(options.Denoise) {
		return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "denoise must be off, light, medium or strong"}
	}

	if options.Preset != EnhancePresetCustom {
		if options.Stabilize || options.Shakiness != 0 || options.Smoothing != 0 || options.Denoise != EnhanceDenoiseOff || options.Deband || options.Deflicker || options.Deinterlace {
			return options, &VideoError{
				Code:    ErrorCodeVideoEnhanceOptionInvalid,
				Message: fmt.Sprintf("%s uses a fixed filter chain; choose preset=custom to set individual effects", options.Preset),
			}
		}
		options.Shakiness = 0
		options.Smoothing = 0
		return options, nil
	}

	if options.Stabilize {
		if options.Shakiness == 0 {
			options.Shakiness = EnhanceDefaultShakiness
		}
		if options.Shakiness < EnhanceMinShakiness || options.Shakiness > EnhanceMaxShakiness {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "shakiness must be between 1 and 10"}
		}
		if options.Smoothing < EnhanceMinSmoothing || options.Smoothing > EnhanceMaxSmoothing {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "smoothing must be between 0 and 1000"}
		}
	} else {
		if options.Shakiness != 0 || options.Smoothing != 0 {
			return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "shakiness and smoothing require stabilize=true"}
		}
		options.Shakiness = 0
		options.Smoothing = 0
	}

	if !options.Stabilize && options.Denoise == EnhanceDenoiseOff && !options.Deband && !options.Deflicker && !options.Deinterlace {
		return options, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "preset=custom needs at least one effect: stabilize, denoise, deband, deflicker or deinterlace"}
	}

	return options, nil
}

// ValidateEnhanceOptions validates options without returning the normalized
// value.
func ValidateEnhanceOptions(options EnhanceOptions) *VideoError {
	_, err := NormalizeEnhanceOptions(options)
	return err
}

func isEnhancePreset(preset string) bool {
	switch preset {
	case EnhancePresetPhoneShaky, EnhancePresetLowLight, EnhancePresetOldTape, EnhancePresetBanding, EnhancePresetCustom:
		return true
	default:
		return false
	}
}

func isEnhanceDenoise(level string) bool {
	switch level {
	case EnhanceDenoiseOff, EnhanceDenoiseLight, EnhanceDenoiseMedium, EnhanceDenoiseStrong:
		return true
	default:
		return false
	}
}

func enhanceInteger(value any) (int, bool) {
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

// EnhanceEffectsForOptions expands a preset into its documented effect set.
func EnhanceEffectsForOptions(options EnhanceOptions) (EnhanceEffects, *VideoError) {
	normalized, err := NormalizeEnhanceOptions(options)
	if err != nil {
		return EnhanceEffects{}, err
	}

	switch normalized.Preset {
	case EnhancePresetPhoneShaky:
		return EnhanceEffects{
			Stabilize: true,
			Shakiness: 6,
			Smoothing: EnhanceDefaultSmoothing,
			Denoise:   EnhanceDenoiseLight,
		}, nil
	case EnhancePresetLowLight:
		return EnhanceEffects{
			Denoise: EnhanceDenoiseStrong,
			Deband:  true,
		}, nil
	case EnhancePresetOldTape:
		return EnhanceEffects{
			Denoise:     EnhanceDenoiseMedium,
			Deflicker:   true,
			Deinterlace: true,
		}, nil
	case EnhancePresetBanding:
		return EnhanceEffects{
			Denoise: EnhanceDenoiseLight,
			Deband:  true,
		}, nil
	default:
		return EnhanceEffects{
			Stabilize:   normalized.Stabilize,
			Shakiness:   normalized.Shakiness,
			Smoothing:   normalized.Smoothing,
			Denoise:     normalized.Denoise,
			Deband:      normalized.Deband,
			Deflicker:   normalized.Deflicker,
			Deinterlace: normalized.Deinterlace,
		}, nil
	}
}

func enhanceDenoiseFilter(level string) (string, bool) {
	switch level {
	case EnhanceDenoiseLight:
		return "hqdn3d=1.5:1.5:3:3", true
	case EnhanceDenoiseMedium:
		return "hqdn3d=2.5:2.5:6:6", true
	case EnhanceDenoiseStrong:
		return "hqdn3d=4:4:10:10", true
	default:
		return "", false
	}
}

// EnhanceRequiredFilters lists the ffmpeg filters the selected preset or
// custom chain needs. The tool and the engine probe these before running.
func EnhanceRequiredFilters(options EnhanceOptions) []string {
	effects, err := EnhanceEffectsForOptions(options)
	if err != nil {
		return nil
	}

	filters := make([]string, 0, 6)
	if effects.Deinterlace {
		filters = append(filters, "yadif")
	}
	if effects.Stabilize {
		filters = append(filters, "vidstabdetect", "vidstabtransform")
	}
	if effects.Denoise != EnhanceDenoiseOff {
		filters = append(filters, "hqdn3d")
	}
	if effects.Deband {
		filters = append(filters, "deband")
	}
	if effects.Deflicker {
		filters = append(filters, "deflicker")
	}

	return filters
}

// escapeEnhanceFilterPath escapes characters that separate ffmpeg filter
// options so a temporary transform path stays one option value on every OS.
func escapeEnhanceFilterPath(path string) string {
	normalized := filepath.ToSlash(strings.TrimSpace(path))
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`:`, `\:`,
		`'`, `\'`,
		`,`, `\,`,
		`;`, `\;`,
		`[`, `\[`,
		`]`, `\]`,
	)

	return replacer.Replace(normalized)
}

// BuildEnhanceFilterChain builds the ordered video filter chain for the encode
// pass. Deinterlace runs first, then stabilization, denoise, deband and
// deflicker; the transform pass reads transformPath when stabilization is on.
func BuildEnhanceFilterChain(options EnhanceOptions, transformPath string) (string, *VideoError) {
	effects, err := EnhanceEffectsForOptions(options)
	if err != nil {
		return "", err
	}
	if effects.Stabilize && strings.TrimSpace(transformPath) == "" {
		return "", &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "stabilization requires a transforms file"}
	}

	filters := make([]string, 0, 5)
	if effects.Deinterlace {
		filters = append(filters, "yadif")
	}
	if effects.Stabilize {
		filters = append(filters, fmt.Sprintf(
			"vidstabtransform=input=%s:smoothing=%d",
			escapeEnhanceFilterPath(transformPath),
			effects.Smoothing,
		))
	}
	if effects.Denoise != EnhanceDenoiseOff {
		denoiseFilter, ok := enhanceDenoiseFilter(effects.Denoise)
		if !ok {
			return "", &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "denoise must be off, light, medium or strong"}
		}
		filters = append(filters, denoiseFilter)
	}
	if effects.Deband {
		filters = append(filters, "deband")
	}
	if effects.Deflicker {
		filters = append(filters, "deflicker")
	}
	if len(filters) == 0 {
		return "", &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "preset=custom needs at least one effect"}
	}

	return strings.Join(filters, ","), nil
}

func normalizeEnhanceRequest(req EnhanceRequest) EnhanceRequest {
	if strings.TrimSpace(req.TargetFormat) == "" {
		req.TargetFormat = OutputFormatForInput(req.InputPath)
	}
	if strings.TrimSpace(req.QualityPreset) == "" {
		req.QualityPreset = EnhanceQualityPreset
	}
	return req
}

// ValidateEnhanceRequest checks paths, formats and options before ffmpeg runs.
func ValidateEnhanceRequest(req EnhanceRequest) *VideoError {
	req = normalizeEnhanceRequest(req)

	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: "inputPath is required"}
	}
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(inputPath)), ".")
	if !IsEnhanceInputExtension(extension) {
		return &VideoError{
			Code:    ErrorCodeVideoEnhanceInputUnsupported,
			Message: fmt.Sprintf("enhance does not support .%s input; use mp4, mov, mkv or webm", extension),
		}
	}

	outputPath := strings.TrimSpace(req.OutputPath)
	if outputPath == "" {
		return &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: "outputPath is required"}
	}

	targetFormat := strings.ToLower(strings.TrimSpace(req.TargetFormat))
	if targetFormat != TargetFormatMP4 && targetFormat != TargetFormatWebM {
		return &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: "targetFormat must be mp4 or webm"}
	}

	qualityPreset := strings.ToLower(strings.TrimSpace(req.QualityPreset))
	if qualityPreset != QualityPresetHigh && qualityPreset != QualityPresetMedium && qualityPreset != QualityPresetLow {
		return &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: "qualityPreset must be high, medium, or low"}
	}

	if optionsErr := ValidateEnhanceOptions(req.Options); optionsErr != nil {
		return optionsErr
	}

	if outputExt := strings.TrimPrefix(strings.ToLower(filepath.Ext(outputPath)), "."); outputExt != targetFormat {
		return &VideoError{Code: ErrorCodeVideoEnhanceFormatMismatch, Message: fmt.Sprintf("output extension .%s does not match targetFormat=%s", outputExt, targetFormat)}
	}

	if fsx.NormalizePathKey(inputPath) == fsx.NormalizePathKey(outputPath) {
		return &VideoError{Code: ErrorCodeVideoEnhanceOutputCollides, Message: "outputPath collides with inputPath"}
	}

	if dirErr := validateEnhanceOutputDir(outputPath); dirErr != nil {
		return dirErr
	}

	if _, err := os.Stat(outputPath); err == nil {
		return &VideoError{Code: ErrorCodeVideoEnhanceOutputExists, Message: fmt.Sprintf("output already exists: %s", outputPath)}
	} else if !errors.Is(err, os.ErrNotExist) {
		return &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: fmt.Sprintf("output path is not accessible: %s", outputPath), Cause: err}
	}

	if _, err := os.Stat(inputPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: fmt.Sprintf("input does not exist: %s", inputPath), Cause: err}
		}
		return &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: fmt.Sprintf("input is not accessible: %s", inputPath), Cause: err}
	}

	return nil
}

func validateEnhanceOutputDir(outputPath string) *VideoError {
	dir := filepath.Dir(strings.TrimSpace(outputPath))
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}

	info, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoEnhanceOutputDirNotFound, Message: fmt.Sprintf("output directory does not exist: %s", dir), Cause: err}
		}
		return &VideoError{Code: ErrorCodeVideoEnhanceOutputDirNotWritable, Message: fmt.Sprintf("output directory is not accessible: %s", dir), Cause: err}
	}
	if !info.IsDir() {
		return &VideoError{Code: ErrorCodeVideoEnhanceOutputDirNotDirectory, Message: fmt.Sprintf("output path parent is not a directory: %s", dir)}
	}
	if probeErr := fsx.WriteProbe(dir); probeErr != nil {
		return &VideoError{Code: ErrorCodeVideoEnhanceOutputDirNotWritable, Message: fmt.Sprintf("output directory is not writable: %s", dir), Cause: probeErr}
	}

	return nil
}

// BuildEnhanceDetectArgs builds the pass-1 vidstabdetect command. It writes the
// transforms file to transformPath and discards decoded frames with null muxer.
func BuildEnhanceDetectArgs(req EnhanceRequest, transformPath string) ([]string, *VideoError) {
	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return nil, &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: "inputPath is required"}
	}
	effects, err := EnhanceEffectsForOptions(req.Options)
	if err != nil {
		return nil, err
	}
	if !effects.Stabilize {
		return nil, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "stabilization is not enabled"}
	}
	if strings.TrimSpace(transformPath) == "" {
		return nil, &VideoError{Code: ErrorCodeVideoEnhanceOptionInvalid, Message: "stabilization requires a transforms file"}
	}

	filter := fmt.Sprintf(
		"vidstabdetect=shakiness=%d:accuracy=%d:result=%s",
		effects.Shakiness,
		EnhanceVidstabAccuracy,
		escapeEnhanceFilterPath(transformPath),
	)
	args := withFFmpegGlobalArgs([]string{
		"-y",
		"-i", inputPath,
		"-vf", filter,
		"-an",
		"-f", "null",
		"-",
	})

	return args, nil
}

func enhanceAudioCodecCanBeCopied(targetFormat, audioCodec string) bool {
	codec := strings.ToLower(strings.TrimSpace(audioCodec))
	if codec == "" {
		return false
	}

	switch strings.ToLower(strings.TrimSpace(targetFormat)) {
	case TargetFormatWebM:
		return codec == "opus" || codec == "vorbis"
	case TargetFormatMP4:
		switch codec {
		case "aac", "mp3", "ac3", "eac3", "alac":
			return true
		}
	}

	return false
}

// BuildEnhanceEncodeArgs builds the pass-2 encode command. Audio is stream
// copied when compatible with the target container; otherwise it is re-encoded
// with the shared encoder defaults. A source with no audio is mapped -an.
func BuildEnhanceEncodeArgs(req EnhanceRequest, transformPath string) ([]string, *VideoError) {
	req = normalizeEnhanceRequest(req)
	if validationErr := ValidateEnhanceRequest(req); validationErr != nil {
		return nil, validationErr
	}
	filterChain, chainErr := BuildEnhanceFilterChain(req.Options, transformPath)
	if chainErr != nil {
		return nil, chainErr
	}

	targetFormat := strings.ToLower(strings.TrimSpace(req.TargetFormat))
	qualityPreset := strings.ToLower(strings.TrimSpace(req.QualityPreset))
	encoding, encodingErr := resolveVideoEncoding(targetFormat, qualityPreset)
	if encodingErr != nil {
		return nil, &VideoError{Code: ErrorCodeVideoEnhanceValidation, Message: encodingErr.Error()}
	}

	args := withFFmpegGlobalArgs([]string{
		"-y",
		"-i", strings.TrimSpace(req.InputPath),
		"-map", "0:v:0",
		"-map", "0:a?",
		"-vf", filterChain,
	})
	audioCopy := req.HasAudio && enhanceAudioCodecCanBeCopied(targetFormat, req.AudioCodec)
	args = appendVideoEncodingArgsWithAudioCopy(args, encoding, req.HasAudio, audioCopy)
	args = append(args,
		"-map_metadata", "0",
		"-map_chapters", "0",
		strings.TrimSpace(req.OutputPath),
	)

	return args, nil
}

func mapEnhanceExecutionError(err error) *VideoError {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &VideoError{Code: ErrorCodeVideoEnhanceCancelled, Message: "video enhancement canceled", Cause: err}
	}

	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "no such filter") || strings.Contains(lower, "filter not found") || strings.Contains(lower, "unknown filter") || strings.Contains(lower, "error reinitializing filters"):
		return &VideoError{Code: ErrorCodeVideoEnhanceFilterUnavailable, Message: "a video filter required by this enhancement is unavailable in this ffmpeg build", Cause: err}
	case strings.Contains(lower, "unknown encoder") || strings.Contains(lower, "encoder not found") || strings.Contains(lower, "error initializing output stream"):
		return &VideoError{Code: ErrorCodeVideoEnhanceEncoderUnavailable, Message: "the required video/audio encoder is unavailable in this ffmpeg build", Cause: err}
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "read-only file system") || strings.Contains(lower, "no space left") || strings.Contains(lower, "error opening output") || strings.Contains(lower, "could not open output"):
		return &VideoError{Code: ErrorCodeVideoEnhanceOutputWriteFailed, Message: "ffmpeg could not write the enhanced video", Cause: err}
	case strings.Contains(lower, "no such file or directory") || strings.Contains(lower, "not found"):
		return &VideoError{Code: ErrorCodeVideoEnhanceInputOpenFailed, Message: "ffmpeg could not read the input video", Cause: err}
	default:
		return &VideoError{Code: ErrorCodeVideoEnhanceFailed, Message: "ffmpeg video enhancement failed", Cause: err}
	}
}

// probeEnhanceMedia reads source or output metadata through the injectable
// seam, defaulting to the tolerant inspect probe.
func probeEnhanceMedia(ctx context.Context, path string) (inspect.VideoMetadata, bool) {
	if EnhanceMediaProbe != nil {
		return EnhanceMediaProbe(ctx, path)
	}

	return inspect.ProbeVideoMetadata(ctx, path)
}

func enhanceDurationTolerance(expected float64) float64 {
	if expected <= 0 || math.IsNaN(expected) || math.IsInf(expected, 0) {
		return 0
	}
	tolerance := expected * 0.02
	if tolerance < 0.5 {
		tolerance = 0.5
	}

	return tolerance
}

func verifyEnhanceOutput(ctx context.Context, path string, expectedDuration float64, expectAudio bool) *VideoError {
	probed, ok := probeEnhanceMedia(ctx, path)
	if !ok || strings.TrimSpace(probed.VideoCodec) == "" || probed.DurationSeconds <= 0 {
		return &VideoError{Code: ErrorCodeVideoEnhanceVerifyFailed, Message: "the produced video could not be read back"}
	}
	if expectAudio && strings.TrimSpace(probed.AudioCodec) == "" {
		return &VideoError{Code: ErrorCodeVideoEnhanceVerifyFailed, Message: "the produced video is missing its audio stream"}
	}
	if expectedDuration > 0 {
		delta := math.Abs(probed.DurationSeconds - expectedDuration)
		if delta > enhanceDurationTolerance(expectedDuration) {
			return &VideoError{
				Code:    ErrorCodeVideoEnhanceVerifyFailed,
				Message: fmt.Sprintf("output duration %.2fs does not match expected %.2fs", probed.DurationSeconds, expectedDuration),
			}
		}
	}

	return nil
}

func emitEnhanceProgress(onProgress func(EnhanceProgressEvent), stage string, percent float64, message string) {
	if onProgress == nil {
		return
	}
	if math.IsNaN(percent) || percent < 0 {
		percent = 0
	}
	if percent > 100 {
		percent = 100
	}
	onProgress(EnhanceProgressEvent{Percent: percent, Stage: stage, Message: message})
}

// Enhance runs the optional stabilization detect pass and the enhancement
// encode pass, verifies the staged output with ffprobe and publishes it
// atomically. Temporary transform files and partial outputs are always removed.
func Enhance(ctx context.Context, probe RuntimeProbe, filters *FilterProbe, runner CommandRunner, req EnhanceRequest, onProgress func(EnhanceProgressEvent)) *VideoError {
	if ctx == nil {
		ctx = context.Background()
	}
	if probe == nil {
		probe = NewFFmpegRuntimeProbe()
	}
	if runner == nil {
		runner = &ExecCommandRunner{}
	}

	if runtimeErr := probe.Check(ctx); runtimeErr != nil {
		var vErr *VideoError
		if errors.As(runtimeErr, &vErr) {
			if vErr.Code == ErrorCodeRuntimeFFmpegNotFound || vErr.Code == ErrorCodeRuntimeFFprobeNotFound {
				return &VideoError{Code: ErrorCodeRuntimeUnavailable, Message: "ffmpeg/ffprobe runtime is unavailable", Cause: vErr}
			}
			return vErr
		}
		return &VideoError{Code: ErrorCodeRuntimeUnavailable, Message: ErrFFmpegNotFound.Error(), Cause: runtimeErr}
	}

	req = normalizeEnhanceRequest(req)
	if validationErr := ValidateEnhanceRequest(req); validationErr != nil {
		return validationErr
	}
	normalized, optionsErr := NormalizeEnhanceOptions(req.Options)
	if optionsErr != nil {
		return optionsErr
	}
	req.Options = normalized
	effects, effectsErr := EnhanceEffectsForOptions(normalized)
	if effectsErr != nil {
		return effectsErr
	}

	if filterErr := EnsureEnhanceFilters(ctx, filters, EnhanceRequiredFilters(normalized)); filterErr != nil {
		return filterErr
	}

	sourceMeta, sourceOK := probeEnhanceMedia(ctx, req.InputPath)
	sourceDuration := 0.0
	if sourceOK {
		sourceDuration = sourceMeta.DurationSeconds
		req.AudioCodec = sourceMeta.AudioCodec
		req.HasAudio = strings.TrimSpace(sourceMeta.AudioCodec) != ""
	} else {
		sourceDuration = probeSourceDuration(ctx, req.InputPath)
		// Unknown metadata still re-encodes audio instead of assuming a copy
		// is safe for the target container.
		req.HasAudio = true
		req.AudioCodec = ""
	}

	tempPath, tempErr := tempOutputPath(req.OutputPath)
	if tempErr != nil {
		return &VideoError{Code: ErrorCodeVideoEnhanceOutputWriteFailed, Message: "video enhancement output could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			removeTempOutput(tempPath)
		}
	}()

	emitEnhanceProgress(onProgress, "enhance.prepare", 0, "Preparing video enhancement…")

	transformPath := ""
	if effects.Stabilize {
		tempDir, dirErr := os.MkdirTemp("", enhanceTempDirPattern)
		if dirErr != nil {
			return &VideoError{Code: ErrorCodeVideoEnhanceFailed, Message: "the enhancement workspace could not be created", Cause: dirErr}
		}
		defer func() {
			_ = os.RemoveAll(tempDir)
		}()
		transformPath = filepath.Join(tempDir, enhanceTransformFile)

		detectArgs, detectErr := BuildEnhanceDetectArgs(req, transformPath)
		if detectErr != nil {
			return detectErr
		}
		detectProgress := func(percent float64, _ string) {
			mapped := 30 * percent / 100
			emitEnhanceProgress(onProgress, "enhance.detect", mapped, fmt.Sprintf("Detecting camera motion… %d%%", int(math.Round(mapped))))
		}
		if runErr := runFFmpegWithProgress(ctx, runner, detectArgs, sourceDuration, detectProgress); runErr != nil {
			return mapEnhanceExecutionError(runErr)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return mapEnhanceExecutionError(ctxErr)
		}
	}

	encodeReq := req
	encodeReq.OutputPath = tempPath
	encodeArgs, encodeErr := BuildEnhanceEncodeArgs(encodeReq, transformPath)
	if encodeErr != nil {
		return encodeErr
	}

	encodeBase := 0.0
	encodeSpan := 100.0
	if effects.Stabilize {
		encodeBase = 30
		encodeSpan = 70
	}
	encodeProgress := func(percent float64, _ string) {
		mapped := encodeBase + encodeSpan*percent/100
		emitEnhanceProgress(onProgress, "enhance.encode", mapped, fmt.Sprintf("Enhancing video… %d%%", int(math.Round(mapped))))
	}
	if runErr := runFFmpegWithProgress(ctx, runner, encodeArgs, sourceDuration, encodeProgress); runErr != nil {
		return mapEnhanceExecutionError(runErr)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return mapEnhanceExecutionError(ctxErr)
	}

	if verifyErr := verifyEnhanceOutput(ctx, tempPath, sourceDuration, req.HasAudio); verifyErr != nil {
		return verifyErr
	}
	if publishErr := publishOutput(tempPath, req.OutputPath); publishErr != nil {
		return &VideoError{Code: ErrorCodeVideoEnhanceOutputWriteFailed, Message: "video enhancement output could not be published", Cause: publishErr}
	}
	published = true

	emitEnhanceProgress(onProgress, "enhance.done", 100, "Video enhancement completed")

	return nil
}
