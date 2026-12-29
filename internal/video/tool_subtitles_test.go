package video

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/subtitles"
	"fileforge-desktop/internal/video/engine"
)

func writeSubtitleFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture %s: %v", path, err)
	}
}

const subtitleSRTFixture = "1\n00:00:01,000 --> 00:00:02,000\nHello\n"

func TestSubtitlesToolManifest(t *testing.T) {
	manifest := NewSubtitlesTool().Manifest()
	if manifest.ToolID != ToolIDVideoSubtitles || manifest.Domain != "video" {
		t.Fatalf("manifest = %+v", manifest)
	}
	if !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatalf("single=%v batch=%v, want both true", manifest.SupportsSingle, manifest.SupportsBatch)
	}
	wantInputs := []string{"srt", "vtt", "ass", "ssa"}
	wantOutputs := []string{"srt", "vtt", "ass"}
	if strings.Join(manifest.InputExtensions, ",") != strings.Join(wantInputs, ",") {
		t.Fatalf("input extensions = %v", manifest.InputExtensions)
	}
	if strings.Join(manifest.OutputExtensions, ",") != strings.Join(wantOutputs, ",") {
		t.Fatalf("output extensions = %v", manifest.OutputExtensions)
	}
	if len(manifest.RuntimeDeps) != 0 {
		t.Fatalf("runtime deps = %v, want none", manifest.RuntimeDeps)
	}
	if state := NewSubtitlesTool().RuntimeState(context.Background()); !state.Healthy || state.Status != "enabled" {
		t.Fatalf("runtime state = %+v", state)
	}
}

func TestSubtitlesPlanConvertNamingAndCollisions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	writeSubtitleFixture(t, input, subtitleSRTFixture)

	plan, planErr := NewSubtitlesTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"mode": "convert", "format": "vtt"},
	})
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	wantOutput := filepath.Join(dir, "clip.vtt")
	if plan.Outputs[0].OutputPath != wantOutput {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, wantOutput)
	}
	if _, statErr := os.Stat(wantOutput); !os.IsNotExist(statErr) {
		t.Fatal("plan must not write the output")
	}
	if plan.EffectiveOptions["mode"] != "convert" || plan.EffectiveOptions["format"] != "vtt" {
		t.Fatalf("effective = %#v", plan.EffectiveOptions)
	}

	// Same-format conversion keeps the input untouched by resolving -2.
	samePlan, sameErr := NewSubtitlesTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"format": "srt"},
	})
	if sameErr != nil {
		t.Fatalf("same-format plan: %v", sameErr)
	}
	if want := filepath.Join(dir, "clip-2.srt"); samePlan.Outputs[0].OutputPath != want {
		t.Fatalf("same-format output = %q, want %q", samePlan.Outputs[0].OutputPath, want)
	}
	if !samePlan.Outputs[0].Adjusted {
		t.Fatalf("same-format plan should be adjusted: %+v", samePlan.Outputs[0])
	}

	// Existing output collides and gets a -2 suffix with a warning.
	writeSubtitleFixture(t, filepath.Join(dir, "clip.vtt"), "existing")
	collisionPlan, collisionErr := NewSubtitlesTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"format": "vtt"},
	})
	if collisionErr != nil {
		t.Fatalf("collision plan: %v", collisionErr)
	}
	if want := filepath.Join(dir, "clip-2.vtt"); collisionPlan.Outputs[0].OutputPath != want {
		t.Fatalf("collision output = %q, want %q", collisionPlan.Outputs[0].OutputPath, want)
	}
	if !collisionPlan.Outputs[0].Adjusted || len(collisionPlan.Warnings) == 0 {
		t.Fatalf("collision plan warnings = %+v", collisionPlan)
	}
}

func TestSubtitlesPlanRetimeAndFixNaming(t *testing.T) {
	dir := t.TempDir()
	srt := filepath.Join(dir, "clip.srt")
	ssa := filepath.Join(dir, "legacy.ssa")
	writeSubtitleFixture(t, srt, subtitleSRTFixture)
	writeSubtitleFixture(t, ssa, "[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,Hi\n")

	retimePlan, retimeErr := NewSubtitlesTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "batch",
		InputPaths: []string{srt, ssa},
		Options:    map[string]any{"mode": "retime", "offsetSeconds": 1.0},
	})
	if retimeErr != nil {
		t.Fatalf("retime plan: %v", retimeErr)
	}
	if len(retimePlan.Outputs) != 2 {
		t.Fatalf("outputs = %+v", retimePlan.Outputs)
	}
	if want := filepath.Join(dir, "clip_retimed.srt"); retimePlan.Outputs[0].OutputPath != want {
		t.Fatalf("retime output = %q, want %q", retimePlan.Outputs[0].OutputPath, want)
	}
	if want := filepath.Join(dir, "legacy_retimed.ass"); retimePlan.Outputs[1].OutputPath != want {
		t.Fatalf("ssa retime output = %q, want %q", retimePlan.Outputs[1].OutputPath, want)
	}
	if retimePlan.EffectiveOptions["mode"] != "retime" || retimePlan.EffectiveOptions["scaleFactor"] != 1.0 {
		t.Fatalf("effective = %#v", retimePlan.EffectiveOptions)
	}
	if _, exists := retimePlan.EffectiveOptions["format"]; exists {
		t.Fatalf("retime effective must not carry format: %#v", retimePlan.EffectiveOptions)
	}

	fixPlan, fixErr := NewSubtitlesTool().Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{srt},
		Options:    map[string]any{"mode": "fix", "dropEmpty": false},
	})
	if fixErr != nil {
		t.Fatalf("fix plan: %v", fixErr)
	}
	if want := filepath.Join(dir, "clip_fixed.srt"); fixPlan.Outputs[0].OutputPath != want {
		t.Fatalf("fix output = %q, want %q", fixPlan.Outputs[0].OutputPath, want)
	}
	if fixPlan.EffectiveOptions["fixOverlaps"] != true || fixPlan.EffectiveOptions["dropEmpty"] != false {
		t.Fatalf("fix effective = %#v", fixPlan.EffectiveOptions)
	}
}

func TestSubtitlesPlanValidation(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	writeSubtitleFixture(t, input, subtitleSRTFixture)
	unsupported := filepath.Join(dir, "notes.txt")
	writeSubtitleFixture(t, unsupported, "hello")
	dirAsInput := filepath.Join(dir, "folder.srt")
	if err := os.Mkdir(dirAsInput, 0o755); err != nil {
		t.Fatal(err)
	}
	parentFile := filepath.Join(dir, "not-a-folder")
	writeSubtitleFixture(t, parentFile, "x")

	cases := []struct {
		name     string
		mode     string
		inputs   []string
		output   string
		options  map[string]any
		wantCode string
	}{
		{name: "invalid job mode", mode: "merge", inputs: []string{input}, options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleValidation},
		{name: "single count", mode: "single", inputs: []string{input, input}, options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleValidation},
		{name: "batch empty", mode: "batch", inputs: nil, options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleValidation},
		{name: "empty path", mode: "single", inputs: []string{"  "}, options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleValidation},
		{name: "missing format", mode: "single", inputs: []string{input}, options: nil, wantCode: engine.ErrorCodeVideoSubtitleFormatInvalid},
		{name: "bad format", mode: "single", inputs: []string{input}, options: map[string]any{"format": "txt"}, wantCode: engine.ErrorCodeVideoSubtitleFormatInvalid},
		{name: "bad mode option", mode: "single", inputs: []string{input}, options: map[string]any{"mode": "nope"}, wantCode: engine.ErrorCodeVideoSubtitleModeInvalid},
		{name: "unknown key", mode: "single", inputs: []string{input}, options: map[string]any{"format": "vtt", "zoom": 2}, wantCode: engine.ErrorCodeVideoSubtitleOptionInvalid},
		{name: "inapplicable key", mode: "single", inputs: []string{input}, options: map[string]any{"mode": "retime", "offsetSeconds": 1, "format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleOptionInvalid},
		{name: "retime defaults", mode: "single", inputs: []string{input}, options: map[string]any{"mode": "retime"}, wantCode: engine.ErrorCodeVideoSubtitleOptionInvalid},
		{name: "fix both false", mode: "single", inputs: []string{input}, options: map[string]any{"mode": "fix", "fixOverlaps": false, "dropEmpty": false}, wantCode: engine.ErrorCodeVideoSubtitleOptionInvalid},
		{name: "missing input", mode: "single", inputs: []string{filepath.Join(dir, "missing.srt")}, options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleInputNotFound},
		{name: "unsupported input", mode: "single", inputs: []string{unsupported}, options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleInputUnsupported},
		{name: "folder input", mode: "single", inputs: []string{dirAsInput}, options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleInputUnsupported},
		{name: "output dir missing", mode: "single", inputs: []string{input}, output: filepath.Join(dir, "missing"), options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleOutputDirNotFound},
		{name: "output dir is file", mode: "single", inputs: []string{input}, output: parentFile, options: map[string]any{"format": "vtt"}, wantCode: engine.ErrorCodeVideoSubtitleOutputDirNotDirectory},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, planErr := NewSubtitlesTool().Plan(context.Background(), models.JobRequest{
				ToolID:     ToolIDVideoSubtitles,
				Mode:       tc.mode,
				InputPaths: tc.inputs,
				OutputDir:  tc.output,
				Options:    tc.options,
			})
			if planErr == nil || planErr.Code != tc.wantCode {
				t.Fatalf("expected %q, got %+v", tc.wantCode, planErr)
			}
		})
	}
}

func TestSubtitlesExecuteConvertSingle(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	writeSubtitleFixture(t, input, "1\n00:00:01,000 --> 00:00:02,000\nHello\nworld\n")

	tool := NewSubtitlesTool()
	req := models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"format": "vtt"},
	}
	var progress []models.JobProgress
	item, execErr := tool.ExecuteSingleWithProgress(context.Background(), req, func(update models.JobProgress) {
		progress = append(progress, update)
	})
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success {
		t.Fatalf("item = %+v", item)
	}
	wantOutput := filepath.Join(dir, "clip.vtt")
	if item.OutputPath != wantOutput || item.OutputCount != 1 {
		t.Fatalf("item output = %+v", item)
	}
	payload, _ := os.ReadFile(wantOutput)
	if !strings.HasPrefix(string(payload), "WEBVTT\n\n") {
		t.Fatalf("output = %q", payload)
	}
	if item.Details["inputFormat"] != "srt" || item.Details["outputFormat"] != "vtt" || item.Details["outputCues"] != 1 {
		t.Fatalf("details = %#v", item.Details)
	}
	if !strings.Contains(item.Message, "Converted 1 cue") {
		t.Fatalf("message = %q", item.Message)
	}
	if len(progress) != 1 || progress[0].Stage != "subtitles.done" || progress[0].Current != 100 {
		t.Fatalf("progress = %+v", progress)
	}
}

func TestSubtitlesExecuteRetimeAndFix(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	writeSubtitleFixture(t, input, "1\n00:00:03,000 --> 00:00:04,000\nlate\n\n2\n00:00:00,000 --> 00:00:05,000\nearly\n")

	tool := NewSubtitlesTool()
	retimedItem, retimeErr := tool.ExecuteSingle(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"mode": "retime", "offsetSeconds": 2.0, "scaleFactor": 0.5},
	})
	if retimeErr != nil {
		t.Fatalf("retime: %v", retimeErr)
	}
	if !retimedItem.Success || !strings.Contains(retimedItem.OutputPath, "clip_retimed.srt") {
		t.Fatalf("retimed item = %+v", retimedItem)
	}
	payload, _ := os.ReadFile(retimedItem.OutputPath)
	if !strings.Contains(string(payload), "00:00:03,500 --> 00:00:04,000") || !strings.Contains(string(payload), "00:00:02,000 --> 00:00:04,500") {
		t.Fatalf("retimed output = %q", payload)
	}

	fixedItem, fixErr := tool.ExecuteSingle(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"mode": "fix"},
	})
	if fixErr != nil {
		t.Fatalf("fix: %v", fixErr)
	}
	if !fixedItem.Success || fixedItem.Details["overlapsFixed"] != 1 || fixedItem.Details["orderFixed"] != true {
		t.Fatalf("fixed item = %+v", fixedItem)
	}
	fixedPayload, _ := os.ReadFile(fixedItem.OutputPath)
	if !strings.Contains(string(fixedPayload), "00:00:00,000 --> 00:00:03,000\nearly\n\n2\n00:00:03,000 --> 00:00:04,000\nlate\n") {
		t.Fatalf("fixed output = %q", fixedPayload)
	}

	clean := filepath.Join(dir, "clean.srt")
	writeSubtitleFixture(t, clean, subtitleSRTFixture)
	noopItem, noopErr := tool.ExecuteSingle(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{clean},
		Options:    map[string]any{"mode": "fix"},
	})
	if noopErr != nil {
		t.Fatalf("no-op fix: %v", noopErr)
	}
	if !noopItem.Success || noopItem.Details["changed"] != false || !strings.Contains(noopItem.Message, "No changes were needed") {
		t.Fatalf("no-op item = %+v", noopItem)
	}
	warnings, _ := noopItem.Details["warnings"].([]string)
	if len(warnings) == 0 || !strings.Contains(strings.Join(warnings, " "), "No changes were needed") {
		t.Fatalf("no-op warnings = %#v", noopItem.Details["warnings"])
	}
	if _, statErr := os.Stat(noopItem.OutputPath); statErr != nil {
		t.Fatalf("no-op fix copy missing: %v", statErr)
	}
}

func TestSubtitlesExecuteBatchPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.srt")
	bad := filepath.Join(dir, "bad.vtt")
	writeSubtitleFixture(t, good, subtitleSRTFixture)
	writeSubtitleFixture(t, bad, "this is not a WebVTT file")

	tool := NewSubtitlesTool()
	items, batchErr := tool.ExecuteBatch(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "batch",
		InputPaths: []string{good, bad},
		Options:    map[string]any{"format": "ass"},
	}, nil)
	if batchErr == nil {
		t.Fatal("expected batch error for malformed item")
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v", items)
	}
	if !items[0].Success {
		t.Fatalf("first item failed: %+v", items[0])
	}
	if items[1].Success || items[1].Error == nil || items[1].Error.Code != engine.ErrorCodeVideoSubtitleParseFailed {
		t.Fatalf("second item = %+v", items[1])
	}
	if _, statErr := os.Stat(items[0].OutputPath); statErr != nil {
		t.Fatalf("first output missing: %v", statErr)
	}
	if _, statErr := os.Stat(items[1].OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("failed output must not exist: %v", statErr)
	}
}

func TestSubtitlesExecutePlanMutatedPathAndModes(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	writeSubtitleFixture(t, input, subtitleSRTFixture)
	tool := NewSubtitlesTool()
	plan, planErr := tool.Plan(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"format": "vtt"},
	})
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	mutated := filepath.Join(dir, "custom-target.vtt")
	plan.Outputs[0].OutputPath = mutated
	items, execErr := tool.ExecutePlan(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"format": "vtt"},
	}, plan, nil)
	if execErr != nil {
		t.Fatalf("execute plan: %v", execErr)
	}
	if len(items) != 1 || items[0].OutputPath != mutated {
		t.Fatalf("items = %+v", items)
	}
	if _, statErr := os.Stat(mutated); statErr != nil {
		t.Fatalf("mutated output missing: %v", statErr)
	}

	// ExecuteBatch must refuse a non-batch request through Plan.
	if _, err := tool.ExecuteBatch(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "merge",
		InputPaths: []string{input},
		Options:    map[string]any{"format": "vtt"},
	}, nil); err == nil {
		t.Fatal("expected ExecuteBatch to reject invalid mode")
	}
}

func TestSubtitlesExecuteCancellationAndVerifyFailure(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	writeSubtitleFixture(t, input, subtitleSRTFixture)
	tool := NewSubtitlesTool()
	req := models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"format": "vtt"},
	}
	plan, planErr := tool.Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	items, cancelErr := tool.ExecutePlan(ctx, req, plan, nil)
	if cancelErr == nil || cancelErr.Code != engine.ErrorCodeVideoSubtitleCancelled {
		t.Fatalf("cancel error = %+v", cancelErr)
	}
	if len(items) != 0 {
		t.Fatalf("canceled before start should not produce items: %+v", items)
	}
	if _, statErr := os.Stat(plan.Outputs[0].OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("canceled run wrote output: %v", statErr)
	}

	// Output created after planning is never overwritten, even when the
	// original plan is replayed directly.
	if err := os.WriteFile(plan.Outputs[0].OutputPath, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	staleItems, existsErr := tool.ExecutePlan(context.Background(), req, plan, nil)
	if existsErr == nil || existsErr.Code != engine.ErrorCodeVideoSubtitleOutputExists {
		t.Fatalf("expected OUTPUT_EXISTS, got %+v", existsErr)
	}
	if len(staleItems) != 1 || staleItems[0].Success {
		t.Fatalf("stale plan items = %+v", staleItems)
	}
	if content, _ := os.ReadFile(plan.Outputs[0].OutputPath); string(content) != "keep" {
		t.Fatal("existing output was overwritten")
	}
}

func TestSubtitlesExecuteVerifyFailureInTool(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.srt")
	writeSubtitleFixture(t, input, subtitleSRTFixture)
	original := engine.SubtitleVerificationParser
	t.Cleanup(func() { engine.SubtitleVerificationParser = original })
	engine.SubtitleVerificationParser = func([]byte, subtitles.Format) (int, error) {
		return 0, errors.New("forced verify failure")
	}
	item, execErr := NewSubtitlesTool().ExecuteSingle(context.Background(), models.JobRequest{
		ToolID:     ToolIDVideoSubtitles,
		Mode:       "single",
		InputPaths: []string{input},
		Options:    map[string]any{"format": "vtt"},
	})
	if execErr == nil || execErr.Code != engine.ErrorCodeVideoSubtitleVerifyFailed {
		t.Fatalf("expected VERIFY_FAILED, got %+v", execErr)
	}
	if item.Success {
		t.Fatalf("failed item marked successful: %+v", item)
	}
	if _, statErr := os.Stat(item.OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("verify failure wrote output: %v", statErr)
	}
}
