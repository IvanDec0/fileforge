package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/testutil"
)

func TestDuplicatesServiceScanLifecycle(t *testing.T) {
	bundle := newTestApp(t)

	directory := t.TempDir()
	content := bytes.Repeat([]byte("duplicates-service"), 1024)
	testutil.WriteFile(t, filepath.Join(directory, "one.bin"), content)
	testutil.WriteFile(t, filepath.Join(directory, "two.bin"), content)

	start := bundle.Duplicates.StartScan(models.DuplicateScanRequest{
		Directories:  []string{directory},
		MinSizeBytes: 1,
	})
	if !start.Success {
		t.Fatalf("start scan: %s", start.Message)
	}
	if start.ScanID == "" {
		t.Fatal("start scan returned no scan id")
	}

	var scan models.DuplicateScanState
	testutil.Eventually(t, 10*time.Second, 5*time.Millisecond, func() bool {
		status := bundle.Duplicates.GetScan(start.ScanID)
		if !status.Found || status.Scan == nil {
			return false
		}
		if status.Scan.Status == models.JobStatusQueued || status.Scan.Status == models.JobStatusRunning {
			return false
		}
		scan = *status.Scan

		return true
	})

	if scan.Status != models.JobStatusSuccess || !scan.Success {
		t.Fatalf("terminal state = %+v, want success", scan)
	}
	if len(scan.Groups) != 1 || scan.Groups[0].Count != 2 {
		t.Fatalf("groups = %+v, want one group of 2", scan.Groups)
	}

	list := bundle.Duplicates.ListScans()
	if !list.Success || len(list.Scans) == 0 {
		t.Fatalf("list scans = %+v, want the finished scan", list)
	}

	unknown := bundle.Duplicates.GetScan("does-not-exist")
	if unknown.Success || unknown.Found {
		t.Fatalf("get unknown scan = %+v, want not found", unknown)
	}
	if cancel := bundle.Duplicates.CancelScan("does-not-exist"); cancel.Success {
		t.Fatalf("cancel unknown scan = %+v, want failure", cancel)
	}
}

func TestDuplicatesServiceDiskUsageAndLazyChildren(t *testing.T) {
	bundle := newTestApp(t)

	directory := t.TempDir()
	sub := filepath.Join(directory, "media")
	testutil.WriteFile(t, filepath.Join(sub, "clip.bin"), bytes.Repeat([]byte("m"), 64))
	testutil.WriteFile(t, filepath.Join(directory, "note.txt"), bytes.Repeat([]byte("n"), 16))

	start := bundle.Duplicates.StartScan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	})
	if !start.Success || start.ScanID == "" {
		t.Fatalf("start disk usage scan = %+v", start)
	}
	var scan models.DuplicateScanState
	testutil.Eventually(t, 10*time.Second, 5*time.Millisecond, func() bool {
		status := bundle.Duplicates.GetScan(start.ScanID)
		if !status.Found || status.Scan == nil {
			return false
		}
		if status.Scan.Status == models.JobStatusQueued || status.Scan.Status == models.JobStatusRunning {
			return false
		}
		scan = *status.Scan

		return true
	})
	if scan.Status != models.JobStatusSuccess || scan.DiskUsage == nil {
		t.Fatalf("scan = %+v, want successful disk usage payload", scan)
	}
	if scan.DiskUsage.Root.SizeBytes != 80 || scan.DiskUsage.Root.FileCount != 2 {
		t.Fatalf("root = %+v, want 80 bytes/2 files", scan.DiskUsage.Root)
	}

	children := bundle.Duplicates.GetDiskUsageChildren(start.ScanID, sub)
	if !children.Success || len(children.Children) != 1 || children.Children[0].Name != "clip.bin" {
		t.Fatalf("children = %+v, want clip.bin", children)
	}
	missing := bundle.Duplicates.GetDiskUsageChildren("missing", sub)
	if missing.Success || missing.Code != models.DiskUsageCodeScanNotFound {
		t.Fatalf("missing scan children = %+v, want scan_not_found", missing)
	}
	if missing.Children == nil {
		t.Fatal("failed children response must carry an empty slice, not null")
	}
}

func TestDuplicatesServiceRejectsEmptyRequest(t *testing.T) {
	bundle := newTestApp(t)

	response := bundle.Duplicates.StartScan(models.DuplicateScanRequest{})
	if response.Success {
		t.Fatalf("start scan without folders = %+v, want failure", response)
	}
}

func TestDuplicatesServiceCleanupPlanExecuteAndRestore(t *testing.T) {
	bundle := newTestApp(t)

	directory := t.TempDir()
	emptyFile := filepath.Join(directory, "empty.txt")
	testutil.WriteFile(t, emptyFile, nil)
	emptyFolder := filepath.Join(directory, "empty-folder")
	if err := os.MkdirAll(emptyFolder, 0o755); err != nil {
		t.Fatalf("mkdir empty folder: %v", err)
	}

	start := bundle.Duplicates.StartScan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeEmptyFiles,
	})
	if !start.Success {
		t.Fatalf("start scan: %s", start.Message)
	}
	var scan models.DuplicateScanState
	testutil.Eventually(t, 10*time.Second, 5*time.Millisecond, func() bool {
		status := bundle.Duplicates.GetScan(start.ScanID)
		if !status.Found || status.Scan == nil {
			return false
		}
		if status.Scan.Status == models.JobStatusQueued || status.Scan.Status == models.JobStatusRunning {
			return false
		}
		scan = *status.Scan

		return true
	})
	if scan.Status != models.JobStatusSuccess || len(scan.EmptyFiles) != 1 {
		t.Fatalf("scan = %+v, want one empty file", scan)
	}

	request := models.CleanupRequest{
		ScanID:        start.ScanID,
		SelectedPaths: []string{emptyFile},
	}
	plan := bundle.Duplicates.PlanCleanup(request)
	if !plan.Success || plan.TotalItems != 1 || plan.Action != models.CleanupActionTrash {
		t.Fatalf("plan = %+v, want one trashable item", plan)
	}
	if _, err := os.Lstat(emptyFile); err != nil {
		t.Fatalf("plan must not touch the file: %v", err)
	}

	executed := bundle.Duplicates.ExecuteCleanup(request)
	if !executed.Success || executed.TrashedCount != 1 || executed.HistoryEntryID == "" {
		t.Fatalf("execute = %+v, want one trashed file with history", executed)
	}
	if _, err := os.Lstat(emptyFile); !os.IsNotExist(err) {
		t.Fatalf("file must be moved to trash, got %v", err)
	}

	entries := bundle.Tools.ListJobHistory()
	if len(entries) != 1 || entries[0].JobID != executed.HistoryEntryID {
		t.Fatalf("history entries = %+v, want the cleanup entry", entries)
	}
	restore := bundle.Tools.RestoreJob(executed.HistoryEntryID)
	if !restore.Success || len(restore.Moved) != 1 || len(restore.Skipped) != 0 {
		t.Fatalf("restore = %+v, want the file restored", restore)
	}
	if _, err := os.Lstat(emptyFile); err != nil {
		t.Fatalf("restored file missing: %v", err)
	}

	// An empty folder from an emptyFolders scan is removed and recreated on
	// restore through the same history entry.
	folderScan := bundle.Duplicates.StartScan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeEmptyFolders,
	})
	if !folderScan.Success {
		t.Fatalf("start folder scan: %s", folderScan.Message)
	}
	var folderState models.DuplicateScanState
	testutil.Eventually(t, 10*time.Second, 5*time.Millisecond, func() bool {
		status := bundle.Duplicates.GetScan(folderScan.ScanID)
		if !status.Found || status.Scan == nil {
			return false
		}
		if status.Scan.Status == models.JobStatusQueued || status.Scan.Status == models.JobStatusRunning {
			return false
		}
		folderState = *status.Scan

		return true
	})
	selected := make([]string, 0, len(folderState.EmptyFolders))
	for _, folder := range folderState.EmptyFolders {
		selected = append(selected, folder.Path)
	}
	if len(selected) == 0 {
		t.Fatal("emptyFolders scan did not report the empty folder")
	}
	folderRequest := models.CleanupRequest{ScanID: folderScan.ScanID, SelectedPaths: []string{emptyFolder}}
	folderPlan := bundle.Duplicates.PlanCleanup(folderRequest)
	if !folderPlan.Success || folderPlan.TotalItems != 1 || folderPlan.Items[0].Kind != models.CleanupKindDirectory {
		t.Fatalf("folder plan = %+v, want one directory", folderPlan)
	}
	folderExecuted := bundle.Duplicates.ExecuteCleanup(folderRequest)
	if !folderExecuted.Success || folderExecuted.TrashedDirs != 1 {
		t.Fatalf("folder execute = %+v, want one removed folder", folderExecuted)
	}
	if _, err := os.Lstat(emptyFolder); !os.IsNotExist(err) {
		t.Fatalf("folder must be removed, got %v", err)
	}
	folderRestore := bundle.Tools.RestoreJob(folderExecuted.HistoryEntryID)
	if !folderRestore.Success || len(folderRestore.Moved) != 1 {
		t.Fatalf("folder restore = %+v", folderRestore)
	}
	if info, err := os.Stat(emptyFolder); err != nil || !info.IsDir() {
		t.Fatalf("restored folder = %+v err=%v", info, err)
	}

	stale := bundle.Duplicates.PlanCleanup(models.CleanupRequest{ScanID: "missing", SelectedPaths: []string{emptyFile}})
	if stale.Success || stale.Code != models.CleanupCodeStaleScan {
		t.Fatalf("stale scan plan = %+v, want stale_scan failure", stale)
	}
}
