package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fakeFilterProbe(filters ...string) *FilterProbe {
	set := make(map[string]struct{}, len(filters))
	for _, filter := range filters {
		set[filter] = struct{}{}
	}

	return NewFilterProbe(FilterListerFunc(func(context.Context) (map[string]struct{}, error) {
		return set, nil
	}))
}

func allCleanupFilters() *FilterProbe {
	return fakeFilterProbe("afftdn", "highpass", "acompressor", "agate", "adeclick", "bandreject")
}

type recordingRunner struct {
	args     []string
	duration float64
	err      error
	calls    int
}

func (r *recordingRunner) Run(_ context.Context, _ string, args []string) error {
	r.calls++
	r.args = append([]string(nil), args...)
	if r.err != nil {
		return r.err
	}

	return os.WriteFile(args[len(args)-1], []byte("stub-output"), 0o644)
}

func (r *recordingRunner) RunWithProgress(_ context.Context, _ string, args []string, durationSeconds float64, _ func(float64, string)) error {
	r.duration = durationSeconds
	return r.Run(context.Background(), "ffmpeg", args)
}

func TestParseFilterList(t *testing.T) {
	output := `
Filters:
 T.. = Timeline support
 TSC acompressor       A->A       Audio compressor.
 TS. afftdn            A->A       Denoise audio samples using FFT.
 ... amix              N->A       Audio mixing.
 ..  anull             A->A       Pass the source unchanged.
`
	filters := ParseFilterList(output)
	for _, want := range []string{"acompressor", "afftdn", "amix", "anull"} {
		if _, ok := filters[want]; !ok {
			t.Fatalf("expected filter %q in %v", want, filters)
		}
	}
	for _, unwanted := range []string{"Filters:", "Timeline", "->"} {
		if _, ok := filters[unwanted]; ok {
			t.Fatalf("did not expect %q in filter set", unwanted)
		}
	}
}

func TestFilterProbeMissingPreservesOrder(t *testing.T) {
	probe := fakeFilterProbe("afftdn", "agate")
	missing, err := probe.Missing(context.Background(), []string{"highpass", "afftdn", "adeclick"})
	if err != nil {
		t.Fatalf("missing: %v", err)
	}
	want := []string{"highpass", "adeclick"}
	if !reflect.DeepEqual(missing, want) {
		t.Fatalf("missing = %v, want %v", missing, want)
	}
}

func TestResolveCleanupOptions(t *testing.T) {
	tests := []struct {
		name    string
		raw     map[string]any
		want    CleanupOptions
		wantErr string
	}{
		{name: "default voice", raw: nil, want: DefaultCleanupOptions()},
		{name: "light", raw: map[string]any{"preset": "light"}, want: CleanupOptions{Preset: CleanupPresetLight, HumFrequency: HumFrequencyOff}},
		{name: "podcast", raw: map[string]any{"preset": "podcast"}, want: CleanupOptions{Preset: CleanupPresetPodcast, HumFrequency: HumFrequencyOff}},
		{
			name: "custom denoise default strength",
			raw:  map[string]any{"preset": "custom", "denoise": true},
			want: CleanupOptions{Preset: CleanupPresetCustom, Denoise: true, DenoiseStrength: DefaultCleanupStrength, HumFrequency: HumFrequencyOff},
		},
		{
			name: "custom all filters",
			raw: map[string]any{
				"preset":          "custom",
				"denoise":         true,
				"denoiseStrength": 80,
				"humFrequency":    "60",
				"noiseGate":       true,
				"declick":         true,
			},
			want: CleanupOptions{
				Preset:          CleanupPresetCustom,
				Denoise:         true,
				DenoiseStrength: 80,
				HumFrequency:    HumFrequency60,
				NoiseGate:       true,
				Declick:         true,
			},
		},
		{name: "unknown preset", raw: map[string]any{"preset": "studio"}, wantErr: ErrorCodeCleanupOptionInvalid},
		{name: "non string preset", raw: map[string]any{"preset": 3}, wantErr: ErrorCodeCleanupOptionInvalid},
		{name: "preset with custom key", raw: map[string]any{"preset": "voice", "denoise": true}, wantErr: ErrorCodeCleanupOptionInvalid},
		{name: "custom empty", raw: map[string]any{"preset": "custom"}, wantErr: ErrorCodeCleanupOptionInvalid},
		{name: "custom strength without denoise", raw: map[string]any{"preset": "custom", "denoiseStrength": 20}, wantErr: ErrorCodeCleanupOptionInvalid},
		{name: "custom strength too low", raw: map[string]any{"preset": "custom", "denoise": true, "denoiseStrength": 0}, wantErr: ErrorCodeCleanupStrengthInvalid},
		{name: "custom strength too high", raw: map[string]any{"preset": "custom", "denoise": true, "denoiseStrength": 101}, wantErr: ErrorCodeCleanupStrengthInvalid},
		{name: "custom strength fractional", raw: map[string]any{"preset": "custom", "denoise": true, "denoiseStrength": 12.5}, wantErr: ErrorCodeCleanupStrengthInvalid},
		{name: "custom bad hum", raw: map[string]any{"preset": "custom", "humFrequency": "55"}, wantErr: ErrorCodeCleanupOptionInvalid},
		{name: "custom bad denoise type", raw: map[string]any{"preset": "custom", "denoise": "yes"}, wantErr: ErrorCodeCleanupOptionInvalid},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ResolveCleanupOptions(testCase.raw)
			if testCase.wantErr != "" {
				if err == nil || err.Code != testCase.wantErr {
					t.Fatalf("expected %q, got %+v", testCase.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("options = %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestBuildCleanupFiltersExactChains(t *testing.T) {
	tests := []struct {
		name    string
		options CleanupOptions
		want    []string
	}{
		{
			name:    "light",
			options: CleanupOptions{Preset: CleanupPresetLight},
			want:    []string{"afftdn=nr=6.0:nf=-50"},
		},
		{
			name:    "voice",
			options: CleanupOptions{Preset: CleanupPresetVoice},
			want: []string{
				"highpass=f=80",
				"afftdn=nr=12.0:nf=-50",
				"acompressor=threshold=0.089:ratio=3:attack=5:release=100:makeup=1",
			},
		},
		{
			name:    "podcast",
			options: CleanupOptions{Preset: CleanupPresetPodcast},
			want: []string{
				"highpass=f=80",
				"afftdn=nr=18.0:nf=-50",
				"agate=threshold=0.02:ratio=2:attack=20:release=250",
				"acompressor=threshold=0.089:ratio=3:attack=5:release=100:makeup=1",
			},
		},
		{
			name: "custom all",
			options: CleanupOptions{
				Preset:          CleanupPresetCustom,
				Denoise:         true,
				DenoiseStrength: 50,
				HumFrequency:    HumFrequency50,
				NoiseGate:       true,
				Declick:         true,
			},
			want: []string{
				"adeclick",
				"bandreject=f=50:t=h:w=2",
				"afftdn=nr=15.4:nf=-50",
				"agate=threshold=0.02:ratio=2:attack=20:release=250",
			},
		},
		{
			name:    "custom hum 60 only",
			options: CleanupOptions{Preset: CleanupPresetCustom, HumFrequency: HumFrequency60},
			want:    []string{"bandreject=f=60:t=h:w=2"},
		},
		{
			name:    "custom denoise strength max",
			options: CleanupOptions{Preset: CleanupPresetCustom, Denoise: true, DenoiseStrength: 100},
			want:    []string{"afftdn=nr=30.0:nf=-50"},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := BuildCleanupFilters(testCase.options)
			if err != nil {
				t.Fatalf("filters: %v", err)
			}
			if !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("filters = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestBuildCleanupRequiredFilters(t *testing.T) {
	tests := []struct {
		options CleanupOptions
		want    []string
	}{
		{options: CleanupOptions{Preset: CleanupPresetLight}, want: []string{"afftdn"}},
		{options: CleanupOptions{Preset: CleanupPresetVoice}, want: []string{"highpass", "afftdn", "acompressor"}},
		{options: CleanupOptions{Preset: CleanupPresetPodcast}, want: []string{"highpass", "afftdn", "agate", "acompressor"}},
		{
			options: CleanupOptions{Preset: CleanupPresetCustom, Denoise: true, DenoiseStrength: 20, HumFrequency: HumFrequency50, NoiseGate: true, Declick: true},
			want:    []string{"adeclick", "bandreject", "afftdn", "agate"},
		},
	}
	for _, testCase := range tests {
		if got := CleanupRequiredFilters(testCase.options); !reflect.DeepEqual(got, testCase.want) {
			t.Fatalf("required filters = %v, want %v", got, testCase.want)
		}
	}
}

func TestBuildCleanupArgsExact(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "voice_cleaned.wav")

	args, err := BuildCleanupArgs(CleanupRequest{
		InputPath:  input,
		OutputPath: output,
		Format:     FormatWAV,
		Options:    CleanupOptions{Preset: CleanupPresetVoice},
	})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}

	want := []string{
		"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin",
		"-y",
		"-i", input,
		"-af", "highpass=f=80,afftdn=nr=12.0:nf=-50,acompressor=threshold=0.089:ratio=3:attack=5:release=100:makeup=1",
		"-vn", "-c:a", "pcm_s16le",
		output,
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args =\n%v\nwant\n%v", args, want)
	}
}

func TestBuildCleanupArgsMp3AndM4AEncoding(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	mp3Args, err := BuildCleanupArgs(CleanupRequest{
		InputPath:  input,
		OutputPath: filepath.Join(dir, "voice_cleaned.mp3"),
		Format:     FormatMP3,
		Options:    CleanupOptions{Preset: CleanupPresetLight},
	})
	if err != nil {
		t.Fatalf("mp3 args: %v", err)
	}
	if !containsSequence(mp3Args, "-c:a", "libmp3lame") || !containsSequence(mp3Args, "-b:a", "192k") {
		t.Fatalf("expected mp3 encoder and default bitrate in %v", mp3Args)
	}

	m4aArgs, err := BuildCleanupArgs(CleanupRequest{
		InputPath:  input,
		OutputPath: filepath.Join(dir, "voice_cleaned.m4a"),
		Format:     FormatM4A,
		Options:    CleanupOptions{Preset: CleanupPresetLight},
	})
	if err != nil {
		t.Fatalf("m4a args: %v", err)
	}
	if !containsSequence(m4aArgs, "-c:a", "aac") || !containsSequence(m4aArgs, "-movflags", "+faststart") {
		t.Fatalf("expected aac encoder and faststart in %v", m4aArgs)
	}
}

func TestValidateCleanupRequestRejectsUnsupportedInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	err := ValidateCleanupRequest(CleanupRequest{
		InputPath:  input,
		OutputPath: filepath.Join(dir, "notes_cleaned.wav"),
		Format:     FormatWAV,
		Options:    CleanupOptions{Preset: CleanupPresetVoice},
	})
	if err == nil || err.Code != ErrorCodeCleanupInputUnsupported {
		t.Fatalf("expected input unsupported, got %+v", err)
	}
}

func TestCleanupFakeRunnerAppliesFiltersAndPublishes(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "voice_cleaned.wav")

	originalDuration := SourceDurationProbe
	t.Cleanup(func() { SourceDurationProbe = originalDuration })
	SourceDurationProbe = func(context.Context, string) (float64, bool) { return 2.5, true }

	originalProbe := audioProcessProbe
	t.Cleanup(func() { audioProcessProbe = originalProbe })
	audioProcessProbe = func(context.Context, string) (ProbedAudio, bool) {
		return ProbedAudio{Codec: "pcm_s16le", DurationSeconds: 2.5}, true
	}

	runner := &recordingRunner{}
	err := Cleanup(context.Background(), stubRuntimeProbe{}, allCleanupFilters(), runner, CleanupRequest{
		InputPath:  input,
		OutputPath: output,
		Format:     FormatWAV,
		Options:    CleanupOptions{Preset: CleanupPresetCustom, Denoise: true, DenoiseStrength: 25, Declick: true},
	}, func(float64, string) {})
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if runner.calls != 1 {
		t.Fatalf("runner calls = %d, want 1", runner.calls)
	}
	if runner.duration != 2.5 {
		t.Fatalf("progress duration = %v, want 2.5", runner.duration)
	}
	if !containsSequence(runner.args, "-af", "adeclick,afftdn=nr=8.0:nf=-50") {
		t.Fatalf("expected custom chain in %v", runner.args)
	}
	if runner.args[len(runner.args)-1] == output {
		t.Fatalf("ffmpeg must write to the temp path before publish")
	}
	if _, statErr := os.Stat(output); statErr != nil {
		t.Fatalf("expected published output: %v", statErr)
	}
	if matches, _ := filepath.Glob(filepath.Join(dir, ".fileforge-*")); len(matches) != 0 {
		t.Fatalf("temp outputs left behind: %v", matches)
	}
}

func TestCleanupMissingFilterIsTyped(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "voice_cleaned.wav")

	runner := &recordingRunner{}
	err := Cleanup(context.Background(), stubRuntimeProbe{}, fakeFilterProbe("afftdn"), runner, CleanupRequest{
		InputPath:  input,
		OutputPath: output,
		Format:     FormatWAV,
		Options:    CleanupOptions{Preset: CleanupPresetCustom, Denoise: true, DenoiseStrength: 20, Declick: true},
	}, nil)
	if err == nil || err.Code != ErrorCodeCleanupFilterUnavailable {
		t.Fatalf("expected filter unavailable, got %+v", err)
	}
	if !strings.Contains(err.Message, "adeclick") {
		t.Fatalf("missing filter message should name adeclick: %q", err.Message)
	}
	if runner.calls != 0 {
		t.Fatalf("missing filter must not run ffmpeg")
	}
}

func TestCleanupMapsRunnerFailures(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "cancelled", err: context.Canceled, want: ErrorCodeCleanupCancelled},
		{name: "output write", err: errors.New("Error opening output file: Permission denied"), want: ErrorCodeCleanupOutputWriteFailed},
		{name: "filter", err: errors.New("No such filter: afftdn"), want: ErrorCodeCleanupFilterUnavailable},
		{name: "encoder", err: errors.New("Unknown encoder 'libmp3lame'"), want: ErrorCodeCleanupEncoderUnavailable},
		{name: "input open", err: errors.New("No such file or directory"), want: ErrorCodeCleanupInputOpenFailed},
		{name: "generic", err: errors.New("boom"), want: ErrorCodeCleanupFailed},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			output := filepath.Join(dir, testCase.name+".wav")
			runner := &recordingRunner{err: testCase.err}
			err := Cleanup(context.Background(), stubRuntimeProbe{}, allCleanupFilters(), runner, CleanupRequest{
				InputPath:  input,
				OutputPath: output,
				Format:     FormatWAV,
				Options:    CleanupOptions{Preset: CleanupPresetLight},
			}, nil)
			if err == nil || err.Code != testCase.want {
				t.Fatalf("error = %+v, want %q", err, testCase.want)
			}
			if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
				t.Fatalf("failed cleanup must not publish output, stat err = %v", statErr)
			}
		})
	}
}

func TestCleanupVerifyFailureDoesNotPublish(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "voice.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "voice_cleaned.wav")

	originalDuration := SourceDurationProbe
	t.Cleanup(func() { SourceDurationProbe = originalDuration })
	SourceDurationProbe = func(context.Context, string) (float64, bool) { return 2, true }

	originalProbe := audioProcessProbe
	t.Cleanup(func() { audioProcessProbe = originalProbe })
	audioProcessProbe = func(context.Context, string) (ProbedAudio, bool) {
		return ProbedAudio{Codec: "mp3", DurationSeconds: 2}, true
	}

	runner := &recordingRunner{}
	err := Cleanup(context.Background(), stubRuntimeProbe{}, allCleanupFilters(), runner, CleanupRequest{
		InputPath:  input,
		OutputPath: output,
		Format:     FormatWAV,
		Options:    CleanupOptions{Preset: CleanupPresetLight},
	}, nil)
	if err == nil || err.Code != ErrorCodeCleanupVerifyFailed {
		t.Fatalf("expected verify failure, got %+v", err)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatalf("verify failure must not publish output, stat err = %v", statErr)
	}
}
