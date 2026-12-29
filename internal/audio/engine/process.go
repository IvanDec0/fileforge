package engine

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	// MaxAudioDurationSeconds bounds every new audio processing tool at 12
	// hours per job, matching the chapter splitter's per-file cap.
	MaxAudioDurationSeconds = 12 * 60 * 60
)

// audioProcessProbe reads the produced file back before publishing. It is a
// package variable so engine tests can verify the postcondition without
// running ffprobe on a placeholder file.
var audioProcessProbe = ProbeAudioFile

// processErrorCodes maps the shared execution failures onto one tool's stable
// detail codes.
type processErrorCodes struct {
	Failed             string
	Cancelled          string
	OutputWriteFailed  string
	InputOpenFailed    string
	EncoderUnavailable string
	FilterUnavailable  string
}

// appendAudioEncodeArgs adds the audio-only encoding arguments shared by the
// cleanup, trim, merge and convert paths.
func appendAudioEncodeArgs(args []string, format Format, bitrateKbps int) []string {
	args = append(args, "-vn", "-c:a", format.Encoder)
	if !format.Lossless {
		bitrate := bitrateKbps
		if bitrate <= 0 {
			bitrate = format.DefaultBitrateKbps
		}
		args = append(args, "-b:a", fmt.Sprintf("%dk", bitrate))
	}
	if format.Name == FormatM4A {
		args = append(args, "-movflags", "+faststart")
	}

	return args
}

// validateAudioProcessPaths reuses the conversion validator for one input and
// one output so collision, existing output, directory writability and input
// existence keep the audio domain's canonical codes.
func validateAudioProcessPaths(inputPath, outputPath, formatName string) *AudioError {
	return ValidateRequest(Request{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Format:     formatName,
	})
}

// audioDurationTolerance keeps codec delay and container rounding from failing
// a valid output while still catching truncated or duplicated audio.
func audioDurationTolerance(expected float64) float64 {
	if expected <= 0 || math.IsNaN(expected) || math.IsInf(expected, 0) {
		return 0
	}
	tolerance := expected * 0.02
	if tolerance < 0.5 {
		tolerance = 0.5
	}

	return tolerance
}

// verifyProcessedAudio reads the produced temp file back with ffprobe and
// checks the codec and duration. A failed read-back is a typed verify failure,
// never a silent publish.
func verifyProcessedAudio(ctx context.Context, path string, format Format, expectedSeconds, tolerance float64, verifyCode string) *AudioError {
	probed, ok := audioProcessProbe(ctx, path)
	if !ok || probed.DurationSeconds <= 0 {
		return &AudioError{Code: verifyCode, Message: "the produced audio file could not be read back"}
	}
	if probed.Codec != format.Codec {
		return &AudioError{
			Code:    verifyCode,
			Message: fmt.Sprintf("output codec %q does not match expected %q", probed.Codec, format.Codec),
		}
	}
	if expectedSeconds > 0 {
		delta := math.Abs(probed.DurationSeconds - expectedSeconds)
		if delta > tolerance {
			return &AudioError{
				Code:    verifyCode,
				Message: fmt.Sprintf("output duration %.2fs does not match expected %.2fs", probed.DurationSeconds, expectedSeconds),
			}
		}
	}

	return nil
}

// mapProcessExecutionError classifies an ffmpeg failure on the new audio
// pipelines. A cancelled context always wins; filter and encoder failures are
// checked before the generic input-not-found match because ffmpeg phrases both
// with "not found".
func mapProcessExecutionError(err error, operation string, codes processErrorCodes) *AudioError {
	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return &AudioError{Code: codes.Cancelled, Message: operation + " canceled", Cause: err}
	}

	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "no such filter") || strings.Contains(lower, "filter not found") || strings.Contains(lower, "unknown filter") || strings.Contains(lower, "error reinitializing filters"):
		return &AudioError{Code: codes.FilterUnavailable, Message: "an audio filter required by this operation is unavailable in this ffmpeg build", Cause: err}
	case strings.Contains(lower, "unknown encoder") || strings.Contains(lower, "encoder not found") || strings.Contains(lower, "error initializing output stream"):
		return &AudioError{Code: codes.EncoderUnavailable, Message: "the required audio encoder is unavailable in this ffmpeg build", Cause: err}
	case strings.Contains(lower, "permission denied") || strings.Contains(lower, "read-only file system") || strings.Contains(lower, "no space left") || strings.Contains(lower, "error opening output") || strings.Contains(lower, "could not open output"):
		return &AudioError{Code: codes.OutputWriteFailed, Message: "ffmpeg could not write the output file", Cause: err}
	case strings.Contains(lower, "no such file or directory") || strings.Contains(lower, "not found"):
		return &AudioError{Code: codes.InputOpenFailed, Message: "ffmpeg could not read the input file", Cause: err}
	default:
		return &AudioError{Code: codes.Failed, Message: operation + " failed", Cause: err}
	}
}
