// Package subtitles parses, normalizes, converts and serializes subtitle
// documents in SubRip (SRT), WebVTT and Advanced SubStation Alpha (ASS/SSA).
//
// The package is pure Go and has no external dependencies. Parsers are
// bounded and tolerant: malformed lines become explicit warnings or typed
// errors instead of panics, writers are deterministic (UTF-8, LF, no BOM) and
// every operation is a pure function over a document.
package subtitles

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Format identifies a subtitle container format.
type Format string

const (
	SRTFormat Format = "srt"
	VTTFormat Format = "vtt"
	ASSFormat Format = "ass"
)

// Caps shared by the parsers and the tool planner.
const (
	// MaxInputBytes bounds one subtitle file read into memory.
	MaxInputBytes = 8 * 1024 * 1024
	// MaxCues bounds the number of cues parsed or written.
	MaxCues = 100000
	// MaxCueTextBytes bounds the UTF-8 byte length of one cue's text.
	MaxCueTextBytes = 16 * 1024

	// Retime bounds. Retime accepts scale in [MinScaleFactor,
	// MaxScaleFactor] and offset in [-MaxOffset, MaxOffset].
	MinScaleFactor = 0.1
	MaxScaleFactor = 10.0
	MaxOffset      = time.Hour
)

// Typed error codes returned by the package.
const (
	ErrorCodeInvalidFormat   = "SUBTITLES_INVALID_FORMAT"
	ErrorCodeParseFailed     = "SUBTITLES_PARSE_FAILED"
	ErrorCodeInvalidEncoding = "SUBTITLES_INVALID_ENCODING"
	ErrorCodeInputTooLarge   = "SUBTITLES_INPUT_TOO_LARGE"
	ErrorCodeTooManyCues     = "SUBTITLES_TOO_MANY_CUES"
	ErrorCodeTextTooLong     = "SUBTITLES_TEXT_TOO_LONG"
	ErrorCodeInvalidCue      = "SUBTITLES_INVALID_CUE"
	ErrorCodeRetimeInvalid   = "SUBTITLES_RETIME_INVALID"
	ErrorCodeRetimeNegative  = "SUBTITLES_RETIME_NEGATIVE"
)

// Warning codes emitted by parsers, conversions and writers. Warnings are
// informational and keep the input usable; they never fail the operation.
const (
	WarningMissingIndex       = "missing_index"
	WarningMalformedIndex     = "malformed_index"
	WarningMalformedTiming    = "malformed_timing"
	WarningMalformedBlock     = "malformed_block"
	WarningInvalidRange       = "invalid_range"
	WarningNoteIgnored        = "note_ignored"
	WarningIgnoredBlock       = "ignored_block"
	WarningMalformedEvent     = "malformed_event"
	WarningMissingFormat      = "missing_format"
	WarningFormattingStripped = "formatting_stripped"
	WarningFormattingKept     = "formatting_kept"
	WarningMetadataDropped    = "metadata_dropped"
	WarningPrecisionLost      = "precision_lost"
	WarningRetimed            = "retimed"
)

// Error is a typed subtitles failure with a stable code and optional line.
type Error struct {
	Code    string
	Message string
	Line    int
	Cause   error
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

func newError(code, message string, line int, cause error) *Error {
	if line > 0 {
		message = fmt.Sprintf("line %d: %s", line, message)
	}
	return &Error{Code: code, Message: message, Line: line, Cause: cause}
}

// Warning records one tolerated issue at an optional source line.
type Warning struct {
	Code    string
	Line    int
	Message string
}

func (w Warning) String() string {
	if w.Line > 0 {
		return fmt.Sprintf("line %d: %s", w.Line, w.Message)
	}
	return w.Message
}

// WarningStrings renders warnings in order for job results and the UI.
func WarningStrings(warnings []Warning) []string {
	if len(warnings) == 0 {
		return nil
	}
	result := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		result = append(result, warning.String())
	}
	return result
}

// Cue is one subtitle entry.
type Cue struct {
	Start time.Duration
	End   time.Duration
	// Text is the raw cue text. Multiline cues use "\n". WebVTT tags and ASS
	// override blocks are preserved as parsed; Convert decides whether a
	// target format keeps or strips them and reports a warning.
	Text string

	// Identifier is the optional WebVTT cue identifier.
	Identifier string
	// Settings is the optional raw WebVTT cue settings string.
	Settings string
	// Style, Actor and Layer are the ASS fields preserved for ASS output.
	Style string
	Actor string
	Layer int
}

// Document is one subtitle file. SourceFormat records where the cues came
// from so conversions can emit loss warnings; it is optional for hand-built
// documents.
type Document struct {
	SourceFormat Format
	Cues         []Cue
}

// Clone returns a deep copy of the document.
func (d *Document) Clone() *Document {
	if d == nil {
		return nil
	}
	clone := &Document{
		SourceFormat: d.SourceFormat,
		Cues:         append([]Cue(nil), d.Cues...),
	}
	return clone
}

// ParseOptions bounds one parse. Zero fields fall back to the package caps.
type ParseOptions struct {
	MaxBytes     int
	MaxCues      int
	MaxTextBytes int
}

// DefaultParseOptions returns the default bounds.
func DefaultParseOptions() ParseOptions {
	return ParseOptions{MaxBytes: MaxInputBytes, MaxCues: MaxCues, MaxTextBytes: MaxCueTextBytes}
}

func (o ParseOptions) normalized() ParseOptions {
	if o.MaxBytes <= 0 {
		o.MaxBytes = MaxInputBytes
	}
	if o.MaxCues <= 0 {
		o.MaxCues = MaxCues
	}
	if o.MaxTextBytes <= 0 {
		o.MaxTextBytes = MaxCueTextBytes
	}
	return o
}

// WriteOptions bounds serialization. Zero fields fall back to the caps.
type WriteOptions struct {
	MaxCues      int
	MaxTextBytes int
}

// DefaultWriteOptions returns the default bounds.
func DefaultWriteOptions() WriteOptions {
	return WriteOptions{MaxCues: MaxCues, MaxTextBytes: MaxCueTextBytes}
}

func (o WriteOptions) normalized() WriteOptions {
	if o.MaxCues <= 0 {
		o.MaxCues = MaxCues
	}
	if o.MaxTextBytes <= 0 {
		o.MaxTextBytes = MaxCueTextBytes
	}
	return o
}

// SupportedFormats lists the output formats in canonical order.
func SupportedFormats() []Format {
	return []Format{SRTFormat, VTTFormat, ASSFormat}
}

// InputExtensions lists the extensions the tool accepts.
func InputExtensions() []string {
	return []string{"srt", "vtt", "ass", "ssa"}
}

// ParseFormat normalizes an output format name (srt, vtt or ass).
func ParseFormat(raw string) (Format, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case string(SRTFormat):
		return SRTFormat, true
	case string(VTTFormat):
		return VTTFormat, true
	case string(ASSFormat):
		return ASSFormat, true
	default:
		return "", false
	}
}

// FormatFromExtension maps a supported input extension to its format. The
// legacy .ssa extension is normalized to ASSFormat because the writer emits
// ASS v4.00+.
func FormatFromExtension(path string) Format {
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(strings.TrimSpace(path))), ".")
	switch extension {
	case "srt":
		return SRTFormat
	case "vtt":
		return VTTFormat
	case "ass", "ssa":
		return ASSFormat
	default:
		return ""
	}
}

// IsSupportedInputExtension reports whether the path has a subtitle input
// extension.
func IsSupportedInputExtension(path string) bool {
	return FormatFromExtension(path) != ""
}

var (
	srtTimingPattern   = regexp.MustCompile(`(?m)^\s*\d{1,4}:\d{1,2}:\d{1,2},\d{1,3}\s*-->\s*\d{1,4}:\d{1,2}:\d{1,2},\d{1,3}`)
	vttHeaderPattern   = regexp.MustCompile(`(?i)^\s*WEBVTT(?:\s|$)`)
	assSectionPattern  = regexp.MustCompile(`(?i)^\s*\[(script info|v4\+ styles|events)\]\s*$`)
	assDialoguePattern = regexp.MustCompile(`(?i)^\s*dialogue:`)
)

// DetectFormat chooses the subtitle format from content first and falls back
// to the file extension. Content markers are a WebVTT header, ASS section
// headers or a comma-separated SRT timing line.
func DetectFormat(filename string, data []byte) Format {
	payload := stripBOM(data)
	text := string(payload)

	lines := strings.Split(normalizeLineEndings(text), "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if vttHeaderPattern.MatchString(line) {
			return VTTFormat
		}
		break
	}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if assSectionPattern.MatchString(trimmed) || assDialoguePattern.MatchString(trimmed) {
			return ASSFormat
		}
	}
	if srtTimingPattern.MatchString(text) {
		return SRTFormat
	}
	return FormatFromExtension(filename)
}

// SRTFormat renders a duration as HH:MM:SS,mmm. Negative values clamp to zero.
func FormatSRT(d time.Duration) string {
	h, m, s, ms := splitDuration(d)
	return fmt.Sprintf("%02d:%02d:%02d,%03d", h, m, s, ms)
}

// VTTFormat renders a duration as HH:MM:SS.mmm. Negative values clamp to zero.
func FormatVTT(d time.Duration) string {
	h, m, s, ms := splitDuration(d)
	return fmt.Sprintf("%02d:%02d:%02d.%03d", h, m, s, ms)
}

// ASSFormat renders a duration as H:MM:SS.cc with centisecond precision
// (truncated). Negative values clamp to zero.
func FormatASS(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalCentis := int64(d / (10 * time.Millisecond))
	cs := totalCentis % 100
	totalSeconds := totalCentis / 100
	h := totalSeconds / 3600
	m := (totalSeconds % 3600) / 60
	s := totalSeconds % 60
	return fmt.Sprintf("%d:%02d:%02d.%02d", h, m, s, cs)
}

func splitDuration(d time.Duration) (hours, minutes, seconds, millis int) {
	if d < 0 {
		d = 0
	}
	totalMillis := int64(d / time.Millisecond)
	hours = int(totalMillis / 3_600_000)
	minutes = int((totalMillis % 3_600_000) / 60_000)
	seconds = int((totalMillis % 60_000) / 1_000)
	millis = int(totalMillis % 1_000)
	return hours, minutes, seconds, millis
}

// Validate checks every cue has non-negative timestamps and End > Start.
func Validate(doc *Document) error {
	if doc == nil {
		return newError(ErrorCodeInvalidCue, "subtitle document is nil", 0, nil)
	}
	for index, cue := range doc.Cues {
		if cue.Start < 0 || cue.End < 0 {
			return newError(ErrorCodeInvalidCue, fmt.Sprintf("cue %d has a negative timestamp", index+1), 0, nil)
		}
		if cue.End <= cue.Start {
			return newError(ErrorCodeInvalidCue, fmt.Sprintf("cue %d ends at or before it starts", index+1), 0, nil)
		}
	}
	return nil
}

func stripBOM(data []byte) []byte {
	return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
}

func normalizeLineEndings(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.ReplaceAll(text, "\r", "\n")
}

func normalizeCueText(text string) string {
	return normalizeLineEndings(text)
}

type preparedInput struct {
	lines []string
	opts  ParseOptions
}

func prepareInput(data []byte, opts ParseOptions) (preparedInput, error) {
	opts = opts.normalized()
	if len(data) > opts.MaxBytes {
		return preparedInput{}, newError(ErrorCodeInputTooLarge, fmt.Sprintf("subtitle file is larger than the %d byte limit", opts.MaxBytes), 0, nil)
	}
	payload := stripBOM(data)
	if !utf8.Valid(payload) {
		return preparedInput{}, newError(ErrorCodeInvalidEncoding, "subtitle file is not valid UTF-8", 0, nil)
	}
	text := normalizeLineEndings(string(payload))
	return preparedInput{lines: strings.Split(text, "\n"), opts: opts}, nil
}

func (p preparedInput) checkCueCount(current, line int) error {
	if current >= p.opts.MaxCues {
		return newError(ErrorCodeTooManyCues, fmt.Sprintf("subtitle file has more than %d cues", p.opts.MaxCues), line, nil)
	}
	return nil
}

func (p preparedInput) checkText(text string, line int) error {
	if len(text) > p.opts.MaxTextBytes {
		return newError(ErrorCodeTextTooLong, fmt.Sprintf("cue text is larger than the %d byte limit", p.opts.MaxTextBytes), line, nil)
	}
	return nil
}

func cueText(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n")
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func fractionToMillis(raw string) (int, bool) {
	if raw == "" || len(raw) > 3 || !isDigits(raw) {
		return 0, false
	}
	value := 0
	for _, r := range raw {
		value = value*10 + int(r-'0')
	}
	for i := len(raw); i < 3; i++ {
		value *= 10
	}
	return value, true
}
