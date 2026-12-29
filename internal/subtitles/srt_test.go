package subtitles

import (
	"strings"
	"testing"
	"time"
)

func TestParseSRTRoundTripAndTolerance(t *testing.T) {
	input := "\xEF\xBB\xBF1\r\n00:00:01,000 --> 00:00:03,500\r\nHello\r\nworld\r\n\r\n2\r\n00:00:04,000 --> 00:00:05,000\r\nBye\r\n"
	doc, warnings, err := ParseSRT([]byte(input), DefaultParseOptions())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	want := []Cue{
		{Start: time.Second, End: 3500 * time.Millisecond, Text: "Hello\nworld"},
		{Start: 4 * time.Second, End: 5 * time.Second, Text: "Bye"},
	}
	if !reflectEqualCues(doc.Cues, want) {
		t.Fatalf("cues = %#v, want %#v", doc.Cues, want)
	}
	if doc.SourceFormat != SRTFormat {
		t.Fatalf("source format = %q", doc.SourceFormat)
	}

	serialized, writeWarnings, err := WriteSRT(doc, DefaultWriteOptions())
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if len(writeWarnings) != 0 {
		t.Fatalf("write warnings = %v", writeWarnings)
	}
	wantSRT := "1\n00:00:01,000 --> 00:00:03,500\nHello\nworld\n\n2\n00:00:04,000 --> 00:00:05,000\nBye\n"
	if string(serialized) != wantSRT {
		t.Fatalf("serialized = %q, want %q", serialized, wantSRT)
	}

	reparsed, warnings, err := ParseSRT(serialized, DefaultParseOptions())
	if err != nil || len(warnings) != 0 {
		t.Fatalf("reparse: err=%v warnings=%v", err, warnings)
	}
	if !reflectEqualCues(reparsed.Cues, want) {
		t.Fatalf("reparsed cues = %#v", reparsed.Cues)
	}
}

func TestParseSRTTolerantWarnings(t *testing.T) {
	input := strings.Join([]string{
		"00:00:00,500 --> 00:00:01,000",
		"no index",
		"",
		"not-an-index",
		"00:00:01,000 --> 00:00:02,000",
		"malformed index",
		"",
		"3",
		"00:00:xx,000 --> 00:00:03,000",
		"bad timing",
		"",
		"4",
		"00:00:05,000 --> 00:00:04,000",
		"reversed",
		"",
		"garbage block without timing",
		"",
		"6",
		"00:00:06,000 --> 00:00:07,000",
		"kept",
	}, "\n")
	doc, warnings, err := ParseSRT([]byte(input), DefaultParseOptions())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(doc.Cues) != 3 {
		t.Fatalf("cues = %#v, want 3 valid cues", doc.Cues)
	}
	if doc.Cues[0].Text != "no index" || doc.Cues[1].Text != "malformed index" || doc.Cues[2].Text != "kept" {
		t.Fatalf("texts = %q, %q, %q", doc.Cues[0].Text, doc.Cues[1].Text, doc.Cues[2].Text)
	}
	seen := map[string]bool{}
	for _, warning := range warnings {
		seen[warning.Code] = true
	}
	for _, code := range []string{WarningMissingIndex, WarningMalformedIndex, WarningMalformedTiming, WarningInvalidRange, WarningMalformedBlock} {
		if !seen[code] {
			t.Errorf("missing warning code %q in %v", code, warnings)
		}
	}
}

func TestParseSRTEmptyDocumentAndEmptyCue(t *testing.T) {
	doc, warnings, err := ParseSRT([]byte(""), DefaultParseOptions())
	if err != nil || len(doc.Cues) != 0 || len(warnings) != 0 {
		t.Fatalf("empty input: doc=%+v warnings=%v err=%v", doc, warnings, err)
	}
	doc, _, err = ParseSRT([]byte("1\n00:00:01,000 --> 00:00:02,000\n"), DefaultParseOptions())
	if err != nil || len(doc.Cues) != 1 || doc.Cues[0].Text != "" {
		t.Fatalf("empty cue: doc=%+v err=%v", doc, err)
	}
	serialized, _, err := WriteSRT(doc, DefaultWriteOptions())
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	reparsed, _, err := ParseSRT(serialized, DefaultParseOptions())
	if err != nil || len(reparsed.Cues) != 1 || reparsed.Cues[0].Text != "" {
		t.Fatalf("empty cue round trip: doc=%+v err=%v", reparsed, err)
	}
}

func TestParseSRTCaps(t *testing.T) {
	opts := DefaultParseOptions()
	opts.MaxBytes = 4
	if _, _, err := ParseSRT([]byte("12345"), opts); err == nil {
		t.Fatal("expected bytes cap error")
	} else {
		mustErrorCode(t, err, ErrorCodeInputTooLarge)
	}

	opts = DefaultParseOptions()
	opts.MaxCues = 1
	input := "1\n00:00:01,000 --> 00:00:02,000\na\n\n2\n00:00:03,000 --> 00:00:04,000\nb\n"
	if _, _, err := ParseSRT([]byte(input), opts); err == nil {
		t.Fatal("expected cue cap error")
	} else {
		mustErrorCode(t, err, ErrorCodeTooManyCues)
	}

	opts = DefaultParseOptions()
	opts.MaxTextBytes = 3
	input = "1\n00:00:01,000 --> 00:00:02,000\nhello\n"
	if _, _, err := ParseSRT([]byte(input), opts); err == nil {
		t.Fatal("expected text cap error")
	} else {
		mustErrorCode(t, err, ErrorCodeTextTooLong)
	}

	if _, _, err := ParseSRT([]byte{0xff, 0xfe}, DefaultParseOptions()); err == nil {
		t.Fatal("expected invalid encoding error")
	} else {
		mustErrorCode(t, err, ErrorCodeInvalidEncoding)
	}
}

func reflectEqualCues(left, right []Cue) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
