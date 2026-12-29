package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const probeFixtureJSON = `noise before json
{
  "streams": [
    {
      "index": 0,
      "codec_type": "video",
      "codec_name": "h264",
      "profile": "High",
      "width": 1920,
      "height": 1080,
      "bit_rate": "5000000",
      "duration": "12.5",
      "disposition": {"default": 1, "forced": 0, "attached_pic": 0},
      "tags": {"language": "und", "title": "Main"}
    },
    {
      "index": 1,
      "codec_type": "audio",
      "codec_name": "aac",
      "profile": "LC",
      "channels": 2,
      "bit_rate": "128000",
      "duration": "N/A",
      "disposition": {"default": 1},
      "tags": {"LANGUAGE": "eng", "TITLE": "English"}
    },
    {
      "index": 2,
      "codec_type": "subtitle",
      "codec_name": "subrip",
      "disposition": {"forced": 1},
      "tags": {"language": "spa"}
    },
    {
      "index": 3,
      "codec_type": "attachment",
      "codec_name": "ttf",
      "tags": {"filename": "font.ttf"}
    },
    {
      "index": 4,
      "codec_type": "data",
      "codec_name": "bin_data"
    }
  ],
  "format": {
    "format_name": "matroska,webm",
    "duration": "12.432",
    "bit_rate": "5200000",
    "tags": {"title": "Fixture Movie", "language": "eng"}
  },
  "chapters": [
    {"start_time": "0.000000", "end_time": "5.500000", "tags": {"title": "Intro"}},
    {"start_time": "5.500000", "end_time": "12.000000", "tags": {"TITLE": "Outro"}}
  ]
}
trailing noise`

func stubProbeSeams(t *testing.T, lookPath func(string) (string, error), run func(context.Context, string, []string) ([]byte, error)) {
	t.Helper()
	originalLook := ffprobeLookPath
	originalRun := runFFprobeCommand
	t.Cleanup(func() {
		ffprobeLookPath = originalLook
		runFFprobeCommand = originalRun
	})
	if lookPath != nil {
		ffprobeLookPath = lookPath
	}
	if run != nil {
		runFFprobeCommand = run
	}
}

func writeProbeFixtureFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "clip.mkv")
	if err := os.WriteFile(path, []byte("fixture"), 0o644); err != nil {
		t.Fatalf("write probe fixture: %v", err)
	}
	return path
}

func TestProbeStreamsParsesJSONAndIgnoresNoise(t *testing.T) {
	path := writeProbeFixtureFile(t)
	var gotArgs []string
	stubProbeSeams(t,
		func(string) (string, error) { return "/usr/bin/ffprobe", nil },
		func(_ context.Context, name string, args []string) ([]byte, error) {
			if name != "/usr/bin/ffprobe" {
				t.Fatalf("command = %q, want the resolved ffprobe path", name)
			}
			gotArgs = append([]string(nil), args...)
			return []byte(probeFixtureJSON), nil
		},
	)

	result, probeErr := ProbeStreams(context.Background(), path)
	if probeErr != nil {
		t.Fatalf("probe failed: %+v", probeErr)
	}
	if result.Path != path || result.FormatName != "matroska,webm" || result.Title != "Fixture Movie" {
		t.Fatalf("format metadata not parsed: %+v", result)
	}
	if result.DurationSeconds != 12.432 || result.BitRate != 5200000 {
		t.Fatalf("format numbers not parsed: duration=%v bitrate=%d", result.DurationSeconds, result.BitRate)
	}
	if len(result.Streams) != 5 {
		t.Fatalf("streams = %d, want 5", len(result.Streams))
	}
	video := result.Streams[0]
	if video.CodecType != StreamTypeVideo || video.CodecName != "h264" || video.Profile != "High" || video.Width != 1920 || video.Height != 1080 {
		t.Fatalf("video stream not parsed: %+v", video)
	}
	if video.Language != "und" || video.Title != "Main" || !video.Default || video.Forced || video.AttachedPic || video.DurationSeconds != 12.5 || video.BitRate != 5000000 {
		t.Fatalf("video stream fields not parsed: %+v", video)
	}
	audio := result.Streams[1]
	if audio.CodecType != StreamTypeAudio || audio.Channels != 2 || audio.Language != "eng" || audio.Title != "English" || !audio.Default {
		t.Fatalf("audio stream not parsed: %+v", audio)
	}
	if audio.DurationSeconds != 0 {
		t.Fatalf("N/A duration must parse as zero, got %v", audio.DurationSeconds)
	}
	if result.Streams[2].Forced != true || result.Streams[2].Language != "spa" || result.Streams[2].Title != "" {
		t.Fatalf("subtitle stream not parsed: %+v", result.Streams[2])
	}
	if result.Streams[3].CodecType != StreamTypeAttachment || result.Streams[4].CodecType != StreamTypeData {
		t.Fatalf("attachment/data stream types not parsed: %+v %+v", result.Streams[3], result.Streams[4])
	}
	if len(result.Chapters) != 2 || result.Chapters[0].Title != "Intro" || result.Chapters[1].Title != "Outro" {
		t.Fatalf("chapters not parsed: %+v", result.Chapters)
	}
	if result.Chapters[0].StartSeconds != 0 || result.Chapters[0].EndSeconds != 5.5 {
		t.Fatalf("chapter times not parsed: %+v", result.Chapters[0])
	}

	wantArgs := []string{
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		"-show_chapters",
		path,
	}
	if strings.Join(gotArgs, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("ffprobe args = %v, want %v", gotArgs, wantArgs)
	}
}

func TestProbeStreamsReadsMP4StreamTitleFromNameTag(t *testing.T) {
	path := writeProbeFixtureFile(t)
	const payload = `{
	  "streams": [
	    {"index": 0, "codec_type": "audio", "codec_name": "aac", "tags": {"name": "English", "language": "eng"}}
	  ],
	  "format": {"format_name": "mov,mp4,m4a,3gp,3g2,mj2", "duration": "3"}
	}`
	stubProbeSeams(t,
		func(string) (string, error) { return "ffprobe", nil },
		func(context.Context, string, []string) ([]byte, error) { return []byte(payload), nil },
	)

	result, probeErr := ProbeStreams(context.Background(), path)
	if probeErr != nil {
		t.Fatalf("probe failed: %+v", probeErr)
	}
	if result.Streams[0].Title != "English" {
		t.Fatalf("mp4 title should fall back to the name tag, got %q", result.Streams[0].Title)
	}

	const mkvPayload = `{
	  "streams": [
	    {"index": 0, "codec_type": "audio", "codec_name": "aac", "tags": {"name": "Leftover"}}
	  ],
	  "format": {"format_name": "matroska,webm", "duration": "3"}
	}`
	stubProbeSeams(t,
		func(string) (string, error) { return "ffprobe", nil },
		func(context.Context, string, []string) ([]byte, error) { return []byte(mkvPayload), nil },
	)
	mkvResult, mkvErr := ProbeStreams(context.Background(), path)
	if mkvErr != nil {
		t.Fatalf("mkv probe failed: %+v", mkvErr)
	}
	if mkvResult.Streams[0].Title != "" {
		t.Fatalf("mkv probe must not read a stray name tag as title, got %q", mkvResult.Streams[0].Title)
	}
}

func TestProbeStreamsTypedErrors(t *testing.T) {
	path := writeProbeFixtureFile(t)

	t.Run("empty path", func(t *testing.T) {
		_, probeErr := ProbeStreams(context.Background(), "   ")
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxValidation {
			t.Fatalf("error = %+v, want validation", probeErr)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		_, probeErr := ProbeStreams(context.Background(), filepath.Join(t.TempDir(), "missing.mp4"))
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxInputNotFound {
			t.Fatalf("error = %+v, want input not found", probeErr)
		}
	})

	t.Run("directory", func(t *testing.T) {
		_, probeErr := ProbeStreams(context.Background(), t.TempDir())
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxInputUnsupported {
			t.Fatalf("error = %+v, want input unsupported", probeErr)
		}
	})

	t.Run("ffprobe missing", func(t *testing.T) {
		stubProbeSeams(t,
			func(string) (string, error) { return "", errors.New("not found") },
			nil,
		)
		_, probeErr := ProbeStreams(context.Background(), path)
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxProbeMissing {
			t.Fatalf("error = %+v, want probe missing", probeErr)
		}
	})

	t.Run("ffprobe fails", func(t *testing.T) {
		stubProbeSeams(t,
			func(string) (string, error) { return "ffprobe", nil },
			func(context.Context, string, []string) ([]byte, error) {
				return nil, errors.New("ffprobe failed: invalid data")
			},
		)
		_, probeErr := ProbeStreams(context.Background(), path)
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxProbeFailed {
			t.Fatalf("error = %+v, want probe failed", probeErr)
		}
	})

	t.Run("ffprobe reports encrypted input", func(t *testing.T) {
		stubProbeSeams(t,
			func(string) (string, error) { return "ffprobe", nil },
			func(context.Context, string, []string) ([]byte, error) {
				return nil, errors.New("Invalid data found: encrypted media")
			},
		)
		_, probeErr := ProbeStreams(context.Background(), path)
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxInputUnsupported {
			t.Fatalf("error = %+v, want input unsupported", probeErr)
		}
	})

	t.Run("output too large", func(t *testing.T) {
		stubProbeSeams(t,
			func(string) (string, error) { return "ffprobe", nil },
			func(context.Context, string, []string) ([]byte, error) {
				return nil, errProbeOutputTooLarge
			},
		)
		_, probeErr := ProbeStreams(context.Background(), path)
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxProbeFailed || !strings.Contains(probeErr.Message, "4 MiB") {
			t.Fatalf("error = %+v, want probe failed with size cap", probeErr)
		}
	})

	t.Run("invalid json", func(t *testing.T) {
		stubProbeSeams(t,
			func(string) (string, error) { return "ffprobe", nil },
			func(context.Context, string, []string) ([]byte, error) { return []byte("not json at all"), nil },
		)
		_, probeErr := ProbeStreams(context.Background(), path)
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxProbeFailed {
			t.Fatalf("error = %+v, want probe failed", probeErr)
		}
	})

	t.Run("no streams", func(t *testing.T) {
		stubProbeSeams(t,
			func(string) (string, error) { return "ffprobe", nil },
			func(context.Context, string, []string) ([]byte, error) {
				return []byte(`{"streams":[],"format":{}}`), nil
			},
		)
		_, probeErr := ProbeStreams(context.Background(), path)
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxInputUnsupported {
			t.Fatalf("error = %+v, want input unsupported", probeErr)
		}
	})

	t.Run("encrypted stream", func(t *testing.T) {
		const payload = `{"streams":[{"index":0,"codec_type":"video","codec_name":"h264","codec_tag_string":"encv"}],"format":{"format_name":"mp4"}}`
		stubProbeSeams(t,
			func(string) (string, error) { return "ffprobe", nil },
			func(context.Context, string, []string) ([]byte, error) { return []byte(payload), nil },
		)
		_, probeErr := ProbeStreams(context.Background(), path)
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxInputUnsupported || !strings.Contains(strings.ToLower(probeErr.Message), "encrypted") {
			t.Fatalf("error = %+v, want encrypted unsupported", probeErr)
		}
	})

	t.Run("stream limit", func(t *testing.T) {
		var builder strings.Builder
		builder.WriteString(`{"streams":[`)
		for index := 0; index < VideoRemuxMaxStreams+1; index++ {
			if index > 0 {
				builder.WriteByte(',')
			}
			fmt.Fprintf(&builder, `{"index":%d,"codec_type":"audio","codec_name":"aac"}`, index)
		}
		builder.WriteString(`],"format":{"format_name":"matroska"}}`)
		stubProbeSeams(t,
			func(string) (string, error) { return "ffprobe", nil },
			func(context.Context, string, []string) ([]byte, error) { return []byte(builder.String()), nil },
		)
		_, probeErr := ProbeStreams(context.Background(), path)
		if probeErr == nil || probeErr.Code != ErrorCodeVideoRemuxStreamLimit {
			t.Fatalf("error = %+v, want stream limit", probeErr)
		}
	})
}
