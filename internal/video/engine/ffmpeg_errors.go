package engine

import (
	"context"
	"errors"
	"strings"
)

// ffmpegErrorKind classifies an ffmpeg execution failure from the wrapped
// cancellation state and the process error text.
type ffmpegErrorKind int

const (
	ffmpegErrorOther ffmpegErrorKind = iota
	ffmpegErrorCanceled
	ffmpegErrorInput
	ffmpegErrorOutput
)

// classifyFFmpegError classifies an execution failure for the mappers that do
// not distinguish codec errors. merge, trim, convert and audiomix keep local
// mappers: they also map codec errors and merge/trim/convert intentionally do
// not treat "no space left" as an output-write failure.
func classifyFFmpegError(err error) ffmpegErrorKind {
	if err == nil {
		return ffmpegErrorOther
	}
	if errors.Is(err, context.Canceled) {
		return ffmpegErrorCanceled
	}

	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "no such file or directory") || strings.Contains(lower, "not found"):
		return ffmpegErrorInput
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "read-only file system") || strings.Contains(lower, "no space left"):
		return ffmpegErrorOutput
	default:
		return ffmpegErrorOther
	}
}
