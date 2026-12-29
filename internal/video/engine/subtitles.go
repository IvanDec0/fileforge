package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/subtitles"
)

// Subtitle conversion, retiming and repair run fully in-process. The engine
// reads the input once, parses it with internal/subtitles, applies the
// requested operation, serializes it, re-parses the produced bytes to prove
// they are valid, and publishes the staged file atomically without ever
// overwriting the input or an existing output.
const (
	SubtitleModeConvert = "convert"
	SubtitleModeRetime  = "retime"
	SubtitleModeFix     = "fix"

	SubtitleDefaultMode  = SubtitleModeConvert
	SubtitleDefaultScale = 1.0

	SubtitleMaxOffsetSeconds = 3600.0
	SubtitleMinScaleFactor   = subtitles.MinScaleFactor
	SubtitleMaxScaleFactor   = subtitles.MaxScaleFactor

	ErrorCodeVideoSubtitleValidation            = "VIDEO_SUBTITLE_VALIDATION_ERROR"
	ErrorCodeVideoSubtitleModeInvalid           = "VIDEO_SUBTITLE_MODE_INVALID"
	ErrorCodeVideoSubtitleOptionInvalid         = "VIDEO_SUBTITLE_OPTION_INVALID"
	ErrorCodeVideoSubtitleFormatInvalid         = "VIDEO_SUBTITLE_FORMAT_INVALID"
	ErrorCodeVideoSubtitleInputRequired         = "VIDEO_SUBTITLE_INPUT_REQUIRED"
	ErrorCodeVideoSubtitleInputNotFound         = "VIDEO_SUBTITLE_INPUT_NOT_FOUND"
	ErrorCodeVideoSubtitleInputUnsupported      = "VIDEO_SUBTITLE_INPUT_UNSUPPORTED"
	ErrorCodeVideoSubtitleInputTooLarge         = "VIDEO_SUBTITLE_INPUT_TOO_LARGE"
	ErrorCodeVideoSubtitleParseFailed           = "VIDEO_SUBTITLE_PARSE_FAILED"
	ErrorCodeVideoSubtitleRetimeNegative        = "VIDEO_SUBTITLE_RETIME_NEGATIVE"
	ErrorCodeVideoSubtitleCueInvalid            = "VIDEO_SUBTITLE_CUE_INVALID"
	ErrorCodeVideoSubtitleCancelled             = "VIDEO_SUBTITLE_CANCELLED"
	ErrorCodeVideoSubtitleFailed                = "VIDEO_SUBTITLE_FAILED"
	ErrorCodeVideoSubtitleVerifyFailed          = "VIDEO_SUBTITLE_VERIFY_FAILED"
	ErrorCodeVideoSubtitleInputOpenFailed       = "VIDEO_SUBTITLE_INPUT_OPEN_FAILED"
	ErrorCodeVideoSubtitleOutputWriteFailed     = "VIDEO_SUBTITLE_OUTPUT_WRITE_FAILED"
	ErrorCodeVideoSubtitleOutputExists          = "VIDEO_SUBTITLE_OUTPUT_EXISTS"
	ErrorCodeVideoSubtitleOutputCollides        = "VIDEO_SUBTITLE_OUTPUT_COLLIDES_INPUT"
	ErrorCodeVideoSubtitleOutputDirNotFound     = "VIDEO_SUBTITLE_OUTPUT_DIR_NOT_FOUND"
	ErrorCodeVideoSubtitleOutputDirNotDirectory = "VIDEO_SUBTITLE_OUTPUT_DIR_NOT_DIRECTORY"
	ErrorCodeVideoSubtitleOutputDirNotWritable  = "VIDEO_SUBTITLE_OUTPUT_DIR_NOT_WRITABLE"

	subtitleWarningNoChanges = "No changes were needed; a copy was still written."
)

// SubtitleInputExtensions lists the accepted subtitle input extensions.
func SubtitleInputExtensions() []string {
	return subtitles.InputExtensions()
}

// SubtitleOutputExtensions lists the produced subtitle output extensions.
func SubtitleOutputExtensions() []string {
	return []string{"srt", "vtt", "ass"}
}

// IsSubtitleInputExtension reports whether the extension is accepted.
func IsSubtitleInputExtension(extension string) bool {
	extension = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(extension)), ".")
	switch extension {
	case "srt", "vtt", "ass", "ssa":
		return true
	default:
		return false
	}
}

// SubtitleOptions is the resolved, validated option set for one subtitles run.
type SubtitleOptions struct {
	Mode          string
	Format        string
	OffsetSeconds float64
	ScaleFactor   float64
	FixOverlaps   bool
	DropEmpty     bool
}

// DefaultSubtitleOptions returns the documented defaults.
func DefaultSubtitleOptions() SubtitleOptions {
	return SubtitleOptions{
		Mode:        SubtitleDefaultMode,
		ScaleFactor: SubtitleDefaultScale,
		FixOverlaps: true,
		DropEmpty:   true,
	}
}

// ResolveSubtitleOptions strictly parses options for the subtitles tool.
// Mode-inapplicable keys and unknown keys are rejected.
func ResolveSubtitleOptions(raw map[string]any) (SubtitleOptions, *VideoError) {
	options := DefaultSubtitleOptions()

	mode := SubtitleDefaultMode
	if value, supplied := raw["mode"]; supplied && value != nil {
		text, ok := value.(string)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleModeInvalid, Message: "options.mode must be convert, retime or fix"}
		}
		trimmed := strings.ToLower(strings.TrimSpace(text))
		if trimmed != "" {
			mode = trimmed
		}
	}
	if mode != SubtitleModeConvert && mode != SubtitleModeRetime && mode != SubtitleModeFix {
		return options, &VideoError{Code: ErrorCodeVideoSubtitleModeInvalid, Message: "options.mode must be convert, retime or fix"}
	}
	options.Mode = mode

	allowed := map[string]struct{}{"mode": {}}
	switch mode {
	case SubtitleModeConvert:
		allowed["format"] = struct{}{}
	case SubtitleModeRetime:
		allowed["offsetSeconds"] = struct{}{}
		allowed["scaleFactor"] = struct{}{}
	case SubtitleModeFix:
		allowed["fixOverlaps"] = struct{}{}
		allowed["dropEmpty"] = struct{}{}
	}

	keys := make([]string, 0, len(raw))
	for key := range raw {
		if key == "outputDir" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, ok := allowed[key]; !ok {
			return options, &VideoError{
				Code:    ErrorCodeVideoSubtitleOptionInvalid,
				Message: fmt.Sprintf("options.%s is not supported in %s mode", key, mode),
			}
		}
	}

	switch mode {
	case SubtitleModeConvert:
		rawFormat, supplied := raw["format"]
		if !supplied || rawFormat == nil {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleFormatInvalid, Message: "options.format is required in convert mode (srt, vtt or ass)"}
		}
		text, ok := rawFormat.(string)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleFormatInvalid, Message: "options.format must be srt, vtt or ass"}
		}
		format, valid := subtitles.ParseFormat(text)
		if !valid {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleFormatInvalid, Message: "options.format must be srt, vtt or ass"}
		}
		options.Format = string(format)

	case SubtitleModeRetime:
		offset, offsetSupplied, offsetErr := subtitleFloatOption(raw, "offsetSeconds")
		if offsetErr != nil {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleOptionInvalid, Message: offsetErr.Error()}
		}
		if offsetSupplied {
			if math.IsNaN(offset) || math.IsInf(offset, 0) || offset < -SubtitleMaxOffsetSeconds || offset > SubtitleMaxOffsetSeconds {
				return options, &VideoError{Code: ErrorCodeVideoSubtitleOptionInvalid, Message: "options.offsetSeconds must be between -3600 and 3600"}
			}
			options.OffsetSeconds = offset
		}
		scale, scaleSupplied, scaleErr := subtitleFloatOption(raw, "scaleFactor")
		if scaleErr != nil {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleOptionInvalid, Message: scaleErr.Error()}
		}
		if scaleSupplied {
			if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < SubtitleMinScaleFactor || scale > SubtitleMaxScaleFactor {
				return options, &VideoError{Code: ErrorCodeVideoSubtitleOptionInvalid, Message: "options.scaleFactor must be between 0.1 and 10"}
			}
			options.ScaleFactor = scale
		}
		if options.OffsetSeconds == 0 && options.ScaleFactor == 1 {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleOptionInvalid, Message: "retime requires offsetSeconds or scaleFactor to differ from the default"}
		}

	case SubtitleModeFix:
		fixOverlaps, supplied, boolErr := subtitleBoolOption(raw, "fixOverlaps")
		if boolErr != nil {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleOptionInvalid, Message: boolErr.Error()}
		}
		if supplied {
			options.FixOverlaps = fixOverlaps
		}
		dropEmpty, supplied, boolErr := subtitleBoolOption(raw, "dropEmpty")
		if boolErr != nil {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleOptionInvalid, Message: boolErr.Error()}
		}
		if supplied {
			options.DropEmpty = dropEmpty
		}
		if !options.FixOverlaps && !options.DropEmpty {
			return options, &VideoError{Code: ErrorCodeVideoSubtitleOptionInvalid, Message: "fix requires fixOverlaps or dropEmpty to be true"}
		}
	}

	return options, nil
}

func subtitleFloatOption(raw map[string]any, key string) (float64, bool, error) {
	value, supplied := raw[key]
	if !supplied || value == nil {
		return 0, false, nil
	}
	switch typed := value.(type) {
	case float64:
		return typed, true, nil
	case float32:
		return float64(typed), true, nil
	case int:
		return float64(typed), true, nil
	case int32:
		return float64(typed), true, nil
	case int64:
		return float64(typed), true, nil
	default:
		return 0, true, fmt.Errorf("options.%s must be numeric", key)
	}
}

func subtitleBoolOption(raw map[string]any, key string) (bool, bool, error) {
	value, supplied := raw[key]
	if !supplied || value == nil {
		return false, false, nil
	}
	switch typed := value.(type) {
	case bool:
		return typed, true, nil
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(typed))
		if err == nil {
			return parsed, true, nil
		}
	}
	return false, true, fmt.Errorf("options.%s must be a boolean", key)
}

// SubtitleInputInfo is the detected identity of one accepted input file.
type SubtitleInputInfo struct {
	Path      string
	Format    subtitles.Format
	SizeBytes int64
}

// InspectSubtitleInput validates the extension, existence and size and
// detects the format from content with extension fallback. It never writes.
func InspectSubtitleInput(inputPath string) (SubtitleInputInfo, *VideoError) {
	trimmed := strings.TrimSpace(inputPath)
	if trimmed == "" {
		return SubtitleInputInfo{}, &VideoError{Code: ErrorCodeVideoSubtitleInputRequired, Message: "inputPath is required"}
	}
	if !subtitles.IsSupportedInputExtension(trimmed) {
		return SubtitleInputInfo{}, &VideoError{
			Code:    ErrorCodeVideoSubtitleInputUnsupported,
			Message: fmt.Sprintf("subtitles do not support %q input; use srt, vtt, ass or ssa", filepath.Ext(trimmed)),
		}
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return SubtitleInputInfo{}, &VideoError{
				Code:    ErrorCodeVideoSubtitleInputNotFound,
				Message: fmt.Sprintf("input does not exist: %s", filepath.Base(trimmed)),
				Cause:   err,
			}
		}
		return SubtitleInputInfo{}, &VideoError{
			Code:    ErrorCodeVideoSubtitleInputNotFound,
			Message: fmt.Sprintf("input is not accessible: %s", filepath.Base(trimmed)),
			Cause:   err,
		}
	}
	if info.IsDir() {
		return SubtitleInputInfo{}, &VideoError{
			Code:    ErrorCodeVideoSubtitleInputUnsupported,
			Message: fmt.Sprintf("%s is a folder, not a subtitle file", filepath.Base(trimmed)),
		}
	}
	if info.Size() > subtitles.MaxInputBytes {
		return SubtitleInputInfo{}, &VideoError{
			Code:    ErrorCodeVideoSubtitleInputTooLarge,
			Message: fmt.Sprintf("%s is larger than the %d MB limit", filepath.Base(trimmed), subtitles.MaxInputBytes>>20),
		}
	}
	payload, readErr := os.ReadFile(trimmed)
	if readErr != nil {
		return SubtitleInputInfo{}, &VideoError{
			Code:    ErrorCodeVideoSubtitleInputOpenFailed,
			Message: fmt.Sprintf("input could not be read: %s", filepath.Base(trimmed)),
			Cause:   readErr,
		}
	}
	format := subtitles.DetectFormat(trimmed, payload)
	if format == "" {
		return SubtitleInputInfo{}, &VideoError{Code: ErrorCodeVideoSubtitleInputUnsupported, Message: "the input is not a supported subtitle file"}
	}
	return SubtitleInputInfo{Path: trimmed, Format: format, SizeBytes: info.Size()}, nil
}

// ValidateSubtitleOutputDir checks that an output folder exists, is a folder
// and is writable.
func ValidateSubtitleOutputDir(dir string) *VideoError {
	return validateSubtitleOutputDir(dir)
}

func validateSubtitleOutputDir(dir string) *VideoError {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		trimmed = "."
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoSubtitleOutputDirNotFound, Message: fmt.Sprintf("output directory does not exist: %s", trimmed), Cause: err}
		}
		return &VideoError{Code: ErrorCodeVideoSubtitleOutputDirNotWritable, Message: fmt.Sprintf("output directory is not accessible: %s", trimmed), Cause: err}
	}
	if !info.IsDir() {
		return &VideoError{Code: ErrorCodeVideoSubtitleOutputDirNotDirectory, Message: fmt.Sprintf("output path parent is not a directory: %s", trimmed)}
	}
	if probeErr := fsx.WriteProbe(trimmed); probeErr != nil {
		return &VideoError{Code: ErrorCodeVideoSubtitleOutputDirNotWritable, Message: fmt.Sprintf("output directory is not writable: %s", trimmed), Cause: probeErr}
	}
	return nil
}

// SubtitleRequest is one confirmed subtitle operation.
type SubtitleRequest struct {
	InputPath  string
	OutputPath string
	Options    SubtitleOptions
}

// SubtitleResult is the measured outcome of one operation.
type SubtitleResult struct {
	InputFormat  string               `json:"inputFormat"`
	OutputFormat string               `json:"outputFormat"`
	InputCues    int                  `json:"inputCues"`
	OutputCues   int                  `json:"outputCues"`
	Warnings     []string             `json:"warnings,omitempty"`
	FixReport    *subtitles.FixReport `json:"fixReport,omitempty"`
}

// SubtitleVerificationParser re-parses serialized output to verify validity. It
// is a package variable so tests can force a verification failure without
// corrupting the serializer.
var SubtitleVerificationParser = func(data []byte, format subtitles.Format) (int, error) {
	doc, _, err := subtitles.Parse(data, format, subtitles.DefaultParseOptions())
	if err != nil {
		return 0, err
	}
	return len(doc.Cues), nil
}

// ExecuteSubtitle runs one subtitle operation: read, parse, apply, serialize,
// verify by re-parsing, then stage and publish atomically.
func ExecuteSubtitle(ctx context.Context, req SubtitleRequest) (SubtitleResult, *VideoError) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleCancelled, Message: "subtitle conversion canceled", Cause: ctx.Err()}
	}

	inputPath := strings.TrimSpace(req.InputPath)
	outputPath := strings.TrimSpace(req.OutputPath)
	if inputPath == "" {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleInputRequired, Message: "inputPath is required"}
	}
	if outputPath == "" {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleValidation, Message: "outputPath is required"}
	}
	if fsx.HostPathKey(inputPath) == fsx.HostPathKey(outputPath) {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleOutputCollides, Message: "outputPath collides with inputPath"}
	}
	if err := validateSubtitleOutputDir(filepath.Dir(outputPath)); err != nil {
		return SubtitleResult{}, err
	}
	if _, statErr := os.Stat(outputPath); statErr == nil {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleOutputExists, Message: fmt.Sprintf("output already exists: %s", filepath.Base(outputPath))}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleOutputWriteFailed, Message: fmt.Sprintf("output path is not accessible: %s", filepath.Base(outputPath)), Cause: statErr}
	}

	options := req.Options
	if options.Mode == "" {
		options.Mode = SubtitleDefaultMode
	}
	if options.Mode != SubtitleModeConvert && options.Mode != SubtitleModeRetime && options.Mode != SubtitleModeFix {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleModeInvalid, Message: "mode must be convert, retime or fix"}
	}
	if options.Mode == SubtitleModeRetime && options.ScaleFactor == 0 {
		options.ScaleFactor = SubtitleDefaultScale
	}

	payload, readErr := readSubtitleInputBytes(inputPath)
	if readErr != nil {
		return SubtitleResult{}, readErr
	}
	sourceFormat := subtitles.DetectFormat(inputPath, payload)
	if sourceFormat == "" {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleInputUnsupported, Message: "the input is not a supported subtitle file"}
	}

	outputFormat := sourceFormat
	if options.Mode == SubtitleModeConvert {
		format, ok := subtitles.ParseFormat(options.Format)
		if !ok {
			return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleFormatInvalid, Message: "format must be srt, vtt or ass"}
		}
		outputFormat = format
	}
	expectedExt := string(outputFormat)
	if ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(outputPath)), "."); ext != expectedExt {
		return SubtitleResult{}, &VideoError{
			Code:    ErrorCodeVideoSubtitleFormatInvalid,
			Message: fmt.Sprintf("output extension .%s does not match %s output", ext, expectedExt),
		}
	}

	doc, parseWarnings, parseErr := subtitles.Parse(payload, sourceFormat, subtitles.DefaultParseOptions())
	if parseErr != nil {
		return SubtitleResult{}, mapSubtitleLibraryError(parseErr)
	}
	warnings := make([]string, 0, len(parseWarnings)+4)
	for _, warning := range parseWarnings {
		warnings = append(warnings, warning.String())
	}
	inputCues := len(doc.Cues)

	result := SubtitleResult{
		InputFormat:  string(sourceFormat),
		OutputFormat: string(outputFormat),
		InputCues:    inputCues,
	}

	switch options.Mode {
	case SubtitleModeConvert:
		converted, convertWarnings, convertErr := subtitles.Convert(doc, outputFormat)
		if convertErr != nil {
			return SubtitleResult{}, mapSubtitleLibraryError(convertErr)
		}
		doc = converted
		for _, warning := range convertWarnings {
			warnings = append(warnings, warning.String())
		}

	case SubtitleModeRetime:
		scale := options.ScaleFactor
		if scale == 0 {
			scale = SubtitleDefaultScale
		}
		offset := time.Duration(math.Round(options.OffsetSeconds * float64(time.Second)))
		retimed, retimeWarnings, retimeErr := subtitles.Retime(doc, offset, scale)
		if retimeErr != nil {
			return SubtitleResult{}, mapSubtitleLibraryError(retimeErr)
		}
		doc = retimed
		for _, warning := range retimeWarnings {
			warnings = append(warnings, warning.String())
		}

	case SubtitleModeFix:
		fixed, report, fixErr := subtitles.Fix(doc, subtitles.FixOptions{
			FixOverlaps: options.FixOverlaps,
			DropEmpty:   options.DropEmpty,
		})
		if fixErr != nil {
			return SubtitleResult{}, mapSubtitleLibraryError(fixErr)
		}
		doc = fixed
		result.FixReport = &report
		if !report.Changed {
			warnings = append(warnings, subtitleWarningNoChanges)
		}
	}

	serialized, writeWarnings, writeErr := subtitles.Serialize(doc, outputFormat, subtitles.DefaultWriteOptions())
	if writeErr != nil {
		return SubtitleResult{}, mapSubtitleLibraryError(writeErr)
	}
	for _, warning := range writeWarnings {
		warnings = append(warnings, warning.String())
	}
	result.OutputCues = len(doc.Cues)
	result.Warnings = uniqueStrings(warnings)

	verifiedCues, verifyErr := SubtitleVerificationParser(serialized, outputFormat)
	if verifyErr != nil {
		return SubtitleResult{}, &VideoError{
			Code:    ErrorCodeVideoSubtitleVerifyFailed,
			Message: "the produced subtitle file could not be parsed back",
			Cause:   verifyErr,
		}
	}
	if verifiedCues != len(doc.Cues) {
		return SubtitleResult{}, &VideoError{
			Code:    ErrorCodeVideoSubtitleVerifyFailed,
			Message: fmt.Sprintf("verification parsed %d cue(s); expected %d", verifiedCues, len(doc.Cues)),
		}
	}

	if ctx.Err() != nil {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleCancelled, Message: "subtitle conversion canceled", Cause: ctx.Err()}
	}

	tempPath, tempErr := tempOutputPath(outputPath)
	if tempErr != nil {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleOutputWriteFailed, Message: "subtitle output could not be staged", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			removeTempOutput(tempPath)
		}
	}()
	if writeErr := os.WriteFile(tempPath, serialized, 0o644); writeErr != nil {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleOutputWriteFailed, Message: "subtitle output could not be written", Cause: writeErr}
	}
	if ctx.Err() != nil {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleCancelled, Message: "subtitle conversion canceled", Cause: ctx.Err()}
	}
	if _, statErr := os.Stat(outputPath); statErr == nil {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleOutputExists, Message: fmt.Sprintf("output already exists: %s", filepath.Base(outputPath))}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleOutputWriteFailed, Message: fmt.Sprintf("output path is not accessible: %s", filepath.Base(outputPath)), Cause: statErr}
	}
	if publishErr := publishOutput(tempPath, outputPath); publishErr != nil {
		return SubtitleResult{}, &VideoError{Code: ErrorCodeVideoSubtitleOutputWriteFailed, Message: "subtitle output could not be published", Cause: publishErr}
	}
	published = true

	return result, nil
}

func readSubtitleInputBytes(inputPath string) ([]byte, *VideoError) {
	if !subtitles.IsSupportedInputExtension(inputPath) {
		return nil, &VideoError{
			Code:    ErrorCodeVideoSubtitleInputUnsupported,
			Message: fmt.Sprintf("subtitles do not support %q input; use srt, vtt, ass or ssa", filepath.Ext(inputPath)),
		}
	}
	info, err := os.Stat(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, &VideoError{Code: ErrorCodeVideoSubtitleInputNotFound, Message: fmt.Sprintf("input does not exist: %s", filepath.Base(inputPath)), Cause: err}
		}
		return nil, &VideoError{Code: ErrorCodeVideoSubtitleInputOpenFailed, Message: fmt.Sprintf("input is not accessible: %s", filepath.Base(inputPath)), Cause: err}
	}
	if info.IsDir() {
		return nil, &VideoError{Code: ErrorCodeVideoSubtitleInputUnsupported, Message: fmt.Sprintf("%s is a folder, not a subtitle file", filepath.Base(inputPath))}
	}
	if info.Size() > subtitles.MaxInputBytes {
		return nil, &VideoError{
			Code:    ErrorCodeVideoSubtitleInputTooLarge,
			Message: fmt.Sprintf("%s is larger than the %d MB limit", filepath.Base(inputPath), subtitles.MaxInputBytes>>20),
		}
	}
	payload, readErr := os.ReadFile(inputPath)
	if readErr != nil {
		return nil, &VideoError{Code: ErrorCodeVideoSubtitleInputOpenFailed, Message: fmt.Sprintf("input could not be read: %s", filepath.Base(inputPath)), Cause: readErr}
	}
	return payload, nil
}

func mapSubtitleLibraryError(err error) *VideoError {
	if err == nil {
		return nil
	}
	var subErr *subtitles.Error
	if !errors.As(err, &subErr) || subErr == nil {
		return &VideoError{Code: ErrorCodeVideoSubtitleFailed, Message: "subtitle processing failed", Cause: err}
	}
	code := ErrorCodeVideoSubtitleFailed
	switch subErr.Code {
	case subtitles.ErrorCodeInputTooLarge:
		code = ErrorCodeVideoSubtitleInputTooLarge
	case subtitles.ErrorCodeInvalidFormat:
		code = ErrorCodeVideoSubtitleFormatInvalid
	case subtitles.ErrorCodeInvalidEncoding, subtitles.ErrorCodeParseFailed, subtitles.ErrorCodeTooManyCues, subtitles.ErrorCodeTextTooLong:
		code = ErrorCodeVideoSubtitleParseFailed
	case subtitles.ErrorCodeRetimeNegative:
		code = ErrorCodeVideoSubtitleRetimeNegative
	case subtitles.ErrorCodeRetimeInvalid:
		code = ErrorCodeVideoSubtitleOptionInvalid
	case subtitles.ErrorCodeInvalidCue:
		code = ErrorCodeVideoSubtitleCueInvalid
	}
	return &VideoError{Code: code, Message: subErr.Message, Cause: err}
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
