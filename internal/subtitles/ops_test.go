package subtitles

import (
	"math"
	"strings"
	"testing"
	"time"
)

func cueAt(start, end time.Duration, text string) Cue {
	return Cue{Start: start, End: end, Text: text}
}

func TestConvertWarningsAndTransforms(t *testing.T) {
	t.Run("SRT to VTT has no warnings", func(t *testing.T) {
		doc := &Document{SourceFormat: SRTFormat, Cues: []Cue{cueAt(time.Second, 2*time.Second, "Hello")}}
		converted, warnings, err := Convert(doc, VTTFormat)
		if err != nil {
			t.Fatalf("convert: %v", err)
		}
		if len(warnings) != 0 {
			t.Fatalf("warnings = %v", warnings)
		}
		if converted.SourceFormat != VTTFormat || converted.Cues[0].Text != "Hello" {
			t.Fatalf("converted = %#v", converted)
		}
		if doc.Cues[0].Text != "Hello" {
			t.Fatal("convert must not mutate input")
		}
	})

	t.Run("VTT metadata and markup to SRT warns", func(t *testing.T) {
		doc := &Document{SourceFormat: VTTFormat, Cues: []Cue{{
			Start:      time.Second,
			End:        2 * time.Second,
			Text:       "<i>Hi</i>",
			Identifier: "cue-1",
			Settings:   "align:start",
		}}}
		converted, warnings, err := Convert(doc, SRTFormat)
		if err != nil {
			t.Fatalf("convert: %v", err)
		}
		joined := warningMessages(warnings)
		if !strings.Contains(joined, "identifiers") || !strings.Contains(joined, "styling tags") {
			t.Fatalf("warnings = %v", warnings)
		}
		if converted.Cues[0].Identifier != "" || converted.Cues[0].Settings != "" {
			t.Fatalf("metadata was not cleared: %#v", converted.Cues[0])
		}
		if converted.Cues[0].Text != "<i>Hi</i>" {
			t.Fatalf("text = %q, tags should be kept raw", converted.Cues[0].Text)
		}
	})

	t.Run("ASS formatting to SRT is stripped with warnings", func(t *testing.T) {
		doc := &Document{SourceFormat: ASSFormat, Cues: []Cue{{
			Start: time.Second,
			End:   2 * time.Second,
			Text:  "{\\i1}Hi{\\i0} there",
			Style: "Fancy",
			Actor: "Narrator",
			Layer: 2,
		}}}
		converted, warnings, err := Convert(doc, VTTFormat)
		if err != nil {
			t.Fatalf("convert: %v", err)
		}
		joined := warningMessages(warnings)
		if !strings.Contains(joined, "override tags") || !strings.Contains(joined, "style, layer and actor") {
			t.Fatalf("warnings = %v", warnings)
		}
		cue := converted.Cues[0]
		if cue.Text != "Hi there" || cue.Style != "" || cue.Actor != "" || cue.Layer != 0 {
			t.Fatalf("converted cue = %#v", cue)
		}
	})

	t.Run("markup into ASS is kept and precision loss warned", func(t *testing.T) {
		doc := &Document{SourceFormat: SRTFormat, Cues: []Cue{{
			Start: 1001 * time.Millisecond,
			End:   2002 * time.Millisecond,
			Text:  "<b>Hi</b>",
		}}}
		converted, warnings, err := Convert(doc, ASSFormat)
		if err != nil {
			t.Fatalf("convert: %v", err)
		}
		joined := warningMessages(warnings)
		if !strings.Contains(joined, "styling tags") || !strings.Contains(joined, "centiseconds") {
			t.Fatalf("warnings = %v", warnings)
		}
		if converted.Cues[0].Text != "<b>Hi</b>" {
			t.Fatalf("text = %q", converted.Cues[0].Text)
		}
	})

	t.Run("same format is a clean copy", func(t *testing.T) {
		doc := &Document{SourceFormat: VTTFormat, Cues: []Cue{{Start: time.Second, End: 2 * time.Second, Text: "x", Identifier: "id"}}}
		converted, warnings, err := Convert(doc, VTTFormat)
		if err != nil || len(warnings) != 0 {
			t.Fatalf("convert: err=%v warnings=%v", err, warnings)
		}
		if converted == doc {
			t.Fatal("expected a copy")
		}
		if !reflectEqualCues(converted.Cues, doc.Cues) {
			t.Fatalf("cues changed: %#v", converted.Cues)
		}
	})

	t.Run("invalid target format", func(t *testing.T) {
		if _, _, err := Convert(&Document{}, Format("txt")); err == nil {
			t.Fatal("expected format error")
		} else {
			mustErrorCode(t, err, ErrorCodeInvalidFormat)
		}
	})
}

func TestRetimeMathAndBounds(t *testing.T) {
	doc := &Document{SourceFormat: SRTFormat, Cues: []Cue{
		cueAt(0, 2*time.Second, "one"),
		cueAt(2*time.Second, 4*time.Second, "two"),
	}}
	retimed, warnings, err := Retime(doc, 1500*time.Millisecond, 1.25)
	if err != nil {
		t.Fatalf("retime: %v", err)
	}
	if got := retimed.Cues[0]; got.Start != 1500*time.Millisecond || got.End != 4*time.Second {
		t.Fatalf("cue 0 = %v..%v", got.Start, got.End)
	}
	if got := retimed.Cues[1]; got.Start != 4*time.Second || got.End != 6500*time.Millisecond {
		t.Fatalf("cue 1 = %v..%v", got.Start, got.End)
	}
	if len(warnings) != 1 || warnings[0].Code != WarningRetimed {
		t.Fatalf("warnings = %v", warnings)
	}
	if doc.Cues[0].Start != 0 {
		t.Fatal("retime must not mutate input")
	}

	scaled, _, err := Retime(&Document{SourceFormat: SRTFormat, Cues: []Cue{cueAt(time.Second, 3*time.Second, "x")}}, 500*time.Millisecond, 2)
	if err != nil {
		t.Fatalf("scale retime: %v", err)
	}
	if scaled.Cues[0].Start != 2500*time.Millisecond || scaled.Cues[0].End != 6500*time.Millisecond {
		t.Fatalf("scaled = %v..%v", scaled.Cues[0].Start, scaled.Cues[0].End)
	}

	negativeDoc := &Document{SourceFormat: SRTFormat, Cues: []Cue{cueAt(0, time.Second, "x")}}
	if _, _, err := Retime(negativeDoc, -time.Second, 1); err == nil {
		t.Fatal("expected negative timestamp error")
	} else {
		mustErrorCode(t, err, ErrorCodeRetimeNegative)
	}

	validDoc := &Document{SourceFormat: SRTFormat, Cues: []Cue{cueAt(2*time.Second, 3*time.Second, "x")}}
	if _, _, err := Retime(validDoc, -time.Second, 1); err != nil {
		t.Fatalf("non-negative offset should pass: %v", err)
	}

	invalidCases := []struct {
		name   string
		offset time.Duration
		scale  float64
	}{
		{name: "scale low", scale: 0.05},
		{name: "scale high", scale: 10.5},
		{name: "scale nan", scale: math.NaN()},
		{name: "scale inf", scale: math.Inf(1)},
		{name: "offset high", offset: 2 * time.Hour, scale: 1},
		{name: "offset low", offset: -2 * time.Hour, scale: 1},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := Retime(validDoc, tc.offset, tc.scale); err == nil {
				t.Fatal("expected invalid retime error")
			} else {
				mustErrorCode(t, err, ErrorCodeRetimeInvalid)
			}
		})
	}
}

func TestFixCleanDocumentIsNoOp(t *testing.T) {
	doc := &Document{SourceFormat: SRTFormat, Cues: []Cue{
		cueAt(time.Second, 2*time.Second, "a"),
		cueAt(2*time.Second, 3*time.Second, "b"),
	}}
	fixed, report, err := Fix(doc, FixOptions{FixOverlaps: true, DropEmpty: true})
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	if report.Changed || report.OrderFixed || report.OverlapsFixed != 0 || report.EmptyDropped != 0 || report.InvalidDropped != 0 {
		t.Fatalf("report = %+v", report)
	}
	if report.OriginalCues != 2 || report.ResultCues != 2 {
		t.Fatalf("report counts = %+v", report)
	}
	if !reflectEqualCues(fixed.Cues, doc.Cues) {
		t.Fatalf("fixed changed clean cues: %#v", fixed.Cues)
	}
}

func TestFixSortsOverlapsEmptiesAndInvalid(t *testing.T) {
	doc := &Document{SourceFormat: SRTFormat, Cues: []Cue{
		cueAt(5*time.Second, 8*time.Second, "late"),
		cueAt(0, 5*time.Second, "early"),
		cueAt(3*time.Second, 4*time.Second, "middle"),
		cueAt(8*time.Second, 9*time.Second, "   "),
		cueAt(9*time.Second, 9*time.Second, "bad range"),
		cueAt(-time.Second, time.Second, "negative"),
	}}
	fixed, report, err := Fix(doc, FixOptions{FixOverlaps: true, DropEmpty: true})
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	if !report.Changed || !report.OrderFixed {
		t.Fatalf("report = %+v", report)
	}
	if report.InvalidDropped != 2 || report.EmptyDropped != 1 {
		t.Fatalf("drop counts = %+v", report)
	}
	if report.OriginalCues != 6 || report.ResultCues != 3 {
		t.Fatalf("counts = %+v", report)
	}
	want := []Cue{
		cueAt(0, 3*time.Second, "early"),
		cueAt(3*time.Second, 4*time.Second, "middle"),
		cueAt(5*time.Second, 8*time.Second, "late"),
	}
	if !reflectEqualCues(fixed.Cues, want) {
		t.Fatalf("fixed = %#v, want %#v", fixed.Cues, want)
	}
	if report.OverlapsFixed != 1 {
		t.Fatalf("overlaps fixed = %d, want 1", report.OverlapsFixed)
	}
}

func TestFixDropsCueTrimmedToZero(t *testing.T) {
	doc := &Document{SourceFormat: SRTFormat, Cues: []Cue{
		cueAt(time.Second, 3*time.Second, "first"),
		cueAt(time.Second, 2*time.Second, "second"),
	}}
	fixed, report, err := Fix(doc, FixOptions{FixOverlaps: true, DropEmpty: true})
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	if report.OverlapsFixed != 1 || report.InvalidDropped != 1 {
		t.Fatalf("report = %+v", report)
	}
	if len(fixed.Cues) != 1 || fixed.Cues[0].Text != "second" || fixed.Cues[0].Start != time.Second || fixed.Cues[0].End != 2*time.Second {
		t.Fatalf("fixed = %#v", fixed.Cues)
	}
}

func TestFixOptionsRespectToggles(t *testing.T) {
	doc := &Document{SourceFormat: SRTFormat, Cues: []Cue{
		cueAt(0, 5*time.Second, "a"),
		cueAt(2*time.Second, 4*time.Second, "b"),
		cueAt(5*time.Second, 6*time.Second, ""),
	}}

	onlyEmpty, report, err := Fix(doc, FixOptions{FixOverlaps: false, DropEmpty: true})
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	if report.EmptyDropped != 1 || report.OverlapsFixed != 0 || len(onlyEmpty.Cues) != 2 {
		t.Fatalf("onlyEmpty report=%+v cues=%#v", report, onlyEmpty.Cues)
	}
	if onlyEmpty.Cues[0].End != 5*time.Second {
		t.Fatalf("overlap should remain untouched: %#v", onlyEmpty.Cues)
	}

	onlyOverlaps, report, err := Fix(doc, FixOptions{FixOverlaps: true, DropEmpty: false})
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	if report.EmptyDropped != 0 || report.OverlapsFixed != 1 {
		t.Fatalf("onlyOverlaps report = %+v", report)
	}
	if len(onlyOverlaps.Cues) != 3 {
		t.Fatalf("empty cue should stay: %#v", onlyOverlaps.Cues)
	}
	if onlyOverlaps.Cues[0].End != 2*time.Second || onlyOverlaps.Cues[1].End != 4*time.Second {
		t.Fatalf("overlaps not resolved correctly: %#v", onlyOverlaps.Cues)
	}
}
