package duplicates

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/testutil"
)

func findChild(t *testing.T, node models.DuplicateScanDiskUsageNode, name string) models.DuplicateScanDiskUsageNode {
	t.Helper()

	for _, child := range node.Children {
		if child.Name == name {
			return child
		}
	}
	t.Fatalf("child %q not found in %q (children: %d)", name, node.Path, len(node.Children))

	return models.DuplicateScanDiskUsageNode{}
}

func resolvedDir(t *testing.T, path string) string {
	t.Helper()

	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("resolve %s: %v", path, err)
	}

	return resolved
}

func TestScanDiskUsageAggregatesNestedSizes(t *testing.T) {
	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "direct.txt"), bytes.Repeat([]byte("d"), 100))
	testutil.WriteFile(t, filepath.Join(directory, "alpha", "big.bin"), bytes.Repeat([]byte("b"), 300))
	testutil.WriteFile(t, filepath.Join(directory, "alpha", "nested", "small.bin"), bytes.Repeat([]byte("s"), 7))
	testutil.WriteFile(t, filepath.Join(directory, "alpha", "zero.bin"), nil)
	testutil.WriteFile(t, filepath.Join(directory, "beta", "one.bin"), bytes.Repeat([]byte("o"), 200))
	testutil.WriteFile(t, filepath.Join(directory, ".hidden.bin"), bytes.Repeat([]byte("h"), 500))
	testutil.WriteFile(t, filepath.Join(directory, "scratch.tmp"), bytes.Repeat([]byte("t"), 400))
	testutil.WriteFile(t, filepath.Join(directory, "alpha", ".secret"), bytes.Repeat([]byte("x"), 300))

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories:  []string{directory},
		Mode:         models.ScanModeDiskUsage,
		MinSizeBytes: 10_000,
		Extensions:   []string{"jpg"},
	}, nil)
	if err != nil {
		t.Fatalf("scan disk usage: %v", err)
	}
	if result.Mode != models.ScanModeDiskUsage {
		t.Fatalf("mode = %q, want %q", result.Mode, models.ScanModeDiskUsage)
	}
	if result.DiskUsage == nil {
		t.Fatal("disk usage payload is nil")
	}

	root := result.DiskUsage.Root
	if root.Path != resolvedDir(t, directory) {
		t.Fatalf("root path = %q, want resolved %q", root.Path, resolvedDir(t, directory))
	}
	if root.Kind != models.DiskUsageKindDirectory {
		t.Fatalf("root kind = %q, want directory", root.Kind)
	}
	if root.Name != filepath.Base(directory) {
		t.Fatalf("root name = %q, want %q", root.Name, filepath.Base(directory))
	}
	if root.SizeBytes != 607 || root.FileCount != 5 {
		t.Fatalf("root size/files = %d/%d, want 607/5", root.SizeBytes, root.FileCount)
	}
	if root.ChildCount != 3 || len(root.Children) != 3 {
		t.Fatalf("root children = %d listed/%d count, want 3/3", len(root.Children), root.ChildCount)
	}
	if result.DiskUsage.TotalBytes != 607 || result.DiskUsage.TotalFiles != 5 {
		t.Fatalf("totals = %d bytes/%d files, want 607/5", result.DiskUsage.TotalBytes, result.DiskUsage.TotalFiles)
	}
	if result.DiskUsage.TotalFolders != 4 {
		t.Fatalf("total folders = %d, want 4", result.DiskUsage.TotalFolders)
	}
	if result.DiskUsage.Partial || result.DiskUsage.MaxNodes != MaxDiskUsageNodes || result.DiskUsage.MaxChildren != MaxDiskUsageChildren {
		t.Fatalf("disk usage caps/partial = %+v", result.DiskUsage)
	}

	// Children are ordered by size descending, with path ascending on ties.
	if root.Children[0].Name != "alpha" || root.Children[0].SizeBytes != 307 || root.Children[0].FileCount != 3 {
		t.Fatalf("first child = %+v, want alpha with 307 bytes/3 files", root.Children[0])
	}
	if root.Children[1].Name != "beta" || root.Children[1].SizeBytes != 200 {
		t.Fatalf("second child = %+v, want beta with 200 bytes", root.Children[1])
	}
	if root.Children[2].Name != "direct.txt" || root.Children[2].Kind != models.DiskUsageKindFile || root.Children[2].SizeBytes != 100 || root.Children[2].FileCount != 1 {
		t.Fatalf("third child = %+v, want direct.txt file with 100 bytes", root.Children[2])
	}
	// Snapshot children are shallow: deeper folders are fetched lazily.
	alpha := root.Children[0]
	if len(alpha.Children) != 0 {
		t.Fatalf("alpha snapshot children = %+v, want shallow", alpha.Children)
	}
	if alpha.ChildCount != 3 {
		t.Fatalf("alpha child count = %d, want 3", alpha.ChildCount)
	}

	if result.Totals.FilesScanned != 5 || result.Totals.BytesScanned != 607 || result.Totals.FoldersScanned != 4 {
		t.Fatalf("totals = %+v, want 5 files/607 bytes/4 folders", result.Totals)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("warnings = %+v, want none", result.Warnings)
	}

	// The retained tree answers lazy drill-down with the sorted children.
	if result.diskUsageTree == nil {
		t.Fatal("disk usage tree was not retained")
	}
	alphaNode := result.diskUsageTree.dirs[fsx.HostPathKey(alpha.Path)]
	if alphaNode == nil {
		t.Fatalf("alpha dir %q missing from tree index", alpha.Path)
	}
	children := result.diskUsageTree.childrenPayload(alphaNode)
	if !children.Success || len(children.Children) != 3 {
		t.Fatalf("alpha lazy children = %+v, want 3", children)
	}
	if children.Children[0].Name != "big.bin" || children.Children[0].SizeBytes != 300 {
		t.Fatalf("alpha first child = %+v, want big.bin 300", children.Children[0])
	}
	if children.Children[1].Name != "nested" || children.Children[1].SizeBytes != 7 {
		t.Fatalf("alpha second child = %+v, want nested 7", children.Children[1])
	}
	if children.Children[2].Name != "zero.bin" || children.Children[2].SizeBytes != 0 || children.Children[2].FileCount != 1 {
		t.Fatalf("alpha third child = %+v, want zero.bin 0 bytes/1 file", children.Children[2])
	}
}

func TestScanDiskUsageTieOrderIsDeterministic(t *testing.T) {
	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "b.txt"), bytes.Repeat([]byte("b"), 10))
	testutil.WriteFile(t, filepath.Join(directory, "a.txt"), bytes.Repeat([]byte("a"), 10))

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("scan disk usage: %v", err)
	}
	root := result.DiskUsage.Root
	if len(root.Children) != 2 || root.Children[0].Name != "a.txt" || root.Children[1].Name != "b.txt" {
		t.Fatalf("tie order = %+v, want a.txt then b.txt", root.Children)
	}
}

func TestScanDiskUsageSkipsSymlinksAndNeverFollowsThem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires privileges on Windows")
	}

	outside := t.TempDir()
	testutil.WriteFile(t, filepath.Join(outside, "outside.bin"), bytes.Repeat([]byte("x"), 4096))

	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "inside.txt"), []byte("12345"))
	if err := os.Symlink(outside, filepath.Join(directory, "linked-dir")); err != nil {
		t.Skipf("create directory symlink: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "outside.bin"), filepath.Join(directory, "linked-file.bin")); err != nil {
		t.Skipf("create file symlink: %v", err)
	}
	if err := os.Symlink("/does/not/exist", filepath.Join(directory, "broken-link")); err != nil {
		t.Skipf("create broken symlink: %v", err)
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("scan disk usage: %v", err)
	}
	root := result.DiskUsage.Root
	if root.SizeBytes != 5 || root.FileCount != 1 || root.ChildCount != 1 {
		t.Fatalf("root = %+v, want only inside.txt (5 bytes)", root)
	}
	if len(root.Children) != 1 || root.Children[0].Name != "inside.txt" {
		t.Fatalf("children = %+v, want only inside.txt", root.Children)
	}
}

func TestScanDiskUsageWarnsOnUnreadableFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod permissions differ on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read chmod 000 folders")
	}

	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "ok.txt"), bytes.Repeat([]byte("o"), 10))
	locked := filepath.Join(directory, "locked")
	testutil.WriteFile(t, filepath.Join(locked, "secret.bin"), bytes.Repeat([]byte("s"), 100))
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatalf("chmod locked: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(locked, 0o755)
	})

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("scan disk usage: %v", err)
	}
	root := result.DiskUsage.Root
	if root.SizeBytes != 10 || root.FileCount != 1 {
		t.Fatalf("root size/files = %d/%d, want 10/1", root.SizeBytes, root.FileCount)
	}
	if result.Totals.FilesScanned != 1 || result.Totals.BytesScanned != 10 {
		t.Fatalf("totals = %+v, want 1 file/10 bytes", result.Totals)
	}
	foundWarning := false
	for _, warning := range result.Warnings {
		if warning.Path == locked && strings.Contains(warning.Message, "could not inspect folder") {
			foundWarning = true
		}
	}
	if !foundWarning {
		t.Fatalf("warnings = %+v, want one for locked folder %s", result.Warnings, locked)
	}
	lockedNode := findChild(t, root, "locked")
	if lockedNode.SizeBytes != 0 || lockedNode.FileCount != 0 || lockedNode.Kind != models.DiskUsageKindDirectory {
		t.Fatalf("locked node = %+v, want empty directory", lockedNode)
	}
}

func TestScanDiskUsageAggregatesChildrenBeyondCap(t *testing.T) {
	directory := t.TempDir()
	var wantTotal int64
	for index := 0; index < 105; index++ {
		size := 1000 + index
		wantTotal += int64(size)
		testutil.WriteFile(t, filepath.Join(directory, fmt.Sprintf("file-%03d.bin", index)), bytes.Repeat([]byte("x"), size))
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("scan disk usage: %v", err)
	}
	root := result.DiskUsage.Root
	if root.SizeBytes != wantTotal || root.FileCount != 105 || root.ChildCount != 105 {
		t.Fatalf("root = size %d files %d childCount %d, want %d/105/105", root.SizeBytes, root.FileCount, root.ChildCount, wantTotal)
	}
	if !root.Truncated || len(root.Children) != MaxDiskUsageChildren {
		t.Fatalf("root truncated/children = %v/%d, want true/%d", root.Truncated, len(root.Children), MaxDiskUsageChildren)
	}
	if root.OtherChildren != 5 || root.OtherFileCount != 5 {
		t.Fatalf("other children/files = %d/%d, want 5/5", root.OtherChildren, root.OtherFileCount)
	}
	// The leftover children are the five smallest: sizes 1000..1004.
	wantOther := int64(1000 + 1001 + 1002 + 1003 + 1004)
	if root.OtherBytes != wantOther {
		t.Fatalf("other bytes = %d, want %d", root.OtherBytes, wantOther)
	}
	if root.Children[0].SizeBytes != 1104 || root.Children[len(root.Children)-1].SizeBytes != 1005 {
		t.Fatalf("children bounds = %d..%d, want 1104..1005", root.Children[0].SizeBytes, root.Children[len(root.Children)-1].SizeBytes)
	}
	if result.DiskUsage.Partial {
		t.Fatal("per-folder aggregation is not a partial scan")
	}
}

func TestScanDiskUsageFileCapAndNodeCap(t *testing.T) {
	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "a.txt"), []byte("a"))
	testutil.WriteFile(t, filepath.Join(directory, "b.txt"), []byte("bb"))
	testutil.WriteFile(t, filepath.Join(directory, "c.txt"), []byte("ccc"))
	testutil.WriteFile(t, filepath.Join(directory, "d.txt"), []byte("dddd"))

	capped, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
		MaxFiles:    2,
	}, nil)
	if err != nil {
		t.Fatalf("scan disk usage: %v", err)
	}
	if !capped.DiskUsage.Partial || capped.DiskUsage.Root.FileCount != 2 || capped.DiskUsage.Root.SizeBytes != 3 {
		t.Fatalf("capped root = %+v, want 2 files/3 bytes and partial", capped.DiskUsage)
	}
	if capped.Totals.FilesScanned != 2 || capped.Totals.BytesScanned != 3 {
		t.Fatalf("capped totals = %+v, want 2 files/3 bytes", capped.Totals)
	}
	assertWarningContains(t, capped.Warnings, "file cap of 2")

	previousCap := diskUsageNodeCap
	diskUsageNodeCap = 3
	t.Cleanup(func() {
		diskUsageNodeCap = previousCap
	})

	treeDir := t.TempDir()
	testutil.WriteFile(t, filepath.Join(treeDir, "dirA", "a1.bin"), bytes.Repeat([]byte("a"), 10))
	testutil.WriteFile(t, filepath.Join(treeDir, "dirA", "a2.bin"), bytes.Repeat([]byte("b"), 20))
	testutil.WriteFile(t, filepath.Join(treeDir, "dirB", "b1.bin"), bytes.Repeat([]byte("c"), 30))
	testutil.WriteFile(t, filepath.Join(treeDir, "root.bin"), bytes.Repeat([]byte("d"), 40))

	nodeCapped, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{treeDir},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("scan disk usage: %v", err)
	}
	if !nodeCapped.DiskUsage.Partial {
		t.Fatal("node cap must mark the scan partial")
	}
	if nodeCapped.DiskUsage.MaxNodes != 3 {
		t.Fatalf("max nodes = %d, want 3", nodeCapped.DiskUsage.MaxNodes)
	}
	assertWarningContains(t, nodeCapped.Warnings, "tree cap of 3 nodes")
	root := nodeCapped.DiskUsage.Root
	if len(root.Children) > 1 {
		t.Fatalf("root children = %+v, want the walk stopped after dirA", root.Children)
	}
	if root.SizeBytes > 30 {
		t.Fatalf("root size = %d, want partial measurement under the cap", root.SizeBytes)
	}
}

func TestScanDiskUsageEmptyAndNonRecursiveFolders(t *testing.T) {
	empty := t.TempDir()
	emptyResult, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{empty},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("scan empty disk usage: %v", err)
	}
	if emptyResult.DiskUsage == nil || emptyResult.DiskUsage.Root.SizeBytes != 0 || emptyResult.DiskUsage.Root.FileCount != 0 {
		t.Fatalf("empty result = %+v, want a zero tree", emptyResult.DiskUsage)
	}
	if emptyResult.DiskUsage.TotalFolders != 1 || emptyResult.DiskUsage.Partial {
		t.Fatalf("empty folders/partial = %d/%v, want 1/false", emptyResult.DiskUsage.TotalFolders, emptyResult.DiskUsage.Partial)
	}

	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "top.bin"), bytes.Repeat([]byte("t"), 10))
	testutil.WriteFile(t, filepath.Join(directory, "sub", "nested.bin"), bytes.Repeat([]byte("n"), 20))

	shallow, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
		Recursive:   boolPointer(false),
	}, nil)
	if err != nil {
		t.Fatalf("scan non-recursive disk usage: %v", err)
	}
	if shallow.DiskUsage.Root.SizeBytes != 10 || shallow.DiskUsage.Root.FileCount != 1 || len(shallow.DiskUsage.Root.Children) != 1 {
		t.Fatalf("non-recursive root = %+v, want only top.bin", shallow.DiskUsage.Root)
	}
	if shallow.DiskUsage.TotalFolders != 1 {
		t.Fatalf("non-recursive folders = %d, want 1", shallow.DiskUsage.TotalFolders)
	}
}

func TestScanDiskUsageCountsHardlinksPerPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hardlinks are exercised on Unix-like systems")
	}

	directory := t.TempDir()
	first := filepath.Join(directory, "first.bin")
	second := filepath.Join(directory, "second.bin")
	testutil.WriteFile(t, first, bytes.Repeat([]byte("h"), 100))
	if err := os.Link(first, second); err != nil {
		t.Skipf("create hardlink: %v", err)
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("scan disk usage: %v", err)
	}
	if result.DiskUsage.Root.SizeBytes != 200 || result.DiskUsage.Root.FileCount != 2 {
		t.Fatalf("hardlink root = %+v, want each path counted (200 bytes, 2 files)", result.DiskUsage.Root)
	}
}

func TestScanDiskUsageIsReadOnlyAndDeterministic(t *testing.T) {
	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "a.bin"), bytes.Repeat([]byte("a"), 128))
	testutil.WriteFile(t, filepath.Join(directory, "nested", "b.bin"), bytes.Repeat([]byte("b"), 64))

	before := snapshotTree(t, directory)
	mtimesBefore := snapshotMtimes(t, directory)

	first, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("first scan: %v", err)
	}
	second, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	}, nil)
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}

	if marshalResult(t, first) != marshalResult(t, second) {
		t.Fatal("disk usage scan results are not deterministic")
	}
	assertSnapshotUnchanged(t, before, snapshotTree(t, directory))
	assertSnapshotUnchanged(t, mtimesBefore, snapshotMtimes(t, directory))
}

func TestScanDiskUsageCancellation(t *testing.T) {
	directory := t.TempDir()
	for index := 0; index < 300; index++ {
		testutil.WriteFile(t, filepath.Join(directory, fmt.Sprintf("file-%03d.bin", index)), []byte("x"))
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	result, err := Scan(ctx, models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	}, func(progress models.JobProgress) {
		if progress.Stage == StageWalking && progress.Current > 0 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("scan error = %v, want context.Canceled", err)
	}
	if result.DiskUsage != nil {
		t.Fatalf("cancelled scan disk usage = %+v, want nil", result.DiskUsage)
	}
	if result.Totals.FilesScanned >= 300 {
		t.Fatalf("cancelled scan files = %d, want partial", result.Totals.FilesScanned)
	}
}

func TestPlanDiskUsageCapsAndSingleFolder(t *testing.T) {
	directory := t.TempDir()
	plan := Plan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	})
	if !plan.Success {
		t.Fatalf("plan failed: %s", plan.Message)
	}
	if plan.Mode != models.ScanModeDiskUsage {
		t.Fatalf("plan mode = %q, want %q", plan.Mode, models.ScanModeDiskUsage)
	}
	if plan.Caps.MaxFiles != MaxScanFiles {
		t.Fatalf("max files = %d, want %d", plan.Caps.MaxFiles, MaxScanFiles)
	}
	if plan.Caps.MaxNodes != MaxDiskUsageNodes || plan.Caps.MaxChildren != MaxDiskUsageChildren {
		t.Fatalf("caps = %+v, want node cap %d and child cap %d", plan.Caps, MaxDiskUsageNodes, MaxDiskUsageChildren)
	}
	joined := strings.Join(plan.Warnings, " | ")
	for _, fragment := range []string{"apparent", "hardlinks", "Symlinks", "largest children"} {
		if !strings.Contains(joined, fragment) {
			t.Fatalf("warnings = %v, want one containing %q", plan.Warnings, fragment)
		}
	}

	nonRecursive := Plan(models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
		Recursive:   boolPointer(false),
	})
	if !strings.Contains(strings.Join(nonRecursive.Warnings, " | "), "Non-recursive") {
		t.Fatalf("non-recursive warnings = %v, want a warning", nonRecursive.Warnings)
	}

	other := t.TempDir()
	multiple := Plan(models.DuplicateScanRequest{
		Directories: []string{directory, other},
		Mode:        models.ScanModeDiskUsage,
	})
	if multiple.Success || !strings.Contains(multiple.Message, "exactly one folder") {
		t.Fatalf("multiple folders plan = %+v, want rejection", multiple)
	}
	if _, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory, other},
		Mode:        models.ScanModeDiskUsage,
	}, nil); err == nil {
		t.Fatal("multiple folders scan was accepted")
	}
	// Repeating the same folder resolves to one folder and is accepted.
	if err := ValidateRequest(models.DuplicateScanRequest{
		Directories: []string{directory, directory},
		Mode:        models.ScanModeDiskUsage,
	}); err != nil {
		t.Fatalf("duplicate folder request rejected: %v", err)
	}
}

func TestServiceDiskUsageSnapshotAndLazyChildren(t *testing.T) {
	directory := t.TempDir()
	nested := filepath.Join(directory, "sub")
	testutil.WriteFile(t, filepath.Join(nested, "nested.bin"), bytes.Repeat([]byte("n"), 100))
	testutil.WriteFile(t, filepath.Join(directory, "top.bin"), bytes.Repeat([]byte("t"), 20))

	service := NewService(Config{})
	t.Cleanup(func() {
		_ = service.Shutdown(context.Background())
	})

	response := service.StartScan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	})
	if !response.Success {
		t.Fatalf("start scan: %s", response.Message)
	}
	state := waitForTerminal(t, service, response.ScanID)
	if state.Status != models.JobStatusSuccess || !state.Success || state.Mode != models.ScanModeDiskUsage {
		t.Fatalf("terminal state = %+v, want diskUsage success", state)
	}
	if state.DiskUsage == nil || state.DiskUsage.Root.FileCount != 2 || state.DiskUsage.Root.SizeBytes != 120 {
		t.Fatalf("state disk usage = %+v, want 2 files/120 bytes", state.DiskUsage)
	}
	if state.EmptyFiles == nil || state.EmptyFolders == nil || state.Groups == nil {
		t.Fatalf("state slices must remain non-nil: %+v", state)
	}
	root := state.DiskUsage.Root
	if len(root.Children) != 2 || root.Children[0].Name != "sub" || len(root.Children[0].Children) != 0 {
		t.Fatalf("root children = %+v, want shallow sub + top.bin", root.Children)
	}
	subPath := filepath.Join(root.Path, "sub")

	children := service.GetDiskUsageChildren(response.ScanID, subPath)
	if !children.Success || children.Code != "" || len(children.Children) != 1 || children.Children[0].Name != "nested.bin" {
		t.Fatalf("lazy children = %+v, want nested.bin", children)
	}
	if children.ScanID != response.ScanID || children.Path != resolvedDir(t, nested) {
		t.Fatalf("lazy response identity = %q/%q, want %q/%q", children.ScanID, children.Path, response.ScanID, resolvedDir(t, nested))
	}

	rootChildren := service.GetDiskUsageChildren(response.ScanID, root.Path)
	if !rootChildren.Success || len(rootChildren.Children) != 2 {
		t.Fatalf("root lazy children = %+v, want 2", rootChildren)
	}

	// GetScan clones the disk usage payload; mutating one snapshot must not
	// leak into later reads.
	state.DiskUsage.Root.Children[0].Name = "mutated"
	again := service.GetScan(response.ScanID)
	if again.Scan == nil || again.Scan.DiskUsage == nil || again.Scan.DiskUsage.Root.Children[0].Name != "sub" {
		t.Fatalf("snapshot clone leaked mutation: %+v", again.Scan)
	}

	// Typed children errors.
	fileResponse := service.GetDiskUsageChildren(response.ScanID, filepath.Join(directory, "top.bin"))
	if fileResponse.Success || fileResponse.Code != models.DiskUsageCodeNotDirectory {
		t.Fatalf("file path response = %+v, want not_a_directory", fileResponse)
	}
	outside := service.GetDiskUsageChildren(response.ScanID, t.TempDir())
	if outside.Success || outside.Code != models.DiskUsageCodeInvalidPath {
		t.Fatalf("outside path response = %+v, want invalid_path", outside)
	}
	blankPath := service.GetDiskUsageChildren(response.ScanID, "  ")
	if blankPath.Success || blankPath.Code != models.DiskUsageCodeInvalidPath {
		t.Fatalf("blank path response = %+v, want invalid_path", blankPath)
	}
	unknown := service.GetDiskUsageChildren("missing", root.Path)
	if unknown.Success || unknown.Code != models.DiskUsageCodeScanNotFound {
		t.Fatalf("unknown scan response = %+v, want scan_not_found", unknown)
	}
	blankScan := service.GetDiskUsageChildren(" ", root.Path)
	if blankScan.Success || blankScan.Code != models.DiskUsageCodeScanNotFound {
		t.Fatalf("blank scan response = %+v, want scan_not_found", blankScan)
	}
}

func TestServiceDiskUsageChildrenRejectsOtherModesAndEvictedScans(t *testing.T) {
	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "a.bin"), bytes.Repeat([]byte("a"), 10))

	service := NewService(Config{MaxScans: 1})
	t.Cleanup(func() {
		_ = service.Shutdown(context.Background())
	})

	exact := service.StartScan(context.Background(), models.DuplicateScanRequest{
		Directories:  []string{directory},
		MinSizeBytes: 1,
	})
	if !exact.Success {
		t.Fatalf("start exact scan: %s", exact.Message)
	}
	waitForTerminal(t, service, exact.ScanID)
	wrongMode := service.GetDiskUsageChildren(exact.ScanID, resolvedDir(t, directory))
	if wrongMode.Success || wrongMode.Code != models.DiskUsageCodeScanNotReady {
		t.Fatalf("wrong mode children = %+v, want scan_not_ready", wrongMode)
	}

	// A running diskUsage record has no tree yet.
	service.mu.Lock()
	service.scans["running_scan"] = &scanRecord{state: models.DuplicateScanState{
		ScanID: "running_scan",
		Mode:   models.ScanModeDiskUsage,
		Status: models.JobStatusRunning,
	}}
	service.mu.Unlock()
	running := service.GetDiskUsageChildren("running_scan", directory)
	if running.Success || running.Code != models.DiskUsageCodeScanNotReady || !strings.Contains(running.Message, "still running") {
		t.Fatalf("running children = %+v, want scan_not_ready while running", running)
	}
	service.mu.Lock()
	delete(service.scans, "running_scan")
	service.mu.Unlock()

	disk := service.StartScan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	})
	if !disk.Success {
		t.Fatalf("start disk usage scan: %s", disk.Message)
	}
	waitForTerminal(t, service, disk.ScanID)

	// MaxScans=1 evicts the previous terminal scan, including its tree.
	evicted := service.StartScan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeDiskUsage,
	})
	if !evicted.Success {
		t.Fatalf("start second disk usage scan: %s", evicted.Message)
	}
	waitForTerminal(t, service, evicted.ScanID)
	stale := service.GetDiskUsageChildren(disk.ScanID, resolvedDir(t, directory))
	if stale.Success || stale.Code != models.DiskUsageCodeScanNotFound {
		t.Fatalf("evicted scan children = %+v, want scan_not_found", stale)
	}
}

func snapshotMtimes(t *testing.T, root string) fsSnapshot {
	t.Helper()

	snapshot := make(fsSnapshot)
	err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, relativeErr := filepath.Rel(root, path)
		if relativeErr != nil {
			return relativeErr
		}
		snapshot[relative] = info.ModTime().UTC().Format(time.RFC3339Nano)

		return nil
	})
	if err != nil {
		t.Fatalf("snapshot mtimes %s: %v", root, err)
	}

	return snapshot
}

func boolPointer(value bool) *bool {
	return &value
}
