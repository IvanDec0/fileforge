package subtitles

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var srtCueTimingPattern = regexp.MustCompile(`^\s*(\d{1,4}):(\d{1,2}):(\d{1,2})[,.](\d{1,3})\s*-->\s*(\d{1,4}):(\d{1,2}):(\d{1,2})[,.](\d{1,3})(?:\s+.*)?\s*$`)

// ParseSRT parses SubRip text. Index lines are optional; malformed index,
// timing and block lines are skipped with per-cue warnings. CRLF, LF and a
// UTF-8 BOM are accepted.
func ParseSRT(data []byte, opts ParseOptions) (*Document, []Warning, error) {
	prepared, err := prepareInput(data, opts)
	if err != nil {
		return nil, nil, err
	}

	doc := &Document{SourceFormat: SRTFormat}
	warnings := make([]Warning, 0)
	lines := prepared.lines

	for index := 0; index < len(lines); {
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

		timingOffset := -1
		for offset, line := range block {
			if strings.Contains(line, "-->") {
				timingOffset = offset
				break
			}
		}
		if timingOffset < 0 {
			warnings = append(warnings, Warning{
				Code:    WarningMalformedBlock,
				Line:    startLine,
				Message: "skipped block without a timing line",
			})
			continue
		}

		prefix := block[:timingOffset]
		if len(prefix) == 0 {
			warnings = append(warnings, Warning{
				Code:    WarningMissingIndex,
				Line:    startLine,
				Message: "cue has no index line; renumbered on write",
			})
		} else if len(prefix) > 1 || !isDigits(strings.TrimSpace(prefix[0])) {
			warnings = append(warnings, Warning{
				Code:    WarningMalformedIndex,
				Line:    startLine,
				Message: "ignored malformed cue index line",
			})
		}

		timingLine := startLine + timingOffset
		start, end, ok := parseSRTTiming(block[timingOffset])
		if !ok {
			warnings = append(warnings, Warning{
				Code:    WarningMalformedTiming,
				Line:    timingLine,
				Message: "skipped cue with a malformed timing line",
			})
			continue
		}
		if end <= start {
			warnings = append(warnings, Warning{
				Code:    WarningInvalidRange,
				Line:    timingLine,
				Message: fmt.Sprintf("skipped cue with invalid range %s --> %s", FormatSRT(start), FormatSRT(end)),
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
		doc.Cues = append(doc.Cues, Cue{Start: start, End: end, Text: text})
	}

	return doc, warnings, nil
}

func parseSRTTiming(line string) (time.Duration, time.Duration, bool) {
	matches := srtCueTimingPattern.FindStringSubmatch(line)
	if len(matches) != 9 {
		return 0, 0, false
	}
	start, ok := srtPartsToDuration(matches[1], matches[2], matches[3], matches[4])
	if !ok {
		return 0, 0, false
	}
	end, ok := srtPartsToDuration(matches[5], matches[6], matches[7], matches[8])
	if !ok {
		return 0, 0, false
	}
	return start, end, true
}

func srtPartsToDuration(hoursRaw, minutesRaw, secondsRaw, fractionRaw string) (time.Duration, bool) {
	hours, err := strconv.Atoi(hoursRaw)
	if err != nil {
		return 0, false
	}
	minutes, err := strconv.Atoi(minutesRaw)
	if err != nil || minutes >= 60 {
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
	return time.Duration(hours)*time.Hour +
		time.Duration(minutes)*time.Minute +
		time.Duration(seconds)*time.Second +
		time.Duration(millis)*time.Millisecond, true
}
