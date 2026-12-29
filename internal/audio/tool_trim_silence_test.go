package audio

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/audio/engine"
)

func stubDetectTrimPlan(t *testing.T, fn func(context.Context, string, float64, engine.TrimSilenceOptions) (engine.TrimPlan, *engine.AudioError)) {
	t.Helper()

	original := detectAudioTrimPlan
	t.Cleanup(func() {
		detectAudioTrimPlan = original
	})
	detectAudioTrimPlan = fn
}

func TestTrimSilencePlanSegmentsAndOutput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "talk.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 16, true)
	stubDetectTrimPlan(t, func(_ context.Context, _ string, duration float64, options engine.TrimSilenceOptions) (engine.TrimPlan, *engine.AudioError) {
		return engine.BuildTrimPlan([]engine.Silence{{Start: 4, End: 6}}, duration, options.PaddingSeconds)
	})
	probe, encoders := planDeps()
	tool := NewTrimSilenceToolWithDeps(probe, nil, encoders, filterProbe())

	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioTrimSilence, "single", []string{input}, map[string]any{
		"thresholdDb":       -55.0,
		"minSilenceSeconds": 0.4,
		"paddingSeconds":    0.1,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != filepath.Join(dir, "talk_trimmed.wav") {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if plan.EffectiveOptions["thresholdDb"] != -55.0 || plan.EffectiveOptions["minSilenceSeconds"] != 0.4 || plan.EffectiveOptions["paddingSeconds"] != 0.1 {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}
	trimPlans, ok := plan.EffectiveOptions["trimPlans"].([]map[string]any)
	if !ok || len(trimPlans) != 1 {
		t.Fatalf("trimPlans = %#v", plan.EffectiveOptions["trimPlans"])
	}
	if trimPlans[0]["trimmed"] != true {
		t.Fatalf("expected trimmed plan: %+v", trimPlans[0])
	}
	if len(plan.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", plan.Warnings)
	}
}

func TestTrimSilencePlanNoSilenceWarningAndCollision(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "talk.wav")
	writeAudioFixture(t, input)
	existing := filepath.Join(dir, "talk_trimmed.wav")
	writeAudioFixture(t, existing)
	stubAudioSourceDuration(t, 10, true)
	stubDetectTrimPlan(t, func(_ context.Context, _ string, duration float64, options engine.TrimSilenceOptions) (engine.TrimPlan, *engine.AudioError) {
		return engine.BuildTrimPlan(nil, duration, options.PaddingSeconds)
	})
	probe, encoders := planDeps()
	tool := NewTrimSilenceToolWithDeps(probe, nil, encoders, filterProbe())

	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioTrimSilence, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if want := filepath.Join(dir, "talk_trimmed-2.wav"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted {
		t.Fatalf("expected adjusted output: %+v", plan.Outputs[0])
	}
	joined := strings.Join(plan.Warnings, "\n")
	if !strings.Contains(joined, "no_silence_removed") {
		t.Fatalf("warnings = %v, want no_silence_removed", plan.Warnings)
	}
}

func TestTrimSilencePlanErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "talk.wav")
	writeAudioFixture(t, input)
	textInput := filepath.Join(dir, "notes.txt")
	writeAudioFixture(t, textInput)
	probe, encoders := planDeps()

	tests := []struct {
		name     string
		inputs   []string
		options  map[string]any
		setup    func(t *testing.T)
		filters  *engine.FilterProbe
		encoders *engine.EncoderProbe
		want     string
	}{
		{
			name:   "unsupported input",
			inputs: []string{textInput},
			want:   engine.ErrorCodeTrimSilenceInputUnsupported,
		},
		{
			name:    "invalid threshold",
			inputs:  []string{input},
			options: map[string]any{"thresholdDb": -10},
			want:    engine.ErrorCodeTrimSilenceOptionInvalid,
		},
		{
			name:    "format option rejected",
			inputs:  []string{input},
			options: map[string]any{"format": "mp3"},
			want:    engine.ErrorCodeTrimSilenceOptionInvalid,
		},
		{
			name:   "no speech",
			inputs: []string{input},
			setup: func(t *testing.T) {
				stubDetectTrimPlan(t, func(_ context.Context, _ string, _ float64, _ engine.TrimSilenceOptions) (engine.TrimPlan, *engine.AudioError) {
					return engine.TrimPlan{}, &engine.AudioError{Code: engine.ErrorCodeTrimSilenceNoSpeech, Message: "silent"}
				})
			},
			want: engine.ErrorCodeTrimSilenceNoSpeech,
		},
		{
			name:   "missing filter",
			inputs: []string{input},
			setup: func(t *testing.T) {
				stubDetectTrimPlan(t, func(_ context.Context, _ string, duration float64, options engine.TrimSilenceOptions) (engine.TrimPlan, *engine.AudioError) {
					return engine.BuildTrimPlan([]engine.Silence{{Start: 2, End: 4}}, duration, options.PaddingSeconds)
				})
			},
			filters: filterProbe("atrim", "asetpts"),
			want:    engine.ErrorCodeTrimSilenceFilterUnavailable,
		},
		{
			name:     "missing encoder",
			inputs:   []string{input},
			encoders: encoderProbe("libopus"),
			want:     engine.ErrorCodeTrimSilenceEncoderUnavailable,
		},
		{
			name:   "duration unavailable",
			inputs: []string{input},
			setup: func(t *testing.T) {
				stubAudioSourceDuration(t, 0, false)
			},
			want: engine.ErrorCodeTrimSilenceDurationUnavailable,
		},
		{
			name:   "duration limit",
			inputs: []string{input},
			setup: func(t *testing.T) {
				stubAudioSourceDuration(t, engine.MaxAudioDurationSeconds+1, true)
			},
			want: engine.ErrorCodeTrimSilenceDurationLimit,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			stubAudioSourceDuration(t, 12, true)
			stubDetectTrimPlan(t, func(_ context.Context, _ string, duration float64, options engine.TrimSilenceOptions) (engine.TrimPlan, *engine.AudioError) {
				return engine.BuildTrimPlan([]engine.Silence{{Start: 4, End: 6}}, duration, options.PaddingSeconds)
			})
			toolEncoders := encoders
			if testCase.encoders != nil {
				toolEncoders = testCase.encoders
			}
			toolFilters := filterProbe()
			if testCase.filters != nil {
				toolFilters = testCase.filters
			}
			if testCase.setup != nil {
				testCase.setup(t)
			}
			tool := NewTrimSilenceToolWithDeps(probe, nil, toolEncoders, toolFilters)
			_, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioTrimSilence, "single", testCase.inputs, testCase.options))
			if planErr == nil || planErr.Code != testCase.want {
				t.Fatalf("expected %q, got %+v", testCase.want, planErr)
			}
		})
	}
}

func TestTrimSilenceIntegrationRemovesSilenceGaps(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "speech.wav")
	generateSpeechWithPauses(t, input)
	originalBytes, readErr := os.ReadFile(input)
	if readErr != nil {
		t.Fatalf("read input: %v", readErr)
	}

	probe, encoders := planDeps()
	tool := NewTrimSilenceToolWithDeps(probe, nil, encoders, filterProbe())
	request := audioToolRequest(ToolIDAudioTrimSilence, "single", []string{input}, map[string]any{
		"thresholdDb":       -40.0,
		"minSilenceSeconds": 0.8,
		"paddingSeconds":    0.1,
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}

	items, execErr := tool.ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if want := filepath.Join(dir, "speech_trimmed.wav"); items[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", items[0].OutputPath, want)
	}
	probed := probeAudioOutput(t, items[0].OutputPath)
	if probed.Codec != "pcm_s16le" {
		t.Fatalf("codec = %q, want pcm_s16le", probed.Codec)
	}
	if probed.DurationSeconds >= 15 {
		t.Fatalf("trimmed duration = %.3f, want clearly shorter than 16s", probed.DurationSeconds)
	}
	if probed.DurationSeconds < 11 || probed.DurationSeconds > 13.5 {
		t.Fatalf("trimmed duration = %.3f, want about 12.4s", probed.DurationSeconds)
	}
	if items[0].Details["trimmed"] != true {
		t.Fatalf("details = %+v", items[0].Details)
	}
	afterBytes, _ := os.ReadFile(input)
	if string(afterBytes) != string(originalBytes) {
		t.Fatalf("trim silence must not modify the input")
	}
}

func TestTrimSilenceIntegrationNoSilenceStillOutputsCopy(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "tone.wav")
	generateSineWAV(t, input, 2)

	probe, encoders := planDeps()
	tool := NewTrimSilenceToolWithDeps(probe, nil, encoders, filterProbe())
	item, itemErr := tool.ExecuteSingle(context.Background(), audioToolRequest(ToolIDAudioTrimSilence, "single", []string{input}, nil))
	if itemErr != nil {
		t.Fatalf("trim silence: %v", itemErr)
	}
	if item.Details["noSilenceRemoved"] != true || item.Details["trimmed"] != false {
		t.Fatalf("details = %+v", item.Details)
	}
	probed := probeAudioOutput(t, item.OutputPath)
	if probed.Codec != "pcm_s16le" {
		t.Fatalf("codec = %q, want pcm_s16le", probed.Codec)
	}
	assertDurationNear(t, probed.DurationSeconds, 2)
}
