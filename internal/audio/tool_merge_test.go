package audio

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/audio/engine"
)

func TestMergePlanConcatAndCollision(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.wav")
	second := filepath.Join(dir, "second.mp3")
	writeAudioFixture(t, first)
	writeAudioFixture(t, second)
	existing := filepath.Join(dir, "first_merged.wav")
	writeAudioFixture(t, existing)
	stubAudioSourceDurations(t, map[string]float64{first: 2, second: 3})
	probe, encoders := planDeps()
	tool := NewMergeToolWithDeps(probe, nil, encoders, filterProbe())

	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioMerge, "single", []string{first, second}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if want := filepath.Join(dir, "first_merged-2.wav"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Warnings) == 0 {
		t.Fatalf("expected adjusted warning, got %+v", plan.Outputs[0])
	}
	if plan.EffectiveOptions["mode"] != engine.MergeModeConcat {
		t.Fatalf("mode = %#v", plan.EffectiveOptions["mode"])
	}
	if plan.EffectiveOptions["outputFormat"] != "wav" {
		t.Fatalf("outputFormat = %#v", plan.EffectiveOptions["outputFormat"])
	}
	durations, ok := plan.EffectiveOptions["inputDurations"].([]float64)
	if !ok || len(durations) != 2 || durations[0] != 2 || durations[1] != 3 {
		t.Fatalf("durations = %#v", plan.EffectiveOptions["inputDurations"])
	}
	if plan.EffectiveOptions["expectedDurationSeconds"] != 5.0 {
		t.Fatalf("expectedDuration = %#v", plan.EffectiveOptions["expectedDurationSeconds"])
	}
}

func TestMergePlanMixUsesLongestAndPreservesFirstContainer(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.mp3")
	second := filepath.Join(dir, "second.wav")
	writeAudioFixture(t, first)
	writeAudioFixture(t, second)
	stubAudioSourceDurations(t, map[string]float64{first: 2, second: 5})
	probe, encoders := planDeps()
	tool := NewMergeToolWithDeps(probe, nil, encoders, filterProbe())

	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioMerge, "single", []string{first, second}, map[string]any{
		"mode":           "mix",
		"fadeInSeconds":  0.5,
		"fadeOutSeconds": 1.0,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if want := filepath.Join(dir, "first_merged.mp3"); plan.Outputs[0].OutputPath != want {
		t.Fatalf("output = %q, want %q", plan.Outputs[0].OutputPath, want)
	}
	if plan.EffectiveOptions["expectedDurationSeconds"] != 5.0 {
		t.Fatalf("expectedDuration = %#v", plan.EffectiveOptions["expectedDurationSeconds"])
	}
	if plan.EffectiveOptions["mixNormalize"] != false {
		t.Fatalf("mixNormalize = %#v", plan.EffectiveOptions["mixNormalize"])
	}
}

func TestMergePlanValidationErrors(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.wav")
	second := filepath.Join(dir, "second.wav")
	writeAudioFixture(t, first)
	writeAudioFixture(t, second)
	textPath := filepath.Join(dir, "notes.txt")
	writeAudioFixture(t, textPath)
	missing := filepath.Join(dir, "missing.wav")

	probe, encoders := planDeps()

	many := make([]string, engine.MaxMergeInputs+1)
	for index := range many {
		many[index] = first
	}

	tests := []struct {
		name     string
		mode     string
		inputs   []string
		options  map[string]any
		setup    func(t *testing.T)
		encoders *engine.EncoderProbe
		filters  *engine.FilterProbe
		want     string
	}{
		{name: "mode must be single", mode: "batch", inputs: []string{first, second}, want: engine.ErrorCodeValidation},
		{name: "one input", mode: "single", inputs: []string{first}, want: engine.ErrorCodeMergeInputRequired},
		{name: "too many inputs", mode: "single", inputs: many, want: engine.ErrorCodeMergeInputLimit},
		{name: "unsupported input", mode: "single", inputs: []string{first, textPath}, want: engine.ErrorCodeMergeInputUnsupported},
		{name: "missing input", mode: "single", inputs: []string{first, missing}, want: engine.ErrorCodeInputNotFound},
		{
			name:    "invalid mode",
			mode:    "single",
			inputs:  []string{first, second},
			options: map[string]any{"mode": "overlay"},
			want:    engine.ErrorCodeMergeOptionInvalid,
		},
		{
			name:    "invalid fade",
			mode:    "single",
			inputs:  []string{first, second},
			options: map[string]any{"fadeInSeconds": 61},
			want:    engine.ErrorCodeMergeOptionInvalid,
		},
		{
			name:    "fades exceed output",
			mode:    "single",
			inputs:  []string{first, second},
			options: map[string]any{"fadeInSeconds": 2.5, "fadeOutSeconds": 2},
			want:    engine.ErrorCodeMergeOptionInvalid,
		},
		{
			name:   "duration unavailable",
			mode:   "single",
			inputs: []string{first, second},
			setup: func(t *testing.T) {
				stubAudioSourceDurations(t, map[string]float64{first: 2})
			},
			want: engine.ErrorCodeMergeDurationUnavailable,
		},
		{
			name:   "duration limit",
			mode:   "single",
			inputs: []string{first, second},
			setup: func(t *testing.T) {
				stubAudioSourceDurations(t, map[string]float64{first: engine.MaxAudioDurationSeconds, second: 1})
			},
			want: engine.ErrorCodeMergeDurationLimit,
		},
		{
			name:     "missing encoder",
			mode:     "single",
			inputs:   []string{first, second},
			encoders: encoderProbe("libopus"),
			want:     engine.ErrorCodeMergeEncoderUnavailable,
		},
		{
			name:    "missing fade filter",
			mode:    "single",
			inputs:  []string{first, second},
			options: map[string]any{"fadeInSeconds": 0.5},
			filters: filterProbe("concat"),
			want:    engine.ErrorCodeMergeFilterUnavailable,
		},
		{
			name:    "missing mix filter",
			mode:    "single",
			inputs:  []string{first, second},
			options: map[string]any{"mode": "mix"},
			filters: filterProbe("concat"),
			want:    engine.ErrorCodeMergeFilterUnavailable,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			stubAudioSourceDurations(t, map[string]float64{first: 2, second: 2})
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
			tool := NewMergeToolWithDeps(probe, nil, toolEncoders, toolFilters)
			mode := testCase.mode
			_, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioMerge, mode, testCase.inputs, testCase.options))
			if planErr == nil || planErr.Code != testCase.want {
				t.Fatalf("expected %q, got %+v", testCase.want, planErr)
			}
		})
	}
}

func TestMergeIntegrationConcatAndMix(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	firstWAV := filepath.Join(dir, "first.wav")
	secondMP3 := filepath.Join(dir, "second.mp3")
	firstMP3 := filepath.Join(dir, "lead.mp3")
	generateSineWAV(t, firstWAV, 2)
	generateLongSineMP3(t, secondMP3, 1)
	generateLongSineMP3(t, firstMP3, 1)

	probe, encoders := planDeps()
	tool := NewMergeToolWithDeps(probe, nil, encoders, filterProbe())

	t.Run("concat wav and mp3", func(t *testing.T) {
		item, itemErr := tool.ExecuteSingle(context.Background(), audioToolRequest(ToolIDAudioMerge, "single", []string{firstWAV, secondMP3}, map[string]any{
			"mode":           "concat",
			"fadeInSeconds":  0.2,
			"fadeOutSeconds": 0.2,
		}))
		if itemErr != nil {
			t.Fatalf("merge concat: %v", itemErr)
		}
		if want := filepath.Join(dir, "first_merged.wav"); item.OutputPath != want {
			t.Fatalf("output = %q, want %q", item.OutputPath, want)
		}
		probed := probeAudioOutput(t, item.OutputPath)
		if probed.Codec != "pcm_s16le" {
			t.Fatalf("codec = %q, want pcm_s16le", probed.Codec)
		}
		assertDurationNear(t, probed.DurationSeconds, 3)
	})

	t.Run("mix wav and mp3", func(t *testing.T) {
		item, itemErr := tool.ExecuteSingle(context.Background(), audioToolRequest(ToolIDAudioMerge, "single", []string{firstWAV, secondMP3}, map[string]any{
			"mode": "mix",
		}))
		if itemErr != nil {
			t.Fatalf("merge mix: %v", itemErr)
		}
		// The mix output uses a different plan output name after the concat
		// output exists: first_merged-2.wav.
		if want := filepath.Join(dir, "first_merged-2.wav"); item.OutputPath != want {
			t.Fatalf("output = %q, want %q", item.OutputPath, want)
		}
		probed := probeAudioOutput(t, item.OutputPath)
		if probed.Codec != "pcm_s16le" {
			t.Fatalf("codec = %q, want pcm_s16le", probed.Codec)
		}
		assertDurationNear(t, probed.DurationSeconds, 2)
	})

	t.Run("first input mp3 preserves mp3 output", func(t *testing.T) {
		item, itemErr := tool.ExecuteSingle(context.Background(), audioToolRequest(ToolIDAudioMerge, "single", []string{firstMP3, firstWAV}, map[string]any{
			"mode": "concat",
		}))
		if itemErr != nil {
			t.Fatalf("merge mp3 first: %v", itemErr)
		}
		if want := filepath.Join(dir, "lead_merged.mp3"); item.OutputPath != want {
			t.Fatalf("output = %q, want %q", item.OutputPath, want)
		}
		probed := probeAudioOutput(t, item.OutputPath)
		if probed.Codec != "mp3" {
			t.Fatalf("codec = %q, want mp3", probed.Codec)
		}
		assertDurationNear(t, probed.DurationSeconds, 3)
	})
}

func TestMergeIntegrationInputsStayUntouched(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	first := filepath.Join(dir, "a.wav")
	second := filepath.Join(dir, "b.wav")
	generateSineWAV(t, first, 1)
	generateSineWAV(t, second, 1)
	beforeFirst, _ := os.ReadFile(first)
	beforeSecond, _ := os.ReadFile(second)

	probe, encoders := planDeps()
	tool := NewMergeToolWithDeps(probe, nil, encoders, filterProbe())
	item, itemErr := tool.ExecuteSingle(context.Background(), audioToolRequest(ToolIDAudioMerge, "single", []string{first, second}, nil))
	if itemErr != nil {
		t.Fatalf("merge: %v", itemErr)
	}
	if _, statErr := os.Stat(item.OutputPath); statErr != nil {
		t.Fatalf("output missing: %v", statErr)
	}
	afterFirst, _ := os.ReadFile(first)
	afterSecond, _ := os.ReadFile(second)
	if string(beforeFirst) != string(afterFirst) || string(beforeSecond) != string(afterSecond) {
		t.Fatalf("merge must not modify its inputs")
	}
	if item.Details["inputCount"] != 2 {
		t.Fatalf("details = %+v", item.Details)
	}
}
