package subtitles

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Convert returns a copy of doc transformed for target. It reports explicit
// warnings for lossy formatting/metadata changes instead of pretending the
// conversion is lossless. Same-format conversion only validates and copies.
func Convert(doc *Document, target Format) (*Document, []Warning, error) {
	if err := Validate(doc); err != nil {
		return nil, nil, err
	}
	if _, ok := ParseFormat(string(target)); !ok {
		return nil, nil, newError(ErrorCodeInvalidFormat, "unsupported subtitle format", 0, nil)
	}

	result := doc.Clone()
	result.SourceFormat = target
	source := doc.SourceFormat
	if source == "" || source == target {
		return result, nil, nil
	}

	warnings := make([]Warning, 0)
	switch target {
	case ASSFormat:
		metadataDropped := 0
		markupKept := false
		for index := range result.Cues {
			cue := &result.Cues[index]
			if cue.Identifier != "" || cue.Settings != "" {
				metadataDropped++
				cue.Identifier = ""
				cue.Settings = ""
			}
			if hasStyleMarkup(cue.Text) {
				markupKept = true
			}
		}
		if metadataDropped > 0 {
			warnings = append(warnings, Warning{
				Code:    WarningMetadataDropped,
				Message: fmt.Sprintf("WebVTT cue identifiers and settings were dropped for %d cue(s)", metadataDropped),
			})
		}
		if markupKept {
			warnings = append(warnings, Warning{
				Code:    WarningFormattingKept,
				Message: "SRT/WebVTT styling tags were kept as plain text; ASS override tags were not generated",
			})
		}
		truncated := countTruncatedCues(result.Cues, 10*time.Millisecond)
		if truncated > 0 {
			warnings = append(warnings, Warning{
				Code:    WarningPrecisionLost,
				Message: fmt.Sprintf("ASS timestamps use centiseconds; %d cue(s) will be truncated to 10 ms precision", truncated),
			})
		}

	case SRTFormat, VTTFormat:
		if source == ASSFormat {
			stripped := 0
			metadataDropped := 0
			for index := range result.Cues {
				cue := &result.Cues[index]
				cleaned, removed := stripOverrideTags(cue.Text)
				if removed {
					stripped++
					cue.Text = cleaned
				}
				if cue.Layer != 0 || cue.Actor != "" || (cue.Style != "" && !strings.EqualFold(cue.Style, "Default")) {
					metadataDropped++
				}
				cue.Layer = 0
				cue.Actor = ""
				cue.Style = ""
			}
			if stripped > 0 {
				warnings = append(warnings, Warning{
					Code:    WarningFormattingStripped,
					Message: fmt.Sprintf("ASS override tags were removed for %s output (%d cue(s))", strings.ToUpper(string(target)), stripped),
				})
			}
			if metadataDropped > 0 {
				warnings = append(warnings, Warning{
					Code:    WarningMetadataDropped,
					Message: fmt.Sprintf("ASS style, layer and actor fields were dropped for %s output (%d cue(s))", strings.ToUpper(string(target)), metadataDropped),
				})
			}
		}
		if source == VTTFormat && target == SRTFormat {
			metadataDropped := 0
			markupKept := false
			for index := range result.Cues {
				cue := &result.Cues[index]
				if cue.Identifier != "" || cue.Settings != "" {
					metadataDropped++
					cue.Identifier = ""
					cue.Settings = ""
				}
				if hasStyleMarkup(cue.Text) {
					markupKept = true
				}
			}
			if metadataDropped > 0 {
				warnings = append(warnings, Warning{
					Code:    WarningMetadataDropped,
					Message: fmt.Sprintf("WebVTT cue identifiers and settings were dropped for SRT output (%d cue(s))", metadataDropped),
				})
			}
			if markupKept {
				warnings = append(warnings, Warning{
					Code:    WarningFormattingKept,
					Message: "WebVTT styling tags were kept as plain text in SRT output",
				})
			}
		}
		if source == SRTFormat && target == VTTFormat {
			markupKept := false
			for _, cue := range result.Cues {
				if hasStyleMarkup(cue.Text) {
					markupKept = true
					break
				}
			}
			if markupKept {
				warnings = append(warnings, Warning{
					Code:    WarningFormattingKept,
					Message: "SRT styling tags were kept as plain text in WebVTT output",
				})
			}
		}
	}

	return result, warnings, nil
}

func countTruncatedCues(cues []Cue, unit time.Duration) int {
	count := 0
	for _, cue := range cues {
		if cue.Start%unit != 0 || cue.End%unit != 0 {
			count++
		}
	}
	return count
}

// hasStyleMarkup reports whether text contains tag-like markup such as
// <i>, <b>, </font> or <v Speaker>.
func hasStyleMarkup(text string) bool {
	for index := 0; index < len(text); index++ {
		if text[index] != '<' {
			continue
		}
		closeIndex := strings.IndexByte(text[index+1:], '>')
		if closeIndex < 0 {
			continue
		}
		content := text[index+1 : index+1+closeIndex]
		if strings.ContainsAny(content, "\n\r") {
			continue
		}
		trimmed := strings.TrimSpace(content)
		if trimmed == "" {
			continue
		}
		first := trimmed[0]
		if (first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || first == '/' {
			return true
		}
	}
	return false
}

// stripOverrideTags removes non-nested {...} ASS override blocks. Literal
// braces without a closing brace are preserved.
func stripOverrideTags(text string) (string, bool) {
	var builder strings.Builder
	builder.Grow(len(text))
	removed := false
	for index := 0; index < len(text); index++ {
		if text[index] == '{' {
			closeOffset := strings.IndexByte(text[index+1:], '}')
			if closeOffset >= 0 {
				removed = true
				index += closeOffset + 1
				continue
			}
		}
		builder.WriteByte(text[index])
	}
	if !removed {
		return text, false
	}
	return builder.String(), true
}

// Retime transforms every timestamp with t' = t*scale + offset, preserving
// the scaled duration between Start and End. Scale is bounded to [0.1, 10] and
// offset to ±1 hour. A resulting negative timestamp is rejected with a typed
// error instead of being clamped.
func Retime(doc *Document, offset time.Duration, scale float64) (*Document, []Warning, error) {
	if err := Validate(doc); err != nil {
		return nil, nil, err
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale < MinScaleFactor || scale > MaxScaleFactor {
		return nil, nil, newError(ErrorCodeRetimeInvalid, fmt.Sprintf("scale must be between %g and %g", MinScaleFactor, MaxScaleFactor), 0, nil)
	}
	if offset < -MaxOffset || offset > MaxOffset {
		return nil, nil, newError(ErrorCodeRetimeInvalid, fmt.Sprintf("offset must be between -%s and %s", MaxOffset, MaxOffset), 0, nil)
	}

	result := doc.Clone()
	const maxDuration = time.Duration(math.MaxInt64)
	for index := range result.Cues {
		cue := &result.Cues[index]
		newStart, ok := transformTimestamp(cue.Start, offset, scale)
		if !ok {
			return nil, nil, newError(ErrorCodeRetimeInvalid, fmt.Sprintf("cue %d timestamp overflowed", index+1), 0, nil)
		}
		newEnd, ok := transformTimestamp(cue.End, offset, scale)
		if !ok {
			return nil, nil, newError(ErrorCodeRetimeInvalid, fmt.Sprintf("cue %d timestamp overflowed", index+1), 0, nil)
		}
		if newStart < 0 || newEnd < 0 {
			return nil, nil, newError(ErrorCodeRetimeNegative, fmt.Sprintf("cue %d would start at a negative timestamp", index+1), 0, nil)
		}
		if newStart > maxDuration || newEnd > maxDuration {
			return nil, nil, newError(ErrorCodeRetimeInvalid, fmt.Sprintf("cue %d timestamp overflowed", index+1), 0, nil)
		}
		if newEnd <= newStart {
			return nil, nil, newError(ErrorCodeInvalidCue, fmt.Sprintf("cue %d would end at or before it starts after retiming", index+1), 0, nil)
		}
		cue.Start = newStart
		cue.End = newEnd
	}

	warnings := []Warning{{
		Code:    WarningRetimed,
		Message: fmt.Sprintf("Retimed %d cue(s) with offset %s and scale %g.", len(result.Cues), offset.String(), scale),
	}}
	return result, warnings, nil
}

func transformTimestamp(value time.Duration, offset time.Duration, scale float64) (time.Duration, bool) {
	transformed := math.Round(float64(value)*scale + float64(offset))
	if math.IsNaN(transformed) || math.IsInf(transformed, 0) || transformed < float64(math.MinInt64) || transformed > float64(math.MaxInt64) {
		return 0, false
	}
	return time.Duration(int64(transformed)), true
}

// FixOptions selects the repairs Fix applies. Ordering is always fixed;
// overlaps and empty cues are optional.
type FixOptions struct {
	FixOverlaps bool
	DropEmpty   bool
}

// FixReport describes every change Fix made. Changed is false for a clean
// document, which makes the operation a deterministic no-op.
type FixReport struct {
	OriginalCues   int  `json:"originalCues"`
	ResultCues     int  `json:"resultCues"`
	OrderFixed     bool `json:"orderFixed"`
	OverlapsFixed  int  `json:"overlapsFixed"`
	EmptyDropped   int  `json:"emptyDropped"`
	InvalidDropped int  `json:"invalidDropped"`
	Changed        bool `json:"changed"`
}

// Fix returns a cleaned copy of doc: invalid cues (negative or End <= Start)
// are dropped, empty-text cues are dropped when DropEmpty is set, cues are
// sorted by Start (stable), and when FixOverlaps is set each overlap is
// resolved by shortening the earlier cue's End to the next cue's Start; a cue
// left with End <= Start is dropped. The report describes the changes.
func Fix(doc *Document, opts FixOptions) (*Document, FixReport, error) {
	if doc == nil {
		return nil, FixReport{}, newError(ErrorCodeInvalidCue, "subtitle document is nil", 0, nil)
	}
	report := FixReport{OriginalCues: len(doc.Cues)}
	kept := make([]Cue, 0, len(doc.Cues))
	for _, cue := range doc.Cues {
		if cue.Start < 0 || cue.End <= cue.Start {
			report.InvalidDropped++
			continue
		}
		if opts.DropEmpty && strings.TrimSpace(cue.Text) == "" {
			report.EmptyDropped++
			continue
		}
		kept = append(kept, cue)
	}

	for index := 1; index < len(kept); index++ {
		if kept[index].Start < kept[index-1].Start {
			report.OrderFixed = true
			break
		}
	}
	sort.SliceStable(kept, func(left, right int) bool {
		return kept[left].Start < kept[right].Start
	})

	if opts.FixOverlaps {
		resolved := make([]Cue, 0, len(kept))
		for _, cue := range kept {
			if len(resolved) > 0 {
				previous := &resolved[len(resolved)-1]
				if previous.End > cue.Start {
					previous.End = cue.Start
					report.OverlapsFixed++
					if previous.End <= previous.Start {
						resolved = resolved[:len(resolved)-1]
						report.InvalidDropped++
					}
				}
			}
			resolved = append(resolved, cue)
		}
		kept = resolved
	}

	result := &Document{SourceFormat: doc.SourceFormat, Cues: kept}
	if result.Cues == nil {
		result.Cues = []Cue{}
	}
	report.ResultCues = len(result.Cues)
	report.Changed = report.OrderFixed || report.OverlapsFixed > 0 || report.EmptyDropped > 0 || report.InvalidDropped > 0
	return result, report, nil
}
