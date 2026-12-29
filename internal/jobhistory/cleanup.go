package jobhistory

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

// CleanupToolID is the synthetic history tool id for library cleanup runs. It
// has no registered tool definition; the Trash and history panel maps it to a
// localized label.
const CleanupToolID = "library.cleanup"

// CleanupTrashItem is one validated item a library cleanup wants to process.
// File and symlink items are moved to the app trash; directory items are
// removed only when still empty and recorded so Restore recreates them.
type CleanupTrashItem struct {
	Path       string
	Kind       string
	SizeBytes  int64
	ModifiedAt int64
	Mode       uint32
	LinkTarget string
}

// CleanupTrashOutcome reports the result for one CleanupTrashItem.
type CleanupTrashOutcome struct {
	Path        string
	Kind        string
	TrashedPath string
	FileSize    int64
	Moved       bool
	Skipped     bool
	Reason      string
}

// MoveCleanupToTrash performs one library cleanup and records it as a single
// jobhistory entry. It serializes with Undo, Restore, EmptyTrash and retention
// through opMu, re-checks the fingerprint of every file (and the target of
// every symlink) immediately before moving, never overwrites a trash
// collision, and preserves metadata through the existing cross-device move
// fallback. Empty folders are removed with os.Remove only after confirming they
// are still empty; their mode is recorded so Restore can recreate them.
//
// Per-item problems skip that item and are reported in the outcome; an error
// is returned only when the store is not configured, the job id is missing, or
// the job id is already recorded. Empty input returns no outcomes and no error.
func (s *Store) MoveCleanupToTrash(jobID, toolID string, items []CleanupTrashItem) ([]CleanupTrashOutcome, error) {
	outcomes := make([]CleanupTrashOutcome, 0, len(items))
	if s == nil || !s.configured() {
		return outcomes, errors.New("jobhistory: history path is not configured")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return outcomes, errors.New("jobhistory: cleanup id is required")
	}
	if strings.TrimSpace(toolID) == "" {
		toolID = CleanupToolID
	}
	if len(items) == 0 {
		return outcomes, nil
	}

	s.opMu.Lock()
	defer s.opMu.Unlock()

	s.mu.RLock()
	exists := s.findIndexLocked(jobID) >= 0
	s.mu.RUnlock()
	if exists {
		return outcomes, fmt.Errorf("jobhistory: cleanup %q is already recorded", jobID)
	}

	records := make([]models.JobOutputRecord, 0, len(items))
	seen := make(map[string]struct{}, len(items))
	skip := func(path, kind, reason string) {
		outcomes = append(outcomes, CleanupTrashOutcome{
			Path:    path,
			Kind:    kind,
			Skipped: true,
			Reason:  reason,
		})
	}

	for _, item := range items {
		trimmed := strings.TrimSpace(item.Path)
		if trimmed == "" {
			skip(item.Path, item.Kind, "path is empty")
			continue
		}
		path := filepath.Clean(trimmed)
		key := fsx.HostPathKey(path)
		if _, duplicate := seen[key]; duplicate {
			skip(path, item.Kind, "duplicate selection")
			continue
		}
		seen[key] = struct{}{}

		kind := normalizeCleanupKind(item.Kind)
		switch kind {
		case models.CleanupKindFile:
			info, err := os.Lstat(path)
			if err != nil {
				reason := "file is missing"
				if !errors.Is(err, os.ErrNotExist) {
					reason = fmt.Sprintf("file cannot be accessed: %v", err)
				}
				skip(path, kind, reason)
				continue
			}
			if !info.Mode().IsRegular() {
				skip(path, kind, "path is not a regular file")
				continue
			}
			if item.SizeBytes > 0 || item.ModifiedAt > 0 {
				expected := models.JobOutputRecord{SizeBytes: item.SizeBytes, ModifiedAt: item.ModifiedAt}
				if !matchesFingerprint(info, expected) {
					skip(path, kind, "file changed since the scan")
					continue
				}
			}
			trashPath := s.trashPathFor(jobID, len(records), path)
			if err := os.MkdirAll(filepath.Dir(trashPath), dirPermissions); err != nil {
				skip(path, kind, fmt.Sprintf("could not create trash folder: %v", err))
				continue
			}
			if err := moveFile(path, trashPath, s.rename); err != nil {
				skip(path, kind, fmt.Sprintf("could not move file to trash: %v", err))
				continue
			}
			size := item.SizeBytes
			if size == 0 {
				size = info.Size()
			}
			modified := item.ModifiedAt
			if modified <= 0 {
				modified = info.ModTime().UnixMilli()
			}
			records = append(records, models.JobOutputRecord{
				Path:        path,
				SizeBytes:   size,
				ModifiedAt:  modified,
				TrashedPath: trashPath,
				Undone:      true,
				Kind:        models.CleanupKindFile,
				Mode:        uint32(info.Mode().Perm()),
			})
			outcomes = append(outcomes, CleanupTrashOutcome{
				Path:        path,
				Kind:        kind,
				TrashedPath: trashPath,
				FileSize:    size,
				Moved:       true,
			})
		case models.CleanupKindSymlink:
			info, err := os.Lstat(path)
			if err != nil {
				reason := "symlink is missing"
				if !errors.Is(err, os.ErrNotExist) {
					reason = fmt.Sprintf("symlink cannot be accessed: %v", err)
				}
				skip(path, kind, reason)
				continue
			}
			if info.Mode()&os.ModeSymlink == 0 {
				skip(path, kind, "path is no longer a symbolic link")
				continue
			}
			target, readErr := os.Readlink(path)
			if readErr != nil {
				skip(path, kind, fmt.Sprintf("could not read symlink: %v", readErr))
				continue
			}
			if item.LinkTarget != "" && target != item.LinkTarget {
				skip(path, kind, "symlink target changed since the scan")
				continue
			}
			trashPath := s.trashPathFor(jobID, len(records), path)
			if err := os.MkdirAll(filepath.Dir(trashPath), dirPermissions); err != nil {
				skip(path, kind, fmt.Sprintf("could not create trash folder: %v", err))
				continue
			}
			if err := moveSymlink(path, trashPath, s.rename); err != nil {
				skip(path, kind, fmt.Sprintf("could not move symlink to trash: %v", err))
				continue
			}
			records = append(records, models.JobOutputRecord{
				Path:        path,
				SizeBytes:   0,
				ModifiedAt:  info.ModTime().UnixMilli(),
				TrashedPath: trashPath,
				Undone:      true,
				Kind:        models.CleanupKindSymlink,
				LinkTarget:  target,
				Mode:        uint32(info.Mode().Perm()),
			})
			outcomes = append(outcomes, CleanupTrashOutcome{
				Path:        path,
				Kind:        kind,
				TrashedPath: trashPath,
				Moved:       true,
			})
		case models.CleanupKindDirectory:
			info, err := os.Lstat(path)
			if err != nil {
				reason := "folder is missing"
				if !errors.Is(err, os.ErrNotExist) {
					reason = fmt.Sprintf("folder cannot be accessed: %v", err)
				}
				skip(path, kind, reason)
				continue
			}
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				skip(path, kind, "path is no longer a folder")
				continue
			}
			entries, readErr := os.ReadDir(path)
			if readErr != nil {
				skip(path, kind, fmt.Sprintf("could not inspect folder: %v", readErr))
				continue
			}
			if len(entries) != 0 {
				skip(path, kind, "folder is not empty")
				continue
			}
			if err := os.Remove(path); err != nil {
				skip(path, kind, fmt.Sprintf("could not remove empty folder: %v", err))
				continue
			}
			mode := uint32(info.Mode().Perm())
			if item.Mode != 0 {
				mode = item.Mode
			}
			records = append(records, models.JobOutputRecord{
				Path:       path,
				SizeBytes:  0,
				ModifiedAt: info.ModTime().UnixMilli(),
				Undone:     true,
				Kind:       models.CleanupKindDirectory,
				Mode:       mode,
			})
			outcomes = append(outcomes, CleanupTrashOutcome{
				Path:  path,
				Kind:  kind,
				Moved: true,
			})
		default:
			skip(path, kind, "unsupported item kind")
		}
	}

	if len(records) == 0 {
		return outcomes, nil
	}

	s.insertEntryLocked(models.JobHistoryEntry{
		JobID:     jobID,
		ToolID:    toolID,
		CreatedAt: time.Now().UnixMilli(),
		Undone:    allUndone(records),
		Outputs:   records,
	})
	if err := s.retainTrash(); err != nil {
		log.Printf("jobhistory.retention.failed err=%v", err)
	}

	return outcomes, nil
}

func normalizeCleanupKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "", models.CleanupKindFile:
		return models.CleanupKindFile
	case models.CleanupKindDirectory, "dir", "folder":
		return models.CleanupKindDirectory
	case models.CleanupKindSymlink, "link":
		return models.CleanupKindSymlink
	default:
		return strings.ToLower(strings.TrimSpace(kind))
	}
}

// moveSymlink moves a symbolic link itself to the destination. A rename works
// on the same filesystem; the fallback recreates the link and removes the
// original so the final component is never followed.
func moveSymlink(src, dst string, rename func(oldPath, newPath string) error) error {
	if rename != nil {
		if err := rename(src, dst); err == nil {
			return nil
		}
	}

	target, err := os.Readlink(src)
	if err != nil {
		return err
	}
	if err := os.Symlink(target, dst); err != nil {
		return fmt.Errorf("create symlink %s: %w", dst, err)
	}
	if err := os.Remove(src); err != nil {
		_ = os.Remove(dst)

		return fmt.Errorf("remove source symlink %s: %w", src, err)
	}

	return nil
}
