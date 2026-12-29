package subtitles

import (
	"fmt"
	"strings"
	"time"
)

// Serialize writes a document in format and returns the bytes and any
// precision-loss warnings. Output is deterministic UTF-8 with LF line endings
// and no BOM.
func Serialize(doc *Document, format Format, opts WriteOptions) ([]byte, []Warning, error) {
	switch format {
	case SRTFormat:
		return WriteSRT(doc, opts)
	case VTTFormat:
		return WriteVTT(doc, opts)
	case ASSFormat:
		return WriteASS(doc, opts)
	default:
		return nil, nil, newError(ErrorCodeInvalidFormat, "unsupported subtitle format", 0, nil)
	}
}

// WriteSRT serializes a document as SubRip. Cues keep their order and are
// renumbered from 1. The output ends with a trailing newline.
func WriteSRT(doc *Document, opts WriteOptions) ([]byte, []Warning, error) {
	if err := validateForWrite(doc, opts); err != nil {
		return nil, nil, err
	}
	warnings := precisionWarnings(doc, time.Millisecond, "SRT timestamps use milliseconds")

	var builder strings.Builder
	for index, cue := range doc.Cues {
		if index > 0 {
			builder.WriteByte('\n')
		}
		fmt.Fprintf(&builder, "%d\n%s --> %s\n", index+1, FormatSRT(cue.Start), FormatSRT(cue.End))
		if cue.Text != "" {
			builder.WriteString(normalizeCueText(cue.Text))
			builder.WriteByte('\n')
		}
	}
	return []byte(builder.String()), warnings, nil
}

// WriteVTT serializes a document as WebVTT with a WEBVTT header. Cue
// identifiers and settings are preserved; text tags stay raw.
func WriteVTT(doc *Document, opts WriteOptions) ([]byte, []Warning, error) {
	if err := validateForWrite(doc, opts); err != nil {
		return nil, nil, err
	}
	warnings := precisionWarnings(doc, time.Millisecond, "WebVTT timestamps use milliseconds")

	var builder strings.Builder
	builder.WriteString("WEBVTT\n")
	if len(doc.Cues) == 0 {
		return []byte(builder.String()), warnings, nil
	}
	builder.WriteByte('\n')
	for index, cue := range doc.Cues {
		if index > 0 {
			builder.WriteByte('\n')
		}
		if identifier := sanitizeSingleLine(cue.Identifier); identifier != "" {
			builder.WriteString(identifier)
			builder.WriteByte('\n')
		}
		fmt.Fprintf(&builder, "%s --> %s", FormatVTT(cue.Start), FormatVTT(cue.End))
		if settings := sanitizeSingleLine(cue.Settings); settings != "" {
			builder.WriteByte(' ')
			builder.WriteString(settings)
		}
		builder.WriteByte('\n')
		if cue.Text != "" {
			builder.WriteString(normalizeCueText(cue.Text))
			builder.WriteByte('\n')
		}
	}
	return []byte(builder.String()), warnings, nil
}

// WriteASS serializes a document as ASS v4.00+ with a minimal [Script Info],
// a default [V4+ Styles] entry and the [Events] section. Newlines become \N.
// Centisecond precision is documented with a precision-loss warning when a
// timestamp needs truncation.
func WriteASS(doc *Document, opts WriteOptions) ([]byte, []Warning, error) {
	if err := validateForWrite(doc, opts); err != nil {
		return nil, nil, err
	}
	warnings := precisionWarnings(doc, 10*time.Millisecond, "ASS timestamps use centiseconds")

	var builder strings.Builder
	builder.WriteString("[Script Info]\n")
	builder.WriteString("ScriptType: v4.00+\n")
	builder.WriteString("PlayResX: 1920\n")
	builder.WriteString("PlayResY: 1080\n")
	builder.WriteString("WrapStyle: 0\n")
	builder.WriteString("ScaledBorderAndShadow: yes\n")
	builder.WriteByte('\n')
	builder.WriteString("[V4+ Styles]\n")
	builder.WriteString("Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	builder.WriteString("Style: Default,Arial,48,&H00FFFFFF,&H000000FF,&H00000000,&H80000000,0,0,0,0,100,100,0,0,1,2,0,2,20,20,20,1\n")
	builder.WriteByte('\n')
	builder.WriteString("[Events]\n")
	builder.WriteString("Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n")
	for _, cue := range doc.Cues {
		style := sanitizeASSField(cue.Style)
		if style == "" {
			style = "Default"
		}
		actor := sanitizeASSField(cue.Actor)
		text := strings.ReplaceAll(normalizeCueText(cue.Text), "\n", `\N`)
		fmt.Fprintf(&builder, "Dialogue: %d,%s,%s,%s,%s,0,0,0,,%s\n",
			cue.Layer, FormatASS(cue.Start), FormatASS(cue.End), style, actor, text)
	}
	return []byte(builder.String()), warnings, nil
}

func validateForWrite(doc *Document, opts WriteOptions) error {
	if err := Validate(doc); err != nil {
		return err
	}
	opts = opts.normalized()
	if len(doc.Cues) > opts.MaxCues {
		return newError(ErrorCodeTooManyCues, fmt.Sprintf("subtitle document has more than %d cues", opts.MaxCues), 0, nil)
	}
	for index, cue := range doc.Cues {
		if len(cue.Text) > opts.MaxTextBytes {
			return newError(ErrorCodeTextTooLong, fmt.Sprintf("cue %d text is larger than the %d byte limit", index+1, opts.MaxTextBytes), 0, nil)
		}
	}
	return nil
}

func precisionWarnings(doc *Document, unit time.Duration, label string) []Warning {
	if unit <= 0 || len(doc.Cues) == 0 {
		return nil
	}
	truncated := 0
	for _, cue := range doc.Cues {
		if cue.Start%unit != 0 || cue.End%unit != 0 {
			truncated++
		}
	}
	if truncated == 0 {
		return nil
	}
	return []Warning{{
		Code:    WarningPrecisionLost,
		Message: fmt.Sprintf("%s; %d cue(s) were truncated to %s precision", label, truncated, unitLabel(unit)),
	}}
}

func unitLabel(unit time.Duration) string {
	if unit == 10*time.Millisecond {
		return "10 ms"
	}
	return "1 ms"
}

func sanitizeSingleLine(value string) string {
	replacer := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ")
	return strings.TrimSpace(replacer.Replace(value))
}

func sanitizeASSField(value string) string {
	cleaned := sanitizeSingleLine(value)
	return strings.ReplaceAll(cleaned, ",", `\,`)
}
