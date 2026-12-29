package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"fileforge-desktop/internal/inspect"
)

func enhanceFakeFilterProbe(filters ...string) *FilterProbe {
	set := make(map[string]struct{}, len(filters))
	for _, filter := range filters {
		set[filter] = struct{}{}
	}

	return NewFilterProbe(FilterListerFunc(func(context.Context) (map[string]struct{}, error) {
		return set, nil
	}))
}

func allEnhanceFilters() []string {
	return []string{"vidstabdetect", "vidstabtransform", "yadif", "hqdn3d", "deband", "deflicker"}
}

func stubEnhanceMediaProbe(t *testing.T, source, output inspect.VideoMetadata) {
	t.Helper()

	original := EnhanceMediaProbe
	t.Cleanup(func() {
		EnhanceMediaProbe = original
	})

	var inputPath string
	EnhanceMediaProbe = func(_ context.Context, path string) (inspect.VideoMetadata, bool) {
		if inputPath == "" {
			inputPath = path
		}
		if path == inputPath {
			return source, true
		}
		return output, true
	}
}

type enhanceFakeRunner struct {
	calls         [][]string
	durations     []float64
	progressLines [][]string
	failOnCall    int
	failErr       error
}

func (r *enhanceFakeRunner) handle(ctx context.Context, name string, args []string) error {
	index := len(r.calls)
	r.calls = append(r.calls, append([]string{name}, args...))
	if r.failOnCall > 0 && index+1 == r.failOnCall {
		if len(args) > 0 && args[len(args)-1] != "-" {
			_ = os.WriteFile(args[len(args)-1], []byte("partial"), 0o644)
		}
		if r.failErr != nil {
			return r.failErr
		}
		return errors.New("ffmpeg exploded")
	}

	if len(args) == 0 {
		return nil
	}
	if args[len(args)-1] == "-" {
		for _, arg := range args {
			if strings.HasPrefix(arg, "vidstabdetect=") {
				if _, value, found := strings.Cut(arg, "result="); found {
					_ = os.WriteFile(value, []byte("trf"), 0o644)
				}
			}
		}
		return nil
	}

	return os.WriteFile(args[len(args)-1], []byte("rendered"), 0o644)
}

func (r *enhanceFakeRunner) Run(ctx context.Context, name string, args []string) error {
	return r.handle(ctx, name, args)
}

func (r *enhanceFakeRunner) RunWithProgress(ctx context.Context, name string, args []string, durationSeconds float64, onProgress func(percent float64, message string)) error {
	r.durations = append(r.durations, durationSeconds)
	if index := len(r.calls); index < len(r.progressLines) {
		handler := newFFmpegProgressHandler(durationSeconds, onProgress)
		for _, line := range r.progressLines[index] {
			handler(line)
		}
	}
	return r.handle(ctx, name, args)
}

func writeEnhanceFixtures(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(input, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	return input, filepath.Join(dir, "clip_enhanced.mp4")
}

func TestResolveEnhanceOptions(t *testing.T) {
	tests := []struct {
		name    string
		raw     map[string]any
		want    EnhanceOptions
		wantErr string
	}{
		{name: "default", raw: nil, want: DefaultEnhanceOptions()},
		{name: "phone-shaky", raw: map[string]any{"preset": "phone-shaky"}, want: EnhanceOptions{Preset: EnhancePresetPhoneShaky, Denoise: EnhanceDenoiseOff}},
		{name: "banding", raw: map[string]any{"preset": "banding"}, want: EnhanceOptions{Preset: EnhancePresetBanding, Denoise: EnhanceDenoiseOff}},
		{
			name: "custom stabilize defaults",
			raw:  map[string]any{"preset": "custom", "stabilize": true},
			want: EnhanceOptions{
				Preset:    EnhancePresetCustom,
				Stabilize: true,
				Shakiness: EnhanceDefaultShakiness,
				Smoothing: EnhanceDefaultSmoothing,
				Denoise:   EnhanceDenoiseOff,
			},
		},
		{
			name: "custom smoothing zero",
			raw:  map[string]any{"preset": "custom", "stabilize": true, "shakiness": 3, "smoothing": 0},
			want: EnhanceOptions{
				Preset:    EnhancePresetCustom,
				Stabilize: true,
				Shakiness: 3,
				Smoothing: 0,
				Denoise:   EnhanceDenoiseOff,
			},
		},
		{
			name: "custom all effects",
			raw: map[string]any{
				"preset":      "custom",
				"stabilize":   true,
				"shakiness":   10,
				"smoothing":   1000,
				"denoise":     "strong",
				"deband":      true,
				"deflicker":   true,
				"deinterlace": true,
			},
			want: EnhanceOptions{
				Preset:      EnhancePresetCustom,
				Stabilize:   true,
				Shakiness:   10,
				Smoothing:   1000,
				Denoise:     EnhanceDenoiseStrong,
				Deband:      true,
				Deflicker:   true,
				Deinterlace: true,
			},
		},
		{name: "unknown preset", raw: map[string]any{"preset": "cinema"}, wantErr: ErrorCodeVideoEnhancePresetInvalid},
		{name: "non string preset", raw: map[string]any{"preset": 4}, wantErr: ErrorCodeVideoEnhancePresetInvalid},
		{name: "unknown key", raw: map[string]any{"preset": "banding", "contrast": 2}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "preset with custom key", raw: map[string]any{"preset": "banding", "deband": true}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "custom empty", raw: map[string]any{"preset": "custom"}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "custom denoise off only", raw: map[string]any{"preset": "custom", "denoise": "off"}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "bad denoise", raw: map[string]any{"preset": "custom", "denoise": "ultra"}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "bad denoise type", raw: map[string]any{"preset": "custom", "denoise": 2}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "shakiness without stabilize", raw: map[string]any{"preset": "custom", "deband": true, "shakiness": 4}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "smoothing without stabilize", raw: map[string]any{"preset": "custom", "deband": true, "smoothing": 10}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "shakiness low", raw: map[string]any{"preset": "custom", "stabilize": true, "shakiness": 0}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "shakiness high", raw: map[string]any{"preset": "custom", "stabilize": true, "shakiness": 11}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "shakiness fractional", raw: map[string]any{"preset": "custom", "stabilize": true, "shakiness": 4.5}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "smoothing low", raw: map[string]any{"preset": "custom", "stabilize": true, "smoothing": -1}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "smoothing high", raw: map[string]any{"preset": "custom", "stabilize": true, "smoothing": 1001}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
		{name: "bad boolean", raw: map[string]any{"preset": "custom", "deband": "yes"}, wantErr: ErrorCodeVideoEnhanceOptionInvalid},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ResolveEnhanceOptions(testCase.raw)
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

func TestBuildEnhanceFilterChainExactPresetsAndOrder(t *testing.T) {
	trf := filepath.Join(t.TempDir(), "transforms.trf")
	tests := []struct {
		name    string
		options EnhanceOptions
		want    string
	}{
		{
			name:    "phone-shaky",
			options: EnhanceOptions{Preset: EnhancePresetPhoneShaky},
			want:    "vidstabtransform=input=" + filepath.ToSlash(trf) + ":smoothing=15,hqdn3d=1.5:1.5:3:3",
		},
		{
			name:    "low-light",
			options: EnhanceOptions{Preset: EnhancePresetLowLight},
			want:    "hqdn3d=4:4:10:10,deband",
		},
		{
			name:    "old-tape",
			options: EnhanceOptions{Preset: EnhancePresetOldTape},
			want:    "yadif,hqdn3d=2.5:2.5:6:6,deflicker",
		},
		{
			name:    "banding",
			options: EnhanceOptions{Preset: EnhancePresetBanding},
			want:    "hqdn3d=1.5:1.5:3:3,deband",
		},
		{
			name: "custom all",
			options: EnhanceOptions{
				Preset:      EnhancePresetCustom,
				Stabilize:   true,
				Shakiness:   7,
				Smoothing:   20,
				Denoise:     EnhanceDenoiseMedium,
				Deband:      true,
				Deflicker:   true,
				Deinterlace: true,
			},
			want: "yadif,vidstabtransform=input=" + filepath.ToSlash(trf) + ":smoothing=20,hqdn3d=2.5:2.5:6:6,deband,deflicker",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := BuildEnhanceFilterChain(testCase.options, trf)
			if err != nil {
				t.Fatalf("filter chain: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("filter chain = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestEnhanceRequiredFilters(t *testing.T) {
	tests := []struct {
		options EnhanceOptions
		want    []string
	}{
		{options: EnhanceOptions{Preset: EnhancePresetPhoneShaky}, want: []string{"vidstabdetect", "vidstabtransform", "hqdn3d"}},
		{options: EnhanceOptions{Preset: EnhancePresetLowLight}, want: []string{"hqdn3d", "deband"}},
		{options: EnhanceOptions{Preset: EnhancePresetOldTape}, want: []string{"yadif", "hqdn3d", "deflicker"}},
		{options: EnhanceOptions{Preset: EnhancePresetBanding}, want: []string{"hqdn3d", "deband"}},
		{
			options: EnhanceOptions{Preset: EnhancePresetCustom, Stabilize: true, Shakiness: 5, Smoothing: 15, Denoise: EnhanceDenoiseStrong, Deband: true, Deflicker: true, Deinterlace: true},
			want:    []string{"yadif", "vidstabdetect", "vidstabtransform", "hqdn3d", "deband", "deflicker"},
		},
	}
	for _, testCase := range tests {
		if got := EnhanceRequiredFilters(testCase.options); !reflect.DeepEqual(got, testCase.want) {
			t.Fatalf("required filters = %v, want %v", got, testCase.want)
		}
	}
}

func TestFilterProbeParseAndMissing(t *testing.T) {
	output := `
Filters:
 T.. = Timeline support
 TS. vidstabdetect     V->V       Extract relative transformations.
 TS. vidstabtransform  V->V       Transform the frames.
 TS. yadif             V->V       Deinterlace the input image.
 ... hqdn3d            V->V       Apply a High Quality 3D Denoiser.
 ... deband            V->V       Debands video.
 ... deflicker         V->V       Remove temporal frame luminance variations.
`
	filters := ParseVideoFilterList(output)
	for _, want := range []string{"vidstabdetect", "vidstabtransform", "yadif", "hqdn3d", "deband", "deflicker"} {
		if _, ok := filters[want]; !ok {
			t.Fatalf("expected filter %q in %v", want, filters)
		}
	}
	for _, unwanted := range []string{"Filters:", "Timeline", "V->V"} {
		if _, ok := filters[unwanted]; ok {
			t.Fatalf("did not expect %q in filter set", unwanted)
		}
	}

	probe := enhanceFakeFilterProbe("hqdn3d", "deband")
	missing, err := probe.Missing(context.Background(), []string{"vidstabdetect", "hqdn3d", "deflicker"})
	if err != nil {
		t.Fatalf("missing: %v", err)
	}
	if want := []string{"vidstabdetect", "deflicker"}; !reflect.DeepEqual(missing, want) {
		t.Fatalf("missing = %v, want %v", missing, want)
	}
}

func TestEnhanceMissingFilterIsTyped(t *testing.T) {
	input, output := writeEnhanceFixtures(t)
	runner := &enhanceFakeRunner{}
	err := Enhance(context.Background(), stubMergeRuntimeProbe{}, enhanceFakeFilterProbe("hqdn3d"), runner, EnhanceRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    EnhanceOptions{Preset: EnhancePresetCustom, Deband: true},
	}, nil)
	if err == nil || err.Code != ErrorCodeVideoEnhanceFilterUnavailable {
		t.Fatalf("expected filter unavailable, got %+v", err)
	}
	if !strings.Contains(err.Message, "deband") {
		t.Fatalf("missing filter message should name deband: %q", err.Message)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("missing filter must not run ffmpeg, calls = %d", len(runner.calls))
	}
}

func TestBuildEnhanceArgsAudioCopyAndEncoding(t *testing.T) {
	input, output := writeEnhanceFixtures(t)
	trf := filepath.Join(t.TempDir(), "transforms.trf")

	copyArgs, err := BuildEnhanceEncodeArgs(EnhanceRequest{
		InputPath:     input,
		OutputPath:    output,
		TargetFormat:  TargetFormatMP4,
		QualityPreset: EnhanceQualityPreset,
		Options:       EnhanceOptions{Preset: EnhancePresetPhoneShaky},
		HasAudio:      true,
		AudioCodec:    "aac",
	}, trf)
	if err != nil {
		t.Fatalf("copy args: %v", err)
	}
	if !containsArgSequence(copyArgs, "-c:a", "copy") {
		t.Fatalf("expected audio copy, got %v", copyArgs)
	}
	if !containsArgSequence(copyArgs, "-movflags", "+faststart") {
		t.Fatalf("expected faststart, got %v", copyArgs)
	}
	if !containsArgSequence(copyArgs, "-map", "0:v:0", "-map", "0:a?") {
		t.Fatalf("expected explicit stream mapping, got %v", copyArgs)
	}

	reencodeArgs, err := BuildEnhanceEncodeArgs(EnhanceRequest{
		InputPath:     input,
		OutputPath:    output,
		TargetFormat:  TargetFormatMP4,
		QualityPreset: EnhanceQualityPreset,
		Options:       EnhanceOptions{Preset: EnhancePresetBanding},
		HasAudio:      true,
		AudioCodec:    "pcm_s16le",
	}, "")
	if err != nil {
		t.Fatalf("reencode args: %v", err)
	}
	if !containsArgSequence(reencodeArgs, "-c:a", "aac", "-b:a", "160k") {
		t.Fatalf("expected aac fallback, got %v", reencodeArgs)
	}

	noAudioArgs, err := BuildEnhanceEncodeArgs(EnhanceRequest{
		InputPath:     input,
		OutputPath:    output,
		TargetFormat:  TargetFormatMP4,
		QualityPreset: EnhanceQualityPreset,
		Options:       EnhanceOptions{Preset: EnhancePresetBanding},
		HasAudio:      false,
	}, "")
	if err != nil {
		t.Fatalf("no-audio args: %v", err)
	}
	if !containsArgSequence(noAudioArgs, "-an") {
		t.Fatalf("expected -an for a silent source, got %v", noAudioArgs)
	}

	webmOutput := filepath.Join(filepath.Dir(input), "clip_enhanced.webm")
	webmArgs, err := BuildEnhanceEncodeArgs(EnhanceRequest{
		InputPath:     input,
		OutputPath:    webmOutput,
		TargetFormat:  TargetFormatWebM,
		QualityPreset: EnhanceQualityPreset,
		Options:       EnhanceOptions{Preset: EnhancePresetBanding},
		HasAudio:      true,
		AudioCodec:    "aac",
	}, "")
	if err != nil {
		t.Fatalf("webm args: %v", err)
	}
	if !containsArgSequence(webmArgs, "-c:v", "libvpx-vp9") {
		t.Fatalf("expected vp9 for webm, got %v", webmArgs)
	}
	if !containsArgSequence(webmArgs, "-c:a", "libopus", "-b:a", "128k") {
		t.Fatalf("aac is not webm-compatible and must be re-encoded, got %v", webmArgs)
	}
}

func TestValidateEnhanceRequestRejectsBadPathsFormatsAndOptions(t *testing.T) {
	input, output := writeEnhanceFixtures(t)
	tests := []struct {
		name   string
		mutate func(*EnhanceRequest)
		want   string
	}{
		{name: "unsupported input", mutate: func(req *EnhanceRequest) { req.InputPath = strings.TrimSuffix(req.InputPath, ".mp4") + ".txt" }, want: ErrorCodeVideoEnhanceInputUnsupported},
		{name: "format mismatch", mutate: func(req *EnhanceRequest) { req.OutputPath = strings.TrimSuffix(req.OutputPath, ".mp4") + ".webm" }, want: ErrorCodeVideoEnhanceFormatMismatch},
		{name: "invalid options", mutate: func(req *EnhanceRequest) { req.Options = EnhanceOptions{Preset: "nope"} }, want: ErrorCodeVideoEnhancePresetInvalid},
		{name: "output exists", mutate: func(req *EnhanceRequest) {
			_ = os.WriteFile(req.OutputPath, []byte("existing"), 0o644)
		}, want: ErrorCodeVideoEnhanceOutputExists},
		{name: "output collision", mutate: func(req *EnhanceRequest) { req.OutputPath = input }, want: ErrorCodeVideoEnhanceOutputCollides},
		{name: "missing output dir", mutate: func(req *EnhanceRequest) { req.OutputPath = filepath.Join(filepath.Dir(output), "missing", "out.mp4") }, want: ErrorCodeVideoEnhanceOutputDirNotFound},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			req := EnhanceRequest{
				InputPath:     input,
				OutputPath:    output,
				TargetFormat:  TargetFormatMP4,
				QualityPreset: EnhanceQualityPreset,
				Options:       EnhanceOptions{Preset: EnhancePresetBanding},
			}
			testCase.mutate(&req)
			err := ValidateEnhanceRequest(req)
			if err == nil || err.Code != testCase.want {
				t.Fatalf("expected %q, got %+v", testCase.want, err)
			}
		})
	}
}

func TestMapEnhanceExecutionErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "cancelled", err: context.Canceled, want: ErrorCodeVideoEnhanceCancelled},
		{name: "output write", err: errors.New("Error opening output file: Permission denied"), want: ErrorCodeVideoEnhanceOutputWriteFailed},
		{name: "filter", err: errors.New("No such filter: deband"), want: ErrorCodeVideoEnhanceFilterUnavailable},
		{name: "encoder", err: errors.New("Unknown encoder 'libx264'"), want: ErrorCodeVideoEnhanceEncoderUnavailable},
		{name: "input open", err: errors.New("No such file or directory"), want: ErrorCodeVideoEnhanceInputOpenFailed},
		{name: "generic", err: errors.New("boom"), want: ErrorCodeVideoEnhanceFailed},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := mapEnhanceExecutionError(testCase.err)
			if err == nil || err.Code != testCase.want {
				t.Fatalf("error = %+v, want %q", err, testCase.want)
			}
		})
	}
	if mapEnhanceExecutionError(nil) != nil {
		t.Fatal("nil error must map to nil")
	}
}

func TestEnhanceTwoPassStabilizationPublishesAndCleansUp(t *testing.T) {
	input, output := writeEnhanceFixtures(t)
	stubEnhanceMediaProbe(t, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	}, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})

	runner := &enhanceFakeRunner{
		progressLines: [][]string{
			{"out_time_ms=5000000", "progress=end"},
			{"out_time_ms=5000000", "out_time_ms=10000000", "progress=end"},
		},
	}
	var events []EnhanceProgressEvent
	err := Enhance(context.Background(), stubMergeRuntimeProbe{}, enhanceFakeFilterProbe(allEnhanceFilters()...), runner, EnhanceRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    EnhanceOptions{Preset: EnhancePresetPhoneShaky},
	}, func(evt EnhanceProgressEvent) {
		events = append(events, evt)
	})
	if err != nil {
		t.Fatalf("enhance: %v", err)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("ffmpeg calls = %d, want 2 (detect then encode)", len(runner.calls))
	}

	detectArgs := runner.calls[0]
	if !hasEnhanceArgSequence(detectArgs, "-f", "null", "-") {
		t.Fatalf("pass 1 must discard frames to null: %v", detectArgs)
	}
	detectFilter := enhanceArgAfter(detectArgs, "-vf")
	if !strings.HasPrefix(detectFilter, "vidstabdetect=shakiness=6:accuracy=15:result=") {
		t.Fatalf("detect filter = %q", detectFilter)
	}
	trfPath := strings.TrimPrefix(detectFilter, "vidstabdetect=shakiness=6:accuracy=15:result=")
	if filepath.Base(trfPath) != enhanceTransformFile {
		t.Fatalf("trf path = %q, want transforms.trf", trfPath)
	}
	if _, statErr := os.Stat(filepath.Dir(trfPath)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the temporary trf workspace must be removed after success, stat err = %v", statErr)
	}

	encodeArgs := runner.calls[1]
	encodeFilter := enhanceArgAfter(encodeArgs, "-vf")
	wantFilter := "vidstabtransform=input=" + filepath.ToSlash(trfPath) + ":smoothing=15,hqdn3d=1.5:1.5:3:3"
	if encodeFilter != wantFilter {
		t.Fatalf("encode filter = %q, want %q", encodeFilter, wantFilter)
	}
	tempOutput := encodeArgs[len(encodeArgs)-1]
	if tempOutput == output {
		t.Fatal("ffmpeg must write to a temp sibling, not the final output")
	}
	if filepath.Dir(tempOutput) != filepath.Dir(output) || filepath.Ext(tempOutput) != ".mp4" {
		t.Fatalf("unexpected temp output path %q", tempOutput)
	}
	if _, statErr := os.Stat(output); statErr != nil {
		t.Fatalf("expected published output: %v", statErr)
	}
	assertNoVideoTempOutputs(t, filepath.Dir(output))

	if len(runner.durations) != 2 || runner.durations[0] != 10 || runner.durations[1] != 10 {
		t.Fatalf("progress durations = %v, want [10 10]", runner.durations)
	}
	stages := make([]string, 0, len(events))
	lastPercent := -1.0
	for _, evt := range events {
		stages = append(stages, evt.Stage)
		if evt.Percent < lastPercent {
			t.Fatalf("progress moved backwards: %v after %v", evt.Percent, lastPercent)
		}
		lastPercent = evt.Percent
	}
	for _, wantStage := range []string{"enhance.prepare", "enhance.detect", "enhance.encode", "enhance.done"} {
		if !containsEnhanceString(stages, wantStage) {
			t.Fatalf("progress stages = %v, missing %q", stages, wantStage)
		}
	}
}

func TestEnhanceSinglePassWithoutStabilization(t *testing.T) {
	input, output := writeEnhanceFixtures(t)
	stubEnhanceMediaProbe(t, inspect.VideoMetadata{
		DurationSeconds: 4,
		Width:           320,
		Height:          180,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	}, inspect.VideoMetadata{
		DurationSeconds: 4,
		Width:           320,
		Height:          180,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})

	runner := &enhanceFakeRunner{}
	err := Enhance(context.Background(), stubMergeRuntimeProbe{}, enhanceFakeFilterProbe(allEnhanceFilters()...), runner, EnhanceRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    EnhanceOptions{Preset: EnhancePresetBanding},
	}, nil)
	if err != nil {
		t.Fatalf("enhance: %v", err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("ffmpeg calls = %d, want 1", len(runner.calls))
	}
	if hasEnhanceArgSequence(runner.calls[0], "vidstabdetect") {
		t.Fatalf("non-stabilizing preset must not run detect: %v", runner.calls[0])
	}
	if got := enhanceArgAfter(runner.calls[0], "-vf"); got != "hqdn3d=1.5:1.5:3:3,deband" {
		t.Fatalf("filter = %q", got)
	}
	if _, statErr := os.Stat(output); statErr != nil {
		t.Fatalf("expected published output: %v", statErr)
	}
}

func TestEnhanceFailureRemovesTransformsAndTempOutput(t *testing.T) {
	input, output := writeEnhanceFixtures(t)
	stubEnhanceMediaProbe(t, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	}, inspect.VideoMetadata{})

	runner := &enhanceFakeRunner{failOnCall: 2, failErr: errors.New("ffmpeg exploded")}
	err := Enhance(context.Background(), stubMergeRuntimeProbe{}, enhanceFakeFilterProbe(allEnhanceFilters()...), runner, EnhanceRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    EnhanceOptions{Preset: EnhancePresetPhoneShaky},
	}, nil)
	if err == nil || err.Code != ErrorCodeVideoEnhanceFailed {
		t.Fatalf("expected failed code, got %+v", err)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("ffmpeg calls = %d, want 2", len(runner.calls))
	}
	trfPath := strings.TrimPrefix(enhanceArgAfter(runner.calls[0], "-vf"), "vidstabdetect=shakiness=6:accuracy=15:result=")
	if _, statErr := os.Stat(filepath.Dir(trfPath)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("temporary trf workspace left behind after error: %v", statErr)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("failed run must not publish output: %v", statErr)
	}
	assertNoVideoTempOutputs(t, filepath.Dir(output))
}

func TestEnhanceCancellationStopsBeforePassTwo(t *testing.T) {
	input, output := writeEnhanceFixtures(t)
	stubEnhanceMediaProbe(t, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	}, inspect.VideoMetadata{})

	runner := &enhanceFakeRunner{failOnCall: 1, failErr: context.Canceled}
	err := Enhance(context.Background(), stubMergeRuntimeProbe{}, enhanceFakeFilterProbe(allEnhanceFilters()...), runner, EnhanceRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    EnhanceOptions{Preset: EnhancePresetPhoneShaky},
	}, nil)
	if err == nil || err.Code != ErrorCodeVideoEnhanceCancelled {
		t.Fatalf("expected cancelled code, got %+v", err)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("cancellation must stop before pass 2, calls = %d", len(runner.calls))
	}
	trfPath := strings.TrimPrefix(enhanceArgAfter(runner.calls[0], "-vf"), "vidstabdetect=shakiness=6:accuracy=15:result=")
	if _, statErr := os.Stat(filepath.Dir(trfPath)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("temporary trf workspace left behind after cancel: %v", statErr)
	}
}

func TestEnhanceVerifyFailureDoesNotPublish(t *testing.T) {
	input, output := writeEnhanceFixtures(t)
	stubEnhanceMediaProbe(t, inspect.VideoMetadata{
		DurationSeconds: 10,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	}, inspect.VideoMetadata{
		DurationSeconds: 30,
		Width:           640,
		Height:          360,
		VideoCodec:      "h264",
		AudioCodec:      "aac",
	})

	runner := &enhanceFakeRunner{}
	err := Enhance(context.Background(), stubMergeRuntimeProbe{}, enhanceFakeFilterProbe(allEnhanceFilters()...), runner, EnhanceRequest{
		InputPath:  input,
		OutputPath: output,
		Options:    EnhanceOptions{Preset: EnhancePresetBanding},
	}, nil)
	if err == nil || err.Code != ErrorCodeVideoEnhanceVerifyFailed {
		t.Fatalf("expected verify failure, got %+v", err)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("verify failure must not publish output: %v", statErr)
	}
	assertNoVideoTempOutputs(t, filepath.Dir(output))
}

func TestEnhanceIntegrationPhoneShakyAndAllEffects(t *testing.T) {
	ffmpegPath, ffprobePath := requireFFmpeg(t)
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	generateAudioSyncVideo(t, ffmpegPath, input, 1, 440)

	probe := NewFFmpegRuntimeProbe()
	filters := NewFilterProbe(ExecFilterLister{})
	runner := &ExecCommandRunner{}
	for name, options := range map[string]EnhanceOptions{
		"phone-shaky": {Preset: EnhancePresetPhoneShaky},
		"all-effects": {
			Preset:      EnhancePresetCustom,
			Stabilize:   true,
			Shakiness:   5,
			Smoothing:   10,
			Denoise:     EnhanceDenoiseMedium,
			Deband:      true,
			Deflicker:   true,
			Deinterlace: true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			output := filepath.Join(dir, "clip_"+name+"_enhanced.mp4")
			var stages []string
			err := Enhance(context.Background(), probe, filters, runner, EnhanceRequest{
				InputPath:  input,
				OutputPath: output,
				Options:    options,
			}, func(evt EnhanceProgressEvent) {
				stages = append(stages, evt.Stage)
			})
			if err != nil {
				t.Fatalf("enhance: %v", err)
			}
			if options.Preset == EnhancePresetPhoneShaky {
				if !containsEnhanceString(stages, "enhance.detect") || !containsEnhanceString(stages, "enhance.encode") {
					t.Fatalf("stages = %v, want detect and encode", stages)
				}
			}
			codec, videoCount, audioCount, duration := probeAudioSyncOutput(t, ffprobePath, output)
			if codec != "h264" || videoCount != 1 || audioCount != 1 {
				t.Fatalf("output streams = %s %d/%d, want h264 1/1", codec, videoCount, audioCount)
			}
			if duration < 0.5 || duration > 1.5 {
				t.Fatalf("output duration = %.2f s, want about 1 s", duration)
			}
		})
	}
}

func hasEnhanceArgSequence(args []string, want ...string) bool {
	if len(want) == 0 {
		return true
	}
	for index := 0; index+len(want) <= len(args); index++ {
		matched := true
		for offset, value := range want {
			if args[index+offset] != value {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func enhanceArgAfter(args []string, flag string) string {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == flag {
			return args[index+1]
		}
	}
	return ""
}

func containsEnhanceString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
