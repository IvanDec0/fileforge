package subtitles

import (
	"strings"
	"testing"
	"time"
)

func TestParseVTTRoundTrip(t *testing.T) {
	input := "WEBVTT - Demo\n\nNOTE this is a comment\nignored\n\nSTYLE\n::cue { color: red }\n\nintro\n00:00.500 --> 00:02.250 align:start position:10%\n<i>Hi &amp; bye</i>\n\n00:00:03.000 --> 00:00:04.000\nSecond\n"
	doc, warnings, err := ParseVTT([]byte(input), DefaultParseOptions())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if doc.SourceFormat != VTTFormat {
		t.Fatalf("source = %q", doc.SourceFormat)
	}
	if len(doc.Cues) != 2 {
		t.Fatalf("cues = %#v", doc.Cues)
	}
	texts := warningMessages(warnings)
	if !strings.Contains(texts, "NOTE") || !strings.Contains(texts, "STYLE") {
		t.Fatalf("warnings = %v", warnings)
	}
	want := []Cue{
		{
			Start:      500 * time.Millisecond,
			End:        2250 * time.Millisecond,
			Text:       "<i>Hi &amp; bye</i>",
			Identifier: "intro",
			Settings:   "align:start position:10%",
		},
		{
			Start: 3 * time.Second,
			End:   4 * time.Second,
			Text:  "Second",
		},
	}
	if !reflectEqualCues(doc.Cues, want) {
		t.Fatalf("cues = %#v, want %#v", doc.Cues, want)
	}

	serialized, writeWarnings, err := WriteVTT(doc, DefaultWriteOptions())
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if len(writeWarnings) != 0 {
		t.Fatalf("write warnings = %v", writeWarnings)
	}
	wantVTT := "WEBVTT\n\nintro\n00:00:00.500 --> 00:00:02.250 align:start position:10%\n<i>Hi &amp; bye</i>\n\n00:00:03.000 --> 00:00:04.000\nSecond\n"
	if string(serialized) != wantVTT {
		t.Fatalf("serialized = %q, want %q", serialized, wantVTT)
	}
	reparsed, _, err := ParseVTT(serialized, DefaultParseOptions())
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if !reflectEqualCues(reparsed.Cues, want) {
		t.Fatalf("reparsed = %#v", reparsed.Cues)
	}
}

func TestParseVTTRequiresHeaderAndWarnsMalformed(t *testing.T) {
	if _, _, err := ParseVTT([]byte("00:00.000 --> 00:01.000\nhi\n"), DefaultParseOptions()); err == nil {
		t.Fatal("expected missing header error")
	} else {
		mustErrorCode(t, err, ErrorCodeParseFailed)
	}

	input := "WEBVTT\n\n00:00.000 --> bad\nx\n\n00:05.000 --> 00:04.000\nreversed\n\ncue\n\n00:06.000 --> 00:07.000\nkept\n"
	doc, warnings, err := ParseVTT([]byte(input), DefaultParseOptions())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(doc.Cues) != 1 || doc.Cues[0].Text != "kept" {
		t.Fatalf("cues = %#v", doc.Cues)
	}
	seen := map[string]bool{}
	for _, warning := range warnings {
		seen[warning.Code] = true
	}
	for _, code := range []string{WarningMalformedTiming, WarningInvalidRange, WarningMalformedBlock} {
		if !seen[code] {
			t.Errorf("missing warning %q in %v", code, warnings)
		}
	}
}

func TestParseVTTEmptyDocumentAndWriter(t *testing.T) {
	doc, warnings, err := ParseVTT([]byte("WEBVTT\n"), DefaultParseOptions())
	if err != nil || len(doc.Cues) != 0 || len(warnings) != 0 {
		t.Fatalf("parse empty: doc=%+v warnings=%v err=%v", doc, warnings, err)
	}
	serialized, _, err := WriteVTT(doc, DefaultWriteOptions())
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if string(serialized) != "WEBVTT\n" {
		t.Fatalf("empty vtt = %q", serialized)
	}
}

func TestParseVTTCaps(t *testing.T) {
	opts := DefaultParseOptions()
	opts.MaxCues = 1
	input := "WEBVTT\n\n00:00.000 --> 00:01.000\na\n\n00:02.000 --> 00:03.000\nb\n"
	if _, _, err := ParseVTT([]byte(input), opts); err == nil {
		t.Fatal("expected cue cap")
	} else {
		mustErrorCode(t, err, ErrorCodeTooManyCues)
	}
	opts = DefaultParseOptions()
	opts.MaxTextBytes = 2
	if _, _, err := ParseVTT([]byte("WEBVTT\n\n00:00.000 --> 00:01.000\nlong\n"), opts); err == nil {
		t.Fatal("expected text cap")
	} else {
		mustErrorCode(t, err, ErrorCodeTextTooLong)
	}
}
