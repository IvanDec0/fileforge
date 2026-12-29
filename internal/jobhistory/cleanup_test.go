package jobhistory

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
)

func cleanupFileItem(t *testing.T, path string) CleanupTrashItem {
	t.Helper()

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}

	return CleanupTrashItem{
		Path:       path,
		Kind:       models.CleanupKindFile,
		SizeBytes:  info.Size(),
		ModifiedAt: info.ModTime().UnixMilli(),
		Mode:       uint32(info.Mode().Perm()),
	}
}

func cleanupDirItem(t *testing.T, path string) CleanupTrashItem {
	t.Helper()

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}

	return CleanupTrashItem{
		Path:       path,
		Kind:       models.CleanupKindDirectory,
		ModifiedAt: info.ModTime().UnixMilli(),
		Mode:       uint32(info.Mode().Perm()),
	}
}

func TestMoveCleanupToTrashRestoresFilesAndEmptyFolders(t *testing.T) {
	store, dir := newTestStore(t)
	filePath := filepath.Join(dir, "library", "copy.bin")
	writeTestFile(t, filePath, "cleanup bytes")
	modified := time.UnixMilli(1700000012345)
	if err := os.Chtimes(filePath, modified, modified); err != nil {
		t.Fatalf("set mtime: %v", err)
	}
	if err := os.Chmod(filePath, 0o640); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	emptyDir := filepath.Join(dir, "library", "empty-folder")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("mkdir empty folder: %v", err)
	}
	if err := os.Chmod(emptyDir, 0o750); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}

	items := []CleanupTrashItem{
		cleanupFileItem(t, filePath),
		cleanupDirItem(t, emptyDir),
	}
	outcomes, err := store.MoveCleanupToTrash("cleanup_1", CleanupToolID, items)
	if err != nil {
		t.Fatalf("move cleanup to trash: %v", err)
	}
	if len(outcomes) != 2 {
		t.Fatalf("outcomes = %+v, want 2", outcomes)
	}
	for _, outcome := range outcomes {
		if !outcome.Moved || outcome.Skipped {
			t.Fatalf("outcome = %+v, want moved", outcome)
		}
	}
	if _, err := os.Lstat(filePath); !os.IsNotExist(err) {
		t.Fatalf("file must be moved out of its original path, got %v", err)
	}
	if _, err := os.Lstat(emptyDir); !os.IsNotExist(err) {
		t.Fatalf("empty folder must be removed, got %v", err)
	}

	entry, found := store.Get("cleanup_1")
	if !found {
		t.Fatal("cleanup history entry was not recorded")
	}
	if entry.ToolID != CleanupToolID || !entry.Undone || len(entry.Outputs) != 2 {
		t.Fatalf("entry = %+v, want undone cleanup entry with two outputs", entry)
	}
	var fileOutput, dirOutput models.JobOutputRecord
	for _, output := range entry.Outputs {
		switch output.Kind {
		case models.CleanupKindFile:
			fileOutput = output
		case models.CleanupKindDirectory:
			dirOutput = output
		default:
			t.Fatalf("unexpected output kind: %+v", output)
		}
	}
	if fileOutput.TrashedPath == "" || !fileOutput.Undone || fileOutput.SizeBytes != int64(len("cleanup bytes")) {
		t.Fatalf("file output = %+v, want trashed and fingerprint preserved", fileOutput)
	}
	if dirOutput.TrashedPath != "" || !dirOutput.Undone || dirOutput.Mode != 0o750 {
		t.Fatalf("directory output = %+v, want removed with mode recorded", dirOutput)
	}
	if got := readTestFile(t, fileOutput.TrashedPath); got != "cleanup bytes" {
		t.Fatalf("trashed bytes = %q", got)
	}

	restore := store.Restore("cleanup_1")
	if !restore.Success || len(restore.Moved) != 2 || len(restore.Skipped) != 0 {
		t.Fatalf("restore = %+v, want both items restored", restore)
	}
	if got := readTestFile(t, filePath); got != "cleanup bytes" {
		t.Fatalf("restored bytes = %q", got)
	}
	info, err := os.Stat(filePath)
	if err != nil {
		t.Fatalf("stat restored file: %v", err)
	}
	if info.ModTime().UnixMilli() != modified.UnixMilli() {
		t.Fatalf("restored mtime = %d, want %d", info.ModTime().UnixMilli(), modified.UnixMilli())
	}
	if info.Mode().Perm() != 0o640 {
		t.Fatalf("restored permissions = %v, want 0640", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(emptyDir)
	if err != nil {
		t.Fatalf("stat recreated folder: %v", err)
	}
	if !dirInfo.IsDir() || dirInfo.Mode().Perm() != 0o750 {
		t.Fatalf("recreated folder info = %v, want directory mode 0750", dirInfo.Mode())
	}

	entry, _ = store.Get("cleanup_1")
	if entry.Undone {
		t.Fatal("entry must not be undone after restore")
	}
	for _, output := range entry.Outputs {
		if output.Undone || output.TrashedPath != "" {
			t.Fatalf("restored output = %+v, want cleared state", output)
		}
	}

	// Undo after restore moves the file back to trash and removes the empty
	// folder again.
	undo := store.Undo("cleanup_1")
	if !undo.Success || len(undo.Moved) != 2 || len(undo.Skipped) != 0 {
		t.Fatalf("undo after restore = %+v, want both items undone", undo)
	}
	if _, err := os.Lstat(filePath); !os.IsNotExist(err) {
		t.Fatalf("file must be back in trash, got %v", err)
	}
	if _, err := os.Lstat(emptyDir); !os.IsNotExist(err) {
		t.Fatalf("empty folder must be removed again, got %v", err)
	}
}

func TestMoveCleanupToTrashRestoresSymlinkWithoutTouchingTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	store, dir := newTestStore(t)
	target := filepath.Join(dir, "target.txt")
	writeTestFile(t, target, "target bytes")
	link := filepath.Join(dir, "broken-link")
	if err := os.Symlink(filepath.Join(dir, "missing-target"), link); err != nil {
		t.Skipf("create symlink: %v", err)
	}
	linkTarget, err := os.Readlink(link)
	if err != nil {
		t.Fatalf("readlink: %v", err)
	}

	item := CleanupTrashItem{
		Path:       link,
		Kind:       models.CleanupKindSymlink,
		LinkTarget: linkTarget,
	}
	outcomes, err := store.MoveCleanupToTrash("cleanup_link", CleanupToolID, []CleanupTrashItem{item})
	if err != nil {
		t.Fatalf("move symlink: %v", err)
	}
	if len(outcomes) != 1 || !outcomes[0].Moved {
		t.Fatalf("outcomes = %+v, want moved", outcomes)
	}
	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Fatalf("symlink must be moved, got %v", err)
	}
	if got := readTestFile(t, target); got != "target bytes" {
		t.Fatalf("target must be untouched, got %q", got)
	}
	entry, _ := store.Get("cleanup_link")
	if len(entry.Outputs) != 1 || entry.Outputs[0].Kind != models.CleanupKindSymlink || entry.Outputs[0].LinkTarget != linkTarget {
		t.Fatalf("symlink output = %+v", entry.Outputs)
	}

	restore := store.Restore("cleanup_link")
	if !restore.Success || len(restore.Moved) != 1 || len(restore.Skipped) != 0 {
		t.Fatalf("restore = %+v, want symlink restored", restore)
	}
	recreatedTarget, err := os.Readlink(link)
	if err != nil || recreatedTarget != linkTarget {
		t.Fatalf("recreated symlink target = %q (err %v), want %q", recreatedTarget, err, linkTarget)
	}
	if got := readTestFile(t, target); got != "target bytes" {
		t.Fatalf("target must still be untouched, got %q", got)
	}
}

func TestMoveCleanupToTrashSkipsChangedMissingAndNonEmpty(t *testing.T) {
	store, dir := newTestStore(t)
	changed := filepath.Join(dir, "changed.bin")
	writeTestFile(t, changed, "before")
	changedItem := cleanupFileItem(t, changed)
	writeTestFile(t, changed, "after with different size")
	changedTime := time.UnixMilli(changedItem.ModifiedAt + 5000)
	if err := os.Chtimes(changed, changedTime, changedTime); err != nil {
		t.Fatalf("set mtime: %v", err)
	}
	missing := filepath.Join(dir, "missing.bin")
	nonEmptyDir := filepath.Join(dir, "not-empty")
	writeTestFile(t, filepath.Join(nonEmptyDir, "inside.txt"), "data")

	items := []CleanupTrashItem{
		changedItem,
		{Path: missing, Kind: models.CleanupKindFile},
		cleanupDirItem(t, nonEmptyDir),
		{Path: filepath.Join(dir, "unknown-kind"), Kind: "socket"},
	}
	outcomes, err := store.MoveCleanupToTrash("cleanup_skip", CleanupToolID, items)
	if err != nil {
		t.Fatalf("move cleanup: %v", err)
	}
	if len(outcomes) != len(items) {
		t.Fatalf("outcomes = %+v, want %d", outcomes, len(items))
	}
	for _, outcome := range outcomes {
		if outcome.Moved || !outcome.Skipped || outcome.Reason == "" {
			t.Fatalf("outcome = %+v, want skipped with a reason", outcome)
		}
	}
	if outcomes[0].Reason != "file changed since the scan" {
		t.Fatalf("changed reason = %q", outcomes[0].Reason)
	}
	if outcomes[1].Reason != "file is missing" {
		t.Fatalf("missing reason = %q", outcomes[1].Reason)
	}
	if outcomes[2].Reason != "folder is not empty" {
		t.Fatalf("non-empty reason = %q", outcomes[2].Reason)
	}
	if got := readTestFile(t, changed); got != "after with different size" {
		t.Fatalf("changed file must be untouched, got %q", got)
	}
	if got := readTestFile(t, filepath.Join(nonEmptyDir, "inside.txt")); got != "data" {
		t.Fatalf("non-empty folder must be untouched, got %q", got)
	}
	if entries := store.List(); len(entries) != 0 {
		t.Fatalf("no entry must be recorded when nothing moved: %+v", entries)
	}
}

func TestMoveCleanupToTrashSkipsChangedSymlinkTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	store, dir := newTestStore(t)
	link := filepath.Join(dir, "link")
	if err := os.Symlink("target-a", link); err != nil {
		t.Skipf("create symlink: %v", err)
	}

	outcomes, err := store.MoveCleanupToTrash("cleanup_link_changed", CleanupToolID, []CleanupTrashItem{{
		Path:       link,
		Kind:       models.CleanupKindSymlink,
		LinkTarget: "target-b",
	}})
	if err != nil {
		t.Fatalf("move cleanup: %v", err)
	}
	if len(outcomes) != 1 || !outcomes[0].Skipped || outcomes[0].Reason != "symlink target changed since the scan" {
		t.Fatalf("outcomes = %+v, want target-changed skip", outcomes)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Fatalf("symlink must remain: %v", err)
	}
}

func TestMoveCleanupToTrashFingerprintCoversEmptyFiles(t *testing.T) {
	store, dir := newTestStore(t)
	empty := filepath.Join(dir, "empty.log")
	writeTestFile(t, empty, "")
	item := cleanupFileItem(t, empty)
	modified := time.UnixMilli(item.ModifiedAt + 2000)
	if err := os.Chtimes(empty, modified, modified); err != nil {
		t.Fatalf("touch empty file: %v", err)
	}

	outcomes, err := store.MoveCleanupToTrash("cleanup_empty", CleanupToolID, []CleanupTrashItem{item})
	if err != nil {
		t.Fatalf("move cleanup: %v", err)
	}
	if len(outcomes) != 1 || !outcomes[0].Skipped || outcomes[0].Reason != "file changed since the scan" {
		t.Fatalf("outcomes = %+v, want modified empty file skipped", outcomes)
	}
	if _, err := os.Lstat(empty); err != nil {
		t.Fatalf("empty file must remain: %v", err)
	}
}

func TestMoveCleanupToTrashDoesNotOverwriteTrashCollision(t *testing.T) {
	store, dir := newTestStore(t)
	path := filepath.Join(dir, "keep", "report.pdf")
	writeTestFile(t, path, "new cleanup content")

	collision := filepath.Join(store.trashRoot, "cleanup_collision", "0-report.pdf")
	writeTestFile(t, collision, "existing trash content")

	outcomes, err := store.MoveCleanupToTrash("cleanup_collision", CleanupToolID, []CleanupTrashItem{cleanupFileItem(t, path)})
	if err != nil {
		t.Fatalf("move cleanup: %v", err)
	}
	if len(outcomes) != 1 || !outcomes[0].Moved {
		t.Fatalf("outcomes = %+v, want moved", outcomes)
	}
	if outcomes[0].TrashedPath == collision {
		t.Fatalf("trash path reused an occupied path: %s", collision)
	}
	if got := readTestFile(t, collision); got != "existing trash content" {
		t.Fatalf("existing trash file was overwritten: %q", got)
	}
	if got := readTestFile(t, outcomes[0].TrashedPath); got != "new cleanup content" {
		t.Fatalf("moved file content = %q", got)
	}
}

func TestMoveCleanupToTrashCrossDeviceFallbackPreservesMetadata(t *testing.T) {
	store, dir := newTestStore(t)
	crossDevice := func(oldPath, newPath string) error {
		return &os.LinkError{Op: "rename", Old: oldPath, New: newPath, Err: syscall.EXDEV}
	}
	store.rename = crossDevice

	path := filepath.Join(dir, "media", "clip.bin")
	writeTestFile(t, path, "payload-bytes")
	modified := time.UnixMilli(1700000099999)
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatalf("set mtime: %v", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("chmod: %v", err)
	}

	outcomes, err := store.MoveCleanupToTrash("cleanup_cross", CleanupToolID, []CleanupTrashItem{cleanupFileItem(t, path)})
	if err != nil {
		t.Fatalf("move cleanup: %v", err)
	}
	if len(outcomes) != 1 || !outcomes[0].Moved {
		t.Fatalf("outcomes = %+v, want moved", outcomes)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("source must be removed after copy fallback, got %v", err)
	}
	trashed := outcomes[0].TrashedPath
	info, err := os.Stat(trashed)
	if err != nil {
		t.Fatalf("stat trashed file: %v", err)
	}
	if info.ModTime().UnixMilli() != modified.UnixMilli() || info.Mode().Perm() != 0o600 {
		t.Fatalf("trashed metadata = mode %v mtime %d, want 0600 / %d", info.Mode().Perm(), info.ModTime().UnixMilli(), modified.UnixMilli())
	}

	restore := store.Restore("cleanup_cross")
	if !restore.Success || len(restore.Moved) != 1 || len(restore.Skipped) != 0 {
		t.Fatalf("restore = %+v, want restored through copy fallback", restore)
	}
	if got := readTestFile(t, path); got != "payload-bytes" {
		t.Fatalf("restored content = %q", got)
	}
	restoredInfo, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat restored file: %v", err)
	}
	if restoredInfo.ModTime().UnixMilli() != modified.UnixMilli() || restoredInfo.Mode().Perm() != 0o600 {
		t.Fatalf("restored metadata = mode %v mtime %d, want 0600 / %d", restoredInfo.Mode().Perm(), restoredInfo.ModTime().UnixMilli(), modified.UnixMilli())
	}
}

func TestRestoreSkipsModifiedTrashedFile(t *testing.T) {
	store, dir := newTestStore(t)
	path := filepath.Join(dir, "file.bin")
	writeTestFile(t, path, "original")
	outcomes, err := store.MoveCleanupToTrash("cleanup_modified_trash", CleanupToolID, []CleanupTrashItem{cleanupFileItem(t, path)})
	if err != nil || len(outcomes) != 1 || !outcomes[0].Moved {
		t.Fatalf("move cleanup: outcomes=%+v err=%v", outcomes, err)
	}
	trashed := outcomes[0].TrashedPath
	writeTestFile(t, trashed, "tampered with")
	future := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(trashed, future, future); err != nil {
		t.Fatalf("touch trashed file: %v", err)
	}

	restore := store.Restore("cleanup_modified_trash")
	if restore.Success {
		t.Fatalf("restore must refuse a modified trashed file, got %+v", restore)
	}
	if len(restore.Skipped) != 1 || restore.Skipped[0].Reason != "trashed file was modified" {
		t.Fatalf("skipped = %+v, want trashed-file-modified", restore.Skipped)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("modified trashed file must not be restored, got %v", err)
	}
	if got := readTestFile(t, trashed); got != "tampered with" {
		t.Fatalf("trashed file must stay untouched, got %q", got)
	}
}

func TestEmptyTrashRemovesCleanupFilesAndKeepsEntry(t *testing.T) {
	store, dir := newTestStore(t)
	path := filepath.Join(dir, "file.bin")
	writeTestFile(t, path, "content")
	outcomes, err := store.MoveCleanupToTrash("cleanup_empty_trash", CleanupToolID, []CleanupTrashItem{cleanupFileItem(t, path)})
	if err != nil || len(outcomes) != 1 || !outcomes[0].Moved {
		t.Fatalf("move cleanup: outcomes=%+v err=%v", outcomes, err)
	}
	trashed := outcomes[0].TrashedPath

	if err := store.EmptyTrash(); err != nil {
		t.Fatalf("empty trash: %v", err)
	}
	if _, err := os.Lstat(trashed); !os.IsNotExist(err) {
		t.Fatalf("trashed file must be gone after EmptyTrash, got %v", err)
	}
	entry, found := store.Get("cleanup_empty_trash")
	if !found || !entry.TrashEmptied {
		t.Fatalf("entry = %+v, want TrashEmptied", entry)
	}
	for _, output := range entry.Outputs {
		if output.TrashedPath != "" || !output.Undone {
			t.Fatalf("output = %+v, want cleared trash path and undone", output)
		}
	}
	restore := store.Restore("cleanup_empty_trash")
	if restore.Success {
		t.Fatalf("restore after emptying trash must fail, got %+v", restore)
	}
}
