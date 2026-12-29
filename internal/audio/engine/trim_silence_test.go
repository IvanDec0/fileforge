package engine

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveTrimSilenceOptions(t *testing.T) {
	options, err := ResolveTrimSilenceOptions(nil)
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if options != DefaultTrimSilenceOptions() {
		t.Fatalf("defaults = %+v, want %+v", options, DefaultTrimSilenceOptions())
	}

	options, err = ResolveTrimSilenceOptions(map[string]any{
		"thresholdDb":       -40.0,
		"minSilenceSeconds": 0.3,
		"paddingSeconds":    0.05,
	})
	if err != nil {
		t.Fatalf("values: %v", err)
	}
	if options.ThresholdDb != -40 || options.MinSilenceSeconds != 0.3 || options.PaddingSeconds != 0.05 {
		t.Fatalf("resolved = %+v", options)
	}

	tests := []struct {
		name string
		raw  map[string]any
	}{
		{name: "threshold too high", raw: map[string]any{"thresholdDb": -10}},
		{name: "threshold too low", raw: map[string]any{"thresholdDb": -70}},
		{name: "threshold not numeric", raw: map[string]any{"thresholdDb": "loud"}},
		{name: "min silence too low", raw: map[string]any{"minSilenceSeconds": 0.01}},
		{name: "min silence too high", raw: map[string]any{"minSilenceSeconds": 11}},
		{name: "padding negative", raw: map[string]any{"paddingSeconds": -0.1}},
		{name: "padding too high", raw: map[string]any{"paddingSeconds": 2.1}},
		{name: "padding NaN", raw: map[string]any{"paddingSeconds": math.NaN()}},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := ResolveTrimSilenceOptions(testCase.raw); err == nil || err.Code != ErrorCodeTrimSilenceOptionInvalid {
				t.Fatalf("expected option invalid, got %+v", err)
			}
		})
	}
}

func TestBuildTrimPlanInteriorSilenceKeepsPadding(t *testing.T) {
	plan, err := BuildTrimPlan([]Silence{{Start: 4, End: 6}}, 16, 0.1)
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}
	want := []TrimSegment{{StartSeconds: 0, EndSeconds: 4.1}, {StartSeconds: 5.9, EndSeconds: 16}}
	if !reflect.DeepEqual(plan.Segments, want) {
		t.Fatalf("segments = %+v, want %+v", plan.Segments, want)
	}
	if !plan.Trimmed {
		t.Fatalf("expected trimmed plan")
	}
	if math.Abs(plan.RemovedSeconds-1.8) > 0.0001 {
		t.Fatalf("removed = %v, want 1.8", plan.RemovedSeconds)
	}
}

func TestBuildTrimPlanLeadingAndTrailingSilence(t *testing.T) {
	plan, err := BuildTrimPlan([]Silence{{Start: 0, End: 3}, {Start: 13, End: 16}}, 16, 0.1)
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}
	want := []TrimSegment{{StartSeconds: 2.9, EndSeconds: 13.1}}
	if !reflect.DeepEqual(plan.Segments, want) {
		t.Fatalf("segments = %+v, want %+v", plan.Segments, want)
	}
	if math.Abs(plan.RemovedSeconds-5.8) > 0.0001 {
		t.Fatalf("removed = %v, want 5.8", plan.RemovedSeconds)
	}
}

func TestBuildTrimPlanOpenTrailingSilence(t *testing.T) {
	plan, err := BuildTrimPlan([]Silence{{Start: 12.5, Open: true}}, 16, 0.2)
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}
	want := []TrimSegment{{StartSeconds: 0, EndSeconds: 12.7}}
	if !reflect.DeepEqual(plan.Segments, want) {
		t.Fatalf("segments = %+v, want %+v", plan.Segments, want)
	}
}

func TestBuildTrimPlanNoSilenceReturnsFullUntrimmed(t *testing.T) {
	plan, err := BuildTrimPlan(nil, 16, 0.1)
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}
	want := []TrimSegment{{StartSeconds: 0, EndSeconds: 16}}
	if !reflect.DeepEqual(plan.Segments, want) {
		t.Fatalf("segments = %+v, want %+v", plan.Segments, want)
	}
	if plan.Trimmed || plan.RemovedSeconds != 0 || plan.KeptSeconds != 16 {
		t.Fatalf("unexpected plan: %+v", plan)
	}
}

func TestBuildTrimPlanShortSilenceIgnoredWithPadding(t *testing.T) {
	plan, err := BuildTrimPlan([]Silence{{Start: 4, End: 4.1}}, 16, 0.5)
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}
	if plan.Trimmed || len(plan.Segments) != 1 || plan.Segments[0] != (TrimSegment{StartSeconds: 0, EndSeconds: 16}) {
		t.Fatalf("expected an untrimmed plan, got %+v", plan)
	}
}

func TestBuildTrimPlanAllSilenceIsTypedError(t *testing.T) {
	for _, silences := range [][]Silence{
		{{Start: 0, End: 16}},
		{{Start: 0, Open: true}},
	} {
		_, err := BuildTrimPlan(silences, 16, 0.1)
		if err == nil || err.Code != ErrorCodeTrimSilenceNoSpeech {
			t.Fatalf("expected no speech, got %+v", err)
		}
	}
}

func TestBuildTrimPlanSegmentLimit(t *testing.T) {
	silences := make([]Silence, 0, MaxTrimSegments+1)
	for index := 0; index < MaxTrimSegments+1; index++ {
		start := float64(index*2) + 0.5
		silences = append(silences, Silence{Start: start, End: start + 1})
	}
	_, err := BuildTrimPlan(silences, float64((MaxTrimSegments+1)*2)+2, 0)
	if err == nil || err.Code != ErrorCodeTrimSilenceLimit {
		t.Fatalf("expected segment limit, got %+v", err)
	}
}

func TestTranslateTrimSilenceError(t *testing.T) {
	tests := map[string]string{
		ErrorCodeCancelled:             ErrorCodeTrimSilenceCancelled,
		ErrorCodeChapterDetectionLimit: ErrorCodeTrimSilenceLimit,
		ErrorCodeExecutionFailed:       ErrorCodeTrimSilenceFailed,
		ErrorCodeInputOpenFailed:       ErrorCodeTrimSilenceInputOpenFailed,
	}
	for input, want := range tests {
		err := translateTrimSilenceError(&AudioError{Code: input, Message: input})
		if err == nil || err.Code != want {
			t.Fatalf("translate %q = %+v, want %q", input, err, want)
		}
	}
}

func TestBuildTrimSilenceGraphAndArgsExact(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "talk.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "talk_trimmed.wav")
	segments := []TrimSegment{{StartSeconds: 0, EndSeconds: 4.1}, {StartSeconds: 5.9, EndSeconds: 16}}

	graph := BuildTrimSilenceGraph(segments)
	wantGraph := "[0:a]atrim=start=0:end=4.1,asetpts=PTS-STARTPTS[a0];[0:a]atrim=start=5.9:end=16,asetpts=PTS-STARTPTS[a1];[a0][a1]concat=n=2:v=0:a=1[aout]"
	if graph != wantGraph {
		t.Fatalf("graph = %q, want %q", graph, wantGraph)
	}

	args, err := BuildTrimSilenceArgs(TrimSilenceRequest{
		InputPath:  input,
		OutputPath: output,
		Format:     FormatWAV,
		Segments:   segments,
	})
	if err != nil {
		t.Fatalf("build args: %v", err)
	}
	want := []string{
		"-hide_banner", "-loglevel", "error", "-nostats", "-nostdin",
		"-y",
		"-i", input,
		"-filter_complex", wantGraph,
		"-map", "[aout]",
		"-vn", "-c:a", "pcm_s16le",
		output,
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args =\n%v\nwant\n%v", args, want)
	}

	singleGraph := BuildTrimSilenceGraph([]TrimSegment{{StartSeconds: 0, EndSeconds: 10}})
	wantSingle := "[0:a]atrim=start=0:end=10,asetpts=PTS-STARTPTS[aout]"
	if singleGraph != wantSingle {
		t.Fatalf("single graph = %q, want %q", singleGraph, wantSingle)
	}
	if got := TrimSilenceRequiredFilters(segments); !reflect.DeepEqual(got, []string{"atrim", "asetpts", "concat"}) {
		t.Fatalf("required filters = %v", got)
	}
}

func TestTrimSilenceFakeRunnerPublishesVerifiedOutput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "talk.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "talk_trimmed.wav")
	segments := []TrimSegment{{StartSeconds: 0, EndSeconds: 4.1}, {StartSeconds: 5.9, EndSeconds: 16}}
	expected := 4.1 + 10.1

	originalDuration := SourceDurationProbe
	t.Cleanup(func() { SourceDurationProbe = originalDuration })
	SourceDurationProbe = func(context.Context, string) (float64, bool) { return 16, true }

	originalProbe := audioProcessProbe
	t.Cleanup(func() { audioProcessProbe = originalProbe })
	audioProcessProbe = func(context.Context, string) (ProbedAudio, bool) {
		return ProbedAudio{Codec: "pcm_s16le", DurationSeconds: expected}, true
	}

	runner := &recordingRunner{}
	err := TrimSilence(context.Background(), stubRuntimeProbe{}, fakeFilterProbe("atrim", "asetpts", "concat"), runner, TrimSilenceRequest{
		InputPath:  input,
		OutputPath: output,
		Format:     FormatWAV,
		Segments:   segments,
	}, func(float64, string) {})
	if err != nil {
		t.Fatalf("trim: %v", err)
	}
	if math.Abs(runner.duration-expected) > 0.0001 {
		t.Fatalf("progress duration = %v, want %v", runner.duration, expected)
	}
	if !containsSequence(runner.args, "-filter_complex", BuildTrimSilenceGraph(segments)) {
		t.Fatalf("expected trim graph in %v", runner.args)
	}
	if _, statErr := os.Stat(output); statErr != nil {
		t.Fatalf("expected published output: %v", statErr)
	}
}

func TestTrimSilenceMissingFilter(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "talk.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	runner := &recordingRunner{}
	err := TrimSilence(context.Background(), stubRuntimeProbe{}, fakeFilterProbe("atrim", "asetpts"), runner, TrimSilenceRequest{
		InputPath:  input,
		OutputPath: filepath.Join(dir, "talk_trimmed.wav"),
		Format:     FormatWAV,
		Segments:   []TrimSegment{{StartSeconds: 0, EndSeconds: 1}, {StartSeconds: 2, EndSeconds: 3}},
	}, nil)
	if err == nil || err.Code != ErrorCodeTrimSilenceFilterUnavailable {
		t.Fatalf("expected filter unavailable, got %+v", err)
	}
	if !strings.Contains(err.Message, "concat") || runner.calls != 0 {
		t.Fatalf("unexpected result: %+v calls=%d", err, runner.calls)
	}
}

func TestTrimSilenceVerifyFailureDoesNotPublish(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "talk.wav")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "talk_trimmed.wav")
	originalProbe := audioProcessProbe
	t.Cleanup(func() { audioProcessProbe = originalProbe })
	audioProcessProbe = func(context.Context, string) (ProbedAudio, bool) {
		return ProbedAudio{Codec: "pcm_s16le", DurationSeconds: 3}, true
	}

	runner := &recordingRunner{}
	err := TrimSilence(context.Background(), stubRuntimeProbe{}, fakeFilterProbe("atrim", "asetpts"), runner, TrimSilenceRequest{
		InputPath:  input,
		OutputPath: output,
		Format:     FormatWAV,
		Segments:   []TrimSegment{{StartSeconds: 0, EndSeconds: 10}},
	}, nil)
	if err == nil || err.Code != ErrorCodeTrimSilenceVerifyFailed {
		t.Fatalf("expected verify failure, got %+v", err)
	}
	if _, statErr := os.Stat(output); !os.IsNotExist(statErr) {
		t.Fatalf("verify failure must not publish, stat err = %v", statErr)
	}
}
