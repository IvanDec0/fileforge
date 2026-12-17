package ffmpegex

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"
)

var (
	_ CommandRunner         = (*ExecCommandRunner)(nil)
	_ ProgressCommandRunner = (*ExecCommandRunner)(nil)
	_ CaptureCommandRunner  = (*ExecCommandRunner)(nil)
)

type progressEvent struct {
	percent float64
	message string
}

func collectProgress(events *[]progressEvent) func(float64, string) {
	return func(percent float64, message string) {
		*events = append(*events, progressEvent{percent: percent, message: message})
	}
}

func TestParseFFmpegProgress(t *testing.T) {
	tests := []struct {
		name string
		line string
		want FFmpegProgressSample
		ok   bool
	}{
		{
			name: "out_time_us",
			line: "out_time_us=123456",
			want: FFmpegProgressSample{Microseconds: 123456},
			ok:   true,
		},
		{
			name: "out_time_ms",
			line: "out_time_ms=250000",
			want: FFmpegProgressSample{Microseconds: 250000},
			ok:   true,
		},
		{
			name: "out_time zero",
			line: "out_time_us=0",
			want: FFmpegProgressSample{Microseconds: 0},
			ok:   true,
		},
		{
			name: "out_time timestamp",
			line: "out_time=00:00:01.500000",
			want: FFmpegProgressSample{Microseconds: 1500000},
			ok:   true,
		},
		{
			name: "out_time multi hour timestamp",
			line: "out_time=01:02:03.25",
			want: FFmpegProgressSample{Microseconds: 3723250000},
			ok:   true,
		},
		{
			name: "whitespace trimmed",
			line: " out_time_us = 42 ",
			want: FFmpegProgressSample{Microseconds: 42},
			ok:   true,
		},
		{
			name: "progress end",
			line: "progress=end",
			want: FFmpegProgressSample{Done: true},
			ok:   true,
		},
		{name: "no equals", line: "out_time_us", ok: false},
		{name: "empty line", line: "", ok: false},
		{name: "malformed out_time_us", line: "out_time_us=abc", ok: false},
		{name: "negative out_time_us", line: "out_time_us=-1", ok: false},
		{name: "negative out_time_ms", line: "out_time_ms=-5", ok: false},
		{name: "malformed out_time", line: "out_time=not-a-time", ok: false},
		{name: "na out_time", line: "out_time=N/A", ok: false},
		{name: "progress continue", line: "progress=continue", ok: false},
		{name: "unknown key", line: "frame=10", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseFFmpegProgress(tt.line)
			if ok != tt.ok {
				t.Fatalf("ParseFFmpegProgress(%q) ok = %v, want %v", tt.line, ok, tt.ok)
			}
			if got != tt.want {
				t.Fatalf("ParseFFmpegProgress(%q) = %+v, want %+v", tt.line, got, tt.want)
			}
		})
	}
}

func TestParseFFmpegTimestamp(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  int64
		ok    bool
	}{
		{name: "zero", value: "00:00:00", want: 0, ok: true},
		{name: "one second", value: "00:00:01", want: 1_000_000, ok: true},
		{name: "minutes and seconds", value: "00:01:05", want: 65_000_000, ok: true},
		{name: "hours", value: "01:02:03", want: 3_723_000_000, ok: true},
		{name: "hours over 23", value: "25:00:00", want: 90_000_000_000, ok: true},
		{name: "fraction 1 digit", value: "00:00:00.1", want: 100_000, ok: true},
		{name: "fraction 2 digits", value: "00:00:00.12", want: 120_000, ok: true},
		{name: "fraction 3 digits", value: "00:00:00.123", want: 123_000, ok: true},
		{name: "fraction 4 digits", value: "00:00:00.1234", want: 123_400, ok: true},
		{name: "fraction 5 digits", value: "00:00:00.12345", want: 123_450, ok: true},
		{name: "fraction 6 digits", value: "00:00:00.123456", want: 123_456, ok: true},
		{name: "zero fraction", value: "00:00:00.000", want: 0, ok: true},
		{name: "empty", value: "", ok: false},
		{name: "na", value: "N/A", ok: false},
		{name: "two parts", value: "00:00", ok: false},
		{name: "four parts", value: "00:00:00:00", ok: false},
		{name: "non numeric hours", value: "aa:00:00", ok: false},
		{name: "negative hours", value: "-1:00:00", ok: false},
		{name: "hours too large", value: "100001:00:00", ok: false},
		{name: "minutes 60", value: "00:60:00", ok: false},
		{name: "negative minutes", value: "00:-1:00", ok: false},
		{name: "non numeric minutes", value: "00:0a:00", ok: false},
		{name: "seconds 60", value: "00:00:60", ok: false},
		{name: "negative seconds", value: "00:00:-1", ok: false},
		{name: "non numeric seconds", value: "00:00:ab", ok: false},
		{name: "empty fraction", value: "00:00:01.", ok: false},
		{name: "fraction too long", value: "00:00:00.1234567", ok: false},
		{name: "non numeric fraction", value: "00:00:00.12x", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseFFmpegTimestamp(tt.value)
			if ok != tt.ok {
				t.Fatalf("ParseFFmpegTimestamp(%q) ok = %v, want %v", tt.value, ok, tt.ok)
			}
			if got != tt.want {
				t.Fatalf("ParseFFmpegTimestamp(%q) = %d, want %d", tt.value, got, tt.want)
			}
		})
	}
}

func TestProgressReporterRejectsInvalidDuration(t *testing.T) {
	tests := []struct {
		name     string
		duration float64
	}{
		{name: "zero", duration: 0},
		{name: "negative", duration: -1},
		{name: "nan", duration: math.NaN()},
		{name: "positive infinity", duration: math.Inf(1)},
		{name: "negative infinity", duration: math.Inf(-1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reporter := NewProgressReporter(tt.duration)
			percent, ok := reporter.Percent(FFmpegProgressSample{Microseconds: 1_000_000})
			if ok || percent != 0 {
				t.Fatalf("Percent() = (%v, %v), want (0, false)", percent, ok)
			}
		})
	}
}

func TestProgressReporterMonotonicAndClamped(t *testing.T) {
	reporter := NewProgressReporter(10)
	steps := []struct {
		name   string
		sample FFmpegProgressSample
		want   float64
		ok     bool
	}{
		{
			name:   "first sample",
			sample: FFmpegProgressSample{Microseconds: 2_000_000},
			want:   20,
			ok:     true,
		},
		{
			name:   "same position",
			sample: FFmpegProgressSample{Microseconds: 2_000_000},
			ok:     false,
		},
		{
			name:   "backwards",
			sample: FFmpegProgressSample{Microseconds: 1_000_000},
			ok:     false,
		},
		{
			name:   "advances",
			sample: FFmpegProgressSample{Microseconds: 4_000_000},
			want:   40,
			ok:     true,
		},
		{
			name:   "clamped above duration",
			sample: FFmpegProgressSample{Microseconds: 15_000_000},
			want:   100,
			ok:     true,
		},
		{
			name:   "after clamp",
			sample: FFmpegProgressSample{Microseconds: 20_000_000},
			ok:     false,
		},
	}

	for _, step := range steps {
		percent, ok := reporter.Percent(step.sample)
		if ok != step.ok || percent != step.want {
			t.Fatalf(
				"%s: Percent(%+v) = (%v, %v), want (%v, %v)",
				step.name,
				step.sample,
				percent,
				ok,
				step.want,
				step.ok,
			)
		}
	}
}

func TestProgressReporterRejectsUnusableSamples(t *testing.T) {
	reporter := NewProgressReporter(10)
	rejected := []FFmpegProgressSample{
		{Done: true, Microseconds: 5_000_000},
		{Microseconds: 0},
		{Microseconds: -1_000_000},
	}
	for _, sample := range rejected {
		percent, ok := reporter.Percent(sample)
		if ok || percent != 0 {
			t.Fatalf("Percent(%+v) = (%v, %v), want (0, false)", sample, percent, ok)
		}
	}

	// Rejected samples must not advance the monotonic position.
	percent, ok := reporter.Percent(FFmpegProgressSample{Microseconds: 5_000_000})
	if !ok || percent != 50 {
		t.Fatalf("Percent(5s) = (%v, %v), want (50, true)", percent, ok)
	}
}

func TestProgressReporterNilReceiver(t *testing.T) {
	var reporter *ProgressReporter
	percent, ok := reporter.Percent(FFmpegProgressSample{Microseconds: 1_000_000})
	if ok || percent != 0 {
		t.Fatalf("nil reporter Percent() = (%v, %v), want (0, false)", percent, ok)
	}
}

func TestNewProgressHandler(t *testing.T) {
	t.Run("reports monotonic percentages with message", func(t *testing.T) {
		var events []progressEvent
		handler := NewProgressHandler(10, collectProgress(&events))

		for _, line := range []string{
			"out_time_us=2000000",
			"out_time_us=1000000",
			"out_time_us=2000000",
			"garbage",
			"progress=continue",
			"progress=end",
			"out_time=00:00:04.000000",
			"out_time_us=15000000",
		} {
			handler(line)
		}

		want := []progressEvent{
			{percent: 20, message: "Encoding… 20%"},
			{percent: 40, message: "Encoding… 40%"},
			{percent: 100, message: "Encoding… 100%"},
		}
		if !slices.Equal(events, want) {
			t.Fatalf("progress calls = %#v, want %#v", events, want)
		}
	})

	t.Run("nil callback is safe", func(t *testing.T) {
		handler := NewProgressHandler(10, nil)
		handler("out_time_us=5000000")
		handler("bad line")
		handler("progress=end")
	})

	t.Run("invalid duration disables reporting", func(t *testing.T) {
		called := false
		handler := NewProgressHandler(0, func(float64, string) {
			called = true
		})
		handler("out_time_us=5000000")
		if called {
			t.Fatal("handler reported progress with zero duration")
		}
	})
}

func TestWithProgressArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "injects both flags",
			args: []string{"-i", "input.mp4", "output.mp4"},
			want: []string{
				"-progress",
				"pipe:1",
				"-nostats",
				"-i",
				"input.mp4",
				"output.mp4",
			},
		},
		{
			name: "empty args",
			args: []string{},
			want: []string{"-progress", "pipe:1", "-nostats"},
		},
		{
			name: "keeps existing progress flag",
			args: []string{"-progress", "pipe:2", "-i", "input.mp4"},
			want: []string{
				"-nostats",
				"-progress",
				"pipe:2",
				"-i",
				"input.mp4",
			},
		},
		{
			name: "keeps existing nostats flag",
			args: []string{"-nostats", "-i", "input.mp4"},
			want: []string{
				"-progress",
				"pipe:1",
				"-nostats",
				"-i",
				"input.mp4",
			},
		},
		{
			name: "keeps both existing flags",
			args: []string{
				"-progress",
				"pipe:1",
				"-nostats",
				"-i",
				"input.mp4",
			},
			want: []string{
				"-progress",
				"pipe:1",
				"-nostats",
				"-i",
				"input.mp4",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			args := make([]string, len(tt.args), len(tt.args)+4)
			copy(args, tt.args)
			original := slices.Clone(args)

			got := WithProgressArgs(args)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("WithProgressArgs() = %v, want %v", got, tt.want)
			}
			if !slices.Equal(args, original) {
				t.Fatalf("WithProgressArgs mutated input: got %v, want %v", args, original)
			}
		})
	}
}

type runRecorder struct {
	runCalls int
	name     string
	args     []string
	err      error
}

func (r *runRecorder) Run(_ context.Context, name string, args []string) error {
	r.runCalls++
	r.name = name
	r.args = slices.Clone(args)
	return r.err
}

type progressRunRecorder struct {
	runRecorder
	progressCalls int
	progressName  string
	progressArgs  []string
	duration      float64
	progressErr   error
	emit          func(onProgress func(float64, string))
}

func (r *progressRunRecorder) RunWithProgress(
	_ context.Context,
	name string,
	args []string,
	durationSeconds float64,
	onProgress func(float64, string),
) error {
	r.progressCalls++
	r.progressName = name
	r.progressArgs = slices.Clone(args)
	r.duration = durationSeconds
	if r.emit != nil {
		r.emit(onProgress)
	}
	return r.progressErr
}

func TestRunWithProgress(t *testing.T) {
	ctx := context.Background()
	args := []string{"-i", "input.mp4", "output.mp4"}

	t.Run("falls back to Run and emits completion", func(t *testing.T) {
		runner := &runRecorder{}
		var events []progressEvent
		original := slices.Clone(args)

		if err := RunWithProgress(ctx, runner, args, 10, collectProgress(&events)); err != nil {
			t.Fatalf("RunWithProgress() error = %v", err)
		}
		if runner.runCalls != 1 {
			t.Fatalf("Run calls = %d, want 1", runner.runCalls)
		}
		if runner.name != "ffmpeg" {
			t.Fatalf("Run name = %q, want ffmpeg", runner.name)
		}
		if !slices.Equal(runner.args, args) {
			t.Fatalf("Run args = %v, want %v", runner.args, args)
		}
		if !slices.Equal(args, original) {
			t.Fatalf("RunWithProgress mutated args: got %v, want %v", args, original)
		}
		want := []progressEvent{{percent: 100, message: "completed"}}
		if !slices.Equal(events, want) {
			t.Fatalf("progress events = %#v, want %#v", events, want)
		}
	})

	t.Run("propagates fallback error without completion", func(t *testing.T) {
		sentinel := errors.New("ffmpeg failed")
		runner := &runRecorder{err: sentinel}
		var events []progressEvent

		err := RunWithProgress(ctx, runner, args, 10, collectProgress(&events))
		if !errors.Is(err, sentinel) {
			t.Fatalf("RunWithProgress() error = %v, want %v", err, sentinel)
		}
		if runner.runCalls != 1 {
			t.Fatalf("Run calls = %d, want 1", runner.runCalls)
		}
		if len(events) != 0 {
			t.Fatalf("progress events = %#v, want none", events)
		}
	})

	t.Run("uses progress runner when available", func(t *testing.T) {
		runner := &progressRunRecorder{
			emit: func(onProgress func(float64, string)) {
				onProgress(25, "Encoding… 25%")
			},
		}
		var events []progressEvent

		if err := RunWithProgress(ctx, runner, args, 12.5, collectProgress(&events)); err != nil {
			t.Fatalf("RunWithProgress() error = %v", err)
		}
		if runner.progressCalls != 1 {
			t.Fatalf("RunWithProgress calls = %d, want 1", runner.progressCalls)
		}
		if runner.runCalls != 0 {
			t.Fatalf("fallback Run calls = %d, want 0", runner.runCalls)
		}
		if runner.progressName != "ffmpeg" {
			t.Fatalf("RunWithProgress name = %q, want ffmpeg", runner.progressName)
		}
		if !slices.Equal(runner.progressArgs, args) {
			t.Fatalf("RunWithProgress args = %v, want %v", runner.progressArgs, args)
		}
		if runner.duration != 12.5 {
			t.Fatalf("RunWithProgress duration = %v, want 12.5", runner.duration)
		}
		want := []progressEvent{
			{percent: 25, message: "Encoding… 25%"},
			{percent: 100, message: "completed"},
		}
		if !slices.Equal(events, want) {
			t.Fatalf("progress events = %#v, want %#v", events, want)
		}
	})

	t.Run("propagates progress runner error without completion", func(t *testing.T) {
		sentinel := errors.New("progress ffmpeg failed")
		runner := &progressRunRecorder{progressErr: sentinel}
		var events []progressEvent

		err := RunWithProgress(ctx, runner, args, 10, collectProgress(&events))
		if !errors.Is(err, sentinel) {
			t.Fatalf("RunWithProgress() error = %v, want %v", err, sentinel)
		}
		if runner.progressCalls != 1 {
			t.Fatalf("RunWithProgress calls = %d, want 1", runner.progressCalls)
		}
		if runner.runCalls != 0 {
			t.Fatalf("fallback Run calls = %d, want 0", runner.runCalls)
		}
		if len(events) != 0 {
			t.Fatalf("progress events = %#v, want none", events)
		}
	})

	t.Run("nil onProgress invokes Run only", func(t *testing.T) {
		runner := &progressRunRecorder{}
		if err := RunWithProgress(ctx, runner, args, 10, nil); err != nil {
			t.Fatalf("RunWithProgress() error = %v", err)
		}
		if runner.runCalls != 1 {
			t.Fatalf("Run calls = %d, want 1", runner.runCalls)
		}
		if runner.progressCalls != 0 {
			t.Fatalf("RunWithProgress calls = %d, want 0", runner.progressCalls)
		}
		if runner.name != "ffmpeg" {
			t.Fatalf("Run name = %q, want ffmpeg", runner.name)
		}
		if !slices.Equal(runner.args, args) {
			t.Fatalf("Run args = %v, want %v", runner.args, args)
		}
	})
}
