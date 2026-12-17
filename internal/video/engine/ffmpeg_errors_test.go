package engine

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestClassifyFFmpegError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want ffmpegErrorKind
	}{
		{name: "nil", err: nil, want: ffmpegErrorOther},
		{name: "canceled", err: context.Canceled, want: ffmpegErrorCanceled},
		{name: "wrapped canceled", err: fmt.Errorf("ffmpeg: %w", context.Canceled), want: ffmpegErrorCanceled},
		{name: "canceled wins over input text", err: fmt.Errorf("file not found: %w", context.Canceled), want: ffmpegErrorCanceled},
		{name: "missing file", err: errors.New("clip.mp4: No such file or directory"), want: ffmpegErrorInput},
		{name: "not found", err: errors.New("Error opening input: not found"), want: ffmpegErrorInput},
		{name: "permission denied", err: errors.New("Permission denied"), want: ffmpegErrorOutput},
		{name: "read-only file system", err: errors.New("Read-only file system"), want: ffmpegErrorOutput},
		{name: "no space left", err: errors.New("No space left on device"), want: ffmpegErrorOutput},
		{name: "other", err: errors.New("invalid argument"), want: ffmpegErrorOther},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := classifyFFmpegError(testCase.err); got != testCase.want {
				t.Fatalf("expected kind %d, got %d", testCase.want, got)
			}
		})
	}
}

func TestFFmpegExecutionErrorMappers(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		contactCode string
		contactMsg  string
		gifCode     string
		gifMsg      string
	}{
		{
			name:        "canceled",
			err:         fmt.Errorf("ffmpeg: %w", context.Canceled),
			contactCode: "CANCELED",
			contactMsg:  "contact sheet export canceled",
			gifCode:     "CANCELED",
			gifMsg:      "GIF export canceled",
		},
		{
			name:        "input",
			err:         errors.New("clip.mp4: No such file or directory"),
			contactCode: ErrorCodeVideoContactSheetInputOpenFailed,
			contactMsg:  "ffmpeg could not read the input video",
			gifCode:     ErrorCodeVideoGIFInputOpenFailed,
			gifMsg:      "ffmpeg could not read the input video",
		},
		{
			name:        "output",
			err:         errors.New("No space left on device"),
			contactCode: ErrorCodeVideoContactSheetOutputWrite,
			contactMsg:  "ffmpeg could not write the contact sheet",
			gifCode:     ErrorCodeVideoGIFOutputWriteFailed,
			gifMsg:      "ffmpeg could not write the GIF",
		},
		{
			name:        "other",
			err:         errors.New("invalid argument"),
			contactCode: ErrorCodeVideoContactSheetExecutionFailed,
			contactMsg:  "ffmpeg contact sheet export failed",
			gifCode:     ErrorCodeVideoGIFExecutionFailed,
			gifMsg:      "ffmpeg GIF export failed",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			contactErr := mapContactSheetExecutionError(testCase.err)
			if contactErr == nil || contactErr.Code != testCase.contactCode || contactErr.Message != testCase.contactMsg || contactErr.Cause != testCase.err {
				t.Fatalf("unexpected contact sheet error: %#v", contactErr)
			}

			gifErr := mapGIFExecutionError(testCase.err)
			if gifErr == nil || gifErr.Code != testCase.gifCode || gifErr.Message != testCase.gifMsg || gifErr.Cause != testCase.err {
				t.Fatalf("unexpected GIF error: %#v", gifErr)
			}
		})
	}

	if mapContactSheetExecutionError(nil) != nil {
		t.Fatal("expected a nil contact sheet error to map to nil")
	}
	if mapGIFExecutionError(nil) != nil {
		t.Fatal("expected a nil GIF error to map to nil")
	}
}
