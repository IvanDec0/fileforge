package image

import (
	"errors"
	"os"
	"path/filepath"
)

// rembgRenameFile and rembgRemoveFile are package seams so tests can simulate
// publication and rollback failures. Production always uses the os functions.
var (
	rembgRenameFile = os.Rename
	rembgRemoveFile = os.Remove
)

// publishFailure classifies a failed atomic output publication. sourceRead
// marks a failure to read the generated workspace file, exists marks an
// already-present destination, and cause carries any other underlying error.
type publishFailure struct {
	sourceRead bool
	exists     bool
	cause      error
}

func (f *publishFailure) Error() string {
	if f == nil {
		return ""
	}
	if f.cause != nil {
		return f.cause.Error()
	}
	if f.exists {
		return "destination already exists"
	}

	return "could not publish output"
}

func (f *publishFailure) Unwrap() error {
	if f == nil {
		return nil
	}

	return f.cause
}

// publishOutput writes the generated workspace file next to its destination,
// refuses an existing file and renames atomically. tempPattern is passed to
// os.CreateTemp in the destination directory so each tool keeps its own
// temporary-file prefix.
func publishOutput(sourcePath, destinationPath, tempPattern string) *publishFailure {
	payload, readErr := os.ReadFile(sourcePath)
	if readErr != nil {
		return &publishFailure{sourceRead: true, cause: readErr}
	}

	tempFile, tempErr := os.CreateTemp(filepath.Dir(destinationPath), tempPattern)
	if tempErr != nil {
		return &publishFailure{cause: tempErr}
	}
	tempPath := tempFile.Name()
	discardTemp := true
	defer func() {
		if discardTemp {
			_ = os.Remove(tempPath)
		}
	}()

	if _, writeErr := tempFile.Write(payload); writeErr != nil {
		_ = tempFile.Close()
		return &publishFailure{cause: writeErr}
	}
	if chmodErr := tempFile.Chmod(0o644); chmodErr != nil {
		_ = tempFile.Close()
		return &publishFailure{cause: chmodErr}
	}
	if closeErr := tempFile.Close(); closeErr != nil {
		return &publishFailure{cause: closeErr}
	}

	// Reserve the destination atomically: O_EXCL fails when a file appeared
	// after preflight, and the later rename replaces this placeholder with the
	// complete payload in one step.
	placeholder, placeholderErr := os.OpenFile(destinationPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if placeholderErr != nil {
		if errors.Is(placeholderErr, os.ErrExist) {
			return &publishFailure{exists: true}
		}

		return &publishFailure{cause: placeholderErr}
	}
	if closeErr := placeholder.Close(); closeErr != nil {
		_ = rembgRemoveFile(destinationPath)

		return &publishFailure{cause: closeErr}
	}

	if renameErr := rembgRenameFile(tempPath, destinationPath); renameErr != nil {
		_ = rembgRemoveFile(destinationPath)

		return &publishFailure{cause: renameErr}
	}
	discardTemp = false

	return nil
}
