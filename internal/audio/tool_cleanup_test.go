package audio

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/audio/engine"
)

func TestCleanupPlanDefaultsAndCollision(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	writeAudioFixture(t, input)
	existing := filepath.Join(dir, "voice_cleaned.wav")
	writeAudioFixture(t, existing)

	stubAudioSourceDuration(t, 120, true)
	probe, encoders := planDeps()
	tool := NewCleanupToolWithDeps(probe, nil, encoders, filterProbe())

	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioCleanup, "single", []string{input}, nil))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	output := plan.Outputs[0]
	if want := filepath.Join(dir, "voice_cleaned-2.wav"); output.OutputPath != want {
		t.Fatalf("output = %q, want %q", output.OutputPath, want)
	}
	if !output.Adjusted || len(output.Warnings) == 0 {
		t.Fatalf("expected an adjusted warning, got %+v", output)
	}
	if plan.EffectiveOptions["preset"] != engine.CleanupPresetVoice {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}
	if _, statErr := os.Stat(input); statErr != nil {
		t.Fatalf("input missing after plan: %v", statErr)
	}
}

func TestCleanupPlanCustomPreservesOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	writeAudioFixture(t, input)
	stubAudioSourceDuration(t, 60, true)
	probe, encoders := planDeps()
	tool := NewCleanupToolWithDeps(probe, nil, encoders, filterProbe())

	plan, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioCleanup, "single", []string{input}, map[string]any{
		"preset":          "custom",
		"denoise":         true,
		"denoiseStrength": 70.0,
		"humFrequency":    "50",
		"noiseGate":       true,
		"declick":         true,
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	for key, want := range map[string]any{
		"preset":          "custom",
		"denoise":         true,
		"denoiseStrength": 70,
		"humFrequency":    "50",
		"noiseGate":       true,
		"declick":         true,
	} {
		got := plan.EffectiveOptions[key]
		if key == "denoiseStrength" {
			if value, err := got.(int); !err || value != 70 {
				t.Fatalf("denoiseStrength = %#v, want 70", got)
			}
			continue
		}
		if got != want {
			t.Fatalf("%s = %#v, want %#v", key, got, want)
		}
	}
}

func TestCleanupPlanValidationErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	writeAudioFixture(t, input)
	textInput := filepath.Join(dir, "notes.txt")
	writeAudioFixture(t, textInput)

	probe, encoders := planDeps()

	tests := []struct {
		name    string
		inputs  []string
		options map[string]any
		setup   func(t *testing.T)
		want    string
	}{
		{
			name:   "unsupported input",
			inputs: []string{textInput},
			want:   engine.ErrorCodeCleanupInputUnsupported,
		},
		{
			name:    "invalid preset",
			inputs:  []string{input},
			options: map[string]any{"preset": "studio"},
			want:    engine.ErrorCodeCleanupOptionInvalid,
		},
		{
			name:    "preset with custom key",
			inputs:  []string{input},
			options: map[string]any{"preset": "voice", "denoise": true},
			want:    engine.ErrorCodeCleanupOptionInvalid,
		},
		{
			name:    "format option rejected",
			inputs:  []string{input},
			options: map[string]any{"format": "mp3"},
			want:    engine.ErrorCodeCleanupOptionInvalid,
		},
		{
			name:    "missing filter",
			inputs:  []string{input},
			options: map[string]any{"preset": "custom", "declick": true},
			want:    engine.ErrorCodeCleanupFilterUnavailable,
		},
		{
			name:    "missing encoder",
			inputs:  []string{input},
			options: nil,
			want:    engine.ErrorCodeCleanupEncoderUnavailable,
		},
		{
			name:    "duration unavailable",
			inputs:  []string{input},
			options: nil,
			setup: func(t *testing.T) {
				stubAudioSourceDuration(t, 0, false)
			},
			want: engine.ErrorCodeCleanupDurationUnavailable,
		},
		{
			name:    "duration limit",
			inputs:  []string{input},
			options: nil,
			setup: func(t *testing.T) {
				stubAudioSourceDuration(t, engine.MaxAudioDurationSeconds+1, true)
			},
			want: engine.ErrorCodeCleanupDurationLimit,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			stubAudioSourceDuration(t, 60, true)
			toolEncoders := encoders
			toolFilters := filterProbe()
			if testCase.name == "missing filter" {
				toolFilters = filterProbe("afftdn")
			}
			if testCase.name == "missing encoder" {
				toolEncoders = encoderProbe("libopus")
			}
			if testCase.setup != nil {
				testCase.setup(t)
			}
			tool := NewCleanupToolWithDeps(probe, nil, toolEncoders, toolFilters)
			_, planErr := tool.Plan(context.Background(), audioToolRequest(ToolIDAudioCleanup, "single", testCase.inputs, testCase.options))
			if planErr == nil || planErr.Code != testCase.want {
				t.Fatalf("expected %q, got %+v", testCase.want, planErr)
			}
		})
	}
}

func TestCleanupIntegrationVoiceAndMp3(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	wavInput := filepath.Join(dir, "voice.wav")
	generateSineWAV(t, wavInput, 2)
	originalBytes, readErr := os.ReadFile(wavInput)
	if readErr != nil {
		t.Fatalf("read input: %v", readErr)
	}

	probe, encoders := planDeps()
	tool := NewCleanupToolWithDeps(probe, nil, encoders, filterProbe())

	item, itemErr := tool.ExecuteSingle(context.Background(), audioToolRequest(ToolIDAudioCleanup, "single", []string{wavInput}, nil))
	if itemErr != nil {
		t.Fatalf("cleanup wav: %v", itemErr)
	}
	if want := filepath.Join(dir, "voice_cleaned.wav"); item.OutputPath != want {
		t.Fatalf("output = %q, want %q", item.OutputPath, want)
	}
	probed := probeAudioOutput(t, item.OutputPath)
	if probed.Codec != "pcm_s16le" {
		t.Fatalf("codec = %q, want pcm_s16le", probed.Codec)
	}
	assertDurationNear(t, probed.DurationSeconds, 2)
	afterBytes, _ := os.ReadFile(wavInput)
	if string(afterBytes) != string(originalBytes) {
		t.Fatalf("cleanup must not modify the input")
	}

	mp3Input := filepath.Join(dir, "voice.mp3")
	generateLongSineMP3(t, mp3Input, 2)
	item, itemErr = tool.ExecuteSingle(context.Background(), audioToolRequest(ToolIDAudioCleanup, "single", []string{mp3Input}, map[string]any{
		"preset":       "custom",
		"denoise":      true,
		"declick":      true,
		"humFrequency": "60",
	}))
	if itemErr != nil {
		t.Fatalf("cleanup mp3: %v", itemErr)
	}
	if want := filepath.Join(dir, "voice_cleaned.mp3"); item.OutputPath != want {
		t.Fatalf("mp3 output = %q, want %q", item.OutputPath, want)
	}
	probed = probeAudioOutput(t, item.OutputPath)
	if probed.Codec != "mp3" {
		t.Fatalf("mp3 codec = %q, want mp3", probed.Codec)
	}
	assertDurationNear(t, probed.DurationSeconds, 2)
}

func TestCleanupBatchPartialSuccess(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	good := filepath.Join(dir, "good.wav")
	generateSineWAV(t, good, 1)
	bad := filepath.Join(dir, "bad.wav")
	if err := os.WriteFile(bad, []byte("not an audio file"), 0o644); err != nil {
		t.Fatalf("write bad input: %v", err)
	}

	// Plan with a stubbed duration probe so the corrupt file reaches execution;
	// ffmpeg then fails only that item while the good input succeeds.
	stubAudioSourceDurations(t, map[string]float64{good: 1, bad: 1})
	probe, encoders := planDeps()
	tool := NewCleanupToolWithDeps(probe, nil, encoders, filterProbe())
	items, batchErr := tool.ExecuteBatch(context.Background(), audioToolRequest(ToolIDAudioCleanup, "batch", []string{good, bad}, nil), nil)
	if batchErr == nil {
		t.Fatal("expected the batch to report the failed item")
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if !items[0].Success {
		t.Fatalf("good item failed: %+v", items[0])
	}
	if items[1].Success || items[1].Error == nil {
		t.Fatalf("bad item should fail: %+v", items[1])
	}
	if !strings.Contains(strings.ToUpper(items[1].Error.DetailCode), "AUDIO_CLEANUP") {
		t.Fatalf("bad item detail = %+v", items[1].Error)
	}
	if _, statErr := os.Stat(items[0].OutputPath); statErr != nil {
		t.Fatalf("good output missing: %v", statErr)
	}
	if _, statErr := os.Stat(items[1].OutputPath); !os.IsNotExist(statErr) {
		t.Fatalf("failed item must not publish output, stat err = %v", statErr)
	}
}
