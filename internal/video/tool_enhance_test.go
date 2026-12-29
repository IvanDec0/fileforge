package video

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fileforge-desktop/internal/inspect"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/video/engine"
)

func enhanceTestFilterProbe(filters ...string) *engine.FilterProbe {
	if len(filters) == 0 {
		filters = []string{"vidstabdetect", "vidstabtransform", "yadif", "hqdn3d", "deband", "deflicker"}
	}
	set := make(map[string]struct{}, len(filters))
	for _, filter := range filters {
		set[filter] = struct{}{}
	}

	return engine.NewFilterProbe(engine.FilterListerFunc(func(context.Context) (map[string]struct{}, error) {
		return set, nil
	}))
}

func stubEnhanceToolMetadata(t *testing.T, metadata inspect.VideoMetadata) {
	t.Helper()

	original := probeVideoMetadata
	t.Cleanup(func() {
		probeVideoMetadata = original
	})
	probeVideoMetadata = func(context.Context, string) (inspect.VideoMetadata, bool) {
		return metadata, true
	}
}

func stubEnhanceEngineMedia(t *testing.T, inputPath string, source, output inspect.VideoMetadata) {
	t.Helper()

	original := engine.EnhanceMediaProbe
	t.Cleanup(func() {
		engine.EnhanceMediaProbe = original
	})
	engine.EnhanceMediaProbe = func(_ context.Context, path string) (inspect.VideoMetadata, bool) {
		if path == inputPath {
			return source, true
		}
		return output, true
	}
}

type enhanceToolRunner struct {
	calls         [][]string
	fail          func(args []string) error
	progressLines [][]float64
}

func (r *enhanceToolRunner) handle(args []string) error {
	r.calls = append(r.calls, append([]string(nil), args...))
	if r.fail != nil {
		if err := r.fail(args); err != nil {
			return err
		}
	}
	if len(args) == 0 {
		return nil
	}
	if args[len(args)-1] == "-" {
		return nil
	}
	return os.WriteFile(args[len(args)-1], []byte("rendered"), 0o644)
}

func (r *enhanceToolRunner) Run(_ context.Context, _ string, args []string) error {
	return r.handle(args)
}

func (r *enhanceToolRunner) RunWithProgress(_ context.Context, _ string, args []string, _ float64, onProgress func(float64, string)) error {
	index := len(r.calls)
	if index < len(r.progressLines) && onProgress != nil {
		for _, percent := range r.progressLines[index] {
			onProgress(percent, "progress")
		}
	}
	return r.handle(args)
}

func TestEnhanceToolManifest(t *testing.T) {
	manifest := NewEnhanceTool().Manifest()
	if manifest.ToolID != ToolIDVideoEnhance {
		t.Fatalf("tool id = %q", manifest.ToolID)
	}
	if manifest.Domain != "video" {
		t.Fatalf("domain = %q", manifest.Domain)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatalf("single=%v batch=%v, want both true", manifest.SupportsSingle, manifest.SupportsBatch)
	}
	if !reflect.DeepEqual(manifest.InputExtensions, []string{"mp4", "mov", "mkv", "webm"}) {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if !reflect.DeepEqual(manifest.OutputExtensions, []string{"mp4", "webm"}) {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
	if !reflect.DeepEqual(manifest.RuntimeDeps, []string{"ffmpeg", "ffprobe"}) {
		t.Fatalf("runtime deps = %v", manifest.RuntimeDeps)
	}
}

func TestEnhancePlanDefaultsAndFollowsInputContainer(t *testing.T) {
	dir := t.TempDir()
	mp4 := filepath.Join(dir, "clip.mp4")
	webm := filepath.Join(dir, "clip.webm")
	writeVideoFixture(t, mp4)
	writeVideoFixture(t, webm)
	stubEnhanceToolMetadata(t, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           1280,
		Height:          720,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})

	tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, nil, enhanceTestFilterProbe())
	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{mp4}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if want := filepath.Join(dir, "clip_enhanced.mp4"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if plan.EffectiveOptions["preset"] != engine.DefaultEnhancePreset {
		t.Fatalf("preset = %v", plan.EffectiveOptions["preset"])
	}
	if _, statErr := os.Stat(plan.Outputs[0].OutputPath); !os.IsNotExist(statErr) {
		t.Fatal("plan must not create the output file")
	}
	if !strings.Contains(strings.Join(plan.Warnings, " "), "re-encodes") {
		t.Fatalf("warnings = %v", plan.Warnings)
	}
	if !strings.Contains(strings.Join(plan.Warnings, " "), "detection pass") {
		t.Fatalf("stabilization warning missing: %v", plan.Warnings)
	}

	webmPlan, webmErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{webm}, map[string]any{"preset": "banding"}))
	if webmErr != nil {
		t.Fatalf("webm plan: %v", webmErr)
	}
	if want := filepath.Join(dir, "clip_enhanced.webm"); webmPlan.Outputs[0].OutputPath != want {
		t.Fatalf("webm output = %q, want %q", webmPlan.Outputs[0].OutputPath, want)
	}
}

func TestEnhancePlanCollisionAndBatchOutputs(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "one", "clip.mp4")
	second := filepath.Join(dir, "two", "clip.webm")
	writeVideoFixture(t, first)
	writeVideoFixture(t, second)
	existing := filepath.Join(dir, "one", "clip_enhanced.mp4")
	writeVideoFixture(t, existing)

	stubEnhanceToolMetadata(t, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           1920,
		Height:          1080,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})
	tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, nil, enhanceTestFilterProbe())

	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoEnhance, "batch", []string{first, second}, map[string]any{"preset": "banding"}))
	if planErr != nil {
		t.Fatalf("batch plan: %v", planErr)
	}
	if len(plan.Outputs) != 2 {
		t.Fatalf("outputs = %d, want 2", len(plan.Outputs))
	}
	if want := filepath.Join(dir, "one", "clip_enhanced-2.mp4"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("first output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Warnings) == 0 {
		t.Fatalf("expected adjusted warning, got %+v", plan.Outputs[0])
	}
	if want := filepath.Join(dir, "two", "clip_enhanced.webm"); plan.Outputs[1].OutputPath != want {
		t.Fatalf("second output = %q, want %q", plan.Outputs[1].OutputPath, want)
	}
	if content, readErr := os.ReadFile(existing); readErr != nil || string(content) != "fixture" {
		t.Fatalf("plan must not overwrite the existing output: %q %v", content, readErr)
	}
}

func TestEnhancePlanCustomOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubEnhanceToolMetadata(t, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           1280,
		Height:          720,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})
	tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, nil, enhanceTestFilterProbe())

	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{input}, map[string]any{
		"preset":      "custom",
		"stabilize":   true,
		"shakiness":   7.0,
		"smoothing":   20.0,
		"denoise":     "medium",
		"deband":      true,
		"deflicker":   true,
		"deinterlace": true,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	for key, want := range map[string]any{
		"preset":      "custom",
		"stabilize":   true,
		"shakiness":   7,
		"smoothing":   20,
		"denoise":     "medium",
		"deband":      true,
		"deflicker":   true,
		"deinterlace": true,
	} {
		if got := plan.EffectiveOptions[key]; got != want {
			t.Fatalf("%s = %#v, want %#v", key, got, want)
		}
	}
	filters, _ := plan.EffectiveOptions["filters"].([]string)
	if want := []string{"yadif", "vidstabdetect", "vidstabtransform", "hqdn3d", "deband", "deflicker"}; !reflect.DeepEqual(filters, want) {
		t.Fatalf("filters = %v, want %v", filters, want)
	}
}

func TestEnhancePlanValidationAndCaps(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	textInput := filepath.Join(dir, "notes.txt")
	writeVideoFixture(t, input)
	writeVideoFixture(t, textInput)

	tests := []struct {
		name     string
		inputs   []string
		mode     string
		options  map[string]any
		metadata inspect.VideoMetadata
		filters  []string
		want     string
	}{
		{name: "invalid preset", mode: "single", inputs: []string{input}, options: map[string]any{"preset": "cinema"}, want: engine.ErrorCodeVideoEnhancePresetInvalid},
		{name: "unknown key", mode: "single", inputs: []string{input}, options: map[string]any{"preset": "banding", "contrast": 1}, want: engine.ErrorCodeVideoEnhanceOptionInvalid},
		{name: "preset with custom key", mode: "single", inputs: []string{input}, options: map[string]any{"preset": "banding", "deband": true}, want: engine.ErrorCodeVideoEnhanceOptionInvalid},
		{name: "custom empty", mode: "single", inputs: []string{input}, options: map[string]any{"preset": "custom"}, want: engine.ErrorCodeVideoEnhanceOptionInvalid},
		{name: "bad shakiness", mode: "single", inputs: []string{input}, options: map[string]any{"preset": "custom", "stabilize": true, "shakiness": 12}, want: engine.ErrorCodeVideoEnhanceOptionInvalid},
		{name: "unsupported input", mode: "single", inputs: []string{textInput}, want: engine.ErrorCodeVideoEnhanceInputUnsupported},
		{name: "missing filter", mode: "single", inputs: []string{input}, options: map[string]any{"preset": "custom", "deband": true}, filters: []string{"hqdn3d"}, want: engine.ErrorCodeVideoEnhanceFilterUnavailable},
		{name: "duration unavailable", mode: "single", inputs: []string{input}, metadata: inspect.VideoMetadata{VideoCodec: "h264", Width: 640, Height: 360}, want: engine.ErrorCodeVideoEnhanceDurationUnavailable},
		{name: "duration limit", mode: "single", inputs: []string{input}, metadata: inspect.VideoMetadata{DurationSeconds: engine.EnhanceMaxDurationSeconds + 1, VideoCodec: "h264", Width: 640, Height: 360}, want: engine.ErrorCodeVideoEnhanceDurationLimit},
		{name: "resolution limit", mode: "single", inputs: []string{input}, metadata: inspect.VideoMetadata{DurationSeconds: 10, VideoCodec: "h264", Width: 3840, Height: 2160}, want: engine.ErrorCodeVideoEnhanceResolutionLimit},
		{name: "mode invalid", mode: "merge", inputs: []string{input}, want: engine.ErrorCodeVideoEnhanceValidation},
		{name: "wrong input count", mode: "single", inputs: []string{input, input}, want: engine.ErrorCodeVideoEnhanceValidation},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			original := probeVideoMetadata
			t.Cleanup(func() { probeVideoMetadata = original })
			metadata := testCase.metadata
			if metadata == (inspect.VideoMetadata{}) {
				metadata = inspect.VideoMetadata{
					DurationSeconds: 10,
					Width:           1920,
					Height:          1080,
					VideoCodec:      "h264",
					AudioCodec:      "aac",
				}
			}
			probeVideoMetadata = func(context.Context, string) (inspect.VideoMetadata, bool) {
				return metadata, true
			}
			filters := testCase.filters
			if len(filters) == 0 {
				filters = []string{"vidstabdetect", "vidstabtransform", "yadif", "hqdn3d", "deband", "deflicker"}
			}
			tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, nil, enhanceTestFilterProbe(filters...))
			_, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoEnhance, testCase.mode, testCase.inputs, testCase.options))
			if planErr == nil || planErr.Code != testCase.want {
				t.Fatalf("expected %q, got %+v", testCase.want, planErr)
			}
		})
	}
}

func TestEnhancePlanAcceptsPortraitWithinCaps(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "portrait.mp4")
	writeVideoFixture(t, input)
	stubEnhanceToolMetadata(t, inspect.VideoMetadata{
		DurationSeconds: engine.EnhanceMaxDurationSeconds,
		Width:           1080,
		Height:          1920,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})
	tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, nil, enhanceTestFilterProbe())
	if _, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{input}, map[string]any{"preset": "banding"})); planErr != nil {
		t.Fatalf("portrait input within caps should plan: %v", planErr)
	}
}

func TestEnhanceExecuteSingleTwoPassAndProgress(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubEnhanceToolMetadata(t, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})
	source := inspect.VideoMetadata{DurationSeconds: 10, Width: 640, Height: 360, VideoCodec: "h264", AudioCodec: "aac"}
	stubEnhanceEngineMedia(t, input, source, source)

	runner := &enhanceToolRunner{progressLines: [][]float64{{50}, {50}}}
	tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, runner, enhanceTestFilterProbe())
	var progress []models.JobProgress
	item, execErr := tool.ExecuteSingleWithProgress(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{input}, nil), func(update models.JobProgress) {
		progress = append(progress, update)
	})
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success {
		t.Fatalf("item = %+v", item)
	}
	wantOutput := filepath.Join(dir, "clip_enhanced.mp4")
	if item.OutputPath != wantOutput {
		t.Fatalf("output = %q, want %q", item.OutputPath, wantOutput)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("ffmpeg calls = %d, want 2", len(runner.calls))
	}
	detectFilter := ""
	for _, arg := range runner.calls[0] {
		if strings.HasPrefix(arg, "vidstabdetect=") {
			detectFilter = arg
		}
	}
	if detectFilter == "" {
		t.Fatalf("pass 1 missing vidstabdetect: %v", runner.calls[0])
	}
	trfPath := strings.TrimPrefix(detectFilter, "vidstabdetect=shakiness=6:accuracy=15:result=")
	if _, statErr := os.Stat(filepath.Dir(trfPath)); !os.IsNotExist(statErr) {
		t.Fatalf("trf workspace not removed: %v", statErr)
	}
	encodeFilter := ""
	for index, arg := range runner.calls[1] {
		if arg == "-vf" && index+1 < len(runner.calls[1]) {
			encodeFilter = runner.calls[1][index+1]
		}
	}
	if !strings.HasPrefix(encodeFilter, "vidstabtransform=input=") {
		t.Fatalf("pass 2 filter = %q", encodeFilter)
	}
	if _, statErr := os.Stat(wantOutput); statErr != nil {
		t.Fatalf("output missing: %v", statErr)
	}
	stages := map[string]bool{}
	for _, update := range progress {
		stages[update.Stage] = true
	}
	for _, want := range []string{"enhance.detect", "enhance.encode", "enhance.done"} {
		if !stages[want] {
			t.Fatalf("progress stages missing %q: %+v", want, progress)
		}
	}
}

func TestEnhanceExecuteBatchPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.mp4")
	second := filepath.Join(dir, "second.mp4")
	writeVideoFixture(t, first)
	writeVideoFixture(t, second)
	stubEnhanceToolMetadata(t, inspect.VideoMetadata{
		DurationSeconds: 5,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})
	source := inspect.VideoMetadata{DurationSeconds: 5, Width: 640, Height: 360, VideoCodec: "h264", AudioCodec: "aac"}
	original := engine.EnhanceMediaProbe
	t.Cleanup(func() { engine.EnhanceMediaProbe = original })
	engine.EnhanceMediaProbe = func(_ context.Context, path string) (inspect.VideoMetadata, bool) {
		if path == first || path == second {
			return source, true
		}
		return source, true
	}

	runner := &enhanceToolRunner{fail: func(args []string) error {
		if hasArgSequence(args, second) {
			return errors.New("ffmpeg exploded")
		}
		return nil
	}}
	tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, runner, enhanceTestFilterProbe())
	items, batchErr := tool.ExecuteBatch(context.Background(), videoToolRequest(ToolIDVideoEnhance, "batch", []string{first, second}, map[string]any{"preset": "banding"}), nil)
	if batchErr == nil {
		t.Fatal("expected the batch to report the failed item")
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if !items[0].Success {
		t.Fatalf("first item failed: %+v", items[0])
	}
	if items[1].Success || items[1].Error == nil {
		t.Fatalf("second item should fail: %+v", items[1])
	}
	if items[1].Error.Code != engine.ErrorCodeVideoEnhanceFailed {
		t.Fatalf("second item code = %q, want %q", items[1].Error.Code, engine.ErrorCodeVideoEnhanceFailed)
	}
	if _, statErr := os.Stat(items[0].OutputPath); statErr != nil {
		t.Fatalf("first output missing: %v", statErr)
	}
	if _, statErr := os.Stat(items[1].OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("failed item must not publish output: %v", statErr)
	}
}

func TestEnhanceExecuteVerifyFailureIsTyped(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubEnhanceToolMetadata(t, inspect.VideoMetadata{
		DurationSeconds: 5,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})
	stubEnhanceEngineMedia(t, input,
		inspect.VideoMetadata{DurationSeconds: 5, Width: 640, Height: 360, VideoCodec: "h264", AudioCodec: "aac"},
		inspect.VideoMetadata{DurationSeconds: 5, Width: 640, Height: 360, VideoCodec: "h264"},
	)

	tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, &enhanceToolRunner{}, enhanceTestFilterProbe())
	item, execErr := tool.ExecuteSingle(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{input}, map[string]any{"preset": "banding"}))
	if execErr == nil || execErr.Code != engine.ErrorCodeVideoEnhanceVerifyFailed {
		t.Fatalf("expected verify failed, got %+v", execErr)
	}
	if item.Success {
		t.Fatalf("failed item = %+v", item)
	}
	if _, statErr := os.Stat(item.OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("verify failure must not publish output: %v", statErr)
	}
}

func TestEnhanceExecutePlanHonorsMutatedOutputPath(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeVideoFixture(t, input)
	stubEnhanceToolMetadata(t, inspect.VideoMetadata{
		DurationSeconds: 5,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})
	source := inspect.VideoMetadata{DurationSeconds: 5, Width: 640, Height: 360, VideoCodec: "h264", AudioCodec: "aac"}
	stubEnhanceEngineMedia(t, input, source, source)

	mutated := filepath.Join(dir, "custom-target.mp4")
	tool := NewEnhanceToolWithDeps(stubRuntimeProbe{}, &enhanceToolRunner{}, enhanceTestFilterProbe())
	plan, planErr := tool.Plan(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{input}, map[string]any{"preset": "banding"}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	plan.Outputs[0].OutputPath = mutated
	items, execErr := tool.ExecutePlan(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{input}, map[string]any{"preset": "banding"}), plan, nil)
	if execErr != nil {
		t.Fatalf("execute plan: %v", execErr)
	}
	if len(items) != 1 || items[0].OutputPath != mutated {
		t.Fatalf("items = %+v", items)
	}
	if _, statErr := os.Stat(mutated); statErr != nil {
		t.Fatalf("mutated output missing: %v", statErr)
	}
}

func requireEnhanceFFmpeg(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("skipping real ffmpeg enhancement tests in short mode")
	}
	for _, binary := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s is not available: %v", binary, err)
		}
	}
}

func generateEnhanceTestVideo(t *testing.T, path string, seconds float64) {
	t.Helper()

	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", fmt.Sprintf("testsrc=size=160x120:rate=10:duration=%.3f", seconds),
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=440:sample_rate=48000:duration=%.3f", seconds),
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "128k", "-shortest",
		path,
	}
	if output, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("generate test video: %v (%s)", err, strings.TrimSpace(string(output)))
	}
}

func TestEnhanceIntegrationRealFFmpegTwoPass(t *testing.T) {
	requireEnhanceFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	generateEnhanceTestVideo(t, input, 1)
	originalBytes, readErr := os.ReadFile(input)
	if readErr != nil {
		t.Fatalf("read input: %v", readErr)
	}

	filters := engine.NewFilterProbe(engine.ExecFilterLister{})
	tool := NewEnhanceToolWithDeps(engine.NewFFmpegRuntimeProbe(), &engine.ExecCommandRunner{}, filters)
	var stages []string
	item, execErr := tool.ExecuteSingleWithProgress(context.Background(), videoToolRequest(ToolIDVideoEnhance, "single", []string{input}, nil), func(update models.JobProgress) {
		stages = append(stages, update.Stage)
	})
	if execErr != nil {
		t.Fatalf("enhance: %v", execErr)
	}
	if want := filepath.Join(dir, "clip_enhanced.mp4"); item.OutputPath != want {
		t.Fatalf("output = %q, want %q", item.OutputPath, want)
	}
	probed, ok := inspect.ProbeVideoMetadata(context.Background(), item.OutputPath)
	if !ok {
		t.Fatal("output metadata could not be read")
	}
	if probed.VideoCodec != "h264" || probed.AudioCodec != "aac" {
		t.Fatalf("codecs = %q/%q, want h264/aac", probed.VideoCodec, probed.AudioCodec)
	}
	if probed.DurationSeconds < 0.5 || probed.DurationSeconds > 1.5 {
		t.Fatalf("duration = %.2f s, want about 1 s", probed.DurationSeconds)
	}
	afterBytes, _ := os.ReadFile(input)
	if string(afterBytes) != string(originalBytes) {
		t.Fatal("enhancement must not modify the input")
	}
	hasDetect, hasEncode := false, false
	for _, stage := range stages {
		if stage == "enhance.detect" {
			hasDetect = true
		}
		if stage == "enhance.encode" {
			hasEncode = true
		}
	}
	if !hasDetect || !hasEncode {
		t.Fatalf("progress stages = %v, want detect and encode", stages)
	}
}
