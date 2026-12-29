package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/internal/platform/execx"
)

// Video stream probing enumerates every stream and chapter of a media file with
// a single ffprobe JSON call. The probe is shared by the remux planner, the
// output verifier and the read-only UI inspection service.
const (
	StreamTypeVideo      = "video"
	StreamTypeAudio      = "audio"
	StreamTypeSubtitle   = "subtitle"
	StreamTypeAttachment = "attachment"
	StreamTypeData       = "data"

	// VideoRemuxMaxStreams caps the number of source streams a remux plan (and
	// therefore a probe) can handle. The UI stream editor and the planner use
	// the same bound.
	VideoRemuxMaxStreams = 64

	probeTimeout         = 15 * time.Second
	probeMaxOutputBytes  = 4 * 1024 * 1024
	probeStderrTailLines = 40
	probeStderrTailBytes = 8 * 1024
)

// StreamInfo describes one ffprobe stream. Zero values mean ffprobe did not
// report the field.
type StreamInfo struct {
	Index           int
	CodecType       string
	CodecName       string
	Profile         string
	Language        string
	Title           string
	Default         bool
	Forced          bool
	AttachedPic     bool
	Channels        int
	Width           int
	Height          int
	BitRate         int64
	DurationSeconds float64
}

// ChapterInfo describes one ffprobe chapter.
type ChapterInfo struct {
	Index        int
	StartSeconds float64
	EndSeconds   float64
	Title        string
}

// StreamProbeResult is the parsed ffprobe identity of one media file.
type StreamProbeResult struct {
	Path            string
	FormatName      string
	DurationSeconds float64
	BitRate         int64
	Title           string
	Streams         []StreamInfo
	Chapters        []ChapterInfo
}

// HasMainVideo reports whether the file has at least one video stream that is
// not an attached cover image.
func (p StreamProbeResult) HasMainVideo() bool {
	for _, stream := range p.Streams {
		if stream.CodecType == StreamTypeVideo && !stream.AttachedPic {
			return true
		}
	}

	return false
}

// ffprobeLookPath and runFFprobeCommand are package seams so tests can simulate
// a missing or failing ffprobe without touching PATH or starting a process.
var ffprobeLookPath = exec.LookPath
var runFFprobeCommand = defaultRunFFprobeCommand

var errProbeOutputTooLarge = errors.New("ffprobe output exceeded the size cap")

func defaultRunFFprobeCommand(ctx context.Context, name string, args []string) ([]byte, error) {
	var stdout strings.Builder
	exceeded := false

	result, err := execx.Run(ctx, execx.Command{
		Path: name,
		Args: args,
		Stdout: func(line string) {
			if exceeded {
				return
			}
			if stdout.Len()+len(line)+1 > probeMaxOutputBytes {
				exceeded = true
				return
			}
			stdout.WriteString(line)
			stdout.WriteByte('\n')
		},
		StderrTailLines: probeStderrTailLines,
		StderrTailBytes: probeStderrTailBytes,
	})
	if exceeded {
		return nil, errProbeOutputTooLarge
	}
	if err != nil {
		if result.Stderr != "" {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(result.Stderr))
		}
		return nil, err
	}

	return []byte(stdout.String()), nil
}

type rawProbeStream struct {
	Index          int               `json:"index"`
	CodecName      string            `json:"codec_name"`
	CodecType      string            `json:"codec_type"`
	CodecTagString string            `json:"codec_tag_string"`
	Profile        string            `json:"profile"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	Channels       int               `json:"channels"`
	BitRate        string            `json:"bit_rate"`
	Duration       string            `json:"duration"`
	Tags           map[string]string `json:"tags"`
	Disposition    map[string]int    `json:"disposition"`
}

type rawProbeFormat struct {
	FormatName string            `json:"format_name"`
	Duration   string            `json:"duration"`
	BitRate    string            `json:"bit_rate"`
	Tags       map[string]string `json:"tags"`
}

type rawProbeChapter struct {
	StartTime string            `json:"start_time"`
	EndTime   string            `json:"end_time"`
	Tags      map[string]string `json:"tags"`
}

type rawProbeOutput struct {
	Streams  []rawProbeStream  `json:"streams"`
	Format   rawProbeFormat    `json:"format"`
	Chapters []rawProbeChapter `json:"chapters"`
}

// ProbeStreams runs ffprobe on path and returns its streams, format metadata
// and chapters. Non-JSON noise around the JSON document is ignored. Every
// failure is a typed VIDEO_REMUX_* error.
func ProbeStreams(ctx context.Context, path string) (StreamProbeResult, *VideoError) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxValidation, Message: "path is required"}
	}
	if ctx == nil {
		ctx = context.Background()
	}

	info, statErr := os.Stat(trimmed)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return StreamProbeResult{}, &VideoError{
				Code:    ErrorCodeVideoRemuxInputNotFound,
				Message: fmt.Sprintf("input does not exist: %s", filepath.Base(trimmed)),
				Cause:   statErr,
			}
		}
		return StreamProbeResult{}, &VideoError{
			Code:    ErrorCodeVideoRemuxInputNotFound,
			Message: fmt.Sprintf("input is not accessible: %s", filepath.Base(trimmed)),
			Cause:   statErr,
		}
	}
	if info.IsDir() {
		return StreamProbeResult{}, &VideoError{
			Code:    ErrorCodeVideoRemuxInputUnsupported,
			Message: fmt.Sprintf("%s is a folder, not a video file", filepath.Base(trimmed)),
		}
	}

	ffprobePath, lookupErr := ffprobeLookPath("ffprobe")
	if lookupErr != nil {
		return StreamProbeResult{}, &VideoError{
			Code:    ErrorCodeVideoRemuxProbeMissing,
			Message: "ffprobe binary was not found in PATH",
			Cause:   fmt.Errorf("ffprobe lookup failed: %w", lookupErr),
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	payload, runErr := runFFprobeCommand(probeCtx, ffprobePath, []string{
		"-v", "error",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		"-show_chapters",
		trimmed,
	})
	if runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxCancelled, Message: "video probe canceled", Cause: ctxErr}
		}
		if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
			return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxProbeFailed, Message: "ffprobe timed out reading the video", Cause: runErr}
		}
		if errors.Is(runErr, exec.ErrNotFound) {
			return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxProbeMissing, Message: "ffprobe binary was not found in PATH", Cause: runErr}
		}
		if errors.Is(runErr, errProbeOutputTooLarge) {
			return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxProbeFailed, Message: "ffprobe output exceeded the 4 MiB limit", Cause: runErr}
		}
		lowerErr := strings.ToLower(runErr.Error())
		if strings.Contains(lowerErr, "encrypted") || strings.Contains(lowerErr, "encryption") {
			return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxInputUnsupported, Message: "encrypted media is not supported", Cause: runErr}
		}
		return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxProbeFailed, Message: "ffprobe could not read the video", Cause: runErr}
	}

	result, parseErr := parseStreamProbeJSON(payload, trimmed)
	if parseErr != nil {
		return StreamProbeResult{}, parseErr
	}

	return result, nil
}

func parseStreamProbeJSON(payload []byte, path string) (StreamProbeResult, *VideoError) {
	start := -1
	for index, value := range payload {
		if value == '{' {
			start = index
			break
		}
	}
	if start < 0 {
		return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxProbeFailed, Message: "ffprobe returned invalid JSON"}
	}

	var raw rawProbeOutput
	decoder := json.NewDecoder(strings.NewReader(string(payload[start:])))
	if decodeErr := decoder.Decode(&raw); decodeErr != nil {
		return StreamProbeResult{}, &VideoError{
			Code:    ErrorCodeVideoRemuxProbeFailed,
			Message: "ffprobe returned invalid JSON",
			Cause:   decodeErr,
		}
	}

	if len(raw.Streams) == 0 {
		return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxInputUnsupported, Message: "the input has no media streams"}
	}
	if len(raw.Streams) > VideoRemuxMaxStreams {
		return StreamProbeResult{}, &VideoError{
			Code:    ErrorCodeVideoRemuxStreamLimit,
			Message: fmt.Sprintf("the input has %d streams; at most %d are supported", len(raw.Streams), VideoRemuxMaxStreams),
		}
	}

	formatName := strings.ToLower(strings.TrimSpace(raw.Format.FormatName))
	result := StreamProbeResult{
		Path:            path,
		FormatName:      formatName,
		DurationSeconds: parseProbeFloat(raw.Format.Duration),
		BitRate:         parseProbeInt64(raw.Format.BitRate),
		Title:           streamTitle(raw.Format.Tags, formatName),
		Streams:         make([]StreamInfo, 0, len(raw.Streams)),
		Chapters:        make([]ChapterInfo, 0, len(raw.Chapters)),
	}

	for _, stream := range raw.Streams {
		tags := lowerTags(stream.Tags)
		codecName := strings.ToLower(strings.TrimSpace(stream.CodecName))
		codecTag := strings.ToLower(strings.TrimSpace(stream.CodecTagString))
		if codecName == "encv" || codecName == "enca" || strings.HasPrefix(codecTag, "enc") {
			return StreamProbeResult{}, &VideoError{
				Code:    ErrorCodeVideoRemuxInputUnsupported,
				Message: "encrypted media is not supported",
			}
		}

		codecType := strings.ToLower(strings.TrimSpace(stream.CodecType))
		if codecType == "" {
			codecType = "unknown"
		}
		duration := parseProbeFloat(stream.Duration)
		if duration <= 0 {
			duration = parseProbeTimestamp(tags["duration"])
		}

		result.Streams = append(result.Streams, StreamInfo{
			Index:           stream.Index,
			CodecType:       codecType,
			CodecName:       codecName,
			Profile:         strings.TrimSpace(stream.Profile),
			Language:        strings.TrimSpace(tags["language"]),
			Title:           streamTitle(stream.Tags, formatName),
			Default:         stream.Disposition != nil && stream.Disposition["default"] != 0,
			Forced:          stream.Disposition != nil && stream.Disposition["forced"] != 0,
			AttachedPic:     stream.Disposition != nil && stream.Disposition["attached_pic"] != 0,
			Channels:        stream.Channels,
			Width:           stream.Width,
			Height:          stream.Height,
			BitRate:         parseProbeInt64(stream.BitRate),
			DurationSeconds: duration,
		})
	}

	for index, chapter := range raw.Chapters {
		tags := lowerTags(chapter.Tags)
		result.Chapters = append(result.Chapters, ChapterInfo{
			Index:        index,
			StartSeconds: parseProbeFloat(chapter.StartTime),
			EndSeconds:   parseProbeFloat(chapter.EndTime),
			Title:        strings.TrimSpace(tags["title"]),
		})
	}

	return result, nil
}

func lowerTags(tags map[string]string) map[string]string {
	if len(tags) == 0 {
		return nil
	}
	normalized := make(map[string]string, len(tags))
	for key, value := range tags {
		normalized[strings.ToLower(strings.TrimSpace(key))] = strings.TrimSpace(value)
	}

	return normalized
}

// streamTitle reads the stream title tag. MP4/MOV store per-stream titles in
// the "name" tag while Matroska uses "title".
func streamTitle(tags map[string]string, formatName string) string {
	normalized := lowerTags(tags)
	title := strings.TrimSpace(normalized["title"])
	if title == "" && isMP4Format(formatName) {
		title = strings.TrimSpace(normalized["name"])
	}

	return title
}

func isMP4Format(formatName string) bool {
	lower := strings.ToLower(formatName)
	for _, token := range []string{"mp4", "mov", "m4a", "3gp", "3g2"} {
		if strings.Contains(lower, token) {
			return true
		}
	}

	return false
}

func parseProbeFloat(raw string) float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return 0
	}

	return value
}

func parseProbeInt64(raw string) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value < 0 {
		return 0
	}

	return value
}

// parseProbeTimestamp parses Matroska-style DURATION tags ("HH:MM:SS.ffffff")
// into seconds. Malformed values return 0.
func parseProbeTimestamp(raw string) float64 {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 3 {
		return 0
	}
	hours, hoursErr := strconv.ParseFloat(parts[0], 64)
	minutes, minutesErr := strconv.ParseFloat(parts[1], 64)
	seconds, secondsErr := strconv.ParseFloat(parts[2], 64)
	if hoursErr != nil || minutesErr != nil || secondsErr != nil {
		return 0
	}
	total := hours*3600 + minutes*60 + seconds
	if math.IsNaN(total) || math.IsInf(total, 0) || total < 0 {
		return 0
	}

	return total
}
