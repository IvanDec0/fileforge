package subtitles

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

func mustErrorCode(t *testing.T, err error, want string) {
	t.Helper()
	var typed *Error
	if !errors.As(err, &typed) {
		t.Fatalf("error = %v, want typed *Error with code %q", err, want)
	}
	if typed.Code != want {
		t.Fatalf("error code = %q, want %q (%v)", typed.Code, want, err)
	}
}

func warningMessages(warnings []Warning) string {
	return strings.Join(WarningStrings(warnings), "\n")
}

func TestTimingHelpers(t *testing.T) {
	cases := []struct {
		duration time.Duration
		srt      string
		vtt      string
		ass      string
	}{
		{duration: 0, srt: "00:00:00,000", vtt: "00:00:00.000", ass: "0:00:00.00"},
		{duration: 1500 * time.Millisecond, srt: "00:00:01,500", vtt: "00:00:01.500", ass: "0:00:01.50"},
		{duration: time.Hour + 2*time.Minute + 3*time.Second + 4*time.Millisecond, srt: "01:02:03,004", vtt: "01:02:03.004", ass: "1:02:03.00"},
		{duration: 100 * time.Hour, srt: "100:00:00,000", vtt: "100:00:00.000", ass: "100:00:00.00"},
		{duration: -time.Second, srt: "00:00:00,000", vtt: "00:00:00.000", ass: "0:00:00.00"},
	}
	for _, tc := range cases {
		if got := FormatSRT(tc.duration); got != tc.srt {
			t.Errorf("FormatSRT(%v) = %q, want %q", tc.duration, got, tc.srt)
		}
		if got := FormatVTT(tc.duration); got != tc.vtt {
			t.Errorf("FormatVTT(%v) = %q, want %q", tc.duration, got, tc.vtt)
		}
		if got := FormatASS(tc.duration); got != tc.ass {
			t.Errorf("FormatASS(%v) = %q, want %q", tc.duration, got, tc.ass)
		}
	}
}

func TestFormatDetection(t *testing.T) {
	cases := []struct {
		name string
		path string
		data string
		want Format
	}{
		{name: "vtt header", path: "clip.srt", data: "WEBVTT\n\n00:00.000 --> 00:01.000\nhi\n", want: VTTFormat},
		{name: "ass section", path: "clip.txt", data: "[Script Info]\n[Events]\n", want: ASSFormat},
		{name: "ass dialogue", path: "clip.txt", data: "Dialogue: 0,0:00:00.00,0:00:01.00,Default,,0,0,0,,hi\n", want: ASSFormat},
		{name: "srt timing", path: "clip.txt", data: "1\n00:00:01,000 --> 00:00:02,000\nhi\n", want: SRTFormat},
		{name: "extension fallback", path: "clip.vtt", data: "not parseable", want: VTTFormat},
		{name: "ssa fallback", path: "clip.ssa", data: "junk", want: ASSFormat},
		{name: "unknown", path: "clip.txt", data: "plain text", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectFormat(tc.path, []byte(tc.data)); got != tc.want {
				t.Fatalf("DetectFormat = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSupportedFormatsAndExtensions(t *testing.T) {
	if got := SupportedFormats(); !reflect.DeepEqual(got, []Format{SRTFormat, VTTFormat, ASSFormat}) {
		t.Fatalf("formats = %v", got)
	}
	if got := InputExtensions(); !reflect.DeepEqual(got, []string{"srt", "vtt", "ass", "ssa"}) {
		t.Fatalf("extensions = %v", got)
	}
	for _, raw := range []string{"srt", "SRT", " vtt ", "ass"} {
		if _, ok := ParseFormat(raw); !ok {
			t.Errorf("ParseFormat(%q) rejected", raw)
		}
	}
	for _, raw := range []string{"ssa", "txt", ""} {
		if _, ok := ParseFormat(raw); ok {
			t.Errorf("ParseFormat(%q) accepted", raw)
		}
	}
	if !IsSupportedInputExtension("clip.SSA") || IsSupportedInputExtension("clip.txt") {
		t.Fatal("unexpected input extension support")
	}
}
