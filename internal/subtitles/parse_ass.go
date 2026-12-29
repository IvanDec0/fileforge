package subtitles

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

var defaultASSFormat = []string{
	"layer", "start", "end", "style", "name", "marginl", "marginr", "marginv", "effect", "text",
}

// ParseASS parses Advanced SubStation Alpha (ASS/SSA) [Events] Dialogue lines.
// The Format line controls the field order; escaped commas (\,) are decoded,
// \N and \n become newlines, \h becomes a space, and {...} override blocks stay
// in the cue text for the writer/converter to keep or strip.
func ParseASS(data []byte, opts ParseOptions) (*Document, []Warning, error) {
	prepared, err := prepareInput(data, opts)
	if err != nil {
		return nil, nil, err
	}

	doc := &Document{SourceFormat: ASSFormat}
	warnings := make([]Warning, 0)
	lines := prepared.lines

	section := ""
	eventsSeen := false
	var format []string
	missingFormatWarned := false

	for index, rawLine := range lines {
		lineNumber := index + 1
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			section = strings.ToLower(strings.TrimSpace(trimmed[1 : len(trimmed)-1]))
			if section == "events" {
				eventsSeen = true
			}
			continue
		}
		if section != "events" {
			continue
		}

		lower := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lower, "format:"):
			rest := strings.TrimSpace(trimmed[len("format:"):])
			parts := strings.Split(rest, ",")
			parsed := make([]string, 0, len(parts))
			for _, part := range parts {
				parsed = append(parsed, strings.ToLower(strings.TrimSpace(part)))
			}
			if !validASSFormat(parsed) {
				return nil, warnings, newError(ErrorCodeParseFailed, "ASS [Events] Format must include Start, End and Text (Text last)", lineNumber, nil)
			}
			format = parsed

		case strings.HasPrefix(lower, "dialogue:"):
			if format == nil {
				if !missingFormatWarned {
					warnings = append(warnings, Warning{
						Code:    WarningMissingFormat,
						Line:    lineNumber,
						Message: "missing [Events] Format line; using the standard ASS field order",
					})
					missingFormatWarned = true
				}
				format = defaultASSFormat
			}
			rest := strings.TrimLeft(trimmed[len("dialogue:"):], " \t")
			fields, ok := splitASSFields(rest, len(format))
			if !ok {
				warnings = append(warnings, Warning{
					Code:    WarningMalformedEvent,
					Line:    lineNumber,
					Message: "skipped Dialogue line with fewer fields than the Format line",
				})
				continue
			}

			cue := Cue{}
			startRaw, endRaw, textRaw := "", "", ""
			layerBad := false
			for fieldIndex, name := range format {
				value := fields[fieldIndex]
				switch name {
				case "start":
					startRaw = strings.TrimSpace(value)
				case "end":
					endRaw = strings.TrimSpace(value)
				case "text":
					textRaw = value
				case "layer":
					layer, layerErr := strconv.Atoi(strings.TrimSpace(value))
					if layerErr != nil {
						layerBad = true
					} else {
						cue.Layer = layer
					}
				case "style":
					cue.Style = strings.TrimSpace(value)
				case "name":
					cue.Actor = strings.TrimSpace(value)
				}
			}
			if layerBad {
				warnings = append(warnings, Warning{
					Code:    WarningMalformedEvent,
					Line:    lineNumber,
					Message: "invalid ASS layer value; using 0",
				})
			}
			start, startOK := parseASSTimestamp(startRaw)
			end, endOK := parseASSTimestamp(endRaw)
			if !startOK || !endOK {
				warnings = append(warnings, Warning{
					Code:    WarningMalformedEvent,
					Line:    lineNumber,
					Message: "skipped Dialogue line with a malformed timestamp",
				})
				continue
			}
			if end <= start {
				warnings = append(warnings, Warning{
					Code:    WarningInvalidRange,
					Line:    lineNumber,
					Message: fmt.Sprintf("skipped cue with invalid range %s --> %s", FormatASS(start), FormatASS(end)),
				})
				continue
			}
			cue.Start = start
			cue.End = end
			cue.Text = decodeASSText(textRaw)
			if textErr := prepared.checkText(cue.Text, lineNumber); textErr != nil {
				return nil, warnings, textErr
			}
			if countErr := prepared.checkCueCount(len(doc.Cues), lineNumber); countErr != nil {
				return nil, warnings, countErr
			}
			doc.Cues = append(doc.Cues, cue)

		case strings.HasPrefix(lower, "comment:"):
			// Comment lines are valid ASS and intentionally ignored.

		default:
			warnings = append(warnings, Warning{
				Code:    WarningMalformedEvent,
				Line:    lineNumber,
				Message: "ignored unrecognized line in [Events]",
			})
		}
	}

	if !eventsSeen {
		return nil, warnings, newError(ErrorCodeParseFailed, "ASS file has no [Events] section", 0, nil)
	}
	return doc, warnings, nil
}

func validASSFormat(fields []string) bool {
	seenStart, seenEnd, seenText := false, false, false
	for index, field := range fields {
		switch field {
		case "start":
			seenStart = true
		case "end":
			seenEnd = true
		case "text":
			seenText = true
			if index != len(fields)-1 {
				return false
			}
		}
	}
	return seenStart && seenEnd && seenText
}

// splitASSFields splits the first count-1 unescaped commas into fields and
// leaves every remaining comma in the last field so ASS text can contain
// literal commas. The escaped sequence \, decodes to a literal comma in every
// field.
func splitASSFields(raw string, count int) ([]string, bool) {
	if count <= 0 {
		return nil, false
	}
	fields := make([]string, 0, count)
	var current strings.Builder
	for index := 0; index < len(raw); index++ {
		ch := raw[index]
		if ch == '\\' && index+1 < len(raw) && raw[index+1] == ',' {
			current.WriteByte(',')
			index++
			continue
		}
		if ch == ',' && len(fields) < count-1 {
			fields = append(fields, current.String())
			current.Reset()
			continue
		}
		current.WriteByte(ch)
	}
	if len(fields) != count-1 {
		return nil, false
	}
	fields = append(fields, current.String())
	return fields, true
}

func parseASSTimestamp(raw string) (time.Duration, bool) {
	value := strings.TrimSpace(raw)
	parts := strings.Split(value, ":")
	if len(parts) != 3 {
		return 0, false
	}
	if !isDigits(parts[0]) || !isDigits(parts[1]) {
		return 0, false
	}
	hours, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, false
	}
	minutes, err := strconv.Atoi(parts[1])
	if err != nil || minutes >= 60 {
		return 0, false
	}
	secondsPart := parts[2]
	dot := strings.Index(secondsPart, ".")
	if dot < 0 {
		return 0, false
	}
	seconds, err := strconv.Atoi(secondsPart[:dot])
	if err != nil || seconds >= 60 {
		return 0, false
	}
	fraction := secondsPart[dot+1:]
	if len(fraction) != 2 || !isDigits(fraction) {
		return 0, false
	}
	centis, err := strconv.Atoi(fraction)
	if err != nil {
		return 0, false
	}
	return time.Duration(hours)*time.Hour +
		time.Duration(minutes)*time.Minute +
		time.Duration(seconds)*time.Second +
		time.Duration(centis)*10*time.Millisecond, true
}

func decodeASSText(raw string) string {
	decoded := strings.ReplaceAll(raw, `\N`, "\n")
	decoded = strings.ReplaceAll(decoded, `\n`, "\n")
	decoded = strings.ReplaceAll(decoded, `\h`, " ")
	return decoded
}
