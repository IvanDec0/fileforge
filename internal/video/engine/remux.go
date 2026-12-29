package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"fileforge-desktop/internal/platform/fsx"
)

// Remuxing copies the selected video and audio streams without re-encoding and
// only rewrites the container, track metadata, subtitles and chapters. Every
// run is staged next to the destination, verified with ffprobe and published
// atomically; partial or mismatched outputs are never published.
const (
	RemuxContainerSame = "same"
	RemuxContainerMKV  = "mkv"
	RemuxContainerMP4  = "mp4"

	RemuxMaxSubtitleFiles = 16
	remuxMaxLanguageLen   = 35
	remuxMaxTitleLen      = 256

	ErrorCodeVideoRemuxValidation            = "VIDEO_REMUX_VALIDATION_ERROR"
	ErrorCodeVideoRemuxOptionsInvalid        = "VIDEO_REMUX_OPTIONS_INVALID"
	ErrorCodeVideoRemuxTracksInvalid         = "VIDEO_REMUX_TRACKS_INVALID"
	ErrorCodeVideoRemuxTrackIndexInvalid     = "VIDEO_REMUX_TRACK_INDEX_INVALID"
	ErrorCodeVideoRemuxTrackDuplicate        = "VIDEO_REMUX_TRACK_DUPLICATE"
	ErrorCodeVideoRemuxTrackTypeUnsupported  = "VIDEO_REMUX_TRACK_TYPE_UNSUPPORTED"
	ErrorCodeVideoRemuxTrackOverrideInvalid  = "VIDEO_REMUX_TRACK_OVERRIDE_INVALID"
	ErrorCodeVideoRemuxTrackLimit            = "VIDEO_REMUX_TRACK_LIMIT"
	ErrorCodeVideoRemuxNoVideoSelected       = "VIDEO_REMUX_NO_VIDEO_SELECTED"
	ErrorCodeVideoRemuxContainerInvalid      = "VIDEO_REMUX_CONTAINER_INVALID"
	ErrorCodeVideoRemuxSubtitleInvalid       = "VIDEO_REMUX_SUBTITLE_INVALID"
	ErrorCodeVideoRemuxSubtitleNotFound      = "VIDEO_REMUX_SUBTITLE_NOT_FOUND"
	ErrorCodeVideoRemuxSubtitleUnsupported   = "VIDEO_REMUX_SUBTITLE_UNSUPPORTED"
	ErrorCodeVideoRemuxSubtitleLimit         = "VIDEO_REMUX_SUBTITLE_LIMIT"
	ErrorCodeVideoRemuxInputNotFound         = "VIDEO_REMUX_INPUT_NOT_FOUND"
	ErrorCodeVideoRemuxInputUnsupported      = "VIDEO_REMUX_INPUT_UNSUPPORTED"
	ErrorCodeVideoRemuxInputNoVideo          = "VIDEO_REMUX_INPUT_NO_VIDEO"
	ErrorCodeVideoRemuxStreamLimit           = "VIDEO_REMUX_STREAM_LIMIT"
	ErrorCodeVideoRemuxProbeMissing          = "VIDEO_REMUX_PROBE_MISSING"
	ErrorCodeVideoRemuxProbeFailed           = "VIDEO_REMUX_PROBE_FAILED"
	ErrorCodeVideoRemuxIncompatibleCodec     = "VIDEO_REMUX_INCOMPATIBLE_CODEC"
	ErrorCodeVideoRemuxIncompatibleStream    = "VIDEO_REMUX_INCOMPATIBLE_STREAM"
	ErrorCodeVideoRemuxFfmpegMissing         = "VIDEO_REMUX_FFMPEG_MISSING"
	ErrorCodeVideoRemuxFailed                = "VIDEO_REMUX_FAILED"
	ErrorCodeVideoRemuxVerifyFailed          = "VIDEO_REMUX_VERIFY_FAILED"
	ErrorCodeVideoRemuxCancelled             = "VIDEO_REMUX_CANCELLED"
	ErrorCodeVideoRemuxInputOpenFailed       = "VIDEO_REMUX_INPUT_OPEN_FAILED"
	ErrorCodeVideoRemuxOutputWriteFailed     = "VIDEO_REMUX_OUTPUT_WRITE_FAILED"
	ErrorCodeVideoRemuxOutputExists          = "VIDEO_REMUX_OUTPUT_EXISTS"
	ErrorCodeVideoRemuxOutputCollides        = "VIDEO_REMUX_OUTPUT_COLLIDES_INPUT"
	ErrorCodeVideoRemuxOutputFormatMismatch  = "VIDEO_REMUX_OUTPUT_FORMAT_MISMATCH"
	ErrorCodeVideoRemuxOutputDirNotFound     = "VIDEO_REMUX_OUTPUT_DIR_NOT_FOUND"
	ErrorCodeVideoRemuxOutputDirNotDirectory = "VIDEO_REMUX_OUTPUT_DIR_NOT_DIRECTORY"
	ErrorCodeVideoRemuxOutputDirNotWritable  = "VIDEO_REMUX_OUTPUT_DIR_NOT_WRITABLE"

	remuxContainerFamilyMP4  = "mp4"
	remuxContainerFamilyMKV  = "mkv"
	remuxContainerFamilyWebM = "webm"

	remuxSubtitleCodecCopy    = "copy"
	remuxSubtitleCodecMovText = "mov_text"
	remuxSubtitleCodecWebVTT  = "webvtt"
)

var (
	remuxInputExtensions = map[string]struct{}{
		"mp4":  {},
		"mov":  {},
		"mkv":  {},
		"webm": {},
	}

	remuxMP4VideoCodecs = map[string]struct{}{
		"h264": {}, "hevc": {}, "av1": {}, "mpeg4": {}, "mjpeg": {},
	}
	remuxMP4AudioCodecs = map[string]struct{}{
		"aac": {}, "mp3": {}, "ac3": {}, "eac3": {}, "alac": {}, "opus": {}, "flac": {},
	}
	remuxMKVVideoCodecs = map[string]struct{}{
		"h264": {}, "hevc": {}, "av1": {}, "vp8": {}, "vp9": {}, "mpeg4": {},
		"mpeg2video": {}, "mjpeg": {}, "prores": {}, "theora": {}, "ffv1": {},
		"vc1": {}, "wmv3": {}, "msmpeg4v3": {},
	}
	remuxMKVAudioCodecs = map[string]struct{}{
		"aac": {}, "mp3": {}, "ac3": {}, "eac3": {}, "alac": {}, "flac": {},
		"opus": {}, "vorbis": {}, "dts": {}, "truehd": {},
	}
	remuxWebMVideoCodecs = map[string]struct{}{
		"vp8": {}, "vp9": {}, "av1": {},
	}
	remuxWebMAudioCodecs = map[string]struct{}{
		"opus": {}, "vorbis": {},
	}
	remuxMKVSubtitleCopyCodecs = map[string]struct{}{
		"subrip": {}, "ass": {}, "ssa": {}, "webvtt": {},
		"hdmv_pgs_subtitle": {}, "dvd_subtitle": {},
	}
	remuxTextSubtitleCodecs = map[string]struct{}{
		"subrip": {}, "ass": {}, "ssa": {}, "webvtt": {}, "mov_text": {},
	}
)

// IsRemuxInputExtension reports whether extension (with or without a leading
// dot) is a supported remux input container.
func IsRemuxInputExtension(extension string) bool {
	_, ok := remuxInputExtensions[strings.TrimPrefix(strings.ToLower(strings.TrimSpace(extension)), ".")]

	return ok
}

// RemuxTrack is one source stream selection parsed from the tracks JSON array.
// HasLanguage and HasTitle distinguish an omitted override (inherit the source
// tag) from an explicit empty value (clear the tag).
type RemuxTrack struct {
	Index       int
	Keep        bool
	Language    string
	HasLanguage bool
	Title       string
	HasTitle    bool
}

// RemuxSubtitle is one external subtitle file to embed.
type RemuxSubtitle struct {
	Path     string
	Language string
	Title    string
}

// RemuxOptions is the resolved, validated option set for one remux run.
type RemuxOptions struct {
	Container    string
	Tracks       []RemuxTrack
	AddSubtitles []RemuxSubtitle
}

// DefaultRemuxOptions returns the documented defaults: keep every stream and
// keep the source container.
func DefaultRemuxOptions() RemuxOptions {
	return RemuxOptions{Container: RemuxContainerSame}
}

// RemuxSelectedStream describes one output stream in the remux plan.
type RemuxSelectedStream struct {
	SourceIndex   int
	External      bool
	ExternalInput int
	CodecType     string
	CodecName     string
	Language      string
	Title         string
	AttachedPic   bool
}

type remuxMetadataArg struct {
	TypeShort string
	Ordinal   int
	Key       string
	Value     string
}

// RemuxPlan is the fully resolved mapping of one remux run. Selected streams
// are in output order (source streams first in source index order, external
// subtitles appended in option order).
type RemuxPlan struct {
	Container       string
	OutputExtension string
	SubtitleCodec   string
	Selected        []RemuxSelectedStream
	SubtitlePaths   []string
	Warnings        []string
	ChapterCount    int
	DurationSeconds float64
	metadata        []remuxMetadataArg
}

// RemuxRequest is one confirmed remux run.
type RemuxRequest struct {
	InputPath  string
	OutputPath string
	Options    RemuxOptions
}

// RemuxResult is the measured outcome of one remux run.
type RemuxResult struct {
	OutputPath      string
	Container       string
	OutputExtension string
	Streams         []StreamInfo
	Chapters        int
	DurationSeconds float64
	Warnings        []string
}

// RemuxSourceProbe and RemuxOutputProbe are package seams so tests can verify
// planning and output verification without ffprobe.
var RemuxSourceProbe = ProbeStreams
var RemuxOutputProbe = ProbeStreams

// ResolveRemuxOptions strictly parses the remux tool options. tracks and
// addSubtitles are JSON strings; unknown keys and malformed shapes are
// rejected with typed errors.
func ResolveRemuxOptions(raw map[string]any) (RemuxOptions, *VideoError) {
	options := DefaultRemuxOptions()

	keys := make([]string, 0, len(raw))
	for key := range raw {
		if key == "outputDir" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		switch key {
		case "container", "tracks", "addSubtitles":
		default:
			return options, &VideoError{
				Code:    ErrorCodeVideoRemuxOptionsInvalid,
				Message: fmt.Sprintf("options.%s is not supported", key),
			}
		}
	}

	if value, supplied := raw["container"]; supplied && value != nil {
		text, ok := value.(string)
		if !ok {
			return options, &VideoError{Code: ErrorCodeVideoRemuxContainerInvalid, Message: "container must be same, mkv or mp4"}
		}
		container := strings.ToLower(strings.TrimSpace(text))
		if container == "" {
			container = RemuxContainerSame
		}
		switch container {
		case RemuxContainerSame, RemuxContainerMKV, RemuxContainerMP4:
			options.Container = container
		default:
			return options, &VideoError{Code: ErrorCodeVideoRemuxContainerInvalid, Message: "container must be same, mkv or mp4"}
		}
	}

	tracks, tracksErr := parseRemuxTracks(raw["tracks"])
	if tracksErr != nil {
		return options, tracksErr
	}
	options.Tracks = tracks

	subtitles, subtitlesErr := parseRemuxSubtitles(raw["addSubtitles"])
	if subtitlesErr != nil {
		return options, subtitlesErr
	}
	options.AddSubtitles = subtitles

	return options, nil
}

func parseRemuxTracks(raw any) ([]RemuxTrack, *VideoError) {
	if raw == nil {
		return nil, nil
	}
	text, ok := raw.(string)
	if !ok {
		return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: "options.tracks must be a JSON string"}
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: "options.tracks must be a JSON array"}
	}

	var items []any
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	if decodeErr := decoder.Decode(&items); decodeErr != nil {
		return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: "options.tracks must be a JSON array", Cause: decodeErr}
	}
	var trailing any
	if trailingErr := decoder.Decode(&trailing); !errors.Is(trailingErr, io.EOF) {
		return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: "options.tracks must be a single JSON array"}
	}
	if items == nil {
		return nil, nil
	}
	if len(items) > VideoRemuxMaxStreams {
		return nil, &VideoError{
			Code:    ErrorCodeVideoRemuxTrackLimit,
			Message: fmt.Sprintf("options.tracks supports at most %d tracks", VideoRemuxMaxStreams),
		}
	}

	tracks := make([]RemuxTrack, 0, len(items))
	seen := make(map[int]struct{}, len(items))
	for position, item := range items {
		number := position + 1
		object, objectOK := item.(map[string]any)
		if !objectOK {
			return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: fmt.Sprintf("track %d must be an object", number)}
		}
		for key := range object {
			switch key {
			case "index", "keep", "language", "title":
			default:
				return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: fmt.Sprintf("track %d has unsupported key %s", number, key)}
			}
		}
		indexValue, supplied := object["index"]
		if !supplied {
			return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: fmt.Sprintf("track %d requires index", number)}
		}
		index, integerOK := remuxIntValue(indexValue)
		if !integerOK || index < 0 {
			return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: fmt.Sprintf("track %d index must be a non-negative integer", number)}
		}
		if _, duplicate := seen[index]; duplicate {
			return nil, &VideoError{Code: ErrorCodeVideoRemuxTrackDuplicate, Message: fmt.Sprintf("track index %d is duplicated", index)}
		}
		seen[index] = struct{}{}

		track := RemuxTrack{Index: index, Keep: true}
		if keepValue, hasKeep := object["keep"]; hasKeep && keepValue != nil {
			keep, keepOK := keepValue.(bool)
			if !keepOK {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxTracksInvalid, Message: fmt.Sprintf("track %d keep must be true or false", number)}
			}
			track.Keep = keep
		}

		if languageValue, hasLanguage := object["language"]; hasLanguage {
			language, languageOK := languageValue.(string)
			if !languageOK {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxTrackOverrideInvalid, Message: fmt.Sprintf("track %d language must be a string", number)}
			}
			language = strings.TrimSpace(language)
			if !validRemuxTagValue(language, remuxMaxLanguageLen) {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxTrackOverrideInvalid, Message: fmt.Sprintf("track %d language must be at most %d characters without control characters", number, remuxMaxLanguageLen)}
			}
			track.Language = language
			track.HasLanguage = true
		}
		if titleValue, hasTitle := object["title"]; hasTitle {
			title, titleOK := titleValue.(string)
			if !titleOK {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxTrackOverrideInvalid, Message: fmt.Sprintf("track %d title must be a string", number)}
			}
			title = strings.TrimSpace(title)
			if !validRemuxTagValue(title, remuxMaxTitleLen) {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxTrackOverrideInvalid, Message: fmt.Sprintf("track %d title must be at most %d characters without control characters", number, remuxMaxTitleLen)}
			}
			track.Title = title
			track.HasTitle = true
		}

		tracks = append(tracks, track)
	}

	return tracks, nil
}

func parseRemuxSubtitles(raw any) ([]RemuxSubtitle, *VideoError) {
	if raw == nil {
		return nil, nil
	}
	text, ok := raw.(string)
	if !ok {
		return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: "options.addSubtitles must be a JSON string"}
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: "options.addSubtitles must be a JSON array"}
	}

	var items []any
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	if decodeErr := decoder.Decode(&items); decodeErr != nil {
		return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: "options.addSubtitles must be a JSON array", Cause: decodeErr}
	}
	var trailing any
	if trailingErr := decoder.Decode(&trailing); !errors.Is(trailingErr, io.EOF) {
		return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: "options.addSubtitles must be a single JSON array"}
	}
	if items == nil {
		return nil, nil
	}
	if len(items) > RemuxMaxSubtitleFiles {
		return nil, &VideoError{
			Code:    ErrorCodeVideoRemuxSubtitleLimit,
			Message: fmt.Sprintf("options.addSubtitles supports at most %d subtitle files", RemuxMaxSubtitleFiles),
		}
	}

	subtitles := make([]RemuxSubtitle, 0, len(items))
	for position, item := range items {
		number := position + 1
		object, objectOK := item.(map[string]any)
		if !objectOK {
			return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: fmt.Sprintf("subtitle %d must be an object", number)}
		}
		for key := range object {
			switch key {
			case "path", "language", "title":
			default:
				return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: fmt.Sprintf("subtitle %d has unsupported key %s", number, key)}
			}
		}
		pathValue, supplied := object["path"]
		path, pathOK := pathValue.(string)
		if !supplied || !pathOK || strings.TrimSpace(path) == "" {
			return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: fmt.Sprintf("subtitle %d requires path", number)}
		}
		path = strings.TrimSpace(path)
		if len(path) > 4096 || containsControlChars(path) {
			return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: fmt.Sprintf("subtitle %d path is invalid", number)}
		}
		extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
		switch extension {
		case "srt", "vtt", "ass", "ssa":
		default:
			return nil, &VideoError{
				Code:    ErrorCodeVideoRemuxSubtitleUnsupported,
				Message: fmt.Sprintf("subtitle %d must be a .srt, .vtt, .ass or .ssa file", number),
			}
		}

		subtitle := RemuxSubtitle{Path: path}
		if languageValue, hasLanguage := object["language"]; hasLanguage && languageValue != nil {
			language, languageOK := languageValue.(string)
			if !languageOK {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: fmt.Sprintf("subtitle %d language must be a string", number)}
			}
			language = strings.TrimSpace(language)
			if !validRemuxTagValue(language, remuxMaxLanguageLen) {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: fmt.Sprintf("subtitle %d language must be at most %d characters without control characters", number, remuxMaxLanguageLen)}
			}
			subtitle.Language = language
		}
		if titleValue, hasTitle := object["title"]; hasTitle && titleValue != nil {
			title, titleOK := titleValue.(string)
			if !titleOK {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: fmt.Sprintf("subtitle %d title must be a string", number)}
			}
			title = strings.TrimSpace(title)
			if !validRemuxTagValue(title, remuxMaxTitleLen) {
				return nil, &VideoError{Code: ErrorCodeVideoRemuxSubtitleInvalid, Message: fmt.Sprintf("subtitle %d title must be at most %d characters without control characters", number, remuxMaxTitleLen)}
			}
			subtitle.Title = title
		}
		subtitles = append(subtitles, subtitle)
	}

	return subtitles, nil
}

func remuxIntValue(value any) (int, bool) {
	switch typed := value.(type) {
	case json.Number:
		integer, err := typed.Int64()
		if err != nil || integer < 0 || integer > int64(math.MaxInt) {
			return 0, false
		}
		return int(integer), true
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || math.Trunc(typed) != typed || typed < 0 || typed > float64(math.MaxInt) {
			return 0, false
		}
		return int(typed), true
	case int:
		if typed < 0 {
			return 0, false
		}
		return typed, true
	case int64:
		if typed < 0 || typed > int64(math.MaxInt) {
			return 0, false
		}
		return int(typed), true
	default:
		return 0, false
	}
}

func validRemuxTagValue(value string, maxLength int) bool {
	if len(value) > maxLength {
		return false
	}

	return !containsControlChars(value)
}

func containsControlChars(value string) bool {
	for _, r := range value {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}

	return false
}

// RemuxTracksJSON encodes normalized tracks in the canonical JSON string form
// stored in the plan's effective options.
func RemuxTracksJSON(tracks []RemuxTrack) string {
	if len(tracks) == 0 {
		return "[]"
	}
	items := make([]map[string]any, 0, len(tracks))
	for _, track := range tracks {
		item := map[string]any{
			"index": track.Index,
			"keep":  track.Keep,
		}
		if track.HasLanguage {
			item["language"] = track.Language
		}
		if track.HasTitle {
			item["title"] = track.Title
		}
		items = append(items, item)
	}
	payload, _ := json.Marshal(items)

	return string(payload)
}

// RemuxSubtitlesJSON encodes external subtitles in the canonical JSON string
// form stored in the plan's effective options.
func RemuxSubtitlesJSON(subtitles []RemuxSubtitle) string {
	if len(subtitles) == 0 {
		return "[]"
	}
	items := make([]map[string]any, 0, len(subtitles))
	for _, subtitle := range subtitles {
		item := map[string]any{"path": subtitle.Path}
		if subtitle.Language != "" {
			item["language"] = subtitle.Language
		}
		if subtitle.Title != "" {
			item["title"] = subtitle.Title
		}
		items = append(items, item)
	}
	payload, _ := json.Marshal(items)

	return string(payload)
}

// ResolveRemuxPlan validates the source streams against the options and
// resolves the exact output stream mapping, stream metadata overrides and
// subtitle codec policy. It never writes anything.
func ResolveRemuxPlan(source StreamProbeResult, inputPath string, options RemuxOptions) (RemuxPlan, *VideoError) {
	family, export, containerErr := resolveRemuxContainer(inputPath, options.Container)
	if containerErr != nil {
		return RemuxPlan{}, containerErr
	}
	if !source.HasMainVideo() {
		return RemuxPlan{}, &VideoError{Code: ErrorCodeVideoRemuxInputNoVideo, Message: "the input does not contain a video stream"}
	}

	streamsByIndex := make(map[int]StreamInfo, len(source.Streams))
	for _, stream := range source.Streams {
		streamsByIndex[stream.Index] = stream
	}

	if len(options.Tracks) > VideoRemuxMaxStreams {
		return RemuxPlan{}, &VideoError{
			Code:    ErrorCodeVideoRemuxTrackLimit,
			Message: fmt.Sprintf("at most %d tracks are supported", VideoRemuxMaxStreams),
		}
	}
	if len(options.AddSubtitles) > RemuxMaxSubtitleFiles {
		return RemuxPlan{}, &VideoError{
			Code:    ErrorCodeVideoRemuxSubtitleLimit,
			Message: fmt.Sprintf("at most %d subtitle files are supported", RemuxMaxSubtitleFiles),
		}
	}
	trackByIndex := make(map[int]RemuxTrack, len(options.Tracks))
	for _, track := range options.Tracks {
		if _, duplicate := trackByIndex[track.Index]; duplicate {
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxTrackDuplicate,
				Message: fmt.Sprintf("track index %d is duplicated", track.Index),
			}
		}
		stream, exists := streamsByIndex[track.Index]
		if !exists {
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxTrackIndexInvalid,
				Message: fmt.Sprintf("track index %d does not exist in the source", track.Index),
			}
		}
		if track.Keep && !isRemuxSelectableType(stream.CodecType) {
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxTrackTypeUnsupported,
				Message: fmt.Sprintf("stream %d (%s) is not selectable", track.Index, stream.CodecType),
			}
		}
		if stream.CodecType == StreamTypeAttachment && (track.HasLanguage || track.HasTitle) {
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxTrackOverrideInvalid,
				Message: fmt.Sprintf("stream %d is an attachment and cannot take language or title overrides", track.Index),
			}
		}
		trackByIndex[track.Index] = track
	}

	plan := RemuxPlan{
		Container:       family,
		OutputExtension: export,
		ChapterCount:    len(source.Chapters),
		DurationSeconds: source.DurationSeconds,
	}

	explicitSelection := len(options.Tracks) > 0
	attachmentSkipWarned := false
	hasASS := false
	hasSubtitle := false

	for _, stream := range source.Streams {
		var track RemuxTrack
		var hasTrack bool
		if explicitSelection {
			track, hasTrack = trackByIndex[stream.Index]
			if !hasTrack || !track.Keep {
				continue
			}
		} else {
			if !isRemuxSelectableType(stream.CodecType) {
				continue
			}
			if stream.CodecType == StreamTypeAttachment && family != remuxContainerFamilyMKV {
				if !attachmentSkipWarned {
					plan.Warnings = append(plan.Warnings, fmt.Sprintf("Attachment streams are skipped because %s does not support attachments.", remuxContainerLabel(family)))
					attachmentSkipWarned = true
				}
				continue
			}
		}

		codec := strings.ToLower(strings.TrimSpace(stream.CodecName))
		if stream.CodecType == StreamTypeAttachment && family != remuxContainerFamilyMKV {
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxIncompatibleStream,
				Message: fmt.Sprintf("stream %d is an attachment; attachments are only supported in MKV", stream.Index),
			}
		}

		expectedCodec, codecErr := remuxExpectedCodec(family, stream.CodecType, codec)
		if codecErr != nil {
			return RemuxPlan{}, codecErr
		}
		if stream.CodecType == StreamTypeSubtitle {
			hasSubtitle = true
			if codec == "ass" || codec == "ssa" {
				hasASS = true
			}
		}

		language, title := stream.Language, stream.Title
		if hasTrack {
			if track.HasLanguage {
				language = track.Language
			}
			if track.HasTitle {
				title = track.Title
			}
		}
		language = normalizeRemuxLanguage(language)
		title = strings.TrimSpace(title)

		plan.Selected = append(plan.Selected, RemuxSelectedStream{
			SourceIndex: stream.Index,
			CodecType:   stream.CodecType,
			CodecName:   expectedCodec,
			Language:    language,
			Title:       title,
			AttachedPic: stream.AttachedPic,
		})

		if stream.CodecType == StreamTypeAttachment {
			continue
		}
		appendRemuxMetadataArgs(&plan, stream.CodecType, language, title, hasTrack, track, stream.Language, stream.Title)
	}

	if !hasSelectedVideo(plan.Selected) {
		return RemuxPlan{}, &VideoError{Code: ErrorCodeVideoRemuxNoVideoSelected, Message: "select at least one video track"}
	}

	for index, subtitle := range options.AddSubtitles {
		info, statErr := os.Stat(subtitle.Path)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				return RemuxPlan{}, &VideoError{
					Code:    ErrorCodeVideoRemuxSubtitleNotFound,
					Message: fmt.Sprintf("subtitle file does not exist: %s", filepath.Base(subtitle.Path)),
					Cause:   statErr,
				}
			}
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxSubtitleNotFound,
				Message: fmt.Sprintf("subtitle file is not accessible: %s", filepath.Base(subtitle.Path)),
				Cause:   statErr,
			}
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxSubtitleUnsupported,
				Message: fmt.Sprintf("%s is not a subtitle file", filepath.Base(subtitle.Path)),
			}
		}
		file, openErr := os.Open(subtitle.Path)
		if openErr != nil {
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxSubtitleNotFound,
				Message: fmt.Sprintf("subtitle file is not readable: %s", filepath.Base(subtitle.Path)),
				Cause:   openErr,
			}
		}
		_ = file.Close()

		extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(subtitle.Path)), ".")
		switch extension {
		case "srt", "vtt", "ass", "ssa":
		default:
			return RemuxPlan{}, &VideoError{
				Code:    ErrorCodeVideoRemuxSubtitleUnsupported,
				Message: fmt.Sprintf("subtitle %s must be a .srt, .vtt, .ass or .ssa file", filepath.Base(subtitle.Path)),
			}
		}
		expectedCodec, codecErr := remuxExternalSubtitleCodec(family, extension)
		if codecErr != nil {
			return RemuxPlan{}, codecErr
		}
		if extension == "ass" || extension == "ssa" {
			hasASS = true
		}
		hasSubtitle = true
		language := normalizeRemuxLanguage(subtitle.Language)
		title := strings.TrimSpace(subtitle.Title)
		inputIndex := index + 1
		plan.SubtitlePaths = append(plan.SubtitlePaths, subtitle.Path)
		plan.Selected = append(plan.Selected, RemuxSelectedStream{
			SourceIndex:   -1,
			External:      true,
			ExternalInput: inputIndex,
			CodecType:     StreamTypeSubtitle,
			CodecName:     expectedCodec,
			Language:      language,
			Title:         title,
		})
		if language != "" {
			plan.metadata = append(plan.metadata, remuxMetadataArg{
				TypeShort: "s",
				Ordinal:   remuxTypeOrdinal(plan.Selected[:len(plan.Selected)-1], StreamTypeSubtitle),
				Key:       "language",
				Value:     language,
			})
		}
		if title != "" {
			plan.metadata = append(plan.metadata, remuxMetadataArg{
				TypeShort: "s",
				Ordinal:   remuxTypeOrdinal(plan.Selected[:len(plan.Selected)-1], StreamTypeSubtitle),
				Key:       "title",
				Value:     title,
			})
		}
	}

	switch family {
	case remuxContainerFamilyMP4:
		if hasSubtitle {
			plan.SubtitleCodec = remuxSubtitleCodecMovText
			plan.Warnings = append(plan.Warnings, "Subtitles are converted to mov_text for MP4.")
			if hasASS {
				plan.Warnings = append(plan.Warnings, "ASS/SSA subtitle formatting is stripped when converting to mov_text for MP4.")
			}
		}
	case remuxContainerFamilyWebM:
		if hasSubtitle {
			plan.SubtitleCodec = remuxSubtitleCodecWebVTT
			plan.Warnings = append(plan.Warnings, "Subtitles are converted to WebVTT for WebM.")
		}
	default:
		if hasSubtitle {
			plan.SubtitleCodec = remuxSubtitleCodecCopy
		}
	}

	// MP4 stores stream titles as "name" and ffprobe reports them; no extra
	// container warning is necessary. External titles keep their tags.
	plan.Warnings = uniqueStrings(plan.Warnings)

	return plan, nil
}

// appendRemuxMetadataArgs records the explicit metadata overrides for one
// selected source stream. Inherited non-empty tags are emitted as well so the
// output container keeps them even when ffmpeg metadata copying changes.
func appendRemuxMetadataArgs(plan *RemuxPlan, codecType, language, title string, hasTrack bool, track RemuxTrack, sourceLanguage, sourceTitle string) {
	typeShort := remuxTypeShort(codecType)
	if typeShort == "" {
		return
	}
	ordinal := remuxTypeOrdinal(plan.Selected, codecType)
	// RemuxSelected already contains this stream, so its ordinal is its index
	// among streams of the same type minus one.
	ordinal--

	if hasTrack && track.HasLanguage {
		plan.metadata = append(plan.metadata, remuxMetadataArg{TypeShort: typeShort, Ordinal: ordinal, Key: "language", Value: strings.TrimSpace(track.Language)})
	} else if language != "" && !strings.EqualFold(strings.TrimSpace(sourceLanguage), "und") {
		plan.metadata = append(plan.metadata, remuxMetadataArg{TypeShort: typeShort, Ordinal: ordinal, Key: "language", Value: language})
	}
	if hasTrack && track.HasTitle {
		plan.metadata = append(plan.metadata, remuxMetadataArg{TypeShort: typeShort, Ordinal: ordinal, Key: "title", Value: strings.TrimSpace(track.Title)})
	} else if title != "" && strings.TrimSpace(sourceTitle) != "" {
		plan.metadata = append(plan.metadata, remuxMetadataArg{TypeShort: typeShort, Ordinal: ordinal, Key: "title", Value: title})
	}
}

func remuxTypeOrdinal(selected []RemuxSelectedStream, codecType string) int {
	ordinal := 0
	for _, stream := range selected {
		if stream.CodecType == codecType {
			ordinal++
		}
	}

	return ordinal
}

func remuxTypeShort(codecType string) string {
	switch codecType {
	case StreamTypeVideo:
		return "v"
	case StreamTypeAudio:
		return "a"
	case StreamTypeSubtitle:
		return "s"
	default:
		return ""
	}
}

func isRemuxSelectableType(codecType string) bool {
	switch codecType {
	case StreamTypeVideo, StreamTypeAudio, StreamTypeSubtitle, StreamTypeAttachment:
		return true
	default:
		return false
	}
}

func hasSelectedVideo(selected []RemuxSelectedStream) bool {
	for _, stream := range selected {
		if stream.CodecType == StreamTypeVideo && !stream.AttachedPic {
			return true
		}
	}

	return false
}

func normalizeRemuxLanguage(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "und" {
		return ""
	}

	return trimmed
}

func resolveRemuxContainer(inputPath, requested string) (string, string, *VideoError) {
	extension := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(filepath.Ext(inputPath))), ".")
	if _, ok := remuxInputExtensions[extension]; !ok {
		return "", "", &VideoError{
			Code:    ErrorCodeVideoRemuxInputUnsupported,
			Message: fmt.Sprintf("remux does not support .%s input; use mp4, mov, mkv or webm", extension),
		}
	}

	container := strings.ToLower(strings.TrimSpace(requested))
	if container == "" {
		container = RemuxContainerSame
	}
	switch container {
	case RemuxContainerSame:
		switch extension {
		case "mkv":
			return remuxContainerFamilyMKV, "mkv", nil
		case "webm":
			return remuxContainerFamilyWebM, "webm", nil
		default:
			return remuxContainerFamilyMP4, extension, nil
		}
	case RemuxContainerMKV:
		return remuxContainerFamilyMKV, "mkv", nil
	case RemuxContainerMP4:
		return remuxContainerFamilyMP4, "mp4", nil
	default:
		return "", "", &VideoError{Code: ErrorCodeVideoRemuxContainerInvalid, Message: "container must be same, mkv or mp4"}
	}
}

func remuxContainerLabel(family string) string {
	switch family {
	case remuxContainerFamilyMKV:
		return "MKV"
	case remuxContainerFamilyWebM:
		return "WebM"
	default:
		return "MP4"
	}
}

func remuxExpectedCodec(family, codecType, codec string) (string, *VideoError) {
	switch codecType {
	case StreamTypeVideo:
		if remuxVideoCodecAllowed(family, codec) {
			return codec, nil
		}
		return "", &VideoError{
			Code:    ErrorCodeVideoRemuxIncompatibleCodec,
			Message: fmt.Sprintf("video codec %q cannot be copied into %s", codec, remuxContainerLabel(family)),
		}
	case StreamTypeAudio:
		if remuxAudioCodecAllowed(family, codec) {
			return codec, nil
		}
		return "", &VideoError{
			Code:    ErrorCodeVideoRemuxIncompatibleCodec,
			Message: fmt.Sprintf("audio codec %q cannot be copied into %s", codec, remuxContainerLabel(family)),
		}
	case StreamTypeSubtitle:
		switch family {
		case remuxContainerFamilyMKV:
			if _, ok := remuxMKVSubtitleCopyCodecs[codec]; !ok {
				return "", &VideoError{
					Code:    ErrorCodeVideoRemuxIncompatibleCodec,
					Message: fmt.Sprintf("subtitle codec %q cannot be copied into MKV", codec),
				}
			}
			return codec, nil
		case remuxContainerFamilyMP4:
			if _, ok := remuxTextSubtitleCodecs[codec]; !ok {
				return "", &VideoError{
					Code:    ErrorCodeVideoRemuxIncompatibleCodec,
					Message: fmt.Sprintf("subtitle codec %q cannot be converted to mov_text for MP4", codec),
				}
			}
			return remuxSubtitleCodecMovText, nil
		default:
			if _, ok := remuxTextSubtitleCodecs[codec]; !ok {
				return "", &VideoError{
					Code:    ErrorCodeVideoRemuxIncompatibleCodec,
					Message: fmt.Sprintf("subtitle codec %q cannot be converted to WebVTT for WebM", codec),
				}
			}
			return remuxSubtitleCodecWebVTT, nil
		}
	case StreamTypeAttachment:
		if family != remuxContainerFamilyMKV {
			return "", &VideoError{
				Code:    ErrorCodeVideoRemuxIncompatibleStream,
				Message: fmt.Sprintf("attachments are only supported in MKV, not %s", remuxContainerLabel(family)),
			}
		}
		return codec, nil
	default:
		return "", &VideoError{
			Code:    ErrorCodeVideoRemuxTrackTypeUnsupported,
			Message: fmt.Sprintf("stream type %q is not selectable", codecType),
		}
	}
}

func remuxExternalSubtitleCodec(family, extension string) (string, *VideoError) {
	switch family {
	case remuxContainerFamilyMP4:
		return remuxSubtitleCodecMovText, nil
	case remuxContainerFamilyWebM:
		return remuxSubtitleCodecWebVTT, nil
	default:
		switch extension {
		case "srt":
			return "subrip", nil
		case "vtt":
			return "webvtt", nil
		case "ass", "ssa":
			return "ass", nil
		default:
			return "", &VideoError{
				Code:    ErrorCodeVideoRemuxSubtitleUnsupported,
				Message: fmt.Sprintf("external subtitle .%s cannot be copied into MKV", extension),
			}
		}
	}
}

func remuxVideoCodecAllowed(family, codec string) bool {
	switch family {
	case remuxContainerFamilyMP4:
		_, ok := remuxMP4VideoCodecs[codec]
		return ok
	case remuxContainerFamilyMKV:
		_, ok := remuxMKVVideoCodecs[codec]
		return ok
	case remuxContainerFamilyWebM:
		_, ok := remuxWebMVideoCodecs[codec]
		return ok
	default:
		return false
	}
}

func remuxAudioCodecAllowed(family, codec string) bool {
	switch family {
	case remuxContainerFamilyMP4:
		_, ok := remuxMP4AudioCodecs[codec]
		return ok
	case remuxContainerFamilyMKV:
		if _, ok := remuxMKVAudioCodecs[codec]; ok {
			return true
		}
		return strings.HasPrefix(codec, "pcm_")
	case remuxContainerFamilyWebM:
		_, ok := remuxWebMAudioCodecs[codec]
		return ok
	default:
		return false
	}
}

// ValidateRemuxOutputDir checks that dir exists, is a directory and is
// writable.
func ValidateRemuxOutputDir(dir string) *VideoError {
	trimmed := strings.TrimSpace(dir)
	if trimmed == "" {
		trimmed = "."
	}
	info, err := os.Stat(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoRemuxOutputDirNotFound, Message: fmt.Sprintf("output directory does not exist: %s", trimmed), Cause: err}
		}
		return &VideoError{Code: ErrorCodeVideoRemuxOutputDirNotWritable, Message: fmt.Sprintf("output directory is not accessible: %s", trimmed), Cause: err}
	}
	if !info.IsDir() {
		return &VideoError{Code: ErrorCodeVideoRemuxOutputDirNotDirectory, Message: fmt.Sprintf("output path parent is not a directory: %s", trimmed)}
	}
	if probeErr := fsx.WriteProbe(trimmed); probeErr != nil {
		return &VideoError{Code: ErrorCodeVideoRemuxOutputDirNotWritable, Message: fmt.Sprintf("output directory is not writable: %s", trimmed), Cause: probeErr}
	}

	return nil
}

// ValidateRemuxRequest checks paths, container extension and output state
// before ffprobe or ffmpeg runs.
func ValidateRemuxRequest(req RemuxRequest) *VideoError {
	inputPath := strings.TrimSpace(req.InputPath)
	if inputPath == "" {
		return &VideoError{Code: ErrorCodeVideoRemuxValidation, Message: "inputPath is required"}
	}
	info, statErr := os.Stat(inputPath)
	if statErr != nil {
		if errors.Is(statErr, os.ErrNotExist) {
			return &VideoError{Code: ErrorCodeVideoRemuxInputNotFound, Message: fmt.Sprintf("input does not exist: %s", filepath.Base(inputPath)), Cause: statErr}
		}
		return &VideoError{Code: ErrorCodeVideoRemuxInputNotFound, Message: fmt.Sprintf("input is not accessible: %s", filepath.Base(inputPath)), Cause: statErr}
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return &VideoError{Code: ErrorCodeVideoRemuxInputUnsupported, Message: fmt.Sprintf("%s is not a video file", filepath.Base(inputPath))}
	}

	_, extension, containerErr := resolveRemuxContainer(inputPath, req.Options.Container)
	if containerErr != nil {
		return containerErr
	}

	outputPath := strings.TrimSpace(req.OutputPath)
	if outputPath == "" {
		return &VideoError{Code: ErrorCodeVideoRemuxValidation, Message: "outputPath is required"}
	}
	outputExt := strings.TrimPrefix(strings.ToLower(filepath.Ext(outputPath)), ".")
	if outputExt != extension {
		return &VideoError{
			Code:    ErrorCodeVideoRemuxOutputFormatMismatch,
			Message: fmt.Sprintf("output extension .%s does not match the %s output", outputExt, extension),
		}
	}
	if fsx.NormalizePathKey(inputPath) == fsx.NormalizePathKey(outputPath) {
		return &VideoError{Code: ErrorCodeVideoRemuxOutputCollides, Message: "outputPath collides with inputPath"}
	}
	if dirErr := ValidateRemuxOutputDir(filepath.Dir(outputPath)); dirErr != nil {
		return dirErr
	}
	if _, err := os.Stat(outputPath); err == nil {
		return &VideoError{Code: ErrorCodeVideoRemuxOutputExists, Message: fmt.Sprintf("output already exists: %s", outputPath)}
	} else if !errors.Is(err, os.ErrNotExist) {
		return &VideoError{Code: ErrorCodeVideoRemuxValidation, Message: fmt.Sprintf("output path is not accessible: %s", outputPath), Cause: err}
	}

	return nil
}

// PlanRemux probes the source and resolves the remux plan for one request.
func PlanRemux(ctx context.Context, req RemuxRequest) (RemuxPlan, StreamProbeResult, *VideoError) {
	if ctx == nil {
		ctx = context.Background()
	}
	if validationErr := ValidateRemuxRequest(req); validationErr != nil {
		return RemuxPlan{}, StreamProbeResult{}, validationErr
	}
	source, probeErr := RemuxSourceProbe(ctx, strings.TrimSpace(req.InputPath))
	if probeErr != nil {
		return RemuxPlan{}, StreamProbeResult{}, probeErr
	}
	plan, planErr := ResolveRemuxPlan(source, strings.TrimSpace(req.InputPath), req.Options)
	if planErr != nil {
		return RemuxPlan{}, StreamProbeResult{}, planErr
	}

	return plan, source, nil
}

// BuildRemuxArgs builds the ffmpeg argv for one remux run. Video and audio are
// always stream-copied: the args never contain a video or audio encoder.
func BuildRemuxArgs(req RemuxRequest, source StreamProbeResult) ([]string, *VideoError) {
	plan, planErr := ResolveRemuxPlan(source, strings.TrimSpace(req.InputPath), req.Options)
	if planErr != nil {
		return nil, planErr
	}

	return buildRemuxArgsFromPlan(plan, strings.TrimSpace(req.InputPath), strings.TrimSpace(req.OutputPath)), nil
}

func buildRemuxArgsFromPlan(plan RemuxPlan, inputPath, outputPath string) []string {
	args := withFFmpegGlobalArgs([]string{
		"-y",
		"-i", inputPath,
	})
	for _, subtitlePath := range plan.SubtitlePaths {
		args = append(args, "-i", subtitlePath)
	}
	for _, stream := range plan.Selected {
		if stream.External {
			args = append(args, "-map", fmt.Sprintf("%d:s:0", stream.ExternalInput))
		} else {
			args = append(args, "-map", fmt.Sprintf("0:%d", stream.SourceIndex))
		}
	}
	args = append(args, "-c", "copy")
	if plan.SubtitleCodec == remuxSubtitleCodecMovText || plan.SubtitleCodec == remuxSubtitleCodecWebVTT {
		args = append(args, "-c:s", plan.SubtitleCodec)
	}
	for _, metadata := range plan.metadata {
		args = append(args,
			fmt.Sprintf("-metadata:s:%s:%d", metadata.TypeShort, metadata.Ordinal),
			fmt.Sprintf("%s=%s", metadata.Key, metadata.Value),
		)
	}
	args = append(args,
		"-map_metadata", "0",
		"-map_chapters", "0",
		outputPath,
	)

	return args
}

// Remux copies the selected streams, verifies the staged output with ffprobe
// and publishes it atomically. The input is never modified and a failed
// verification never publishes anything.
func Remux(ctx context.Context, probe RuntimeProbe, runner CommandRunner, req RemuxRequest, onProgress func(percent float64, message string)) (RemuxResult, *VideoError) {
	if ctx == nil {
		ctx = context.Background()
	}
	if probe == nil {
		probe = NewFFmpegRuntimeProbe()
	}
	if runner == nil {
		runner = &ExecCommandRunner{}
	}

	if runtimeErr := probe.Check(ctx); runtimeErr != nil {
		return RemuxResult{}, mapRemuxRuntimeError(runtimeErr)
	}
	if validationErr := ValidateRemuxRequest(req); validationErr != nil {
		return RemuxResult{}, validationErr
	}

	inputPath := strings.TrimSpace(req.InputPath)
	outputPath := strings.TrimSpace(req.OutputPath)
	source, probeErr := RemuxSourceProbe(ctx, inputPath)
	if probeErr != nil {
		return RemuxResult{}, probeErr
	}
	plan, planErr := ResolveRemuxPlan(source, inputPath, req.Options)
	if planErr != nil {
		return RemuxResult{}, planErr
	}

	tempPath, tempErr := tempOutputPath(outputPath)
	if tempErr != nil {
		return RemuxResult{}, &VideoError{Code: ErrorCodeVideoRemuxOutputWriteFailed, Message: "the remuxed video could not be prepared", Cause: tempErr}
	}
	published := false
	defer func() {
		if !published {
			removeTempOutput(tempPath)
		}
	}()

	args := buildRemuxArgsFromPlan(plan, inputPath, tempPath)
	if runErr := runFFmpegWithProgress(ctx, runner, args, source.DurationSeconds, onProgress); runErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return RemuxResult{}, &VideoError{Code: ErrorCodeVideoRemuxCancelled, Message: "video remux canceled", Cause: ctxErr}
		}
		return RemuxResult{}, mapRemuxExecutionError(runErr)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return RemuxResult{}, &VideoError{Code: ErrorCodeVideoRemuxCancelled, Message: "video remux canceled", Cause: ctxErr}
	}

	verified, verifyErr := verifyRemuxOutput(ctx, tempPath, plan)
	if verifyErr != nil {
		return RemuxResult{}, verifyErr
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return RemuxResult{}, &VideoError{Code: ErrorCodeVideoRemuxCancelled, Message: "video remux canceled", Cause: ctxErr}
	}
	if publishErr := publishOutput(tempPath, outputPath); publishErr != nil {
		return RemuxResult{}, &VideoError{Code: ErrorCodeVideoRemuxOutputWriteFailed, Message: "the remuxed video could not be saved", Cause: publishErr}
	}
	published = true

	return RemuxResult{
		OutputPath:      outputPath,
		Container:       plan.Container,
		OutputExtension: plan.OutputExtension,
		Streams:         verified.Streams,
		Chapters:        len(verified.Chapters),
		DurationSeconds: verified.DurationSeconds,
		Warnings:        plan.Warnings,
	}, nil
}

func mapRemuxRuntimeError(err error) *VideoError {
	if err == nil {
		return nil
	}
	var videoErr *VideoError
	if errors.As(err, &videoErr) && videoErr != nil {
		switch videoErr.Code {
		case ErrorCodeRuntimeFFmpegNotFound:
			return &VideoError{Code: ErrorCodeVideoRemuxFfmpegMissing, Message: "ffmpeg binary was not found in PATH", Cause: err}
		case ErrorCodeRuntimeFFprobeNotFound:
			return &VideoError{Code: ErrorCodeVideoRemuxProbeMissing, Message: "ffprobe binary was not found in PATH", Cause: err}
		case ErrorCodeRuntimeUnavailable:
			return &VideoError{Code: ErrorCodeRuntimeUnavailable, Message: "ffmpeg/ffprobe runtime is unavailable", Cause: err}
		default:
			return videoErr
		}
	}
	return &VideoError{Code: ErrorCodeRuntimeUnavailable, Message: ErrFFmpegNotFound.Error(), Cause: err}
}

func mapRemuxExecutionError(err error) *VideoError {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &VideoError{Code: ErrorCodeVideoRemuxCancelled, Message: "video remux canceled", Cause: err}
	}

	lower := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, exec.ErrNotFound) || strings.Contains(lower, "executable file not found") || strings.Contains(lower, "ffmpeg not found"):
		return &VideoError{Code: ErrorCodeVideoRemuxFfmpegMissing, Message: "ffmpeg binary was not found in PATH", Cause: err}
	case strings.Contains(lower, "unknown encoder") || strings.Contains(lower, "encoder not found") ||
		strings.Contains(lower, "codec not currently supported in container") || strings.Contains(lower, "not currently supported in container") ||
		strings.Contains(lower, "could not find tag for codec") || strings.Contains(lower, "invalid codec") ||
		strings.Contains(lower, "subtitle encoding currently only possible from text to text"):
		return &VideoError{Code: ErrorCodeVideoRemuxIncompatibleCodec, Message: "a selected stream cannot be stored in the target container", Cause: err}
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "read-only file system") || strings.Contains(lower, "no space left") ||
		strings.Contains(lower, "error opening output") || strings.Contains(lower, "could not open output"):
		return &VideoError{Code: ErrorCodeVideoRemuxOutputWriteFailed, Message: "ffmpeg could not write the remuxed video", Cause: err}
	case strings.Contains(lower, "no such file or directory") || strings.Contains(lower, "error opening input") ||
		strings.Contains(lower, "invalid data found when processing input") || strings.Contains(lower, "moov atom not found"):
		return &VideoError{Code: ErrorCodeVideoRemuxInputOpenFailed, Message: "ffmpeg could not read the input video", Cause: err}
	default:
		return &VideoError{Code: ErrorCodeVideoRemuxFailed, Message: "ffmpeg video remux failed", Cause: err}
	}
}

func verifyRemuxOutput(ctx context.Context, path string, plan RemuxPlan) (StreamProbeResult, *VideoError) {
	output, probeErr := RemuxOutputProbe(ctx, path)
	if probeErr != nil {
		return StreamProbeResult{}, &VideoError{
			Code:    ErrorCodeVideoRemuxVerifyFailed,
			Message: "the produced video could not be read back",
			Cause:   probeErr,
		}
	}

	expectedCounts := map[string]int{}
	for _, stream := range plan.Selected {
		expectedCounts[stream.CodecType]++
	}
	actualCounts := map[string]int{}
	for _, stream := range output.Streams {
		actualCounts[stream.CodecType]++
	}
	for _, codecType := range []string{StreamTypeVideo, StreamTypeAudio, StreamTypeSubtitle, StreamTypeAttachment} {
		if expectedCounts[codecType] != actualCounts[codecType] {
			return StreamProbeResult{}, &VideoError{
				Code: ErrorCodeVideoRemuxVerifyFailed,
				Message: fmt.Sprintf(
					"verification found %d %s stream(s); expected %d",
					actualCounts[codecType], codecType, expectedCounts[codecType],
				),
			}
		}
	}
	// Non-selectable data streams can be emitted by the container itself (for
	// example the MP4 muxer's chapter data stream); verification only compares
	// the selectable video, audio, subtitle and attachment streams.
	comparable := make([]StreamInfo, 0, len(plan.Selected))
	for _, stream := range output.Streams {
		if isRemuxSelectableType(stream.CodecType) {
			comparable = append(comparable, stream)
		}
	}
	if len(comparable) != len(plan.Selected) {
		return StreamProbeResult{}, &VideoError{
			Code:    ErrorCodeVideoRemuxVerifyFailed,
			Message: fmt.Sprintf("verification found %d selectable stream(s); expected %d", len(comparable), len(plan.Selected)),
		}
	}

	for index, expected := range plan.Selected {
		actual := comparable[index]
		if actual.CodecType != expected.CodecType {
			return StreamProbeResult{}, &VideoError{
				Code:    ErrorCodeVideoRemuxVerifyFailed,
				Message: fmt.Sprintf("output stream %d is %s; expected %s", index, actual.CodecType, expected.CodecType),
			}
		}
		if strings.ToLower(strings.TrimSpace(actual.CodecName)) != strings.ToLower(strings.TrimSpace(expected.CodecName)) {
			return StreamProbeResult{}, &VideoError{
				Code: ErrorCodeVideoRemuxVerifyFailed,
				Message: fmt.Sprintf(
					"output stream %d codec is %s; expected %s",
					index, actual.CodecName, expected.CodecName,
				),
			}
		}
		if normalizeRemuxLanguage(actual.Language) != normalizeRemuxLanguage(expected.Language) {
			return StreamProbeResult{}, &VideoError{
				Code: ErrorCodeVideoRemuxVerifyFailed,
				Message: fmt.Sprintf(
					"output stream %d language is %q; expected %q",
					index, normalizeRemuxLanguage(actual.Language), normalizeRemuxLanguage(expected.Language),
				),
			}
		}
		if strings.TrimSpace(actual.Title) != strings.TrimSpace(expected.Title) {
			return StreamProbeResult{}, &VideoError{
				Code: ErrorCodeVideoRemuxVerifyFailed,
				Message: fmt.Sprintf(
					"output stream %d title is %q; expected %q",
					index, strings.TrimSpace(actual.Title), strings.TrimSpace(expected.Title),
				),
			}
		}
	}

	if len(output.Chapters) != plan.ChapterCount {
		return StreamProbeResult{}, &VideoError{
			Code:    ErrorCodeVideoRemuxVerifyFailed,
			Message: fmt.Sprintf("verification found %d chapter(s); expected %d", len(output.Chapters), plan.ChapterCount),
		}
	}
	if plan.DurationSeconds > 0 {
		if output.DurationSeconds <= 0 {
			return StreamProbeResult{}, &VideoError{Code: ErrorCodeVideoRemuxVerifyFailed, Message: "the produced video duration could not be read back"}
		}
		delta := math.Abs(output.DurationSeconds - plan.DurationSeconds)
		if delta > remuxDurationTolerance(plan.DurationSeconds) {
			return StreamProbeResult{}, &VideoError{
				Code:    ErrorCodeVideoRemuxVerifyFailed,
				Message: fmt.Sprintf("output duration %.2fs does not match expected %.2fs", output.DurationSeconds, plan.DurationSeconds),
			}
		}
	}

	return output, nil
}

func remuxDurationTolerance(expected float64) float64 {
	if expected <= 0 || math.IsNaN(expected) || math.IsInf(expected, 0) {
		return 0
	}
	tolerance := expected * 0.02
	if tolerance < 0.5 {
		tolerance = 0.5
	}

	return tolerance
}
