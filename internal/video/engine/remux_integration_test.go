package engine

import (
	"bytes"
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type remuxIntegrationSource struct {
	path        string
	externalSRT string
	externalASS string
}

func generateRemuxIntegrationSource(t *testing.T, ffmpegPath string) remuxIntegrationSource {
	t.Helper()
	dir := t.TempDir()
	sourcePath := filepath.Join(dir, "source.mkv")
	embeddedSRT := filepath.Join(dir, "embedded.srt")
	externalSRT := filepath.Join(dir, "external.srt")
	externalASS := filepath.Join(dir, "external.ass")
	chaptersPath := filepath.Join(dir, "chapters.txt")

	writeRemuxFile(t, embeddedSRT, "1\n00:00:00,200 --> 00:00:01,500\nEmbedded line\n")
	writeRemuxFile(t, externalSRT, "1\n00:00:00,300 --> 00:00:01,200\nExternal SRT\n")
	writeRemuxFile(t, externalASS, "[Script Info]\nScriptType: v4.00+\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:00.40,0:00:01.20,Default,,0,0,0,,External ASS\n")
	writeRemuxFile(t, chaptersPath, `;FFMETADATA1
title=Integration Fixture

[CHAPTER]
TIMEBASE=1/1000
START=0
END=1000
title=Intro

[CHAPTER]
TIMEBASE=1/1000
START=1000
END=2000
title=Outro
`)

	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=duration=2:size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2",
		"-f", "lavfi", "-i", "sine=frequency=880:duration=2",
		"-i", embeddedSRT,
		"-i", chaptersPath,
		"-map", "0:v:0",
		"-map", "1:a:0",
		"-map", "2:a:0",
		"-map", "3:s:0",
		"-map_metadata", "4",
		"-map_chapters", "4",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a:0", "aac", "-b:a:0", "96k",
		"-c:a:1", "libmp3lame", "-b:a:1", "96k",
		"-c:s", "copy",
		"-metadata:s:a:0", "language=eng",
		"-metadata:s:a:0", "title=English",
		"-metadata:s:a:1", "language=spa",
		"-metadata:s:a:1", "title=Spanish",
		"-metadata:s:s:0", "language=eng",
		"-metadata:s:s:0", "title=Embedded",
		sourcePath,
	}
	command := exec.Command(ffmpegPath, args...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("generate remux source failed: %v: %s", err, strings.TrimSpace(string(output)))
	}

	return remuxIntegrationSource{path: sourcePath, externalSRT: externalSRT, externalASS: externalASS}
}

func assertRemuxOutputTags(t *testing.T, stream StreamInfo, language, title string) {
	t.Helper()
	if normalizeRemuxLanguage(stream.Language) != normalizeRemuxLanguage(language) {
		t.Fatalf("stream %d (%s) language = %q, want %q", stream.Index, stream.CodecType, stream.Language, language)
	}
	if strings.TrimSpace(stream.Title) != strings.TrimSpace(title) {
		t.Fatalf("stream %d (%s) title = %q, want %q", stream.Index, stream.CodecType, stream.Title, title)
	}
}

func TestRemuxIntegrationMKVKeepsSelectionAddsSubtitlesAndChapters(t *testing.T) {
	ffmpegPath, _ := requireTargetMediaTools(t)
	source := generateRemuxIntegrationSource(t, ffmpegPath)
	inputBefore, readErr := os.ReadFile(source.path)
	if readErr != nil {
		t.Fatalf("read source before remux: %v", readErr)
	}
	dir := filepath.Dir(source.path)
	outputPath := filepath.Join(dir, "source_remux.mkv")

	options, optionsErr := ResolveRemuxOptions(map[string]any{
		"container": "same",
		"tracks": `[
			{"index":0,"keep":true},
			{"index":1,"keep":false},
			{"index":2,"keep":true,"language":"deu","title":"Deutsch"},
			{"index":3,"keep":false}
		]`,
		"addSubtitles": fmt.Sprintf(
			`[{"path":%q,"language":"fra","title":"French SRT"},{"path":%q,"language":"ita","title":"Italian ASS"}]`,
			source.externalSRT, source.externalASS,
		),
	})
	if optionsErr != nil {
		t.Fatalf("resolve options: %+v", optionsErr)
	}

	ctx := context.Background()
	result, remuxErr := Remux(ctx, NewFFmpegRuntimeProbe(), &ExecCommandRunner{}, RemuxRequest{
		InputPath:  source.path,
		OutputPath: outputPath,
		Options:    options,
	}, nil)
	if remuxErr != nil {
		t.Fatalf("remux failed: %+v", remuxErr)
	}
	if result.Container != remuxContainerFamilyMKV || result.OutputExtension != "mkv" {
		t.Fatalf("result container = %+v", result)
	}
	if result.Chapters != 2 {
		t.Fatalf("result chapters = %d, want 2", result.Chapters)
	}
	if math.Abs(result.DurationSeconds-2) > 0.4 {
		t.Fatalf("result duration = %.2f, want about 2s", result.DurationSeconds)
	}

	probed, probeErr := ProbeStreams(ctx, outputPath)
	if probeErr != nil {
		t.Fatalf("probe output: %+v", probeErr)
	}
	if len(probed.Streams) != 4 {
		t.Fatalf("output streams = %+v, want video + audio + 2 subtitles", probed.Streams)
	}
	if probed.Streams[0].CodecType != StreamTypeVideo || probed.Streams[0].CodecName != "h264" {
		t.Fatalf("video stream = %+v", probed.Streams[0])
	}
	if probed.Streams[1].CodecType != StreamTypeAudio || probed.Streams[1].CodecName != "mp3" {
		t.Fatalf("audio stream = %+v", probed.Streams[1])
	}
	assertRemuxOutputTags(t, probed.Streams[1], "deu", "Deutsch")
	if probed.Streams[2].CodecType != StreamTypeSubtitle || probed.Streams[2].CodecName != "subrip" {
		t.Fatalf("external srt stream = %+v", probed.Streams[2])
	}
	assertRemuxOutputTags(t, probed.Streams[2], "fra", "French SRT")
	if probed.Streams[3].CodecType != StreamTypeSubtitle || probed.Streams[3].CodecName != "ass" {
		t.Fatalf("external ass stream = %+v", probed.Streams[3])
	}
	assertRemuxOutputTags(t, probed.Streams[3], "ita", "Italian ASS")
	if len(probed.Chapters) != 2 || probed.Chapters[0].Title != "Intro" || probed.Chapters[1].Title != "Outro" {
		t.Fatalf("chapters not preserved: %+v", probed.Chapters)
	}

	inputAfter, readErr := os.ReadFile(source.path)
	if readErr != nil {
		t.Fatalf("read source after remux: %v", readErr)
	}
	if !bytes.Equal(inputBefore, inputAfter) {
		t.Fatal("remux modified the input file")
	}
	assertNoVideoTempOutputs(t, dir)
}

func TestRemuxIntegrationMP4ConvertsSubtitlesWithWarnings(t *testing.T) {
	ffmpegPath, _ := requireTargetMediaTools(t)
	source := generateRemuxIntegrationSource(t, ffmpegPath)
	inputBefore, readErr := os.ReadFile(source.path)
	if readErr != nil {
		t.Fatalf("read source before remux: %v", readErr)
	}
	dir := filepath.Dir(source.path)
	outputPath := filepath.Join(dir, "source_remux.mp4")

	options, optionsErr := ResolveRemuxOptions(map[string]any{
		"container": "mp4",
		"tracks": `[
			{"index":0,"keep":true},
			{"index":1,"keep":true},
			{"index":2,"keep":false},
			{"index":3,"keep":true,"language":"eng","title":"Embedded"}
		]`,
		"addSubtitles": fmt.Sprintf(`[{"path":%q,"language":"por","title":"Portuguese ASS"}]`, source.externalASS),
	})
	if optionsErr != nil {
		t.Fatalf("resolve options: %+v", optionsErr)
	}

	ctx := context.Background()
	result, remuxErr := Remux(ctx, NewFFmpegRuntimeProbe(), &ExecCommandRunner{}, RemuxRequest{
		InputPath:  source.path,
		OutputPath: outputPath,
		Options:    options,
	}, nil)
	if remuxErr != nil {
		t.Fatalf("mp4 remux failed: %+v", remuxErr)
	}
	joinedWarnings := strings.Join(result.Warnings, " ")
	if !strings.Contains(joinedWarnings, "mov_text") || !strings.Contains(joinedWarnings, "stripped") {
		t.Fatalf("MP4 warnings = %v, want mov_text and ASS stripping", result.Warnings)
	}

	probed, probeErr := ProbeStreams(ctx, outputPath)
	if probeErr != nil {
		t.Fatalf("probe output: %+v", probeErr)
	}
	selectable := make([]StreamInfo, 0, len(probed.Streams))
	for _, stream := range probed.Streams {
		if isRemuxSelectableType(stream.CodecType) {
			selectable = append(selectable, stream)
		}
	}
	if len(selectable) != 4 {
		t.Fatalf("output streams = %+v, want video + audio + 2 subtitles", probed.Streams)
	}
	if selectable[0].CodecType != StreamTypeVideo || selectable[0].CodecName != "h264" {
		t.Fatalf("video stream = %+v", selectable[0])
	}
	if selectable[1].CodecType != StreamTypeAudio || selectable[1].CodecName != "aac" {
		t.Fatalf("audio stream = %+v", selectable[1])
	}
	assertRemuxOutputTags(t, selectable[1], "eng", "English")
	if selectable[2].CodecType != StreamTypeSubtitle || selectable[2].CodecName != "mov_text" {
		t.Fatalf("embedded subtitle stream = %+v", selectable[2])
	}
	assertRemuxOutputTags(t, selectable[2], "eng", "Embedded")
	if selectable[3].CodecType != StreamTypeSubtitle || selectable[3].CodecName != "mov_text" {
		t.Fatalf("external subtitle stream = %+v", selectable[3])
	}
	assertRemuxOutputTags(t, selectable[3], "por", "Portuguese ASS")
	if len(probed.Chapters) != 2 {
		t.Fatalf("MP4 chapters = %+v, want 2", probed.Chapters)
	}
	if math.Abs(probed.DurationSeconds-2) > 0.4 {
		t.Fatalf("MP4 duration = %.2f, want about 2s", probed.DurationSeconds)
	}

	inputAfter, readErr := os.ReadFile(source.path)
	if readErr != nil {
		t.Fatalf("read source after remux: %v", readErr)
	}
	if !bytes.Equal(inputBefore, inputAfter) {
		t.Fatal("remux modified the input file")
	}
	assertNoVideoTempOutputs(t, dir)
}
