package engine

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestResolveMergeOptions(t *testing.T) {
	options, err := ResolveMergeOptions(nil)
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if options != DefaultMergeOptions() {
		t.Fatalf("defaults = %+v, want %+v", options, DefaultMergeOptions())
	}

	options, err = ResolveMergeOptions(map[string]any{
		"mode":           "MIX",
		"fadeInSeconds":  1.5,
		"fadeOutSeconds": 2.0,
	})
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if options.Mode != MergeModeMix || options.FadeInSeconds != 1.5 || options.FadeOutSeconds != 2 {
		t.Fatalf("resolved = %+v", options)
	}

	tests := []struct {
		name string
		raw  map[string]any
	}{
		{name: "bad mode", raw: map[string]any{"mode": "overlay"}},
		{name: "non string mode", raw: map[string]any{"mode": 2}},
		{name: "negative fade in", raw: map[string]any{"fadeInSeconds": -1}},
		{name: "fade in too long", raw: map[string]any{"fadeInSeconds": 61}},
		{name: "negative fade out", raw: map[string]any{"fadeOutSeconds": -0.1}},
		{name: "fade out too long", raw: map[string]any{"fadeOutSeconds": 60.1}},
		{name: "fade NaN", raw: map[string]any{"fadeInSeconds": math.NaN()}},
		{name: "fade non numeric", raw: map[string]any{"fadeOutSeconds": "long"}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := ResolveMergeOptions(testCase.raw); err == nil || err.Code != ErrorCodeMergeOptionInvalid {
				t.Fatalf("expected option invalid, got %+v", err)
			}
		})
	}
}

func TestBuildMergeArgsConcatExact(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.wav")
	second := filepath.Join(dir, "second.wav")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	output := filepath.Join(dir, "first_merged.wav")

	args, err := BuildMergeArgs(MergeRequest{
		InputPaths:     []string{first, second},
		OutputPath:     output,
		Format:         FormatWAV,
		Options:        MergeOptions{Mode: MergeModeConcat},
		InputDurations: []float64{2, 3},
	})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}

	want := []string{
		"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin",
		"-y",
		"-i", first,
		"-i", second,
		"-filter_complex", "[0:a][1:a]concat=n=2:v=0:a=1[aout]",
		"-map", "[aout]",
		"-vn", "-c:a", "pcm_s16le",
		output,
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args =\n%v\nwant\n%v", args, want)
	}
}

func TestBuildMergeArgsMixWithFadesExact(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.mp3")
	second := filepath.Join(dir, "second.mp3")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	output := filepath.Join(dir, "first_merged.mp3")

	args, err := BuildMergeArgs(MergeRequest{
		InputPaths: []string{first, second},
		OutputPath: output,
		Format:     FormatMP3,
		Options: MergeOptions{
			Mode:           MergeModeMix,
			FadeInSeconds:  0.5,
			FadeOutSeconds: 1,
		},
		InputDurations: []float64{2, 3},
	})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}

	wantGraph := "[0:a][1:a]amix=inputs=2:duration=longest:normalize=0[merged];[merged]afade=t=in:st=0:d=0.5,afade=t=out:st=2:d=1[aout]"
	if !containsSequence(args, "-filter_complex", wantGraph) {
		t.Fatalf("expected graph %q in %v", wantGraph, args)
	}
	if !containsSequence(args, "-c:a", "libmp3lame") || !containsSequence(args, "-b:a", "192k") {
		t.Fatalf("expected mp3 encoder in %v", args)
	}
}

func TestMergeRequiredFilters(t *testing.T) {
	tests := []struct {
		options MergeOptions
		want    []string
	}{
		{options: MergeOptions{Mode: MergeModeConcat}, want: []string{"concat"}},
		{options: MergeOptions{Mode: MergeModeMix}, want: []string{"amix"}},
		{options: MergeOptions{Mode: MergeModeConcat, FadeInSeconds: 1}, want: []string{"concat", "afade"}},
		{options: MergeOptions{Mode: MergeModeMix, FadeOutSeconds: 1}, want: []string{"amix", "afade"}},
	}
	for _, testCase := range tests {
		if got := MergeRequiredFilters(testCase.options); !reflect.DeepEqual(got, testCase.want) {
			t.Fatalf("required = %v, want %v", got, testCase.want)
		}
	}
}

func TestValidateMergeRequestCapsAndErrors(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.wav")
	second := filepath.Join(dir, "b.wav")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	output := filepath.Join(dir, "a_merged.wav")

	tests := []struct {
		name    string
		request MergeRequest
		want    string
	}{
		{
			name:    "one input",
			request: MergeRequest{InputPaths: []string{first}, OutputPath: output, Format: FormatWAV},
			want:    ErrorCodeMergeInputRequired,
		},
		{
			name: "unsupported input",
			request: MergeRequest{
				InputPaths: []string{first, filepath.Join(dir, "notes.txt")},
				OutputPath: output,
				Format:     FormatWAV,
			},
			want: ErrorCodeMergeInputUnsupported,
		},
		{
			name: "collides second input",
			request: MergeRequest{
				InputPaths: []string{first, second},
				OutputPath: second,
				Format:     FormatWAV,
			},
			want: ErrorCodeOutputCollidesInput,
		},
		{
			name: "duration mismatch",
			request: MergeRequest{
				InputPaths:     []string{first, second},
				OutputPath:     output,
				Format:         FormatWAV,
				InputDurations: []float64{2},
			},
			want: ErrorCodeMergeOptionInvalid,
		},
		{
			name: "too long",
			request: MergeRequest{
				InputPaths:     []string{first, second},
				OutputPath:     output,
				Format:         FormatWAV,
				InputDurations: []float64{MaxAudioDurationSeconds, 1},
			},
			want: ErrorCodeMergeDurationLimit,
		},
		{
			name: "fades exceed output",
			request: MergeRequest{
				InputPaths:     []string{first, second},
				OutputPath:     output,
				Format:         FormatWAV,
				Options:        MergeOptions{Mode: MergeModeConcat, FadeInSeconds: 2, FadeOutSeconds: 2},
				InputDurations: []float64{1, 2},
			},
			want: ErrorCodeMergeOptionInvalid,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := ValidateMergeRequest(testCase.request)
			if err == nil || err.Code != testCase.want {
				t.Fatalf("expected %q, got %+v", testCase.want, err)
			}
		})
	}

	many := make([]string, MaxMergeInputs+1)
	for index := range many {
		many[index] = first
	}
	err := ValidateMergeRequest(MergeRequest{InputPaths: many, OutputPath: output, Format: FormatWAV})
	if err == nil || err.Code != ErrorCodeMergeInputLimit {
		t.Fatalf("expected input limit, got %+v", err)
	}
}

func TestMergeFakeRunnerConcatPublishes(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.wav")
	second := filepath.Join(dir, "b.wav")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	output := filepath.Join(dir, "a_merged.wav")

	originalProbe := audioProcessProbe
	t.Cleanup(func() { audioProcessProbe = originalProbe })
	audioProcessProbe = func(context.Context, string) (ProbedAudio, bool) {
		return ProbedAudio{Codec: "pcm_s16le", DurationSeconds: 5}, true
	}

	runner := &recordingRunner{}
	err := Merge(context.Background(), stubRuntimeProbe{}, fakeFilterProbe("concat", "amix", "afade"), runner, MergeRequest{
		InputPaths:     []string{first, second},
		OutputPath:     output,
		Format:         FormatWAV,
		Options:        MergeOptions{Mode: MergeModeConcat},
		InputDurations: []float64{2, 3},
	}, func(float64, string) {})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if runner.duration != 5 {
		t.Fatalf("progress duration = %v, want 5", runner.duration)
	}
	if !containsSequence(runner.args, "-filter_complex", "[0:a][1:a]concat=n=2:v=0:a=1[aout]") {
		t.Fatalf("expected concat graph in %v", runner.args)
	}
	if _, statErr := os.Stat(output); statErr != nil {
		t.Fatalf("expected published output: %v", statErr)
	}
}

func TestMergeProbesMissingDurationsAndReportsUnavailable(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.wav")
	second := filepath.Join(dir, "b.wav")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	originalDuration := SourceDurationProbe
	t.Cleanup(func() { SourceDurationProbe = originalDuration })
	SourceDurationProbe = func(context.Context, string) (float64, bool) { return 0, false }

	runner := &recordingRunner{}
	err := Merge(context.Background(), stubRuntimeProbe{}, fakeFilterProbe("concat"), runner, MergeRequest{
		InputPaths: []string{first, second},
		OutputPath: filepath.Join(dir, "a_merged.wav"),
		Format:     FormatWAV,
		Options:    MergeOptions{Mode: MergeModeConcat},
	}, nil)
	if err == nil || err.Code != ErrorCodeMergeDurationUnavailable {
		t.Fatalf("expected duration unavailable, got %+v", err)
	}
	if runner.calls != 0 {
		t.Fatalf("missing duration must not run ffmpeg")
	}
}

func TestMergeMissingFilterIsTyped(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.wav")
	second := filepath.Join(dir, "b.wav")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	runner := &recordingRunner{}
	err := Merge(context.Background(), stubRuntimeProbe{}, fakeFilterProbe("concat"), runner, MergeRequest{
		InputPaths:     []string{first, second},
		OutputPath:     filepath.Join(dir, "a_merged.wav"),
		Format:         FormatWAV,
		Options:        MergeOptions{Mode: MergeModeMix},
		InputDurations: []float64{2, 2},
	}, nil)
	if err == nil || err.Code != ErrorCodeMergeFilterUnavailable {
		t.Fatalf("expected filter unavailable, got %+v", err)
	}
	if runner.calls != 0 {
		t.Fatalf("missing filter must not run ffmpeg")
	}
}

func TestMergeVerifyFailureDoesNotPublish(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.wav")
	second := filepath.Join(dir, "b.wav")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}
	output := filepath.Join(dir, "a_merged.wav")
	originalProbe := audioProcessProbe
	t.Cleanup(func() { audioProcessProbe = originalProbe })
	audioProcessProbe = func(context.Context, string) (ProbedAudio, bool) {
		return ProbedAudio{Codec: "mp3", DurationSeconds: 4}, true
	}

	runner := &recordingRunner{}
	err := Merge(context.Background(), stubRuntimeProbe{}, fakeFilterProbe("concat"), runner, MergeRequest{
		InputPaths:     []string{first, second},
		OutputPath:     output,
		Format:         FormatWAV,
		Options:        MergeOptions{Mode: MergeModeConcat},
		InputDurations: []float64{2, 2},
	}, nil)
	if err == nil || err.Code != ErrorCodeMergeVerifyFailed {
		t.Fatalf("expected verify failure, got %+v", err)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatalf("verify failure must not publish, stat err = %v", statErr)
	}
}
