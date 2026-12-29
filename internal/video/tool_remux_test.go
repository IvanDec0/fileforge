package video

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/video/engine"
)

func remuxToolSource(path string) engine.StreamProbeResult {
	return engine.StreamProbeResult{
		Path:            path,
		FormatName:      "matroska,webm",
		DurationSeconds: 10,
		BitRate:         500000,
		Streams: []engine.StreamInfo{
			{Index: 0, CodecType: engine.StreamTypeVideo, CodecName: "h264", Width: 1280, Height: 720, Default: true, DurationSeconds: 10},
			{Index: 1, CodecType: engine.StreamTypeAudio, CodecName: "aac", Language: "eng", Title: "English", Channels: 2, DurationSeconds: 10},
			{Index: 2, CodecType: engine.StreamTypeSubtitle, CodecName: "ass", Language: "fra", Title: "French ASS", DurationSeconds: 9},
		},
		Chapters: []engine.ChapterInfo{
			{Index: 0, StartSeconds: 0, EndSeconds: 5, Title: "Intro"},
			{Index: 1, StartSeconds: 5, EndSeconds: 10, Title: "Outro"},
		},
	}
}

func remuxToolExpectedOutput(plan engine.RemuxPlan, chapters int, duration float64) engine.StreamProbeResult {
	streams := make([]engine.StreamInfo, 0, len(plan.Selected))
	for index, selected := range plan.Selected {
		streams = append(streams, engine.StreamInfo{
			Index:     index,
			CodecType: selected.CodecType,
			CodecName: selected.CodecName,
			Language:  selected.Language,
			Title:     selected.Title,
		})
	}
	chapterList := make([]engine.ChapterInfo, 0, chapters)
	for index := 0; index < chapters; index++ {
		chapterList = append(chapterList, engine.ChapterInfo{Index: index})
	}
	return engine.StreamProbeResult{
		DurationSeconds: duration,
		Streams:         streams,
		Chapters:        chapterList,
	}
}

func stubRemuxToolProbes(t *testing.T, source engine.StreamProbeResult, output func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError)) {
	t.Helper()
	originalProbe := probeVideoStreams
	originalSource := engine.RemuxSourceProbe
	originalOutput := engine.RemuxOutputProbe
	t.Cleanup(func() {
		probeVideoStreams = originalProbe
		engine.RemuxSourceProbe = originalSource
		engine.RemuxOutputProbe = originalOutput
	})

	sourceProbe := func(_ context.Context, path string) (engine.StreamProbeResult, *engine.VideoError) {
		if path != source.Path {
			return engine.StreamProbeResult{}, &engine.VideoError{Code: engine.ErrorCodeVideoRemuxProbeFailed, Message: "unexpected probe path " + path}
		}
		return source, nil
	}
	probeVideoStreams = sourceProbe
	engine.RemuxSourceProbe = sourceProbe
	engine.RemuxOutputProbe = output
}

func TestRemuxToolManifest(t *testing.T) {
	manifest := NewRemuxTool().Manifest()
	if manifest.ToolID != ToolIDVideoRemux || manifest.Domain != "video" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if !manifest.SupportsSingle || manifest.SupportsBatch {
		t.Fatalf("single=%v batch=%v, want single only", manifest.SupportsSingle, manifest.SupportsBatch)
	}
	if strings.Join(manifest.InputExtensions, ",") != "mp4,mov,mkv,webm" {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if strings.Join(manifest.OutputExtensions, ",") != "mp4,mov,mkv,webm" {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
	if strings.Join(manifest.RuntimeDeps, ",") != "ffmpeg,ffprobe" {
		t.Fatalf("runtime deps = %v", manifest.RuntimeDeps)
	}
	if state := NewRemuxTool().RuntimeState(context.Background()); !state.Healthy || state.Status != "enabled" {
		t.Fatalf("runtime state = %+v", state)
	}
}

func TestRemuxPlanAutoOutputEffectiveOptionsAndWarnings(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mkv")
	writeVideoFixture(t, input)
	subtitle := filepath.Join(dir, "extra.srt")
	writeSubtitleFixture(t, subtitle, "1\n00:00:00,000 --> 00:00:01,000\nHi\n")
	source := remuxToolSource(input)
	stubRemuxToolProbes(t, source, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
		t.Fatal("plan must not probe the output")
		return engine.StreamProbeResult{}, nil
	})

	tool := NewRemuxToolWithDeps(stubRuntimeProbe{}, nil)
	req := videoToolRequest(ToolIDVideoRemux, "single", []string{input}, map[string]any{
		"container":    "mp4",
		"tracks":       `[{"index":0,"keep":true},{"index":1,"keep":true,"language":"deu","title":"Deutsch"},{"index":2,"keep":true,"language":"spa"}]`,
		"addSubtitles": `[{"path":"` + subtitle + `","language":"ita","title":"Italian"}]`,
	})
	plan, planErr := tool.Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	output := plan.Outputs[0]
	if want := filepath.Join(dir, "clip_remux.mp4"); output.OutputPath != want {
		t.Fatalf("output = %q, want %q", output.OutputPath, want)
	}
	if output.OutputKind != "file" || output.Exists || output.Adjusted {
		t.Fatalf("output = %+v", output)
	}
	if _, statErr := os.Stat(output.OutputPath); !os.IsNotExist(statErr) {
		t.Fatal("plan must not write the output")
	}
	if plan.Message != "Ready to remux 1 video." {
		t.Fatalf("message = %q", plan.Message)
	}
	if got := plan.EffectiveOptions["container"]; got != "mp4" {
		t.Fatalf("effective container = %#v", got)
	}
	if got := plan.EffectiveOptions["outputContainer"]; got != "mp4" {
		t.Fatalf("effective outputContainer = %#v", got)
	}
	tracksJSON, _ := plan.EffectiveOptions["tracks"].(string)
	var tracks []map[string]any
	if err := json.Unmarshal([]byte(tracksJSON), &tracks); err != nil {
		t.Fatalf("effective tracks JSON %q: %v", tracksJSON, err)
	}
	if len(tracks) != 3 {
		t.Fatalf("effective tracks = %#v", tracks)
	}
	if tracks[1]["language"] != "deu" || tracks[1]["title"] != "Deutsch" || tracks[1]["keep"] != true {
		t.Fatalf("effective track override = %#v", tracks[1])
	}
	subtitlesJSON, _ := plan.EffectiveOptions["addSubtitles"].(string)
	if !strings.Contains(subtitlesJSON, "extra.srt") || !strings.Contains(subtitlesJSON, `"language":"ita"`) {
		t.Fatalf("effective addSubtitles = %q", subtitlesJSON)
	}
	joinedWarnings := strings.Join(plan.Warnings, " ")
	if !strings.Contains(joinedWarnings, "mov_text") || !strings.Contains(joinedWarnings, "stripped") {
		t.Fatalf("expected MP4 subtitle warnings, got %v", plan.Warnings)
	}
}

func TestRemuxPlanCollisionOutputDirAndDefaults(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	writeVideoFixture(t, filepath.Join(dir, "clip_remux.mp4"))
	source := remuxToolSource(input)
	stubRemuxToolProbes(t, source, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
		return engine.StreamProbeResult{}, nil
	})

	plan, planErr := NewRemuxToolWithDeps(stubRuntimeProbe{}, nil).Plan(context.Background(), videoToolRequest(ToolIDVideoRemux, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if want := filepath.Join(dir, "clip_remux-2.mp4"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("collision output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Warnings) == 0 || !strings.Contains(plan.Warnings[0], "clip_remux.mp4") {
		t.Fatalf("collision plan should warn: %+v", plan)
	}
	if plan.EffectiveOptions["container"] != "same" || plan.EffectiveOptions["outputContainer"] != "mp4" {
		t.Fatalf("effective defaults = %#v", plan.EffectiveOptions)
	}
	if plan.EffectiveOptions["tracks"] != "[]" || plan.EffectiveOptions["addSubtitles"] != "[]" {
		t.Fatalf("effective empty arrays = %#v", plan.EffectiveOptions)
	}

	outDir := filepath.Join(dir, "exports")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	req := videoToolRequest(ToolIDVideoRemux, "single", []string{input}, map[string]any{"outputDir": outDir, "container": "mkv"})
	outPlan, outErr := NewRemuxToolWithDeps(stubRuntimeProbe{}, nil).Plan(context.Background(), req)
	if outErr != nil {
		t.Fatalf("outputDir plan: %+v", outErr)
	}
	if want := filepath.Join(outDir, "clip_remux.mkv"); outPlan.Outputs[0].OutputPath != want {
		t.Fatalf("outputDir output = %q, want %q", outPlan.Outputs[0].OutputPath, want)
	}
}

func TestRemuxPlanValidationErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mkv")
	writeVideoFixture(t, input)
	other := filepath.Join(dir, "notes.txt")
	writeVideoFixture(t, other)
	folder := filepath.Join(dir, "folder.mkv")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	subtitle := filepath.Join(dir, "sub.srt")
	writeSubtitleFixture(t, subtitle, "1\n00:00:00,000 --> 00:00:01,000\nHi\n")
	source := remuxToolSource(input)
	stubRemuxToolProbes(t, source, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
		return engine.StreamProbeResult{}, nil
	})
	parentFile := filepath.Join(dir, "not-a-folder")
	writeVideoFixture(t, parentFile)

	cases := []struct {
		name     string
		mode     string
		inputs   []string
		output   string
		options  map[string]any
		wantCode string
	}{
		{name: "invalid mode", mode: "batch", inputs: []string{input}, wantCode: engine.ErrorCodeVideoRemuxValidation},
		{name: "single count", mode: "single", inputs: []string{input, input}, wantCode: engine.ErrorCodeVideoRemuxValidation},
		{name: "empty path", mode: "single", inputs: []string{"  "}, wantCode: engine.ErrorCodeVideoRemuxValidation},
		{name: "missing input", mode: "single", inputs: []string{filepath.Join(dir, "missing.mkv")}, wantCode: engine.ErrorCodeVideoRemuxInputNotFound},
		{name: "folder input", mode: "single", inputs: []string{folder}, wantCode: engine.ErrorCodeVideoRemuxInputUnsupported},
		{name: "unsupported extension", mode: "single", inputs: []string{other}, wantCode: engine.ErrorCodeVideoRemuxInputUnsupported},
		{name: "unknown option", mode: "single", inputs: []string{input}, options: map[string]any{"zoom": 1}, wantCode: engine.ErrorCodeVideoRemuxOptionsInvalid},
		{name: "bad container", mode: "single", inputs: []string{input}, options: map[string]any{"container": "avi"}, wantCode: engine.ErrorCodeVideoRemuxContainerInvalid},
		{name: "malformed tracks", mode: "single", inputs: []string{input}, options: map[string]any{"tracks": "{"}, wantCode: engine.ErrorCodeVideoRemuxTracksInvalid},
		{name: "duplicate track", mode: "single", inputs: []string{input}, options: map[string]any{"tracks": `[{"index":0},{"index":0}]`}, wantCode: engine.ErrorCodeVideoRemuxTrackDuplicate},
		{name: "missing track index", mode: "single", inputs: []string{input}, options: map[string]any{"tracks": `[{"index":0},{"index":9}]`}, wantCode: engine.ErrorCodeVideoRemuxTrackIndexInvalid},
		{name: "no video selected", mode: "single", inputs: []string{input}, options: map[string]any{"tracks": `[{"index":0,"keep":false},{"index":1,"keep":true}]`}, wantCode: engine.ErrorCodeVideoRemuxNoVideoSelected},
		{name: "missing subtitle", mode: "single", inputs: []string{input}, options: map[string]any{"addSubtitles": `[{"path":"` + filepath.Join(dir, "nope.srt") + `"}]`}, wantCode: engine.ErrorCodeVideoRemuxSubtitleNotFound},
		{name: "unsupported subtitle", mode: "single", inputs: []string{input}, options: map[string]any{"addSubtitles": `[{"path":"` + other + `"}]`}, wantCode: engine.ErrorCodeVideoRemuxSubtitleUnsupported},
		{name: "output dir missing", mode: "single", inputs: []string{input}, output: filepath.Join(dir, "missing"), wantCode: engine.ErrorCodeVideoRemuxOutputDirNotFound},
		{name: "output dir is file", mode: "single", inputs: []string{input}, output: parentFile, wantCode: engine.ErrorCodeVideoRemuxOutputDirNotDirectory},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			plan, planErr := NewRemuxToolWithDeps(stubRuntimeProbe{}, nil).Plan(context.Background(), models.JobRequest{
				ToolID:     ToolIDVideoRemux,
				Mode:       testCase.mode,
				InputPaths: testCase.inputs,
				OutputDir:  testCase.output,
				Options:    testCase.options,
			})
			if planErr == nil || planErr.Code != testCase.wantCode {
				t.Fatalf("error = %+v, want %s", planErr, testCase.wantCode)
			}
			if plan.Success {
				t.Fatal("failed plan must report Success false")
			}
		})
	}

	t.Run("incompatible codec", func(t *testing.T) {
		incompatible := remuxToolSource(input)
		incompatible.Streams[0].CodecName = "vp9"
		stubRemuxToolProbes(t, incompatible, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
			return engine.StreamProbeResult{}, nil
		})
		_, planErr := NewRemuxToolWithDeps(stubRuntimeProbe{}, nil).Plan(context.Background(), videoToolRequest(ToolIDVideoRemux, "single", []string{input}, map[string]any{"container": "mp4"}))
		if planErr == nil || planErr.Code != engine.ErrorCodeVideoRemuxIncompatibleCodec {
			t.Fatalf("error = %+v, want incompatible codec", planErr)
		}
	})

	t.Run("probe failure", func(t *testing.T) {
		stubRemuxToolProbes(t, source, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
			return engine.StreamProbeResult{}, nil
		})
		original := probeVideoStreams
		t.Cleanup(func() { probeVideoStreams = original })
		probeVideoStreams = func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
			return engine.StreamProbeResult{}, &engine.VideoError{Code: engine.ErrorCodeVideoRemuxProbeFailed, Message: "ffprobe failed"}
		}
		_, planErr := NewRemuxToolWithDeps(stubRuntimeProbe{}, nil).Plan(context.Background(), videoToolRequest(ToolIDVideoRemux, "single", []string{input}, nil))
		if planErr == nil || planErr.Code != engine.ErrorCodeVideoRemuxProbeFailed {
			t.Fatalf("error = %+v, want probe failed", planErr)
		}
	})
}

func TestRemuxPlanRuntimeErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mkv")
	writeVideoFixture(t, input)
	cases := []struct {
		name     string
		err      error
		wantCode string
	}{
		{name: "ffmpeg missing", err: &engine.VideoError{Code: engine.ErrorCodeRuntimeFFmpegNotFound, Message: "missing"}, wantCode: engine.ErrorCodeVideoRemuxFfmpegMissing},
		{name: "ffprobe missing", err: &engine.VideoError{Code: engine.ErrorCodeRuntimeFFprobeNotFound, Message: "missing"}, wantCode: engine.ErrorCodeVideoRemuxProbeMissing},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, planErr := NewRemuxToolWithDeps(stubRuntimeProbe{err: testCase.err}, nil).Plan(context.Background(), videoToolRequest(ToolIDVideoRemux, "single", []string{input}, nil))
			if planErr == nil || planErr.Code != testCase.wantCode {
				t.Fatalf("error = %+v, want %s", planErr, testCase.wantCode)
			}
		})
	}
}

func TestRemuxExecuteSinglePublishesOutputAndDetails(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mkv")
	writeVideoFixture(t, input)
	subtitle := filepath.Join(dir, "extra.srt")
	writeSubtitleFixture(t, subtitle, "1\n00:00:00,000 --> 00:00:01,000\nHi\n")
	source := remuxToolSource(input)

	options, optionsErr := engine.ResolveRemuxOptions(map[string]any{
		"container":    "mp4",
		"tracks":       `[{"index":0,"keep":true},{"index":1,"keep":false},{"index":2,"keep":true,"language":"spa"}]`,
		"addSubtitles": `[{"path":"` + subtitle + `","language":"ita"}]`,
	})
	if optionsErr != nil {
		t.Fatalf("resolve options: %+v", optionsErr)
	}
	plan, planErr := engine.ResolveRemuxPlan(source, input, options)
	if planErr != nil {
		t.Fatalf("resolve plan: %+v", planErr)
	}
	stubRemuxToolProbes(t, source, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
		return remuxToolExpectedOutput(plan, len(source.Chapters), source.DurationSeconds), nil
	})

	runner := &stubCommandRunner{}
	tool := NewRemuxToolWithDeps(stubRuntimeProbe{}, runner)
	req := videoToolRequest(ToolIDVideoRemux, "single", []string{input}, map[string]any{
		"container":    "mp4",
		"tracks":       `[{"index":0,"keep":true},{"index":1,"keep":false},{"index":2,"keep":true,"language":"spa"}]`,
		"addSubtitles": `[{"path":"` + subtitle + `","language":"ita"}]`,
	})
	var progress []models.JobProgress
	item, execErr := tool.ExecuteSingleWithProgress(context.Background(), req, func(update models.JobProgress) {
		progress = append(progress, update)
	})
	if execErr != nil {
		t.Fatalf("execute: %+v", execErr)
	}
	if !item.Success {
		t.Fatalf("item = %+v", item)
	}
	wantOutput := filepath.Join(dir, "clip_remux.mp4")
	if item.OutputPath != wantOutput || item.OutputCount != 1 || len(item.Outputs) != 1 || item.Outputs[0] != wantOutput {
		t.Fatalf("item output = %+v", item)
	}
	if !strings.Contains(item.Message, "Remuxed without re-encoding") {
		t.Fatalf("item message = %q", item.Message)
	}
	if item.Details["container"] != "mp4" || item.Details["videoStreams"] != 1 || item.Details["audioStreams"] != 0 || item.Details["subtitleStreams"] != 2 || item.Details["chapters"] != 2 {
		t.Fatalf("item details = %#v", item.Details)
	}
	warnings, _ := item.Details["warnings"].([]string)
	if len(warnings) == 0 || !strings.Contains(strings.Join(warnings, " "), "stripped") {
		t.Fatalf("item warnings = %#v", item.Details["warnings"])
	}
	if len(runner.calls) != 1 {
		t.Fatalf("ffmpeg calls = %d, want 1", len(runner.calls))
	}
	assertAtomicallyPublished(t, runner.calls[0], wantOutput)
	if len(progress) == 0 || progress[len(progress)-1].Stage != "video.remux" || progress[len(progress)-1].Current != jobProgressTotal {
		t.Fatalf("progress = %+v", progress)
	}
	if _, statErr := os.Stat(wantOutput); statErr != nil {
		t.Fatalf("expected output: %v", statErr)
	}
}

func TestRemuxExecutePlanCancellationStaleOutputAndVerifyFailure(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mkv")
	writeVideoFixture(t, input)
	source := remuxToolSource(input)
	options, optionsErr := engine.ResolveRemuxOptions(nil)
	if optionsErr != nil {
		t.Fatalf("resolve options: %+v", optionsErr)
	}
	remuxPlan, planErr := engine.ResolveRemuxPlan(source, input, options)
	if planErr != nil {
		t.Fatalf("resolve plan: %+v", planErr)
	}
	expectedOutput := remuxToolExpectedOutput(remuxPlan, len(source.Chapters), source.DurationSeconds)

	buildToolPlan := func(t *testing.T, output string) models.PlanJobResponse {
		t.Helper()
		stubRemuxToolProbes(t, source, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
			return expectedOutput, nil
		})
		tool := NewRemuxToolWithDeps(stubRuntimeProbe{}, &stubCommandRunner{})
		plan, err := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoRemux, "single", []string{input}, nil))
		if err != nil {
			t.Fatalf("plan: %+v", err)
		}
		plan.Outputs[0].OutputPath = output
		return plan
	}

	t.Run("canceled before start", func(t *testing.T) {
		output := filepath.Join(dir, "canceled.mkv")
		plan := buildToolPlan(t, output)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		items, err := NewRemuxToolWithDeps(stubRuntimeProbe{}, &stubCommandRunner{}).ExecutePlan(ctx, videoToolRequest(ToolIDVideoRemux, "single", []string{input}, nil), plan, nil)
		if err == nil || err.Code != engine.ErrorCodeVideoRemuxCancelled {
			t.Fatalf("error = %+v, want cancelled", err)
		}
		if len(items) != 1 || items[0].Success || items[0].Error == nil || items[0].Error.Code != engine.ErrorCodeVideoRemuxCancelled {
			t.Fatalf("items = %+v", items)
		}
		if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
			t.Fatal("canceled run must not write output")
		}
	})

	t.Run("stale output exists", func(t *testing.T) {
		output := filepath.Join(dir, "stale.mkv")
		plan := buildToolPlan(t, output)
		writeVideoFixture(t, output)
		items, err := NewRemuxToolWithDeps(stubRuntimeProbe{}, &stubCommandRunner{}).ExecutePlan(context.Background(), videoToolRequest(ToolIDVideoRemux, "single", []string{input}, nil), plan, nil)
		if err == nil || err.Code != engine.ErrorCodeVideoRemuxOutputExists {
			t.Fatalf("error = %+v, want output exists", err)
		}
		if len(items) != 1 || items[0].Success {
			t.Fatalf("items = %+v", items)
		}
		if content, _ := os.ReadFile(output); string(content) != "fixture" {
			t.Fatal("existing output was overwritten")
		}
	})

	t.Run("verify failure", func(t *testing.T) {
		stubRemuxToolProbes(t, source, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
			mismatched := expectedOutput
			mismatched.Streams = append([]engine.StreamInfo(nil), expectedOutput.Streams...)
			mismatched.Streams[0].CodecName = "hevc"
			return mismatched, nil
		})
		item, err := NewRemuxToolWithDeps(stubRuntimeProbe{}, &stubCommandRunner{}).ExecuteSingle(context.Background(), videoToolRequest(ToolIDVideoRemux, "single", []string{input}, nil))
		if err == nil || err.Code != engine.ErrorCodeVideoRemuxVerifyFailed {
			t.Fatalf("error = %+v, want verify failed", err)
		}
		if item.Success || item.Error == nil || item.Error.Code != engine.ErrorCodeVideoRemuxVerifyFailed {
			t.Fatalf("item = %+v", item)
		}
		if _, statErr := os.Stat(filepath.Join(dir, "clip_remux.mkv")); !os.IsNotExist(statErr) {
			t.Fatal("verify failure must not publish output")
		}
	})
}

func TestRemuxExecuteFailureMapsTypedCode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mkv")
	writeVideoFixture(t, input)
	source := remuxToolSource(input)
	stubRemuxToolProbes(t, source, func(context.Context, string) (engine.StreamProbeResult, *engine.VideoError) {
		t.Fatal("output probe must not run when ffmpeg fails")
		return engine.StreamProbeResult{}, nil
	})
	runner := &stubCommandRunner{run: func(string, []string) error {
		return errors.New("ffmpeg exploded")
	}}
	item, err := NewRemuxToolWithDeps(stubRuntimeProbe{}, runner).ExecuteSingle(context.Background(), videoToolRequest(ToolIDVideoRemux, "single", []string{input}, nil))
	if err == nil || err.Code != engine.ErrorCodeVideoRemuxFailed {
		t.Fatalf("error = %+v, want remux failed", err)
	}
	if item.Success || item.Error == nil || item.Error.Code != engine.ErrorCodeVideoRemuxFailed {
		t.Fatalf("item = %+v", item)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "clip_remux.mkv")); !os.IsNotExist(statErr) {
		t.Fatal("failed run must not publish output")
	}
}
