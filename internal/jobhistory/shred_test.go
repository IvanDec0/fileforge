package jobhistory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func TestShredTrashOverwritesFilesRemovesLinksAndClearsHistory(t *testing.T) {
	store, dir := newTestStore(t)
	output := filepath.Join(dir, "out", "secret.pdf")
	writeTestFile(t, output, "top secret bytes")

	store.RecordJob(terminalJob("job_1", "tool.pdf.merge", models.JobStatusSuccess, output))
	if result := store.Undo("job_1"); !result.Success {
		t.Fatalf("undo failed: %+v", result)
	}
	trashRoot := filepath.Join(dir, "fileforge", "trash")
	trashed := store.List()[0].Outputs[0].TrashedPath
	if _, err := os.Lstat(trashed); err != nil {
		t.Fatalf("expected trashed file: %v", err)
	}

	target := filepath.Join(dir, "outside.txt")
	writeTestFile(t, target, "outside target")
	link := filepath.Join(trashRoot, "stray-link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	nested := filepath.Join(trashRoot, "stray-dir", "nested")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats, err := store.ShredTrash()
	if err != nil {
		t.Fatalf("ShredTrash: %v", err)
	}
	if stats.Files != 1 {
		t.Fatalf("files shredded = %d, want 1", stats.Files)
	}
	if stats.BytesOverwritten != int64(len("top secret bytes")) {
		t.Fatalf("bytes overwritten = %d, want %d", stats.BytesOverwritten, len("top secret bytes"))
	}
	if stats.Symlinks != 1 {
		t.Fatalf("symlinks removed = %d, want 1", stats.Symlinks)
	}
	if stats.Directories < 2 {
		t.Fatalf("directories removed = %d, want at least 2", stats.Directories)
	}
	if stats.Failed != 0 {
		t.Fatalf("failed = %d, want 0", stats.Failed)
	}
	if _, err := os.Lstat(trashRoot); !os.IsNotExist(err) {
		t.Fatalf("trash root must be removed after shred, got %v", err)
	}
	content, err := os.ReadFile(target)
	if err != nil || string(content) != "outside target" {
		t.Fatalf("symlink target must be untouched: %q err=%v", content, err)
	}

	entry := store.List()[0]
	if !entry.Undone || !entry.TrashEmptied {
		t.Fatalf("entry must be undone and marked trashEmptied, got %+v", entry)
	}
	for _, record := range entry.Outputs {
		if record.TrashedPath != "" || !record.Undone {
			t.Fatalf("trash references must be cleared, got %+v", record)
		}
	}
	restore := store.Restore("job_1")
	if restore.Success || !strings.Contains(restore.Message, "emptied") {
		t.Fatalf("restore after shred must report emptied trash, got %+v", restore)
	}

	again, err := store.ShredTrash()
	if err != nil {
		t.Fatalf("second ShredTrash: %v", err)
	}
	if again.Files != 0 || again.BytesOverwritten != 0 || again.Failed != 0 {
		t.Fatalf("second shred stats = %+v, want zero", again)
	}
}

func TestShredTrashWithoutFilesIsIdempotent(t *testing.T) {
	store, dir := newTestStore(t)
	trashRoot := filepath.Join(dir, "fileforge", "trash")
	if err := os.MkdirAll(filepath.Join(trashRoot, "empty-job"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	stats, err := store.ShredTrash()
	if err != nil {
		t.Fatalf("ShredTrash: %v", err)
	}
	if stats.Files != 0 || stats.BytesOverwritten != 0 || stats.Failed != 0 {
		t.Fatalf("stats = %+v, want zero", stats)
	}
	if _, err := os.Lstat(trashRoot); !os.IsNotExist(err) {
		t.Fatalf("empty trash root must be removed, got %v", err)
	}
}
