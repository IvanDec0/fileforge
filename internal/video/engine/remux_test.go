package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func remuxTestSource() StreamProbeResult {
	return StreamProbeResult{
		Path:            "/tmp/remux-fixture/clip.mp4",
		FormatName:      "mov,mp4,m4a,3gp,3g2,mj2",
		DurationSeconds: 10,
		BitRate:         123456,
		Title:           "Fixture",
		Streams: []StreamInfo{
			{Index: 0, CodecType: StreamTypeVideo, CodecName: "h264", Profile: "High", Language: "und", Default: true, Width: 1280, Height: 720, DurationSeconds: 10},
			{Index: 1, CodecType: StreamTypeAudio, CodecName: "aac", Language: "eng", Title: "English", Default: true, Channels: 2, DurationSeconds: 10},
			{Index: 2, CodecType: StreamTypeAudio, CodecName: "mp3", Language: "spa", Title: "Spanish", Channels: 2, DurationSeconds: 10},
			{Index: 3, CodecType: StreamTypeSubtitle, CodecName: "subrip", Language: "eng", Title: "Subs", DurationSeconds: 9},
			{Index: 4, CodecType: StreamTypeData, CodecName: "bin_data"},
		},
		Chapters: []ChapterInfo{
			{Index: 0, StartSeconds: 0, EndSeconds: 5, Title: "Intro"},
			{Index: 1, StartSeconds: 5, EndSeconds: 10, Title: "Outro"},
		},
	}
}

func remuxArgValues(args []string, flag string) []string {
	values := make([]string, 0)
	for index := 0; index+1 < len(args); index++ {
		if args[index] == flag {
			values = append(values, args[index+1])
		}
	}
	return values
}

func remuxHasMetadata(args []string, spec, pair string) bool {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == spec && args[index+1] == pair {
			return true
		}
	}
	return false
}

func remuxHasMetadataArg(args []string, spec string) bool {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == "-metadata:s:"+spec {
			return true
		}
	}
	return false
}

func remuxHasEncoderArgs(t *testing.T, args []string) {
	t.Helper()
	for index, arg := range args {
		switch arg {
		case "-c:v", "-c:a", "-codec:v", "-codec:a", "-vcodec", "-acodec":
			t.Fatalf("remux args must never re-encode video or audio, found %q in %v", arg, args)
		case "-c":
			if index+1 >= len(args) || args[index+1] != "copy" {
				t.Fatalf("the global codec mode must be copy, found %q", args)
			}
		}
	}
}

func remuxMapValues(args []string) []string {
	return remuxArgValues(args, "-map")
}

func TestResolveRemuxOptions(t *testing.T) {
	defaults, err := ResolveRemuxOptions(nil)
	if err != nil {
		t.Fatalf("defaults failed: %+v", err)
	}
	if defaults.Container != RemuxContainerSame || len(defaults.Tracks) != 0 || len(defaults.AddSubtitles) != 0 {
		t.Fatalf("defaults = %+v", defaults)
	}

	options, resolveErr := ResolveRemuxOptions(map[string]any{
		"outputDir":    "/tmp/out",
		"container":    "mkv",
		"tracks":       `[{"index":0,"keep":true,"language":"eng","title":"Main"},{"index":2,"keep":false,"language":""}]`,
		"addSubtitles": `[{"path":"/tmp/sub.srt","language":"spa","title":"Spanish"}]`,
	})
	if resolveErr != nil {
		t.Fatalf("resolve options: %+v", resolveErr)
	}
	if options.Container != RemuxContainerMKV || len(options.Tracks) != 2 || len(options.AddSubtitles) != 1 {
		t.Fatalf("options = %+v", options)
	}
	track := options.Tracks[0]
	if track.Index != 0 || !track.Keep || track.Language != "eng" || !track.HasLanguage || track.Title != "Main" || !track.HasTitle {
		t.Fatalf("track 0 = %+v", track)
	}
	second := options.Tracks[1]
	if second.Index != 2 || second.Keep || !second.HasLanguage || second.HasTitle {
		t.Fatalf("track 1 = %+v", second)
	}
	subtitle := options.AddSubtitles[0]
	if subtitle.Path != "/tmp/sub.srt" || subtitle.Language != "spa" || subtitle.Title != "Spanish" {
		t.Fatalf("subtitle = %+v", subtitle)
	}

	tracksJSON := RemuxTracksJSON(options.Tracks)
	roundTrip, roundErr := ResolveRemuxOptions(map[string]any{"container": "mkv", "tracks": tracksJSON, "addSubtitles": RemuxSubtitlesJSON(options.AddSubtitles)})
	if roundErr != nil {
		t.Fatalf("round-trip options: %+v", roundErr)
	}
	if !reflect.DeepEqual(options, roundTrip) {
		t.Fatalf("round-trip drifted: %+v != %+v", roundTrip, options)
	}
	if RemuxTracksJSON(nil) != "[]" || RemuxSubtitlesJSON(nil) != "[]" {
		t.Fatal("empty effective JSON must be []")
	}
}

func TestResolveRemuxOptionsValidation(t *testing.T) {
	tooManyTracks := make([]string, 0, VideoRemuxMaxStreams+1)
	for index := 0; index <= VideoRemuxMaxStreams; index++ {
		tooManyTracks = append(tooManyTracks, fmt.Sprintf(`{"index":%d}`, index))
	}
	tooManySubtitles := make([]string, 0, RemuxMaxSubtitleFiles+1)
	for index := 0; index <= RemuxMaxSubtitleFiles; index++ {
		tooManySubtitles = append(tooManySubtitles, fmt.Sprintf(`{"path":"/tmp/s%d.srt"}`, index))
	}

	cases := []struct {
		name     string
		options  map[string]any
		wantCode string
	}{
		{name: "unknown option", options: map[string]any{"zoom": 2}, wantCode: ErrorCodeVideoRemuxOptionsInvalid},
		{name: "bad container", options: map[string]any{"container": "avi"}, wantCode: ErrorCodeVideoRemuxContainerInvalid},
		{name: "non-string container", options: map[string]any{"container": 1}, wantCode: ErrorCodeVideoRemuxContainerInvalid},
		{name: "non-string tracks", options: map[string]any{"tracks": []any{}}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "empty tracks string", options: map[string]any{"tracks": "  "}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "malformed tracks", options: map[string]any{"tracks": "{"}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "tracks trailing garbage", options: map[string]any{"tracks": `[{"index":0}] garbage`}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "tracks not array", options: map[string]any{"tracks": `{"index":0}`}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "track not object", options: map[string]any{"tracks": `[1]`}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "track missing index", options: map[string]any{"tracks": `[{"keep":true}]`}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "track negative index", options: map[string]any{"tracks": `[{"index":-1}]`}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "track fractional index", options: map[string]any{"tracks": `[{"index":1.5}]`}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "track unknown key", options: map[string]any{"tracks": `[{"index":0,"codec":"aac"}]`}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "track duplicate", options: map[string]any{"tracks": `[{"index":0},{"index":0}]`}, wantCode: ErrorCodeVideoRemuxTrackDuplicate},
		{name: "track keep not bool", options: map[string]any{"tracks": `[{"index":0,"keep":"yes"}]`}, wantCode: ErrorCodeVideoRemuxTracksInvalid},
		{name: "track language type", options: map[string]any{"tracks": `[{"index":0,"language":2}]`}, wantCode: ErrorCodeVideoRemuxTrackOverrideInvalid},
		{name: "track language control", options: map[string]any{"tracks": `[{"index":0,"language":"eng\nx"}]`}, wantCode: ErrorCodeVideoRemuxTrackOverrideInvalid},
		{name: "track title too long", options: map[string]any{"tracks": `[{"index":0,"title":"` + strings.Repeat("a", remuxMaxTitleLen+1) + `"}]`}, wantCode: ErrorCodeVideoRemuxTrackOverrideInvalid},
		{name: "track limit", options: map[string]any{"tracks": "[" + strings.Join(tooManyTracks, ",") + "]"}, wantCode: ErrorCodeVideoRemuxTrackLimit},
		{name: "non-string subtitles", options: map[string]any{"addSubtitles": 5}, wantCode: ErrorCodeVideoRemuxSubtitleInvalid},
		{name: "malformed subtitles", options: map[string]any{"addSubtitles": "nope"}, wantCode: ErrorCodeVideoRemuxSubtitleInvalid},
		{name: "subtitles trailing garbage", options: map[string]any{"addSubtitles": `[{"path":"/tmp/a.srt"}] extra`}, wantCode: ErrorCodeVideoRemuxSubtitleInvalid},
		{name: "subtitle not object", options: map[string]any{"addSubtitles": `[true]`}, wantCode: ErrorCodeVideoRemuxSubtitleInvalid},
		{name: "subtitle missing path", options: map[string]any{"addSubtitles": `[{"language":"eng"}]`}, wantCode: ErrorCodeVideoRemuxSubtitleInvalid},
		{name: "subtitle unknown key", options: map[string]any{"addSubtitles": `[{"path":"/tmp/a.srt","codec":"x"}]`}, wantCode: ErrorCodeVideoRemuxSubtitleInvalid},
		{name: "subtitle unsupported ext", options: map[string]any{"addSubtitles": `[{"path":"/tmp/a.txt"}]`}, wantCode: ErrorCodeVideoRemuxSubtitleUnsupported},
		{name: "subtitle language type", options: map[string]any{"addSubtitles": `[{"path":"/tmp/a.srt","language":1}]`}, wantCode: ErrorCodeVideoRemuxSubtitleInvalid},
		{name: "subtitle title too long", options: map[string]any{"addSubtitles": `[{"path":"/tmp/a.srt","title":"` + strings.Repeat("a", remuxMaxTitleLen+1) + `"}]`}, wantCode: ErrorCodeVideoRemuxSubtitleInvalid},
		{name: "subtitle limit", options: map[string]any{"addSubtitles": "[" + strings.Join(tooManySubtitles, ",") + "]"}, wantCode: ErrorCodeVideoRemuxSubtitleLimit},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, resolveErr := ResolveRemuxOptions(testCase.options)
			if resolveErr == nil || resolveErr.Code != testCase.wantCode {
				t.Fatalf("error = %+v, want %s", resolveErr, testCase.wantCode)
			}
		})
	}
}

func TestBuildRemuxArgsDefaultKeepsAllCopyStreams(t *testing.T) {
	source := remuxTestSource()
	source.Path = "/tmp/remux-fixture/clip.mkv"
	source.FormatName = "matroska,webm"
	req := RemuxRequest{
		InputPath:  source.Path,
		OutputPath: "/tmp/remux-fixture/clip_remux.mkv",
		Options:    DefaultRemuxOptions(),
	}

	args, argsErr := BuildRemuxArgs(req, source)
	if argsErr != nil {
		t.Fatalf("build args: %+v", argsErr)
	}
	if len(args) < len(ffmpegGlobalArgs) || strings.Join(args[:len(ffmpegGlobalArgs)], ",") != strings.Join(ffmpegGlobalArgs, ",") {
		t.Fatalf("global args missing at front: %v", args)
	}
	if got := remuxArgValues(args, "-i"); !reflect.DeepEqual(got, []string{source.Path}) {
		t.Fatalf("inputs = %v, want only the source", got)
	}
	wantMaps := []string{"0:0", "0:1", "0:2", "0:3"}
	if got := remuxMapValues(args); !reflect.DeepEqual(got, wantMaps) {
		t.Fatalf("maps = %v, want %v (data stream 4 must be skipped)", got, wantMaps)
	}
	if got := remuxArgValues(args, "-c"); !reflect.DeepEqual(got, []string{"copy"}) {
		t.Fatalf("codec mode = %v, want copy", got)
	}
	remuxHasEncoderArgs(t, args)
	if got := remuxArgValues(args, "-map_metadata"); !reflect.DeepEqual(got, []string{"0"}) {
		t.Fatalf("map_metadata = %v", got)
	}
	if got := remuxArgValues(args, "-map_chapters"); !reflect.DeepEqual(got, []string{"0"}) {
		t.Fatalf("map_chapters = %v", got)
	}
	if !remuxHasMetadata(args, "-metadata:s:a:0", "language=eng") || !remuxHasMetadata(args, "-metadata:s:a:0", "title=English") {
		t.Fatalf("audio 0 inherited tags missing: %v", args)
	}
	if !remuxHasMetadata(args, "-metadata:s:a:1", "language=spa") || !remuxHasMetadata(args, "-metadata:s:a:1", "title=Spanish") {
		t.Fatalf("audio 1 inherited tags missing: %v", args)
	}
	if !remuxHasMetadata(args, "-metadata:s:s:0", "language=eng") || !remuxHasMetadata(args, "-metadata:s:s:0", "title=Subs") {
		t.Fatalf("subtitle 0 inherited tags missing: %v", args)
	}
	if remuxHasMetadataArg(args, "v:0") {
		t.Fatalf("video und language must not be emitted: %v", args)
	}
	if strings.Join(remuxArgValues(args, "-c:s"), ",") != "" {
		t.Fatalf("no subtitle codec override is needed for MP4 without subtitles: %v", args)
	}
	if args[len(args)-1] != req.OutputPath {
		t.Fatalf("output arg = %q, want %q", args[len(args)-1], req.OutputPath)
	}
}

func TestBuildRemuxArgsSelectedTracksAndOverridesRenumberOrdinals(t *testing.T) {
	source := remuxTestSource()
	options, optionsErr := ResolveRemuxOptions(map[string]any{
		"tracks": `[
			{"index":0,"keep":true},
			{"index":1,"keep":false},
			{"index":2,"keep":true,"language":"deu","title":"Deutsch"},
			{"index":3,"keep":true,"language":"","title":""}
		]`,
	})
	if optionsErr != nil {
		t.Fatalf("resolve options: %+v", optionsErr)
	}
	req := RemuxRequest{InputPath: source.Path, OutputPath: "/tmp/remux-fixture/clip_remux.mp4", Options: options}
	args, argsErr := BuildRemuxArgs(req, source)
	if argsErr != nil {
		t.Fatalf("build args: %+v", argsErr)
	}
	if got := remuxMapValues(args); !reflect.DeepEqual(got, []string{"0:0", "0:2", "0:3"}) {
		t.Fatalf("maps = %v, want only kept streams in source order", got)
	}
	if !remuxHasMetadata(args, "-metadata:s:a:0", "language=deu") || !remuxHasMetadata(args, "-metadata:s:a:0", "title=Deutsch") {
		t.Fatalf("audio override must use the renumbered ordinal 0: %v", args)
	}
	if remuxHasMetadataArg(args, "a:1") {
		t.Fatalf("dropped audio must not produce an ordinal 1 override: %v", args)
	}
	if !remuxHasMetadata(args, "-metadata:s:s:0", "language=") || !remuxHasMetadata(args, "-metadata:s:s:0", "title=") {
		t.Fatalf("explicit empty overrides must clear subtitle tags: %v", args)
	}
	remuxHasEncoderArgs(t, args)

	plan, planErr := ResolveRemuxPlan(source, source.Path, options)
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if len(plan.Selected) != 3 {
		t.Fatalf("selected = %+v", plan.Selected)
	}
	audio := plan.Selected[1]
	if audio.CodecType != StreamTypeAudio || audio.SourceIndex != 2 || audio.Language != "deu" || audio.Title != "Deutsch" {
		t.Fatalf("selected audio = %+v", audio)
	}
	if plan.Selected[2].Language != "" || plan.Selected[2].Title != "" {
		t.Fatalf("cleared subtitle = %+v", plan.Selected[2])
	}
}

func TestRemuxPlanMKVExternalSubtitlesCopiesAndTracksOrdinals(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeRemuxFile(t, input, "input")
	srtPath := filepath.Join(dir, "extra.srt")
	assPath := filepath.Join(dir, "styled.ass")
	writeRemuxFile(t, srtPath, "1\n00:00:00,000 --> 00:00:01,000\nHi\n")
	writeRemuxFile(t, assPath, "[Events]\n")

	source := remuxTestSource()
	source.Path = input
	options, optionsErr := ResolveRemuxOptions(map[string]any{
		"container": "mkv",
		"tracks":    `[{"index":0,"keep":true},{"index":1,"keep":true},{"index":3,"keep":true}]`,
		"addSubtitles": fmt.Sprintf(
			`[{"path":%q,"language":"spa","title":"Spanish SRT"},{"path":%q,"language":"fra","title":"French ASS"}]`,
			srtPath, assPath,
		),
	})
	if optionsErr != nil {
		t.Fatalf("resolve options: %+v", optionsErr)
	}

	plan, planErr := ResolveRemuxPlan(source, input, options)
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if plan.Container != remuxContainerFamilyMKV || plan.OutputExtension != "mkv" || plan.SubtitleCodec != remuxSubtitleCodecCopy {
		t.Fatalf("plan container = %+v", plan)
	}
	if len(plan.Selected) != 5 {
		t.Fatalf("selected streams = %+v", plan.Selected)
	}
	wantCodecs := []string{"h264", "aac", "subrip", "subrip", "ass"}
	for index, want := range wantCodecs {
		if plan.Selected[index].CodecName != want {
			t.Fatalf("selected[%d].CodecName = %q, want %q", index, plan.Selected[index].CodecName, want)
		}
	}
	if plan.Selected[3].External != true || plan.Selected[3].ExternalInput != 1 || plan.Selected[3].Language != "spa" || plan.Selected[3].Title != "Spanish SRT" {
		t.Fatalf("external srt = %+v", plan.Selected[3])
	}
	if plan.Selected[4].ExternalInput != 2 || plan.Selected[4].Language != "fra" || plan.Selected[4].Title != "French ASS" {
		t.Fatalf("external ass = %+v", plan.Selected[4])
	}
	if len(plan.Warnings) != 0 {
		t.Fatalf("MKV copies subtitles without conversion warnings: %v", plan.Warnings)
	}

	req := RemuxRequest{InputPath: input, OutputPath: filepath.Join(dir, "clip_remux.mkv"), Options: options}
	args, argsErr := BuildRemuxArgs(req, source)
	if argsErr != nil {
		t.Fatalf("build args: %+v", argsErr)
	}
	if got := remuxArgValues(args, "-i"); !reflect.DeepEqual(got, []string{input, srtPath, assPath}) {
		t.Fatalf("inputs = %v", got)
	}
	if got := remuxMapValues(args); !reflect.DeepEqual(got, []string{"0:0", "0:1", "0:3", "1:s:0", "2:s:0"}) {
		t.Fatalf("maps = %v", got)
	}
	if got := remuxArgValues(args, "-c:s"); len(got) != 0 {
		t.Fatalf("MKV subtitles should be copied, got -c:s %v", got)
	}
	if !remuxHasMetadata(args, "-metadata:s:s:0", "language=eng") {
		t.Fatalf("source subtitle tags missing: %v", args)
	}
	if !remuxHasMetadata(args, "-metadata:s:s:1", "language=spa") || !remuxHasMetadata(args, "-metadata:s:s:1", "title=Spanish SRT") {
		t.Fatalf("external subtitle ordinal 1 missing: %v", args)
	}
	if !remuxHasMetadata(args, "-metadata:s:s:2", "language=fra") || !remuxHasMetadata(args, "-metadata:s:s:2", "title=French ASS") {
		t.Fatalf("external subtitle ordinal 2 missing: %v", args)
	}
	remuxHasEncoderArgs(t, args)
}

func TestRemuxPlanMP4ConvertsSubtitlesToMovTextWithWarnings(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mkv")
	writeRemuxFile(t, input, "input")
	assPath := filepath.Join(dir, "extra.ass")
	writeRemuxFile(t, assPath, "[Events]\n")

	source := remuxTestSource()
	source.Path = input
	source.FormatName = "matroska,webm"
	options, optionsErr := ResolveRemuxOptions(map[string]any{
		"container":    "mp4",
		"tracks":       `[{"index":0,"keep":true},{"index":1,"keep":true},{"index":3,"keep":true,"language":"eng","title":"Embedded"}]`,
		"addSubtitles": fmt.Sprintf(`[{"path":%q,"language":"fra","title":"French"}]`, assPath),
	})
	if optionsErr != nil {
		t.Fatalf("resolve options: %+v", optionsErr)
	}

	plan, planErr := ResolveRemuxPlan(source, input, options)
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if plan.Container != remuxContainerFamilyMP4 || plan.OutputExtension != "mp4" || plan.SubtitleCodec != remuxSubtitleCodecMovText {
		t.Fatalf("plan = %+v", plan)
	}
	for _, selected := range plan.Selected {
		if selected.CodecType == StreamTypeSubtitle && selected.CodecName != remuxSubtitleCodecMovText {
			t.Fatalf("MP4 subtitle codec = %q, want mov_text", selected.CodecName)
		}
	}
	if !containsSubstring(plan.Warnings, "mov_text") || !containsSubstring(plan.Warnings, "stripped") {
		t.Fatalf("MP4 subtitle warnings missing: %v", plan.Warnings)
	}

	args, argsErr := BuildRemuxArgs(RemuxRequest{InputPath: input, OutputPath: filepath.Join(dir, "clip_remux.mp4"), Options: options}, source)
	if argsErr != nil {
		t.Fatalf("build args: %+v", argsErr)
	}
	if got := remuxArgValues(args, "-c:s"); !reflect.DeepEqual(got, []string{"mov_text"}) {
		t.Fatalf("-c:s = %v, want mov_text", got)
	}
	remuxHasEncoderArgs(t, args)
	if !remuxHasMetadata(args, "-metadata:s:s:0", "language=eng") || !remuxHasMetadata(args, "-metadata:s:s:0", "title=Embedded") {
		t.Fatalf("subtitle override 0 missing: %v", args)
	}
	if !remuxHasMetadata(args, "-metadata:s:s:1", "language=fra") || !remuxHasMetadata(args, "-metadata:s:s:1", "title=French") {
		t.Fatalf("external subtitle override 1 missing: %v", args)
	}
}

func TestRemuxPlanWebMSameContainerConvertsSubtitlesToWebVTT(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.webm")
	writeRemuxFile(t, input, "input")
	source := StreamProbeResult{
		Path:            input,
		FormatName:      "matroska,webm",
		DurationSeconds: 4,
		Streams: []StreamInfo{
			{Index: 0, CodecType: StreamTypeVideo, CodecName: "vp9"},
			{Index: 1, CodecType: StreamTypeAudio, CodecName: "opus"},
			{Index: 2, CodecType: StreamTypeSubtitle, CodecName: "subrip", Language: "eng"},
		},
	}
	plan, planErr := ResolveRemuxPlan(source, input, DefaultRemuxOptions())
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}
	if plan.OutputExtension != "webm" || plan.Container != remuxContainerFamilyWebM || plan.SubtitleCodec != remuxSubtitleCodecWebVTT {
		t.Fatalf("webm plan = %+v", plan)
	}
	if !containsSubstring(plan.Warnings, "WebVTT") {
		t.Fatalf("webm subtitle warning missing: %v", plan.Warnings)
	}
	args, argsErr := BuildRemuxArgs(RemuxRequest{InputPath: input, OutputPath: filepath.Join(dir, "clip_remux.webm"), Options: DefaultRemuxOptions()}, source)
	if argsErr != nil {
		t.Fatalf("build args: %+v", argsErr)
	}
	if got := remuxArgValues(args, "-c:s"); !reflect.DeepEqual(got, []string{"webvtt"}) {
		t.Fatalf("-c:s = %v, want webvtt", got)
	}
	remuxHasEncoderArgs(t, args)
}

func TestRemuxPlanContainerResolution(t *testing.T) {
	base := StreamProbeResult{
		DurationSeconds: 2,
		Streams: []StreamInfo{
			{Index: 0, CodecType: StreamTypeVideo, CodecName: "h264"},
			{Index: 1, CodecType: StreamTypeAudio, CodecName: "aac"},
		},
	}
	cases := []struct {
		input     string
		container string
		want      string
		ext       string
		family    string
	}{
		{input: "/tmp/a.mp4", container: "", want: "same", ext: "mp4", family: remuxContainerFamilyMP4},
		{input: "/tmp/a.mov", container: "same", want: "same", ext: "mov", family: remuxContainerFamilyMP4},
		{input: "/tmp/a.mkv", container: "same", want: "same", ext: "mkv", family: remuxContainerFamilyMKV},
		{input: "/tmp/a.mkv", container: "mp4", want: "mp4", ext: "mp4", family: remuxContainerFamilyMP4},
		{input: "/tmp/a.mp4", container: "mkv", want: "mkv", ext: "mkv", family: remuxContainerFamilyMKV},
	}
	for _, testCase := range cases {
		t.Run(testCase.input+"/"+testCase.container, func(t *testing.T) {
			options := DefaultRemuxOptions()
			options.Container = testCase.want
			plan, planErr := ResolveRemuxPlan(base, testCase.input, options)
			if planErr != nil {
				t.Fatalf("plan: %+v", planErr)
			}
			if plan.OutputExtension != testCase.ext || plan.Container != testCase.family {
				t.Fatalf("plan = %+v, want ext %s family %s", plan, testCase.ext, testCase.family)
			}
		})
	}

	webmSource := StreamProbeResult{
		DurationSeconds: 2,
		Streams:         []StreamInfo{{Index: 0, CodecType: StreamTypeVideo, CodecName: "vp9"}},
	}
	webmPlan, webmErr := ResolveRemuxPlan(webmSource, "/tmp/a.webm", DefaultRemuxOptions())
	if webmErr != nil {
		t.Fatalf("webm plan: %+v", webmErr)
	}
	if webmPlan.OutputExtension != "webm" || webmPlan.Container != remuxContainerFamilyWebM {
		t.Fatalf("webm plan = %+v", webmPlan)
	}
}

func TestRemuxPlanRejectsIncompatibleAndInvalidSelections(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	writeRemuxFile(t, input, "input")
	subtitlePath := filepath.Join(dir, "sub.srt")
	writeRemuxFile(t, subtitlePath, "1\n00:00:00,000 --> 00:00:01,000\nHi\n")

	source := remuxTestSource()
	source.Path = input

	withVideoCodec := func(codec string) StreamProbeResult {
		copySource := source
		copySource.Streams = append([]StreamInfo(nil), source.Streams...)
		copySource.Streams[0].CodecName = codec
		return copySource
	}
	withAudioCodec := func(codec string) StreamProbeResult {
		copySource := source
		copySource.Streams = append([]StreamInfo(nil), source.Streams...)
		copySource.Streams[1].CodecName = codec
		return copySource
	}
	withSubtitleCodec := func(codec string) StreamProbeResult {
		copySource := source
		copySource.Streams = append([]StreamInfo(nil), source.Streams...)
		copySource.Streams[3].CodecName = codec
		return copySource
	}
	withAttachment := StreamProbeResult{
		Path:            input,
		FormatName:      "matroska,webm",
		DurationSeconds: 10,
		Streams: append(append([]StreamInfo(nil), source.Streams[:4]...),
			StreamInfo{Index: 5, CodecType: StreamTypeAttachment, CodecName: "ttf"}),
	}

	tracks := func(json string) RemuxOptions {
		options, optionsErr := ResolveRemuxOptions(map[string]any{"tracks": json})
		if optionsErr != nil {
			t.Fatalf("resolve tracks %s: %+v", json, optionsErr)
		}
		return options
	}

	cases := []struct {
		name     string
		source   StreamProbeResult
		input    string
		options  RemuxOptions
		wantCode string
	}{
		{
			name:   "mp4 video codec incompatible",
			source: withVideoCodec("vp9"), input: input,
			options:  tracks(`[{"index":0,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxIncompatibleCodec,
		},
		{
			name:   "mp4 audio codec incompatible",
			source: withAudioCodec("vorbis"), input: input,
			options:  tracks(`[{"index":0,"keep":true},{"index":1,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxIncompatibleCodec,
		},
		{
			name:   "mp4 bitmap subtitle incompatible",
			source: withSubtitleCodec("hdmv_pgs_subtitle"), input: input,
			options:  tracks(`[{"index":0,"keep":true},{"index":3,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxIncompatibleCodec,
		},
		{
			name: "webm h264 video incompatible",
			source: StreamProbeResult{
				DurationSeconds: 2,
				Streams:         []StreamInfo{{Index: 0, CodecType: StreamTypeVideo, CodecName: "h264"}},
			},
			input:    filepath.Join(dir, "clip.webm"),
			options:  tracks(`[{"index":0,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxIncompatibleCodec,
		},
		{
			name: "mvk raw video incompatible",
			source: StreamProbeResult{
				DurationSeconds: 2,
				Streams:         []StreamInfo{{Index: 0, CodecType: StreamTypeVideo, CodecName: "rawvideo"}},
			},
			input:    filepath.Join(dir, "clip.mkv"),
			options:  tracks(`[{"index":0,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxIncompatibleCodec,
		},
		{
			name:   "attachment in mp4",
			source: withAttachment, input: input,
			options:  tracks(`[{"index":0,"keep":true},{"index":5,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxIncompatibleStream,
		},
		{
			name:   "data stream kept",
			source: source, input: input,
			options:  tracks(`[{"index":0,"keep":true},{"index":4,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxTrackTypeUnsupported,
		},
		{
			name:   "missing index",
			source: source, input: input,
			options:  tracks(`[{"index":0,"keep":true},{"index":99,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxTrackIndexInvalid,
		},
		{
			name:   "no video selected",
			source: source, input: input,
			options:  tracks(`[{"index":0,"keep":false},{"index":1,"keep":true}]`),
			wantCode: ErrorCodeVideoRemuxNoVideoSelected,
		},
		{
			name:   "attachment override",
			source: withAttachment, input: filepath.Join(dir, "clip.mkv"),
			options:  tracks(`[{"index":0,"keep":true},{"index":5,"keep":true,"language":"eng"}]`),
			wantCode: ErrorCodeVideoRemuxTrackOverrideInvalid,
		},
		{
			name: "source has no video",
			source: StreamProbeResult{
				DurationSeconds: 2,
				Streams:         []StreamInfo{{Index: 0, CodecType: StreamTypeAudio, CodecName: "aac"}},
			},
			input:    input,
			options:  DefaultRemuxOptions(),
			wantCode: ErrorCodeVideoRemuxInputNoVideo,
		},
		{
			name:   "unsupported input extension",
			source: source, input: filepath.Join(dir, "clip.avi"),
			options:  DefaultRemuxOptions(),
			wantCode: ErrorCodeVideoRemuxInputUnsupported,
		},
		{
			name:   "invalid requested container",
			source: source, input: input,
			options:  RemuxOptions{Container: "avi"},
			wantCode: ErrorCodeVideoRemuxContainerInvalid,
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, planErr := ResolveRemuxPlan(testCase.source, testCase.input, testCase.options)
			if planErr == nil || planErr.Code != testCase.wantCode {
				t.Fatalf("error = %+v, want %s", planErr, testCase.wantCode)
			}
		})
	}

	t.Run("missing subtitle file", func(t *testing.T) {
		options, optionsErr := ResolveRemuxOptions(map[string]any{
			"addSubtitles": fmt.Sprintf(`[{"path":%q}]`, filepath.Join(dir, "missing.srt")),
		})
		if optionsErr != nil {
			t.Fatalf("resolve: %+v", optionsErr)
		}
		_, planErr := ResolveRemuxPlan(source, input, options)
		if planErr == nil || planErr.Code != ErrorCodeVideoRemuxSubtitleNotFound {
			t.Fatalf("error = %+v, want subtitle not found", planErr)
		}
	})

	t.Run("folder subtitle path", func(t *testing.T) {
		folder := filepath.Join(dir, "folder.srt")
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		options, optionsErr := ResolveRemuxOptions(map[string]any{
			"addSubtitles": fmt.Sprintf(`[{"path":%q}]`, folder),
		})
		if optionsErr != nil {
			t.Fatalf("resolve: %+v", optionsErr)
		}
		_, planErr := ResolveRemuxPlan(source, input, options)
		if planErr == nil || planErr.Code != ErrorCodeVideoRemuxSubtitleUnsupported {
			t.Fatalf("error = %+v, want subtitle unsupported", planErr)
		}
	})

	t.Run("default selection skips mp4 attachments with warning", func(t *testing.T) {
		plan, planErr := ResolveRemuxPlan(withAttachment, input, DefaultRemuxOptions())
		if planErr != nil {
			t.Fatalf("plan: %+v", planErr)
		}
		for _, stream := range plan.Selected {
			if stream.CodecType == StreamTypeAttachment {
				t.Fatalf("attachment must be skipped for mp4: %+v", plan.Selected)
			}
		}
		if !containsSubstring(plan.Warnings, "Attachment streams are skipped") {
			t.Fatalf("missing skip warning: %v", plan.Warnings)
		}
	})
}

func TestRemuxExecutionPublishesVerifiedOutputAtomically(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	output := filepath.Join(dir, "clip_remux.mp4")
	writeRemuxFile(t, input, "original input bytes")

	source := remuxTestSource()
	source.Path = input
	req := RemuxRequest{InputPath: input, OutputPath: output, Options: DefaultRemuxOptions()}
	plan, planErr := ResolveRemuxPlan(source, input, req.Options)
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}

	var probedOutputPath string
	stubRemuxProbes(t,
		func(_ context.Context, path string) (StreamProbeResult, *VideoError) {
			if path != input {
				t.Fatalf("source probe path = %q, want %q", path, input)
			}
			return source, nil
		},
		func(_ context.Context, path string) (StreamProbeResult, *VideoError) {
			probedOutputPath = path
			return remuxOutputForPlan(plan, len(source.Chapters), source.DurationSeconds), nil
		},
	)

	runner := &recordingRunner{}
	var percents []float64
	result, remuxErr := Remux(context.Background(), stubMergeRuntimeProbe{}, runner, req, func(percent float64, _ string) {
		percents = append(percents, percent)
	})
	if remuxErr != nil {
		t.Fatalf("remux failed: %+v", remuxErr)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("ffmpeg calls = %d, want 1", len(runner.calls))
	}
	call := runner.calls[0]
	remuxHasEncoderArgs(t, call[1:])
	tempPath := call[len(call)-1]
	if tempPath == output || filepath.Dir(tempPath) != dir || filepath.Ext(tempPath) != ".mp4" {
		t.Fatalf("ffmpeg must write a sibling temp output, got %q", tempPath)
	}
	if probedOutputPath != tempPath {
		t.Fatalf("verification probed %q, want the temp output %q", probedOutputPath, tempPath)
	}
	if len(percents) == 0 || percents[len(percents)-1] != 100 {
		t.Fatalf("progress percents = %v, want completion 100", percents)
	}
	if result.OutputPath != output || result.Container != remuxContainerFamilyMP4 || result.DurationSeconds != 10 || result.Chapters != 2 {
		t.Fatalf("result = %+v", result)
	}
	if content, readErr := os.ReadFile(output); readErr != nil || string(content) != "rendered" {
		t.Fatalf("published output = %q, err %v", content, readErr)
	}
	if content, readErr := os.ReadFile(input); readErr != nil || string(content) != "original input bytes" {
		t.Fatalf("input was modified: %q, err %v", content, readErr)
	}
	assertNoVideoTempOutputs(t, dir)
}

func TestRemuxVerifyFailureNeverPublishes(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	output := filepath.Join(dir, "clip_remux.mp4")
	writeRemuxFile(t, input, "original")
	source := remuxTestSource()
	source.Path = input
	plan, planErr := ResolveRemuxPlan(source, input, DefaultRemuxOptions())
	if planErr != nil {
		t.Fatalf("plan: %+v", planErr)
	}

	stubRemuxProbes(t,
		func(context.Context, string) (StreamProbeResult, *VideoError) { return source, nil },
		func(context.Context, string) (StreamProbeResult, *VideoError) {
			mismatched := remuxOutputForPlan(plan, 2, 10)
			mismatched.Streams[0].CodecName = "hevc"
			return mismatched, nil
		},
	)

	runner := &recordingRunner{}
	_, remuxErr := Remux(context.Background(), stubMergeRuntimeProbe{}, runner, RemuxRequest{
		InputPath: input, OutputPath: output, Options: DefaultRemuxOptions(),
	}, nil)
	if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxVerifyFailed {
		t.Fatalf("error = %+v, want verify failed", remuxErr)
	}
	if len(runner.calls) != 1 {
		t.Fatalf("ffmpeg calls = %d, want 1", len(runner.calls))
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("verify failure must not publish output: %v", statErr)
	}
	assertNoVideoTempOutputs(t, dir)
}

func TestRemuxExecutionFailureAndCancellationCleanUp(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	output := filepath.Join(dir, "clip_remux.mp4")
	writeRemuxFile(t, input, "original")
	source := remuxTestSource()
	source.Path = input
	stubRemuxProbes(t,
		func(context.Context, string) (StreamProbeResult, *VideoError) { return source, nil },
		func(context.Context, string) (StreamProbeResult, *VideoError) {
			t.Fatal("output probe must not run when ffmpeg fails or is canceled")
			return StreamProbeResult{}, nil
		},
	)

	t.Run("ffmpeg failure", func(t *testing.T) {
		runner := &recordingRunner{run: func(_ context.Context, _ string, args []string) error {
			if err := writeRunnerOutput(args); err != nil {
				return err
			}
			return errors.New("ffmpeg exploded")
		}}
		_, remuxErr := Remux(context.Background(), stubMergeRuntimeProbe{}, runner, RemuxRequest{
			InputPath: input, OutputPath: output, Options: DefaultRemuxOptions(),
		}, nil)
		if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxFailed {
			t.Fatalf("error = %+v, want remux failed", remuxErr)
		}
		if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("failed run must not publish: %v", statErr)
		}
		assertNoVideoTempOutputs(t, dir)
	})

	t.Run("cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		runner := &recordingRunner{run: func(runCtx context.Context, _ string, args []string) error {
			if err := writeRunnerOutput(args); err != nil {
				return err
			}
			cancel()
			<-runCtx.Done()
			return runCtx.Err()
		}}
		_, remuxErr := Remux(ctx, stubMergeRuntimeProbe{}, runner, RemuxRequest{
			InputPath: input, OutputPath: output, Options: DefaultRemuxOptions(),
		}, nil)
		if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxCancelled {
			t.Fatalf("error = %+v, want cancelled", remuxErr)
		}
		if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("cancelled run must not publish: %v", statErr)
		}
		assertNoVideoTempOutputs(t, dir)
	})
}

type remuxErrorRuntimeProbe struct {
	err error
}

func (p remuxErrorRuntimeProbe) Check(context.Context) error {
	return p.err
}

func TestRemuxRuntimeAndRequestValidationErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clip.mp4")
	output := filepath.Join(dir, "clip_remux.mp4")
	writeRemuxFile(t, input, "original")
	source := remuxTestSource()
	source.Path = input

	t.Run("ffmpeg missing", func(t *testing.T) {
		_, remuxErr := Remux(context.Background(), remuxErrorRuntimeProbe{err: &VideoError{Code: ErrorCodeRuntimeFFmpegNotFound, Message: "missing"}}, &recordingRunner{}, RemuxRequest{
			InputPath: input, OutputPath: output, Options: DefaultRemuxOptions(),
		}, nil)
		if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxFfmpegMissing {
			t.Fatalf("error = %+v, want ffmpeg missing", remuxErr)
		}
	})

	t.Run("ffprobe missing", func(t *testing.T) {
		_, remuxErr := Remux(context.Background(), remuxErrorRuntimeProbe{err: &VideoError{Code: ErrorCodeRuntimeFFprobeNotFound, Message: "missing"}}, &recordingRunner{}, RemuxRequest{
			InputPath: input, OutputPath: output, Options: DefaultRemuxOptions(),
		}, nil)
		if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxProbeMissing {
			t.Fatalf("error = %+v, want probe missing", remuxErr)
		}
	})

	t.Run("output exists", func(t *testing.T) {
		writeRemuxFile(t, output, "existing")
		stubRemuxProbes(t,
			func(context.Context, string) (StreamProbeResult, *VideoError) { return source, nil },
			func(context.Context, string) (StreamProbeResult, *VideoError) {
				t.Fatal("probe must not run when output exists")
				return StreamProbeResult{}, nil
			},
		)
		runner := &recordingRunner{}
		_, remuxErr := Remux(context.Background(), stubMergeRuntimeProbe{}, runner, RemuxRequest{
			InputPath: input, OutputPath: output, Options: DefaultRemuxOptions(),
		}, nil)
		if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxOutputExists {
			t.Fatalf("error = %+v, want output exists", remuxErr)
		}
		if len(runner.calls) != 0 {
			t.Fatalf("ffmpeg must not run for an existing output, calls = %d", len(runner.calls))
		}
		if content, _ := os.ReadFile(output); string(content) != "existing" {
			t.Fatal("existing output was overwritten")
		}
		_ = os.Remove(output)
	})

	t.Run("output extension mismatch", func(t *testing.T) {
		_, remuxErr := Remux(context.Background(), stubMergeRuntimeProbe{}, &recordingRunner{}, RemuxRequest{
			InputPath: input, OutputPath: filepath.Join(dir, "clip.mkv"), Options: DefaultRemuxOptions(),
		}, nil)
		if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxOutputFormatMismatch {
			t.Fatalf("error = %+v, want format mismatch", remuxErr)
		}
	})

	t.Run("output collides with input", func(t *testing.T) {
		_, remuxErr := Remux(context.Background(), stubMergeRuntimeProbe{}, &recordingRunner{}, RemuxRequest{
			InputPath: input, OutputPath: input, Options: DefaultRemuxOptions(),
		}, nil)
		if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxOutputCollides {
			t.Fatalf("error = %+v, want output collides", remuxErr)
		}
	})

	t.Run("missing input", func(t *testing.T) {
		_, remuxErr := Remux(context.Background(), stubMergeRuntimeProbe{}, &recordingRunner{}, RemuxRequest{
			InputPath: filepath.Join(dir, "missing.mp4"), OutputPath: output, Options: DefaultRemuxOptions(),
		}, nil)
		if remuxErr == nil || remuxErr.Code != ErrorCodeVideoRemuxInputNotFound {
			t.Fatalf("error = %+v, want input not found", remuxErr)
		}
	})
}

func remuxOutputForPlan(plan RemuxPlan, chapters int, duration float64) StreamProbeResult {
	streams := make([]StreamInfo, 0, len(plan.Selected))
	for index, selected := range plan.Selected {
		streams = append(streams, StreamInfo{
			Index:       index,
			CodecType:   selected.CodecType,
			CodecName:   selected.CodecName,
			Language:    selected.Language,
			Title:       selected.Title,
			AttachedPic: selected.AttachedPic,
		})
	}
	chapterList := make([]ChapterInfo, 0, chapters)
	for index := 0; index < chapters; index++ {
		chapterList = append(chapterList, ChapterInfo{Index: index})
	}
	return StreamProbeResult{
		FormatName:      "matroska,webm",
		DurationSeconds: duration,
		Streams:         streams,
		Chapters:        chapterList,
	}
}

func stubRemuxProbes(t *testing.T, source func(context.Context, string) (StreamProbeResult, *VideoError), output func(context.Context, string) (StreamProbeResult, *VideoError)) {
	t.Helper()
	originalSource := RemuxSourceProbe
	originalOutput := RemuxOutputProbe
	t.Cleanup(func() {
		RemuxSourceProbe = originalSource
		RemuxOutputProbe = originalOutput
	})
	RemuxSourceProbe = source
	RemuxOutputProbe = output
}

func writeRemuxFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func containsSubstring(values []string, needle string) bool {
	for _, value := range values {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}
