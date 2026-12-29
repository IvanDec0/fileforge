package cleanup

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/testutil"
)

type fakeScans struct {
	snapshots map[string]models.CleanupScanSnapshot
}

func (f *fakeScans) CleanupSnapshot(scanID string) (models.CleanupScanSnapshot, bool) {
	snapshot, ok := f.snapshots[scanID]

	return snapshot, ok
}

func newTestService(t *testing.T) (*Service, *fakeScans, *jobhistory.Store, string) {
	t.Helper()

	root := t.TempDir()
	historyPath := filepath.Join(root, "config", "job_history.json")
	store := jobhistory.NewStore(historyPath)
	scans := &fakeScans{snapshots: map[string]models.CleanupScanSnapshot{}}
	service := NewService(Config{Scans: scans, History: store})

	return service, scans, store, root
}

func touched(t *testing.T, path string, modified int64) {
	t.Helper()

	when := time.UnixMilli(modified)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatalf("set mtime %s: %v", path, err)
	}
}

func scanEntry(t *testing.T, path string) models.CleanupScanEntry {
	t.Helper()

	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}
	entry := models.CleanupScanEntry{
		Path:       path,
		ModifiedAt: info.ModTime().UnixMilli(),
		Mode:       uint32(info.Mode().Perm()),
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		entry.Kind = models.CleanupKindSymlink
		target, readErr := os.Readlink(path)
		if readErr != nil {
			t.Fatalf("readlink %s: %v", path, readErr)
		}
		entry.LinkTarget = target
	case info.IsDir():
		entry.Kind = models.CleanupKindDirectory
	default:
		entry.Kind = models.CleanupKindFile
		entry.SizeBytes = info.Size()
	}

	return entry
}

func TestPlanIsReadOnlyAndReportsPreview(t *testing.T) {
	service, scans, store, root := newTestService(t)
	work := t.TempDir()
	first := filepath.Join(work, "a.txt")
	second := filepath.Join(work, "b.txt")
	testutil.WriteFile(t, first, []byte("short"))
	testutil.WriteFile(t, second, []byte("a much longer file body"))
	touched(t, first, 1_000)
	touched(t, second, 2_000)
	scans.snapshots["scan_1"] = models.CleanupScanSnapshot{
		ScanID:  "scan_1",
		Mode:    models.ScanModeExact,
		Roots:   []string{work},
		Entries: []models.CleanupScanEntry{scanEntry(t, first), scanEntry(t, second)},
		Groups: []models.DuplicateScanGroup{{
			Hash:      "group-1",
			SizeBytes: 5,
			Count:     2,
			Paths:     []string{first, second},
		}},
	}

	trashRoot := filepath.Join(root, "config", "trash")
	plan := service.Plan(models.CleanupRequest{
		ScanID:         "scan_1",
		SelectedPaths:  []string{first, second},
		ReferencePaths: nil,
	})
	if !plan.Success {
		t.Fatalf("plan failed: %s (%s)", plan.Message, plan.Code)
	}
	if plan.Action != models.CleanupActionTrash || plan.TotalItems != 2 {
		t.Fatalf("plan = %+v, want 2 trashable items", plan)
	}
	if plan.TotalBytes != int64(len("short")+len("a much longer file body")) {
		t.Fatalf("total bytes = %d", plan.TotalBytes)
	}
	if len(plan.Items) != 2 || plan.ItemsTruncated {
		t.Fatalf("items = %+v, truncated=%v", plan.Items, plan.ItemsTruncated)
	}
	if !strings.Contains(plan.Message, "app Trash") {
		t.Fatalf("message = %q, want Trash wording", plan.Message)
	}

	// The dry run touched nothing: files and history are untouched and no
	// trash directory exists yet.
	if got := string(mustRead(t, first)); got != "short" {
		t.Fatalf("first file changed: %q", got)
	}
	if got := string(mustRead(t, second)); got != "a much longer file body" {
		t.Fatalf("second file changed: %q", got)
	}
	if entries := store.List(); len(entries) != 0 {
		t.Fatalf("plan must not record history: %+v", entries)
	}
	if _, err := os.Lstat(trashRoot); !os.IsNotExist(err) {
		t.Fatalf("plan must not create the trash folder, got %v", err)
	}
}

func TestPlanKeepPolicies(t *testing.T) {
	service, scans, _, _ := newTestService(t)
	work := t.TempDir()
	shortPath := filepath.Join(work, "b")
	mediumPath := filepath.Join(work, "mid-medium")
	longPath := filepath.Join(work, "old-large")
	testutil.WriteFile(t, shortPath, []byte("12345"))                // newest, smallest, shortest
	testutil.WriteFile(t, mediumPath, []byte("123456789012345"))     // middle
	testutil.WriteFile(t, longPath, []byte(strings.Repeat("x", 30))) // oldest, largest
	touched(t, shortPath, 2_000)
	touched(t, mediumPath, 1_500)
	touched(t, longPath, 1_000)

	entries := []models.CleanupScanEntry{scanEntry(t, shortPath), scanEntry(t, mediumPath), scanEntry(t, longPath)}
	scans.snapshots["scan_policies"] = models.CleanupScanSnapshot{
		ScanID:  "scan_policies",
		Mode:    models.ScanModeExact,
		Roots:   []string{work},
		Entries: entries,
		Groups: []models.DuplicateScanGroup{{
			Hash:  "group-policy",
			Count: 3,
			Paths: []string{shortPath, mediumPath, longPath},
		}},
	}

	cases := []struct {
		policy   string
		wantKept string
	}{
		{models.KeepPolicyOldest, longPath},
		{models.KeepPolicyNewest, shortPath},
		{models.KeepPolicyLargest, longPath},
		{models.KeepPolicySmallest, shortPath},
		{models.KeepPolicyShortestPath, shortPath},
	}
	for _, testCase := range cases {
		t.Run(testCase.policy, func(t *testing.T) {
			plan := service.Plan(models.CleanupRequest{
				ScanID: "scan_policies",
				GroupSelections: []models.CleanupGroupSelection{{
					GroupKey: "group-policy",
					Policy:   testCase.policy,
				}},
			})
			if !plan.Success {
				t.Fatalf("plan failed: %s (%s)", plan.Message, plan.Code)
			}
			selected := map[string]bool{}
			for _, item := range plan.Items {
				selected[item.Path] = true
			}
			if selected[testCase.wantKept] {
				t.Fatalf("kept path %s was selected: %+v", testCase.wantKept, plan.Items)
			}
			if len(selected) != 2 {
				t.Fatalf("selected = %v, want the other two members", selected)
			}
		})
	}

	// A similar group resolves by its representative path too.
	scans.snapshots["scan_similar"] = models.CleanupScanSnapshot{
		ScanID:  "scan_similar",
		Mode:    models.ScanModeSimilarImages,
		Roots:   []string{work},
		Entries: entries[:2],
		SimilarGroups: []models.DuplicateScanSimilarGroup{{
			Hash:           "sim-hash",
			Representative: mediumPath,
			Count:          2,
			Members: []models.DuplicateScanSimilarMember{
				{Path: mediumPath, SizeBytes: 15},
				{Path: shortPath, SizeBytes: 5},
			},
		}},
	}
	plan := service.Plan(models.CleanupRequest{
		ScanID: "scan_similar",
		GroupSelections: []models.CleanupGroupSelection{{
			GroupKey: mediumPath,
			Policy:   models.KeepPolicyLargest,
		}},
	})
	if !plan.Success {
		t.Fatalf("similar plan failed: %s (%s)", plan.Message, plan.Code)
	}
	if len(plan.Items) != 1 || plan.Items[0].Path != shortPath {
		t.Fatalf("similar plan items = %+v, want short moved", plan.Items)
	}
}

func TestPlanSkipsReferenceProtectedModifiedMissingAndNonEmpty(t *testing.T) {
	service, scans, _, _ := newTestService(t)
	work := t.TempDir()
	protectedDir := filepath.Join(work, "keep")
	protectedFile := filepath.Join(protectedDir, "protected.txt")
	testutil.WriteFile(t, protectedFile, []byte("keep me"))

	changed := filepath.Join(work, "changed.txt")
	testutil.WriteFile(t, changed, []byte("original"))
	changedEntry := scanEntry(t, changed)
	testutil.WriteFile(t, changed, []byte("now a different size"))
	touched(t, changed, changedEntry.ModifiedAt+5000)

	missing := filepath.Join(work, "missing.txt")
	missingEntry := models.CleanupScanEntry{Path: missing, Kind: models.CleanupKindFile, SizeBytes: 4, ModifiedAt: 123}
	nonEmpty := filepath.Join(work, "full")
	testutil.WriteFile(t, filepath.Join(nonEmpty, "inside.txt"), []byte("data"))
	emptyDir := filepath.Join(work, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	scans.snapshots["scan_skip"] = models.CleanupScanSnapshot{
		ScanID: "scan_skip",
		Roots:  []string{work},
		Entries: []models.CleanupScanEntry{
			scanEntry(t, protectedFile),
			changedEntry,
			missingEntry,
			scanEntry(t, nonEmpty),
			scanEntry(t, emptyDir),
		},
	}

	plan := service.Plan(models.CleanupRequest{
		ScanID: "scan_skip",
		SelectedPaths: []string{
			protectedFile,
			changed,
			missing,
			nonEmpty,
			emptyDir,
		},
		ReferencePaths: []string{protectedDir},
	})
	if !plan.Success {
		t.Fatalf("plan failed: %s (%s)", plan.Message, plan.Code)
	}
	if plan.TotalItems != 1 || plan.Items[0].Path != emptyDir || plan.Items[0].Kind != models.CleanupKindDirectory {
		t.Fatalf("items = %+v, want only the empty folder", plan.Items)
	}
	codes := map[string]string{}
	for _, warning := range plan.Warnings {
		codes[warning.Path] = warning.Code
	}
	if codes[protectedFile] != models.CleanupSkipProtected {
		t.Fatalf("protected code = %q, warnings=%+v", codes[protectedFile], plan.Warnings)
	}
	if codes[changed] != models.CleanupSkipModified {
		t.Fatalf("changed code = %q", codes[changed])
	}
	if codes[missing] != models.CleanupSkipMissing {
		t.Fatalf("missing code = %q", codes[missing])
	}
	if codes[nonEmpty] != models.CleanupSkipNotEmpty {
		t.Fatalf("non-empty code = %q", codes[nonEmpty])
	}

	// A reference path nested inside a selected folder protects the folder too.
	nestedRef := filepath.Join(emptyDir, "nested", "reference.txt")
	plan = service.Plan(models.CleanupRequest{
		ScanID:         "scan_skip",
		SelectedPaths:  []string{emptyDir},
		ReferencePaths: []string{nestedRef},
	})
	if !plan.Success || plan.TotalItems != 0 {
		t.Fatalf("nested reference plan = %+v, want zero actionable", plan)
	}
	if len(plan.Warnings) != 1 || plan.Warnings[0].Code != models.CleanupSkipProtected {
		t.Fatalf("nested reference warnings = %+v", plan.Warnings)
	}
}

func TestPlanValidationErrors(t *testing.T) {
	service, scans, _, _ := newTestService(t)
	work := t.TempDir()
	file := filepath.Join(work, "a.txt")
	testutil.WriteFile(t, file, []byte("data"))
	scans.snapshots["scan_ok"] = models.CleanupScanSnapshot{
		ScanID:  "scan_ok",
		Roots:   []string{work},
		Entries: []models.CleanupScanEntry{scanEntry(t, file)},
	}

	cases := []struct {
		name     string
		request  models.CleanupRequest
		wantCode string
	}{
		{name: "stale scan", request: models.CleanupRequest{ScanID: "nope", SelectedPaths: []string{file}}, wantCode: models.CleanupCodeStaleScan},
		{name: "blank scan", request: models.CleanupRequest{SelectedPaths: []string{file}}, wantCode: models.CleanupCodeInvalidRequest},
		{name: "nothing selected", request: models.CleanupRequest{ScanID: "scan_ok"}, wantCode: models.CleanupCodeNothingSelected},
		{name: "foreign path", request: models.CleanupRequest{ScanID: "scan_ok", SelectedPaths: []string{filepath.Join(work, "other.txt")}}, wantCode: models.CleanupCodeInvalidSelection},
		{name: "bad action", request: models.CleanupRequest{ScanID: "scan_ok", Action: "delete", SelectedPaths: []string{file}}, wantCode: models.CleanupCodeUnsupportedAction},
		{name: "bad policy", request: models.CleanupRequest{ScanID: "scan_ok", GroupSelections: []models.CleanupGroupSelection{{GroupKey: "missing", Policy: "keepRandom"}}}, wantCode: models.CleanupCodeInvalidSelection},
		{name: "missing group", request: models.CleanupRequest{ScanID: "scan_ok", GroupSelections: []models.CleanupGroupSelection{{GroupKey: "missing", Policy: models.KeepPolicyOldest}}}, wantCode: models.CleanupCodeInvalidSelection},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			plan := service.Plan(testCase.request)
			if plan.Success || plan.Code != testCase.wantCode {
				t.Fatalf("plan = %+v, want failure code %q", plan, testCase.wantCode)
			}
			executed := service.Execute(testCase.request)
			if executed.Success || executed.Code != testCase.wantCode {
				t.Fatalf("execute = %+v, want failure code %q", executed, testCase.wantCode)
			}
		})
	}

	limited := models.CleanupScanSnapshot{ScanID: "scan_big", Roots: []string{work}}
	selected := make([]string, 0, MaxCleanupItems+1)
	for index := 0; index < MaxCleanupItems+1; index++ {
		path := filepath.Join(work, fmt.Sprintf("fake-%05d.txt", index))
		limited.Entries = append(limited.Entries, models.CleanupScanEntry{Path: path, Kind: models.CleanupKindFile})
		selected = append(selected, path)
	}
	scans.snapshots["scan_big"] = limited
	over := service.Plan(models.CleanupRequest{ScanID: "scan_big", SelectedPaths: selected})
	if over.Success || over.Code != models.CleanupCodeLimitExceeded {
		t.Fatalf("over-limit plan = %+v, want limit_exceeded", over)
	}
}

func TestPlanPreviewIsBounded(t *testing.T) {
	service, scans, _, _ := newTestService(t)
	work := t.TempDir()
	snapshot := models.CleanupScanSnapshot{ScanID: "scan_preview", Roots: []string{work}}
	selected := make([]string, 0, MaxPlanPreviewItems+5)
	for index := 0; index < MaxPlanPreviewItems+5; index++ {
		path := filepath.Join(work, fmt.Sprintf("empty-%03d.txt", index))
		testutil.WriteFile(t, path, nil)
		snapshot.Entries = append(snapshot.Entries, scanEntry(t, path))
		selected = append(selected, path)
	}
	scans.snapshots["scan_preview"] = snapshot

	plan := service.Plan(models.CleanupRequest{ScanID: "scan_preview", SelectedPaths: selected})
	if !plan.Success {
		t.Fatalf("plan failed: %s (%s)", plan.Message, plan.Code)
	}
	if plan.TotalItems != MaxPlanPreviewItems+5 || len(plan.Items) != MaxPlanPreviewItems || !plan.ItemsTruncated {
		t.Fatalf("plan total=%d preview=%d truncated=%v", plan.TotalItems, len(plan.Items), plan.ItemsTruncated)
	}
}

func TestExecuteMovesFilesFoldersAndSymlinksAndRestore(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	service, scans, store, _ := newTestService(t)
	work := t.TempDir()
	filePath := filepath.Join(work, "file.bin")
	testutil.WriteFile(t, filePath, []byte("file bytes"))
	touched(t, filePath, 1_700_000_000_000)
	if err := os.Chmod(filePath, 0o640); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	emptyDir := filepath.Join(work, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Chmod(emptyDir, 0o750); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}
	target := filepath.Join(work, "target.txt")
	testutil.WriteFile(t, target, []byte("target stays"))
	link := filepath.Join(work, "broken-link")
	if err := os.Symlink(filepath.Join(work, "missing"), link); err != nil {
		t.Skipf("create symlink: %v", err)
	}

	scans.snapshots["scan_exec"] = models.CleanupScanSnapshot{
		ScanID: "scan_exec",
		Mode:   models.ScanModeEmptyFiles,
		Roots:  []string{work},
		Entries: []models.CleanupScanEntry{
			scanEntry(t, filePath),
			scanEntry(t, emptyDir),
			scanEntry(t, link),
		},
	}
	request := models.CleanupRequest{
		ScanID:        "scan_exec",
		SelectedPaths: []string{filePath, emptyDir, link},
	}

	response := service.Execute(request)
	if !response.Success {
		t.Fatalf("execute failed: %s (%s)", response.Message, response.Code)
	}
	if response.TrashedCount != 3 || response.TrashedBytes != int64(len("file bytes")) ||
		response.TrashedDirs != 1 || response.TrashedSymlinks != 1 {
		t.Fatalf("response = %+v, want file + dir + symlink", response)
	}
	if !strings.HasPrefix(response.HistoryEntryID, "cleanup_") {
		t.Fatalf("history entry id = %q", response.HistoryEntryID)
	}
	if len(response.Skipped) != 0 {
		t.Fatalf("skipped = %+v, want none", response.Skipped)
	}
	for _, path := range []string{filePath, emptyDir, link} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%s must be gone after cleanup, got %v", path, err)
		}
	}
	if got := string(mustRead(t, target)); got != "target stays" {
		t.Fatalf("symlink target must be untouched, got %q", got)
	}
	entry, found := store.Get(response.HistoryEntryID)
	if !found || entry.ToolID != jobhistory.CleanupToolID || !entry.Undone || len(entry.Outputs) != 3 {
		t.Fatalf("history entry = %+v found=%v", entry, found)
	}

	restore := store.Restore(response.HistoryEntryID)
	if !restore.Success || len(restore.Moved) != 3 || len(restore.Skipped) != 0 {
		t.Fatalf("restore = %+v, want all three restored", restore)
	}
	if got := string(mustRead(t, filePath)); got != "file bytes" {
		t.Fatalf("restored bytes = %q", got)
	}
	info, err := os.Stat(filePath)
	if err != nil {
		t.Fatalf("stat restored file: %v", err)
	}
	if info.ModTime().UnixMilli() != 1_700_000_000_000 || info.Mode().Perm() != 0o640 {
		t.Fatalf("restored file metadata = mtime %d mode %v", info.ModTime().UnixMilli(), info.Mode().Perm())
	}
	dirInfo, err := os.Stat(emptyDir)
	if err != nil || !dirInfo.IsDir() || dirInfo.Mode().Perm() != 0o750 {
		t.Fatalf("restored folder = %+v err=%v, want dir 0750", dirInfo, err)
	}
	linkTarget, err := os.Readlink(link)
	if err != nil || linkTarget != filepath.Join(work, "missing") {
		t.Fatalf("restored link target = %q err=%v", linkTarget, err)
	}
}

func TestExecuteRevalidatesBeforeMoving(t *testing.T) {
	service, scans, store, _ := newTestService(t)
	work := t.TempDir()
	changed := filepath.Join(work, "changed.txt")
	testutil.WriteFile(t, changed, []byte("before"))
	changedEntry := scanEntry(t, changed)
	emptyDir := filepath.Join(work, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	scans.snapshots["scan_revalidate"] = models.CleanupScanSnapshot{
		ScanID:  "scan_revalidate",
		Roots:   []string{work},
		Entries: []models.CleanupScanEntry{changedEntry, scanEntry(t, emptyDir)},
	}
	request := models.CleanupRequest{ScanID: "scan_revalidate", SelectedPaths: []string{changed, emptyDir}}

	plan := service.Plan(request)
	if !plan.Success || plan.TotalItems != 2 {
		t.Fatalf("plan = %+v, want 2 actionable items", plan)
	}

	// Modify the file and make the folder non-empty after the plan.
	testutil.WriteFile(t, changed, []byte("changed after the plan"))
	touched(t, changed, changedEntry.ModifiedAt+9000)
	added := filepath.Join(emptyDir, "new.txt")
	testutil.WriteFile(t, added, []byte("appeared"))

	response := service.Execute(request)
	if !response.Success {
		t.Fatalf("execute failed: %s", response.Message)
	}
	if response.TrashedCount != 0 || response.HistoryEntryID != "" {
		t.Fatalf("response = %+v, want nothing moved", response)
	}
	if len(response.Skipped) != 2 {
		t.Fatalf("skipped = %+v, want changed file and non-empty folder", response.Skipped)
	}
	codes := map[string]string{}
	for _, item := range response.Skipped {
		codes[item.Path] = item.Code
	}
	if codes[changed] != models.CleanupSkipModified {
		t.Fatalf("changed code = %q", codes[changed])
	}
	if codes[emptyDir] != models.CleanupSkipNotEmpty {
		t.Fatalf("folder code = %q", codes[emptyDir])
	}
	if got := string(mustRead(t, changed)); got != "changed after the plan" {
		t.Fatalf("changed file must stay, got %q", got)
	}
	if _, err := os.Lstat(added); err != nil {
		t.Fatalf("file inside folder must stay: %v", err)
	}
	if entries := store.List(); len(entries) != 0 {
		t.Fatalf("no history entry expected when nothing moved: %+v", entries)
	}
}

func TestExecuteReferenceProtectionAndKeepPolicy(t *testing.T) {
	service, scans, store, _ := newTestService(t)
	work := t.TempDir()
	protectedDir := filepath.Join(work, "protected")
	protected := filepath.Join(protectedDir, "keep.txt")
	testutil.WriteFile(t, protected, []byte("protected content"))
	old := filepath.Join(work, "old.bin")
	newer := filepath.Join(work, "newer.bin")
	testutil.WriteFile(t, old, []byte("old"))
	testutil.WriteFile(t, newer, []byte("newer"))
	touched(t, old, 1_000)
	touched(t, newer, 2_000)

	scans.snapshots["scan_policy_exec"] = models.CleanupScanSnapshot{
		ScanID:  "scan_policy_exec",
		Roots:   []string{work},
		Entries: []models.CleanupScanEntry{scanEntry(t, protected), scanEntry(t, old), scanEntry(t, newer)},
		Groups: []models.DuplicateScanGroup{{
			Hash:  "g",
			Count: 2,
			Paths: []string{old, newer},
		}},
	}

	response := service.Execute(models.CleanupRequest{
		ScanID:          "scan_policy_exec",
		GroupSelections: []models.CleanupGroupSelection{{GroupKey: "g", Policy: models.KeepPolicyOldest}},
		ReferencePaths:  []string{protectedDir},
	})
	if !response.Success {
		t.Fatalf("execute failed: %s (%s)", response.Message, response.Code)
	}
	if response.TrashedCount != 1 || len(response.Trashed) != 1 || response.Trashed[0].Path != newer {
		t.Fatalf("response = %+v, want only newer moved", response)
	}
	if got := string(mustRead(t, old)); got != "old" {
		t.Fatalf("kept oldest file changed: %q", got)
	}
	if _, err := os.Lstat(newer); !os.IsNotExist(err) {
		t.Fatalf("newer file must be trashed, got %v", err)
	}
	entry, _ := store.Get(response.HistoryEntryID)
	if len(entry.Outputs) != 1 || entry.Outputs[0].Path != newer {
		t.Fatalf("history outputs = %+v", entry.Outputs)
	}

	// The protected file is never selected, even explicitly.
	blocked := service.Execute(models.CleanupRequest{
		ScanID:         "scan_policy_exec",
		SelectedPaths:  []string{protected},
		ReferencePaths: []string{protectedDir},
	})
	if !blocked.Success || blocked.TrashedCount != 0 {
		t.Fatalf("protected execute = %+v, want nothing moved", blocked)
	}
	if len(blocked.Skipped) != 1 || blocked.Skipped[0].Code != models.CleanupSkipProtected {
		t.Fatalf("protected skipped = %+v", blocked.Skipped)
	}
	if got := string(mustRead(t, protected)); got != "protected content" {
		t.Fatalf("protected file changed: %q", got)
	}
}

func TestExecuteSerializesConcurrentRequests(t *testing.T) {
	service, scans, store, _ := newTestService(t)
	work := t.TempDir()
	first := filepath.Join(work, "first.bin")
	second := filepath.Join(work, "second.bin")
	testutil.WriteFile(t, first, []byte("first"))
	testutil.WriteFile(t, second, []byte("second"))
	scans.snapshots["scan_concurrent"] = models.CleanupScanSnapshot{
		ScanID:  "scan_concurrent",
		Roots:   []string{work},
		Entries: []models.CleanupScanEntry{scanEntry(t, first), scanEntry(t, second)},
	}

	var wait sync.WaitGroup
	results := make(chan models.CleanupExecuteResponse, 2)
	for _, path := range []string{first, second} {
		wait.Add(1)
		go func(path string) {
			defer wait.Done()
			results <- service.Execute(models.CleanupRequest{ScanID: "scan_concurrent", SelectedPaths: []string{path}})
		}(path)
	}
	wait.Wait()
	close(results)

	entries := 0
	for response := range results {
		if !response.Success || response.TrashedCount != 1 {
			t.Fatalf("concurrent execute = %+v, want success", response)
		}
		entries++
	}
	if entries != 2 {
		t.Fatalf("entries = %d, want 2", entries)
	}
	if listed := store.List(); len(listed) != 2 {
		t.Fatalf("history entries = %+v, want 2 separate entries", listed)
	}
	for _, path := range []string{first, second} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%s must be moved, got %v", path, err)
		}
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return content
}
