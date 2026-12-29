package jobhistory

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

// trashShredPasses is the number of random-data passes applied to each regular
// file in the app trash. One pass matches the default of the shred tool.
const trashShredPasses = 1

// ShredTrash overwrites every regular file in the app trash with random bytes,
// syncs it, truncates it and removes it, then removes trashed symlinks and
// directories. On success it clears the trash references exactly like
// EmptyTrash: history entries stay, outputs remain marked undone and the entry
// is marked TrashEmptied so Restore reports the trash was emptied.
//
// If any regular file cannot be overwritten, the failed files stay in place and
// the history is left untouched; the returned error names the failure count.
func (s *Store) ShredTrash() (models.ShredTrashStats, error) {
	stats := models.ShredTrashStats{}
	if !s.configured() {
		return stats, errors.New("jobhistory: history path is not configured")
	}

	s.opMu.Lock()
	defer s.opMu.Unlock()

	root := strings.TrimSpace(s.trashRoot)
	if root != "" {
		if _, err := os.Lstat(root); err == nil {
			var firstErr error
			walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					if errors.Is(err, os.ErrNotExist) {
						return nil
					}
					if firstErr == nil {
						firstErr = err
					}
					stats.Failed++
					return nil
				}
				if path == root {
					return nil
				}
				if entry.IsDir() {
					stats.Directories++
					return nil
				}
				info, infoErr := entry.Info()
				if infoErr != nil {
					if firstErr == nil {
						firstErr = infoErr
					}
					stats.Failed++
					return nil
				}
				if info.Mode()&os.ModeSymlink != 0 {
					if removeErr := os.Remove(path); removeErr != nil {
						stats.Failed++
						if firstErr == nil {
							firstErr = removeErr
						}
						return nil
					}
					stats.Symlinks++
					return nil
				}
				if !info.Mode().IsRegular() {
					if removeErr := os.Remove(path); removeErr != nil {
						stats.Failed++
						if firstErr == nil {
							firstErr = removeErr
						}
					}
					return nil
				}
				written, shredErr := fsx.ShredRegularFile(context.Background(), path, trashShredPasses)
				if shredErr != nil {
					stats.Failed++
					if firstErr == nil {
						firstErr = shredErr
					}
					return nil
				}
				stats.Files++
				stats.BytesOverwritten += written
				return nil
			})
			if walkErr != nil {
				if firstErr == nil {
					firstErr = walkErr
				}
				stats.Failed++
			}
			if stats.Failed > 0 {
				if firstErr == nil {
					firstErr = errors.New("unknown error")
				}
				return stats, fmt.Errorf("jobhistory: shred trash: %d item(s) failed: %w", stats.Failed, firstErr)
			}
			if err := os.RemoveAll(root); err != nil {
				return stats, fmt.Errorf("jobhistory: shred trash: remove root: %w", err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return stats, fmt.Errorf("jobhistory: shred trash: %w", err)
		}
	}

	if err := s.retainTrash(); err != nil {
		log.Printf("jobhistory.retention.failed err=%v", err)
	}

	s.mu.Lock()
	for index := range s.entries {
		entry := &s.entries[index]
		touched := false
		for outputIndex := range entry.Outputs {
			output := &entry.Outputs[outputIndex]
			if output.TrashedPath == "" {
				continue
			}
			output.TrashedPath = ""
			output.Undone = true
			touched = true
		}
		if touched {
			entry.TrashEmptied = true
			entry.Undone = allUndone(entry.Outputs)
		}
	}
	snapshot := s.snapshotEntriesLocked()
	s.mu.Unlock()

	if err := s.saveSnapshot(snapshot); err != nil {
		return stats, fmt.Errorf("jobhistory: persist after shred trash: %w", err)
	}

	return stats, nil
}
