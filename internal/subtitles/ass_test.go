package subtitles

import (
	"strings"
	"testing"
	"time"
)

const validASSSample = `[Script Info]
ScriptType: v4.00+
PlayResX: 1920

[V4+ Styles]
Format: Name, Fontname, Fontsize
Style: Default,Arial,48

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 2,0:00:01.50,0:00:04.25,Fancy,Narrator,0,0,0,,{\i1}Hello\, world{\i0}\NSecond line
Comment: 0,0:00:05.00,0:00:06.00,Default,,0,0,0,,ignored
Dialogue: 0,0:00:05.00,0:00:07.00,Default,,0,0,0,,Plain, with comma
`

func TestParseASSAndRoundTrip(t *testing.T) {
	doc, warnings, err := ParseASS([]byte(validASSSample), DefaultParseOptions())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v", warnings)
	}
	if doc.SourceFormat != ASSFormat {
		t.Fatalf("source = %q", doc.SourceFormat)
	}
	want := []Cue{
		{
			Start: 1500 * time.Millisecond,
			End:   4250 * time.Millisecond,
			Text:  "{\\i1}Hello, world{\\i0}\nSecond line",
			Style: "Fancy",
			Actor: "Narrator",
			Layer: 2,
		},
		{
			Start: 5 * time.Second,
			End:   7 * time.Second,
			Text:  "Plain, with comma",
			Style: "Default",
		},
	}
	if !reflectEqualCues(doc.Cues, want) {
		t.Fatalf("cues = %#v, want %#v", doc.Cues, want)
	}

	serialized, writeWarnings, err := WriteASS(doc, DefaultWriteOptions())
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if len(writeWarnings) != 0 {
		t.Fatalf("write warnings = %v", writeWarnings)
	}
	text := string(serialized)
	for _, fragment := range []string{
		"[Script Info]\n",
		"[V4+ Styles]\n",
		"[Events]\n",
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n",
		"Dialogue: 2,0:00:01.50,0:00:04.25,Fancy,Narrator,0,0,0,,{\\i1}Hello, world{\\i0}\\NSecond line\n",
		"Dialogue: 0,0:00:05.00,0:00:07.00,Default,,0,0,0,,Plain, with comma\n",
	} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("serialized missing %q:\n%s", fragment, text)
		}
	}
	reparsed, warnings, err := ParseASS(serialized, DefaultParseOptions())
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if len(warnings) != 0 || !reflectEqualCues(reparsed.Cues, want) {
		t.Fatalf("reparsed = %#v warnings=%v", reparsed.Cues, warnings)
	}
}

func TestParseASSWarningsAndErrors(t *testing.T) {
	if _, _, err := ParseASS([]byte("[Script Info]\nTitle: x\n"), DefaultParseOptions()); err == nil {
		t.Fatal("expected missing [Events] error")
	} else {
		mustErrorCode(t, err, ErrorCodeParseFailed)
	}

	badFormat := "[Events]\nFormat: Layer, Start, End\nDialogue: 0,0:00:01.00,0:00:02.00,x\n"
	if _, _, err := ParseASS([]byte(badFormat), DefaultParseOptions()); err == nil {
		t.Fatal("expected invalid Format error")
	} else {
		mustErrorCode(t, err, ErrorCodeParseFailed)
	}

	input := strings.Join([]string{
		"[Events]",
		"Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,missing format",
		"Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text",
		"Dialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,ok",
		"Dialogue: 0,bad,0:00:05.00,Default,,0,0,0,,bad timing",
		"Dialogue: 0,0:00:06.00,0:00:05.00,Default,,0,0,0,,reversed",
		"Dialogue: 0,0:00:07.00,0:00:08.00,Default,,0,0,0,,too,few",
		"Dialogue: x,0:00:09.00,0:00:10.00,Default,,0,0,0,,bad layer",
		"weird directive",
	}, "\n")
	doc, warnings, err := ParseASS([]byte(input), DefaultParseOptions())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(doc.Cues) != 4 {
		t.Fatalf("cues = %#v", doc.Cues)
	}
	if doc.Cues[0].Text != "missing format" || doc.Cues[1].Text != "ok" || doc.Cues[2].Text != "too,few" || doc.Cues[3].Text != "bad layer" {
		t.Fatalf("unexpected cues: %#v", doc.Cues)
	}
	seen := map[string]bool{}
	for _, warning := range warnings {
		seen[warning.Code] = true
	}
	for _, code := range []string{WarningMissingFormat, WarningMalformedEvent, WarningInvalidRange} {
		if !seen[code] {
			t.Errorf("missing warning %q in %v", code, warnings)
		}
	}
}

func TestParseASSCapsAndEmpty(t *testing.T) {
	doc, _, err := ParseASS([]byte("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n"), DefaultParseOptions())
	if err != nil || len(doc.Cues) != 0 {
		t.Fatalf("empty events: doc=%+v err=%v", doc, err)
	}
	opts := DefaultParseOptions()
	opts.MaxCues = 1
	input := "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,a\nDialogue: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,b\n"
	if _, _, err := ParseASS([]byte(input), opts); err == nil {
		t.Fatal("expected cue cap")
	} else {
		mustErrorCode(t, err, ErrorCodeTooManyCues)
	}
}

func TestASSPrecisionWarning(t *testing.T) {
	doc := &Document{SourceFormat: ASSFormat, Cues: []Cue{{Start: 1234 * time.Millisecond, End: 2345 * time.Millisecond, Text: "x"}}}
	serialized, warnings, err := WriteASS(doc, DefaultWriteOptions())
	if err != nil {
		t.Fatalf("write: %v", err)
	}
	if len(warnings) != 1 || warnings[0].Code != WarningPrecisionLost {
		t.Fatalf("warnings = %v", warnings)
	}
	if !strings.Contains(string(serialized), "0:00:01.23,0:00:02.34") {
		t.Fatalf("serialized timing = %s", serialized)
	}
}
