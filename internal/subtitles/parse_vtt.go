package subtitles

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ParseVTT parses WebVTT text. It requires a WEBVTT header, accepts HH:MM:SS.mmm
// and MM:SS.mmm timestamps, preserves cue identifiers, settings and raw cue
// markup, and ignores NOTE, STYLE and REGION blocks with warnings.
func ParseVTT(data []byte, opts ParseOptions) (*Document, []Warning, error) {
	prepared, err := prepareInput(data, opts)
	if err != nil {
		return nil, nil, err
	}

	lines := prepared.lines
	headerIndex := 0
	for headerIndex < len(lines) && strings.TrimSpace(lines[headerIndex]) == "" {
		headerIndex++
	}
	if headerIndex >= len(lines) || !vttHeaderLine(lines[headerIndex]) {
		return nil, nil, newError(ErrorCodeParseFailed, "WebVTT header is missing", headerIndex+1, nil)
	}

	doc := &Document{SourceFormat: VTTFormat}
	warnings := make([]Warning, 0)

	for index := headerIndex + 1; index < len(lines); {
		for index < len(lines) && strings.TrimSpace(lines[index]) == "" {
			index++
		}
		if index >= len(lines) {
			break
		}
		startIndex := index
		for index < len(lines) && strings.TrimSpace(lines[index]) != "" {
			index++
		}
		block := lines[startIndex:index]
		startLine := startIndex + 1
		if len(block) == 0 {
			continue
		}

		firstTrimmed := strings.TrimSpace(block[0])
		if isVTTKeyword(firstTrimmed, "NOTE") {
			warnings = append(warnings, Warning{
				Code:    WarningNoteIgnored,
				Line:    startLine,
				Message: "ignored WebVTT NOTE block",
			})
			continue
		}
		if isVTTKeyword(firstTrimmed, "STYLE") || isVTTKeyword(firstTrimmed, "REGION") {
			warnings = append(warnings, Warning{
				Code:    WarningIgnoredBlock,
				Line:    startLine,
				Message: fmt.Sprintf("ignored WebVTT %s block", strings.Fields(firstTrimmed)[0]),
			})
			continue
		}

		timingOffset := 0
		identifier := ""
		if !strings.Contains(block[0], "-->") {
			identifier = firstTrimmed
			timingOffset = 1
			if len(block) < 2 {
				warnings = append(warnings, Warning{
					Code:    WarningMalformedBlock,
					Line:    startLine,
					Message: "skipped WebVTT cue block without a timing line",
				})
				continue
			}
		}

		timingLine := startLine + timingOffset
		start, end, settings, ok := parseVTTTiming(block[timingOffset])
		if !ok {
			warnings = append(warnings, Warning{
				Code:    WarningMalformedTiming,
				Line:    timingLine,
				Message: "skipped cue with a malformed WebVTT timing line",
			})
			continue
		}
		if end <= start {
			warnings = append(warnings, Warning{
				Code:    WarningInvalidRange,
				Line:    timingLine,
				Message: fmt.Sprintf("skipped cue with invalid range %s --> %s", FormatVTT(start), FormatVTT(end)),
			})
			continue
		}

		text := cueText(block[timingOffset+1:])
		if textErr := prepared.checkText(text, timingLine); textErr != nil {
			return nil, warnings, textErr
		}
		if countErr := prepared.checkCueCount(len(doc.Cues), timingLine); countErr != nil {
			return nil, warnings, countErr
		}
		doc.Cues = append(doc.Cues, Cue{
			Start:      start,
			End:        end,
			Text:       text,
			Identifier: identifier,
			Settings:   settings,
		})
	}

	return doc, warnings, nil
}

func vttHeaderLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if len(trimmed) < 6 || !strings.EqualFold(trimmed[:6], "WEBVTT") {
		return false
	}
	if len(trimmed) == 6 {
		return true
	}
	switch trimmed[6] {
	case ' ', '\t':
		return true
	default:
		return false
	}
}

func isVTTKeyword(line, keyword string) bool {
	if len(line) < len(keyword) || !strings.EqualFold(line[:len(keyword)], keyword) {
		return false
	}
	if len(line) == len(keyword) {
		return true
	}
	return line[len(keyword)] == ' ' || line[len(keyword)] == '\t'
}

func parseVTTTiming(line string) (time.Duration, time.Duration, string, bool) {
	arrow := strings.Index(line, "-->")
	if arrow < 0 {
		return 0, 0, "", false
	}
	startRaw := strings.TrimSpace(line[:arrow])
	rest := strings.TrimSpace(line[arrow+3:])
	if rest == "" {
		return 0, 0, "", false
	}
	endRaw := rest
	settings := ""
	if space := strings.IndexAny(rest, " \t"); space >= 0 {
		endRaw = strings.TrimSpace(rest[:space])
		settings = strings.TrimSpace(rest[space+1:])
	}
	start, ok := parseVTTTimestamp(startRaw)
	if !ok {
		return 0, 0, "", false
	}
	end, ok := parseVTTTimestamp(endRaw)
	if !ok {
		return 0, 0, "", false
	}
	return start, end, settings, true
}

func parseVTTTimestamp(raw string) (time.Duration, bool) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return 0, false
	}
	parts := strings.Split(value, ":")
	if len(parts) != 2 && len(parts) != 3 {
		return 0, false
	}
	secondsPart := parts[len(parts)-1]
	dot := strings.Index(secondsPart, ".")
	if dot < 0 {
		return 0, false
	}
	secondsRaw := secondsPart[:dot]
	fractionRaw := secondsPart[dot+1:]
	if secondsRaw == "" || !isDigits(secondsRaw) {
		return 0, false
	}
	seconds, err := strconv.Atoi(secondsRaw)
	if err != nil || seconds >= 60 {
		return 0, false
	}
	millis, ok := fractionToMillis(fractionRaw)
	if !ok {
		return 0, false
	}

	minutes := 0
	hours := 0
	if len(parts) == 3 {
		if !isDigits(parts[0]) || !isDigits(parts[1]) {
			return 0, false
		}
		hours, err = strconv.Atoi(parts[0])
		if err != nil {
			return 0, false
		}
		minutes, err = strconv.Atoi(parts[1])
		if err != nil || minutes >= 60 {
			return 0, false
		}
	} else {
		if !isDigits(parts[0]) {
			return 0, false
		}
		minutes, err = strconv.Atoi(parts[0])
		if err != nil || minutes >= 60 {
			return 0, false
		}
	}

	return time.Duration(hours)*time.Hour +
		time.Duration(minutes)*time.Minute +
		time.Duration(seconds)*time.Second +
		time.Duration(millis)*time.Millisecond, true
}
