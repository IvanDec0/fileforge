package fsx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ShredChunkSize is the block size used when overwriting a file in place.
// One mebibyte keeps memory use bounded while avoiding tiny writes.
const ShredChunkSize = 1 << 20

// Typed refusal errors for ShredRegularFile. Callers map them to their own
// stable detail codes and messages.
var (
	ErrShredSymlink    = errors.New("fsx: refusing to shred a symbolic link")
	ErrShredDirectory  = errors.New("fsx: refusing to shred a directory")
	ErrShredNotRegular = errors.New("fsx: refusing to shred a non-regular file")
)

// ShredRegularFile overwrites a regular file in place with cryptographically
// random bytes, fsyncs each pass, truncates it to zero, then renames it to a
// random name in the same directory and removes it. It refuses symbolic links
// and directories and never follows a link swapped in after the initial check.
//
// Cancellation is checked between chunks. A cancelled pass stops immediately
// and returns the bytes already overwritten with ctx.Err() wrapped; the file is
// left in place, partially overwritten, and is never truncated or removed.
//
// The function returns the total number of bytes written across all passes.
func ShredRegularFile(ctx context.Context, path string, passes int) (int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if passes < 1 {
		return 0, fmt.Errorf("fsx: shred passes must be at least 1")
	}

	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0, ErrShredSymlink
	}
	if info.IsDir() {
		return 0, ErrShredDirectory
	}
	if !info.Mode().IsRegular() {
		return 0, ErrShredNotRegular
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return 0, err
	}
	opened, statErr := file.Stat()
	if statErr != nil {
		_ = file.Close()
		return 0, statErr
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		_ = file.Close()
		return 0, ErrShredNotRegular
	}

	size := info.Size()
	chunk := make([]byte, ShredChunkSize)
	written := int64(0)
	closeWithError := func(shredErr error) (int64, error) {
		_ = file.Close()
		return written, shredErr
	}

	for pass := 0; pass < passes; pass++ {
		if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
			return closeWithError(seekErr)
		}
		remaining := size
		for remaining > 0 {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return closeWithError(ctxErr)
			}
			blockSize := int64(len(chunk))
			if remaining < blockSize {
				blockSize = remaining
			}
			if _, randErr := rand.Read(chunk[:blockSize]); randErr != nil {
				return closeWithError(randErr)
			}
			count, writeErr := file.Write(chunk[:blockSize])
			written += int64(count)
			if writeErr != nil {
				return closeWithError(writeErr)
			}
			remaining -= int64(count)
		}
		if syncErr := file.Sync(); syncErr != nil {
			return closeWithError(syncErr)
		}
	}

	if truncateErr := file.Truncate(0); truncateErr != nil {
		return closeWithError(truncateErr)
	}
	if _, seekErr := file.Seek(0, io.SeekStart); seekErr != nil {
		return closeWithError(seekErr)
	}
	if syncErr := file.Sync(); syncErr != nil {
		return closeWithError(syncErr)
	}
	if closeErr := file.Close(); closeErr != nil {
		return written, closeErr
	}

	dir := filepath.Dir(path)
	for attempt := 0; attempt < 16; attempt++ {
		var random [16]byte
		if _, randErr := rand.Read(random[:]); randErr != nil {
			return written, randErr
		}
		target := filepath.Join(dir, ".fileforge-shred-"+hex.EncodeToString(random[:])+".tmp")
		if _, statErr := os.Lstat(target); statErr == nil {
			continue
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return written, statErr
		}
		if renameErr := os.Rename(path, target); renameErr != nil {
			if _, statErr := os.Lstat(target); statErr == nil {
				continue
			}
			return written, renameErr
		}
		if removeErr := os.Remove(target); removeErr != nil {
			return written, removeErr
		}
		return written, nil
	}

	return written, errors.New("fsx: could not allocate a random shred name")
}
