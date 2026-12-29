package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/subtitles"
)

func TestResolveSubtitleOptions(t *testing.T) {
	t.Run("convert defaults and format", func(t *testing.T) {
		options, err := ResolveSubtitleOptions(map[string]any{"format": "VTT"})
		if err != nil {
			t.Fatalf("resolve: %v", err)
		}
		if options.Mode != SubtitleModeConvert || options.Format != "vtt" {
			t.Fatalf("options = %+v", options)
		}
		for _, raw := range []map[string]any{
			nil,
			{},
			{"format": ""},
			{"format": "ssa"},
			{"format": "txt"},
			{"format": 3},
		} {
			if _, err := ResolveSubtitleOptions(raw); err == nil || err.Code != ErrorCodeVideoSubtitleFormatInvalid {
				t.Fatalf("raw %#v: expected FORMAT_INVALID, got %v", raw, err)
			}
		}
	})

	t.Run("mode and mode-inapplicable keys", func(t *testing.T) {
		if _, err := ResolveSubtitleOptions(map[string]any{"mode": "explode"}); err == nil || err.Code != ErrorCodeVideoSubtitleModeInvalid {
			t.Fatalf("invalid mode error = %v", err)
		}
		cases := []struct {
			name    string
			options map[string]any
			code    string
		}{
			{name: "unknown key", options: map[string]any{"mode": "convert", "format": "srt", "zoom": 1}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "offset in convert", options: map[string]any{"mode": "convert", "format": "srt", "offsetSeconds": 1}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "format in retime", options: map[string]any{"mode": "retime", "offsetSeconds": 1, "format": "srt"}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "format in fix", options: map[string]any{"mode": "fix", "fixOverlaps": true, "format": "srt"}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "retime defaults", options: map[string]any{"mode": "retime"}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "retime scale numeric string", options: map[string]any{"mode": "retime", "scaleFactor": "2"}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "retime offset bound", options: map[string]any{"mode": "retime", "offsetSeconds": 3600.1}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "retime scale low", options: map[string]any{"mode": "retime", "scaleFactor": 0.05}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "retime scale high", options: map[string]any{"mode": "retime", "scaleFactor": 10.5}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "fix both false", options: map[string]any{"mode": "fix", "fixOverlaps": false, "dropEmpty": false}, code: ErrorCodeVideoSubtitleOptionInvalid},
			{name: "fix bool wrong type", options: map[string]any{"mode": "fix", "dropEmpty": 1}, code: ErrorCodeVideoSubtitleOptionInvalid},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := ResolveSubtitleOptions(tc.options); err == nil || err.Code != tc.code {
					t.Fatalf("expected %s, got %v", tc.code, err)
				}
			})
		}
	})

	t.Run("retime and fix valid inputs", func(t *testing.T) {
		options, err := ResolveSubtitleOptions(map[string]any{"mode": "retime", "offsetSeconds": -3600, "scaleFactor": 0.1})
		if err != nil {
			t.Fatalf("retime resolve: %v", err)
		}
		if options.OffsetSeconds != -3600 || options.ScaleFactor != 0.1 {
			t.Fatalf("options = %+v", options)
		}
		options, err = ResolveSubtitleOptions(map[string]any{"mode": "retime", "scaleFactor": 10})
		if err != nil || options.ScaleFactor != 10 {
			t.Fatalf("retime scale resolve: %+v %v", options, err)
		}
		options, err = ResolveSubtitleOptions(map[string]any{"mode": "fix", "fixOverlaps": false})
		if err != nil || options.FixOverlaps || !options.DropEmpty {
			t.Fatalf("fix resolve: %+v %v", options, err)
		}
	})
}

func TestInspectSubtitleInput(t *testing.T) {
	dir := t.TempDir()
	srtPath := filepath.Join(dir, "sample.srt")
	if err := os.WriteFile(srtPath, []byte("1\n00:00:01,000 --> 00:00:02,000\nhi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Content markers win over a misleading extension.
	misnamed := filepath.Join(dir, "misnamed.srt")
	if err := os.WriteFile(misnamed, []byte("WEBVTT\n\n00:00.000 --> 00:01.000\nhi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ssaPath := filepath.Join(dir, "legacy.ssa")
	if err := os.WriteFile(ssaPath, []byte("[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	unsupported := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(unsupported, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	oversized := filepath.Join(dir, "huge.srt")
	file, err := os.Create(oversized)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(subtitles.MaxInputBytes + 1); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	info, infoErr := InspectSubtitleInput(srtPath)
	if infoErr != nil {
		t.Fatalf("inspect srt: %v", infoErr)
	}
	if info.Format != subtitles.SRTFormat || info.SizeBytes <= 0 {
		t.Fatalf("info = %+v", info)
	}
	info, infoErr = InspectSubtitleInput(misnamed)
	if infoErr != nil || info.Format != subtitles.VTTFormat {
		t.Fatalf("misnamed info = %+v err=%v", info, infoErr)
	}
	info, infoErr = InspectSubtitleInput(ssaPath)
	if infoErr != nil || info.Format != subtitles.ASSFormat {
		t.Fatalf("ssa info = %+v err=%v", info, infoErr)
	}

	cases := []struct {
		name string
		path string
		code string
	}{
		{name: "empty", path: "", code: ErrorCodeVideoSubtitleInputRequired},
		{name: "missing", path: filepath.Join(dir, "missing.srt"), code: ErrorCodeVideoSubtitleInputNotFound},
		{name: "unsupported", path: unsupported, code: ErrorCodeVideoSubtitleInputUnsupported},
		{name: "directory", path: dir + ".srt", code: ErrorCodeVideoSubtitleInputUnsupported},
		{name: "oversized", path: oversized, code: ErrorCodeVideoSubtitleInputTooLarge},
	}
	if err := os.Mkdir(dir+".srt", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := InspectSubtitleInput(tc.path); err == nil || err.Code != tc.code {
				t.Fatalf("expected %s, got %v", tc.code, err)
			}
		})
	}
}

func writeSubtitleTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExecuteSubtitleConvert(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	output := filepath.Join(dir, "clip.vtt")
	original := "1\n00:00:01,000 --> 00:00:02,500\nHello\nworld\n"
	writeSubtitleTestFile(t, input, original)

	result, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "vtt"},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if result.InputFormat != "srt" || result.OutputFormat != "vtt" || result.InputCues != 1 || result.OutputCues != 1 {
		t.Fatalf("result = %+v", result)
	}
	payload, readErr := os.ReadFile(output)
	if readErr != nil {
		t.Fatalf("read output: %v", readErr)
	}
	if !strings.HasPrefix(string(payload), "WEBVTT\n\n") || !strings.Contains(string(payload), "00:00:01.000 --> 00:00:02.500\nHello\nworld\n") {
		t.Fatalf("output = %q", payload)
	}
	if after, _ := os.ReadFile(input); string(after) != original {
		t.Fatal("input was modified")
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-") {
			t.Fatalf("temporary file left behind: %s", entry.Name())
		}
	}
}

func TestExecuteSubtitleConvertASSStripsTagsWithWarning(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "styled.ass")
	output := filepath.Join(dir, "styled.srt")
	writeSubtitleTestFile(t, input, "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 1,0:00:01.00,0:00:02.00,Fancy,Actor,0,0,0,,{\\i1}Hi{\\i0} there\n")
	result, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "srt"},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(result.Warnings) == 0 || !strings.Contains(strings.Join(result.Warnings, " "), "override tags") {
		t.Fatalf("warnings = %v", result.Warnings)
	}
	payload, _ := os.ReadFile(output)
	if !strings.Contains(string(payload), "Hi there") || strings.Contains(string(payload), "{\\i1}") {
		t.Fatalf("output = %q", payload)
	}
}

func TestExecuteSubtitleRetimeAndNegative(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	output := filepath.Join(dir, "clip_retimed.srt")
	writeSubtitleTestFile(t, input, "1\n00:00:01,000 --> 00:00:02,000\nHello\n")
	result, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    SubtitleOptions{Mode: SubtitleModeRetime, OffsetSeconds: 1.5, ScaleFactor: 2},
	})
	if err != nil {
		t.Fatalf("retime: %v", err)
	}
	if result.InputCues != 1 || result.OutputCues != 1 || len(result.Warnings) == 0 {
		t.Fatalf("result = %+v", result)
	}
	payload, _ := os.ReadFile(output)
	if !strings.Contains(string(payload), "00:00:03,500 --> 00:00:05,500") {
		t.Fatalf("retimed output = %q", payload)
	}

	negativeOutput := filepath.Join(dir, "negative.srt")
	_, negErr := ExecuteSubtitle(context.Background(), SubtitleRequest{
		InputPath:  input,
		OutputPath: negativeOutput,
		Options:    SubtitleOptions{Mode: SubtitleModeRetime, OffsetSeconds: -5, ScaleFactor: 1},
	})
	if negErr == nil || negErr.Code != ErrorCodeVideoSubtitleRetimeNegative {
		t.Fatalf("negative retime error = %v", negErr)
	}
	if _, statErr := os.Stat(negativeOutput); !os.IsNotExist(statErr) {
		t.Fatalf("failed retime must not publish output: %v", statErr)
	}
}

func TestExecuteSubtitleFixAndNoOpWarning(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "messy.srt")
	output := filepath.Join(dir, "messy_fixed.srt")
	writeSubtitleTestFile(t, input, "1\n00:00:03,000 --> 00:00:04,000\nlate\n\n2\n00:00:00,000 --> 00:00:05,000\nearly\n")
	result, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    SubtitleOptions{Mode: SubtitleModeFix, FixOverlaps: true, DropEmpty: true},
	})
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	if result.FixReport == nil || !result.FixReport.Changed || result.FixReport.OverlapsFixed != 1 || !result.FixReport.OrderFixed {
		t.Fatalf("fix report = %+v", result.FixReport)
	}
	payload, _ := os.ReadFile(output)
	if !strings.Contains(string(payload), "1\n00:00:00,000 --> 00:00:03,000\nearly\n\n2\n00:00:03,000 --> 00:00:04,000\nlate\n") {
		t.Fatalf("fixed output = %q", payload)
	}

	cleanInput := filepath.Join(dir, "clean.srt")
	cleanOutput := filepath.Join(dir, "clean_fixed.srt")
	writeSubtitleTestFile(t, cleanInput, "1\n00:00:01,000 --> 00:00:02,000\nok\n")
	cleanResult, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
		InputPath:  cleanInput,
		OutputPath: cleanOutput,
		Options:    SubtitleOptions{Mode: SubtitleModeFix, FixOverlaps: true, DropEmpty: true},
	})
	if err != nil {
		t.Fatalf("clean fix: %v", err)
	}
	if cleanResult.FixReport == nil || cleanResult.FixReport.Changed {
		t.Fatalf("clean report = %+v", cleanResult.FixReport)
	}
	if len(cleanResult.Warnings) == 0 || !strings.Contains(strings.Join(cleanResult.Warnings, " "), "No changes were needed") {
		t.Fatalf("clean warnings = %v", cleanResult.Warnings)
	}
	if _, statErr := os.Stat(cleanOutput); statErr != nil {
		t.Fatalf("no-op fix must still write a copy: %v", statErr)
	}
}

func TestExecuteSubtitleErrorsAndVerification(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	writeSubtitleTestFile(t, input, "1\n00:00:01,000 --> 00:00:02,000\nHello\n")

	t.Run("output exists", func(t *testing.T) {
		output := filepath.Join(dir, "exists.vtt")
		writeSubtitleTestFile(t, output, "keep")
		_, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
			InputPath:  input,
			OutputPath: output,
			Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "vtt"},
		})
		if err == nil || err.Code != ErrorCodeVideoSubtitleOutputExists {
			t.Fatalf("expected OUTPUT_EXISTS, got %v", err)
		}
		if content, _ := os.ReadFile(output); string(content) != "keep" {
			t.Fatal("existing output was overwritten")
		}
	})

	t.Run("collides with input", func(t *testing.T) {
		_, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
			InputPath:  input,
			OutputPath: input,
			Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "srt"},
		})
		if err == nil || err.Code != ErrorCodeVideoSubtitleOutputCollides {
			t.Fatalf("expected COLLIDES, got %v", err)
		}
	})

	t.Run("output dir missing", func(t *testing.T) {
		_, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
			InputPath:  input,
			OutputPath: filepath.Join(dir, "missing", "clip.vtt"),
			Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "vtt"},
		})
		if err == nil || err.Code != ErrorCodeVideoSubtitleOutputDirNotFound {
			t.Fatalf("expected DIR_NOT_FOUND, got %v", err)
		}
	})

	t.Run("parse failure and bad output extension", func(t *testing.T) {
		badVTT := filepath.Join(dir, "bad.vtt")
		writeSubtitleTestFile(t, badVTT, "not a vtt file")
		_, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
			InputPath:  badVTT,
			OutputPath: filepath.Join(dir, "bad.srt"),
			Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "srt"},
		})
		if err == nil || err.Code != ErrorCodeVideoSubtitleParseFailed {
			t.Fatalf("expected PARSE_FAILED, got %v", err)
		}
		_, err = ExecuteSubtitle(context.Background(), SubtitleRequest{
			InputPath:  input,
			OutputPath: filepath.Join(dir, "wrong.txt"),
			Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "vtt"},
		})
		if err == nil || err.Code != ErrorCodeVideoSubtitleFormatInvalid {
			t.Fatalf("expected FORMAT_INVALID, got %v", err)
		}
	})

	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := ExecuteSubtitle(ctx, SubtitleRequest{
			InputPath:  input,
			OutputPath: filepath.Join(dir, "cancel.vtt"),
			Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "vtt"},
		})
		if err == nil || err.Code != ErrorCodeVideoSubtitleCancelled {
			t.Fatalf("expected CANCELLED, got %v", err)
		}
	})

	t.Run("verification failure", func(t *testing.T) {
		original := SubtitleVerificationParser
		t.Cleanup(func() { SubtitleVerificationParser = original })
		SubtitleVerificationParser = func([]byte, subtitles.Format) (int, error) {
			return 0, errors.New("verification boom")
		}
		output := filepath.Join(dir, "verify.vtt")
		_, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
			InputPath:  input,
			OutputPath: output,
			Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "vtt"},
		})
		if err == nil || err.Code != ErrorCodeVideoSubtitleVerifyFailed {
			t.Fatalf("expected VERIFY_FAILED, got %v", err)
		}
		if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
			t.Fatalf("verification failure must not publish: %v", statErr)
		}
	})

	t.Run("verification cue count mismatch", func(t *testing.T) {
		original := SubtitleVerificationParser
		t.Cleanup(func() { SubtitleVerificationParser = original })
		SubtitleVerificationParser = func([]byte, subtitles.Format) (int, error) {
			return 99, nil
		}
		output := filepath.Join(dir, "verify-count.vtt")
		_, err := ExecuteSubtitle(context.Background(), SubtitleRequest{
			InputPath:  input,
			OutputPath: output,
			Options:    SubtitleOptions{Mode: SubtitleModeConvert, Format: "vtt"},
		})
		if err == nil || err.Code != ErrorCodeVideoSubtitleVerifyFailed {
			t.Fatalf("expected VERIFY_FAILED, got %v", err)
		}
	})
}

func TestSubtitleOutputExtensionsIncludeAllFormats(t *testing.T) {
	exts := SubtitleOutputExtensions()
	if len(exts) != 3 || exts[0] != "srt" || exts[1] != "vtt" || exts[2] != "ass" {
		t.Fatalf("extensions = %v", exts)
	}
	if !IsSubtitleInputExtension(".SSA") || IsSubtitleInputExtension("txt") {
		t.Fatal("unexpected extension support")
	}
}
