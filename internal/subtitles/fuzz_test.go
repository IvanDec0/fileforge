package subtitles

import "testing"

func FuzzParseSRT(f *testing.F) {
	f.Add([]byte("1\n00:00:01,000 --> 00:00:02,000\nHello\n"))
	f.Add([]byte("00:00:00,500 --> 00:00:01,200\nline one\nline two\n"))
	f.Add([]byte("\xEF\xBB\xBF1\r\n00:00:01,000 --> 00:00:02,000\r\nBOM\r\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, _, err := ParseSRT(data, DefaultParseOptions())
		if err != nil {
			return
		}
		for _, cue := range doc.Cues {
			if cue.End <= cue.Start {
				t.Fatalf("parser emitted invalid range: %#v", cue)
			}
			if len(cue.Text) > MaxCueTextBytes {
				t.Fatalf("parser emitted oversized text: %d", len(cue.Text))
			}
		}
	})
}

func FuzzParseVTT(f *testing.F) {
	f.Add([]byte("WEBVTT\n\n00:00:01.000 --> 00:00:02.000\nHello\n"))
	f.Add([]byte("WEBVTT\n\nintro\n00:01.000 --> 00:02.500 align:start\n<i>Hi</i>\n"))
	f.Add([]byte("WEBVTT\n\nNOTE ignored\n\n00:03.000 --> 00:04.000\nBye\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, _, err := ParseVTT(data, DefaultParseOptions())
		if err != nil {
			return
		}
		for _, cue := range doc.Cues {
			if cue.End <= cue.Start {
				t.Fatalf("parser emitted invalid range: %#v", cue)
			}
		}
	})
}

func FuzzParseASS(f *testing.F) {
	f.Add([]byte("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Hello\n"))
	f.Add([]byte("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 2,0:00:01.50,0:00:04.25,Fancy,Narrator,0,0,0,,{\\i1}Hi{\\i0}\\NNext\n"))
	f.Add([]byte("[Script Info]\nScriptType: v4.00+\n[Events]\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,No format\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		doc, _, err := ParseASS(data, DefaultParseOptions())
		if err != nil {
			return
		}
		for _, cue := range doc.Cues {
			if cue.End <= cue.Start {
				t.Fatalf("parser emitted invalid range: %#v", cue)
			}
		}
	})
}
