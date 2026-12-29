package engine

import "fmt"

// Canonical audio detail codes. Every code maps to a canonical family in
// models.job_contract.go; validation, unsupported-format, missing-dependency and
// cancellation codes are deliberately excluded from the retry allowlist.
const (
	ErrorCodeValidation             = "AUDIO_VALIDATION_ERROR"
	ErrorCodeInputRequired          = "AUDIO_INPUT_REQUIRED"
	ErrorCodeInputNotFound          = "AUDIO_INPUT_NOT_FOUND"
	ErrorCodeInputUnsupported       = "AUDIO_INPUT_UNSUPPORTED"
	ErrorCodeFormatUnsupported      = "AUDIO_FORMAT_UNSUPPORTED"
	ErrorCodeFormatMismatch         = "AUDIO_FORMAT_MISMATCH"
	ErrorCodeBitrateInvalid         = "AUDIO_BITRATE_INVALID"
	ErrorCodeRangeInvalid           = "AUDIO_RANGE_INVALID"
	ErrorCodeTargetLufsInvalid      = "AUDIO_TARGET_LUFS_INVALID"
	ErrorCodeTruePeakInvalid        = "AUDIO_TRUE_PEAK_INVALID"
	ErrorCodeOutputExists           = "AUDIO_OUTPUT_EXISTS"
	ErrorCodeOutputCollidesInput    = "AUDIO_OUTPUT_COLLIDES_INPUT"
	ErrorCodeOutputDirNotFound      = "AUDIO_OUTPUT_DIR_NOT_FOUND"
	ErrorCodeOutputDirNotDirectory  = "AUDIO_OUTPUT_DIR_NOT_DIRECTORY"
	ErrorCodeOutputDirNotWritable   = "AUDIO_OUTPUT_DIR_NOT_WRITABLE"
	ErrorCodeEncoderUnavailable     = "AUDIO_ENCODER_UNAVAILABLE"
	ErrorCodeRuntimeUnavailable     = "AUDIO_RUNTIME_UNAVAILABLE"
	ErrorCodeRuntimeFFmpegNotFound  = "AUDIO_RUNTIME_FFMPEG_NOT_FOUND"
	ErrorCodeRuntimeFFprobeNotFound = "AUDIO_RUNTIME_FFPROBE_NOT_FOUND"
	ErrorCodeExecutionFailed        = "AUDIO_EXECUTION_FAILED"
	ErrorCodeInputOpenFailed        = "AUDIO_INPUT_OPEN_FAILED"
	ErrorCodeOutputWriteFailed      = "AUDIO_OUTPUT_WRITE_FAILED"
	ErrorCodeLoudnormFailed         = "AUDIO_LOUDNORM_FAILED"
	ErrorCodeCancelled              = "AUDIO_CANCELLED"

	// Chapter splitting. Every mode that cannot produce a boundary is a typed
	// failure instead of an empty success, so the UI can explain what to change.
	ErrorCodeChapterModeInvalid         = "AUDIO_CHAPTERS_MODE_INVALID"
	ErrorCodeChapterOptionInvalid       = "AUDIO_CHAPTERS_OPTION_INVALID"
	ErrorCodeChapterNoneFound           = "AUDIO_CHAPTERS_NONE_FOUND"
	ErrorCodeChapterNoMetadata          = "AUDIO_CHAPTERS_NO_METADATA"
	ErrorCodeChapterDurationUnavailable = "AUDIO_CHAPTERS_DURATION_UNAVAILABLE"
	ErrorCodeChapterDurationLimit       = "AUDIO_CHAPTERS_DURATION_LIMIT"
	ErrorCodeChapterCountLimit          = "AUDIO_CHAPTERS_COUNT_LIMIT"
	ErrorCodeChapterDetectionLimit      = "AUDIO_CHAPTERS_DETECTION_LIMIT"
	ErrorCodeChapterNamingInvalid       = "AUDIO_CHAPTERS_NAMING_INVALID"
	ErrorCodeChapterPlanMismatch        = "AUDIO_CHAPTERS_PLAN_MISMATCH"
	ErrorCodeChapterVerifyFailed        = "AUDIO_CHAPTERS_VERIFY_FAILED"

	// Tag reading and editing. A container outside the supported set is a typed
	// unsupported error; a write that does not round-trip is a typed failure.
	ErrorCodeTagsUnsupportedContainer = "AUDIO_TAGS_UNSUPPORTED_CONTAINER"
	ErrorCodeTagsInputLimit           = "AUDIO_TAGS_INPUT_LIMIT"
	ErrorCodeTagsValueTooLong         = "AUDIO_TAGS_VALUE_TOO_LONG"
	ErrorCodeTagsFieldInvalid         = "AUDIO_TAGS_FIELD_INVALID"
	ErrorCodeTagsFieldsRequired       = "AUDIO_TAGS_FIELDS_REQUIRED"
	ErrorCodeTagsImportMissing        = "AUDIO_TAGS_IMPORT_MISSING"
	ErrorCodeTagsOptionInvalid        = "AUDIO_TAGS_OPTION_INVALID"
	ErrorCodeTagsReadFailed           = "AUDIO_TAGS_READ_FAILED"
	ErrorCodeTagsVerifyFailed         = "AUDIO_TAGS_VERIFY_FAILED"

	// Noise and voice cleanup. Every failure category has its own stable code
	// so the UI can distinguish bad options, missing filters and bad output.
	ErrorCodeCleanupOptionInvalid       = "AUDIO_CLEANUP_OPTION_INVALID"
	ErrorCodeCleanupStrengthInvalid     = "AUDIO_CLEANUP_STRENGTH_INVALID"
	ErrorCodeCleanupInputUnsupported    = "AUDIO_CLEANUP_INPUT_UNSUPPORTED"
	ErrorCodeCleanupEncoderUnavailable  = "AUDIO_CLEANUP_ENCODER_UNAVAILABLE"
	ErrorCodeCleanupFilterUnavailable   = "AUDIO_CLEANUP_FILTER_UNAVAILABLE"
	ErrorCodeCleanupDurationUnavailable = "AUDIO_CLEANUP_DURATION_UNAVAILABLE"
	ErrorCodeCleanupDurationLimit       = "AUDIO_CLEANUP_DURATION_LIMIT"
	ErrorCodeCleanupFailed              = "AUDIO_CLEANUP_FAILED"
	ErrorCodeCleanupVerifyFailed        = "AUDIO_CLEANUP_VERIFY_FAILED"
	ErrorCodeCleanupCancelled           = "AUDIO_CLEANUP_CANCELLED"
	ErrorCodeCleanupOutputWriteFailed   = "AUDIO_CLEANUP_OUTPUT_WRITE_FAILED"
	ErrorCodeCleanupInputOpenFailed     = "AUDIO_CLEANUP_INPUT_OPEN_FAILED"

	// Silence trimming. Cap, all-silence and verification failures are typed
	// instead of producing an empty or truncated file.
	ErrorCodeTrimSilenceOptionInvalid       = "AUDIO_TRIM_SILENCE_OPTION_INVALID"
	ErrorCodeTrimSilenceInputUnsupported    = "AUDIO_TRIM_SILENCE_INPUT_UNSUPPORTED"
	ErrorCodeTrimSilenceEncoderUnavailable  = "AUDIO_TRIM_SILENCE_ENCODER_UNAVAILABLE"
	ErrorCodeTrimSilenceFilterUnavailable   = "AUDIO_TRIM_SILENCE_FILTER_UNAVAILABLE"
	ErrorCodeTrimSilenceDurationUnavailable = "AUDIO_TRIM_SILENCE_DURATION_UNAVAILABLE"
	ErrorCodeTrimSilenceDurationLimit       = "AUDIO_TRIM_SILENCE_DURATION_LIMIT"
	ErrorCodeTrimSilenceLimit               = "AUDIO_TRIM_SILENCE_LIMIT"
	ErrorCodeTrimSilenceNoSpeech            = "AUDIO_TRIM_SILENCE_NO_SPEECH"
	ErrorCodeTrimSilenceFailed              = "AUDIO_TRIM_SILENCE_FAILED"
	ErrorCodeTrimSilenceVerifyFailed        = "AUDIO_TRIM_SILENCE_VERIFY_FAILED"
	ErrorCodeTrimSilenceCancelled           = "AUDIO_TRIM_SILENCE_CANCELLED"
	ErrorCodeTrimSilenceOutputWriteFailed   = "AUDIO_TRIM_SILENCE_OUTPUT_WRITE_FAILED"
	ErrorCodeTrimSilenceInputOpenFailed     = "AUDIO_TRIM_SILENCE_INPUT_OPEN_FAILED"

	// Multi-input audio merge. Input count, durations and verification all have
	// explicit codes so a bad merge never publishes a wrong-length file.
	ErrorCodeMergeOptionInvalid       = "AUDIO_MERGE_OPTION_INVALID"
	ErrorCodeMergeInputRequired       = "AUDIO_MERGE_INPUT_REQUIRED"
	ErrorCodeMergeInputLimit          = "AUDIO_MERGE_INPUT_LIMIT"
	ErrorCodeMergeInputUnsupported    = "AUDIO_MERGE_INPUT_UNSUPPORTED"
	ErrorCodeMergeEncoderUnavailable  = "AUDIO_MERGE_ENCODER_UNAVAILABLE"
	ErrorCodeMergeFilterUnavailable   = "AUDIO_MERGE_FILTER_UNAVAILABLE"
	ErrorCodeMergeDurationUnavailable = "AUDIO_MERGE_DURATION_UNAVAILABLE"
	ErrorCodeMergeDurationLimit       = "AUDIO_MERGE_DURATION_LIMIT"
	ErrorCodeMergeFailed              = "AUDIO_MERGE_FAILED"
	ErrorCodeMergeVerifyFailed        = "AUDIO_MERGE_VERIFY_FAILED"
	ErrorCodeMergeCancelled           = "AUDIO_MERGE_CANCELLED"
	ErrorCodeMergeOutputWriteFailed   = "AUDIO_MERGE_OUTPUT_WRITE_FAILED"
	ErrorCodeMergeInputOpenFailed     = "AUDIO_MERGE_INPUT_OPEN_FAILED"
)

// AudioError is a typed failure from the audio engine. Code is a stable detail
// code callers can classify; Cause keeps the wrapped process error for logs.
type AudioError struct {
	Code    string
	Message string
	Cause   error
}

func (e *AudioError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause == nil {
		return e.Message
	}

	return fmt.Sprintf("%s: %v", e.Message, e.Cause)
}

func (e *AudioError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}
