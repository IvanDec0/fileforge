package duplicates

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/testutil"
)

func TestScanEmptyFiles(t *testing.T) {
	directory := t.TempDir()
	emptyTop := filepath.Join(directory, "empty.txt")
	emptyNested := filepath.Join(directory, "nested", "zero.log")
	nonEmpty := filepath.Join(directory, "data.txt")
	testutil.WriteFile(t, emptyTop, nil)
	testutil.WriteFile(t, emptyNested, nil)
	testutil.WriteFile(t, nonEmpty, []byte("some bytes"))
	// Hidden names are skipped like every other scan mode.
	testutil.WriteFile(t, filepath.Join(directory, ".hidden-empty"), nil)

	if runtime.GOOS != "windows" {
		if err := os.Symlink(emptyTop, filepath.Join(directory, "link-empty.txt")); err != nil {
			t.Skipf("create symlink: %v", err)
		}
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories:  []string{directory},
		Mode:         models.ScanModeEmptyFiles,
		MinSizeBytes: 1024, // ignored: zero is the finding condition
	}, nil)
	if err != nil {
		t.Fatalf("scan empty files: %v", err)
	}

	if len(result.EmptyFiles) != 2 {
		t.Fatalf("empty files = %+v, want 2", result.EmptyFiles)
	}
	want := []string{emptyTop, emptyNested}
	sort.Strings(want)
	got := []string{result.EmptyFiles[0].Path, result.EmptyFiles[1].Path}
	sort.Strings(got)
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
	for _, entry := range result.EmptyFiles {
		if entry.Directory != filepath.Dir(entry.Path) {
			t.Fatalf("directory = %q, want %q", entry.Directory, filepath.Dir(entry.Path))
		}
	}
	if result.Totals.Matched != 2 {
		t.Fatalf("matched = %d, want 2", result.Totals.Matched)
	}
}

func TestScanEmptyFilesCapsAndWarns(t *testing.T) {
	directory := t.TempDir()
	for index := 0; index < 4; index++ {
		testutil.WriteFile(t, filepath.Join(directory, fmt.Sprintf("empty-%d.txt", index)), nil)
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeEmptyFiles,
		MaxFiles:    2,
	}, nil)
	if err != nil {
		t.Fatalf("scan empty files: %v", err)
	}
	if len(result.EmptyFiles) != 2 {
		t.Fatalf("empty files = %d, want cap of 2", len(result.EmptyFiles))
	}
	assertWarningContains(t, result.Warnings, "file cap of 2")
}

func TestScanEmptyFoldersBottomUpAndExcludesRoot(t *testing.T) {
	directory := t.TempDir()
	// a/ is empty.
	testutil.WriteFile(t, filepath.Join(directory, "placeholder.txt"), []byte("root is not empty"))
	if err := os.MkdirAll(filepath.Join(directory, "a"), 0o755); err != nil {
		t.Fatalf("mkdir a: %v", err)
	}
	// b/ contains only c/, which is empty: both b/c (depth 2) and b (depth 1) qualify.
	if err := os.MkdirAll(filepath.Join(directory, "b", "c"), 0o755); err != nil {
		t.Fatalf("mkdir b/c: %v", err)
	}
	// d/ has a file and an empty subfolder: only d/sub qualifies.
	testutil.WriteFile(t, filepath.Join(directory, "d", "file.txt"), []byte("data"))
	if err := os.MkdirAll(filepath.Join(directory, "d", "sub"), 0o755); err != nil {
		t.Fatalf("mkdir d/sub: %v", err)
	}
	// e/ contains only an excluded hidden folder, so it is still non-empty on disk.
	if err := os.MkdirAll(filepath.Join(directory, "e", ".cache"), 0o755); err != nil {
		t.Fatalf("mkdir e/.cache: %v", err)
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeEmptyFolders,
	}, nil)
	if err != nil {
		t.Fatalf("scan empty folders: %v", err)
	}

	findings := map[string]int{}
	for _, entry := range result.EmptyFolders {
		findings[entry.Path] = entry.Depth
	}
	want := map[string]int{
		filepath.Join(directory, "a"):        1,
		filepath.Join(directory, "b"):        1,
		filepath.Join(directory, "b", "c"):   2,
		filepath.Join(directory, "d", "sub"): 2,
	}
	if len(findings) != len(want) {
		t.Fatalf("findings = %v, want %v", findings, want)
	}
	for path, depth := range want {
		if findings[path] != depth {
			t.Fatalf("finding %s depth = %d, want %d (all: %v)", path, findings[path], depth, findings)
		}
	}
	if _, reported := findings[directory]; reported {
		t.Fatal("the scan root itself must never be reported")
	}
	for index := 1; index < len(result.EmptyFolders); index++ {
		previous := result.EmptyFolders[index-1]
		current := result.EmptyFolders[index]
		if current.Depth > previous.Depth {
			t.Fatalf("findings are not deepest first: %+v", result.EmptyFolders)
		}
	}

	// A scanned root that is itself empty produces no findings.
	emptyRoot := t.TempDir()
	emptyResult, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{emptyRoot},
		Mode:        models.ScanModeEmptyFolders,
	}, nil)
	if err != nil {
		t.Fatalf("scan empty root: %v", err)
	}
	if len(emptyResult.EmptyFolders) != 0 {
		t.Fatalf("empty root findings = %+v, want none", emptyResult.EmptyFolders)
	}
}

func TestScanEmptyFoldersNonRecursiveAndCap(t *testing.T) {
	directory := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "topempty"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(directory, "topnested", "sub"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	disabled := false
	flat, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeEmptyFolders,
		Recursive:   &disabled,
	}, nil)
	if err != nil {
		t.Fatalf("flat scan: %v", err)
	}
	if len(flat.EmptyFolders) != 1 || flat.EmptyFolders[0].Path != filepath.Join(directory, "topempty") {
		t.Fatalf("flat findings = %+v, want only topempty", flat.EmptyFolders)
	}

	capped := t.TempDir()
	for index := 0; index < 3; index++ {
		if err := os.MkdirAll(filepath.Join(capped, fmt.Sprintf("empty-%d", index)), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{capped},
		Mode:        models.ScanModeEmptyFolders,
		MaxFiles:    2,
	}, nil)
	if err != nil {
		t.Fatalf("capped scan: %v", err)
	}
	if len(result.EmptyFolders) != 2 {
		t.Fatalf("empty folders = %d, want cap of 2", len(result.EmptyFolders))
	}
	assertWarningContains(t, result.Warnings, "folder cap of 2")
}

func TestScanEmptyFoldersSymlinkAndHiddenDirBlockEmptiness(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	directory := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(directory, "parent"), 0o755); err != nil {
		t.Fatalf("mkdir parent: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(directory, "parent", "linked")); err != nil {
		t.Skipf("create symlink: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(directory, "hidden", ".secret"), 0o755); err != nil {
		t.Fatalf("mkdir hidden: %v", err)
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeEmptyFolders,
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, entry := range result.EmptyFolders {
		if strings.Contains(entry.Path, "parent") || strings.Contains(entry.Path, "hidden") {
			t.Fatalf("folder with a symlink or hidden directory must not be empty: %+v", result.EmptyFolders)
		}
	}
}

func TestScanTemporaryFilesSuffixList(t *testing.T) {
	directory := t.TempDir()
	expected := map[string]string{}
	expectedBytes := int64(0)
	for index, suffix := range TemporarySuffixes() {
		name := fmt.Sprintf("artifact-%02d%s", index, suffix)
		testutil.WriteFile(t, filepath.Join(directory, name), []byte("temporary"))
		expected[filepath.Join(directory, name)] = suffix
		expectedBytes += int64(len("temporary"))
	}
	// Uppercase suffixes match too, and a hidden swap file inside a normal
	// folder is included.
	testutil.WriteFile(t, filepath.Join(directory, "UPPER.TMP"), []byte("upper"))
	expected[filepath.Join(directory, "UPPER.TMP")] = ".tmp"
	expectedBytes += int64(len("upper"))
	testutil.WriteFile(t, filepath.Join(directory, ".draft.swp"), []byte("swap"))
	expected[filepath.Join(directory, ".draft.swp")] = ".swp"
	expectedBytes += int64(len("swap"))

	// Non-matches and excluded locations.
	testutil.WriteFile(t, filepath.Join(directory, "normal.txt"), []byte("keep"))
	testutil.WriteFile(t, filepath.Join(directory, "file.cache"), []byte("keep"))
	testutil.WriteFile(t, filepath.Join(directory, "photo.jpg.tmp.bak.txt"), []byte("keep"))
	testutil.WriteFile(t, filepath.Join(directory, ".hidden-dir", "inside.tmp"), []byte("skipped folder"))
	if err := os.MkdirAll(filepath.Join(directory, "folder.tmp"), 0o755); err != nil {
		t.Fatalf("mkdir folder.tmp: %v", err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(directory, "normal.txt"), filepath.Join(directory, "linked.tmp")); err != nil {
			t.Skipf("create symlink: %v", err)
		}
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeTemporaryFiles,
	}, nil)
	if err != nil {
		t.Fatalf("scan temporary files: %v", err)
	}

	if len(result.TemporaryFiles) != len(expected) {
		t.Fatalf("temporary files = %d, want %d: %+v", len(result.TemporaryFiles), len(expected), result.TemporaryFiles)
	}
	for _, entry := range result.TemporaryFiles {
		wantSuffix, ok := expected[entry.Path]
		if !ok {
			t.Fatalf("unexpected temporary file %q", entry.Path)
		}
		if entry.Suffix != wantSuffix {
			t.Fatalf("%s suffix = %q, want %q", entry.Path, entry.Suffix, wantSuffix)
		}
		if entry.Directory != filepath.Dir(entry.Path) {
			t.Fatalf("%s directory = %q", entry.Path, entry.Directory)
		}
	}
	if result.Totals.Matched != len(expected) {
		t.Fatalf("matched = %d, want %d", result.Totals.Matched, len(expected))
	}
	if result.Totals.BytesScanned != expectedBytes {
		t.Fatalf("bytes scanned = %d, want %d", result.Totals.BytesScanned, expectedBytes)
	}
}

func TestScanTemporaryFilesCap(t *testing.T) {
	directory := t.TempDir()
	for index := 0; index < 3; index++ {
		testutil.WriteFile(t, filepath.Join(directory, fmt.Sprintf("f-%d.tmp", index)), []byte("x"))
	}
	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeTemporaryFiles,
		MaxFiles:    2,
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.TemporaryFiles) != 2 {
		t.Fatalf("temporary files = %d, want cap of 2", len(result.TemporaryFiles))
	}
	assertWarningContains(t, result.Warnings, "file cap of 2")
}

func TestScanInvalidSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "target.txt"), []byte("target"))
	valid := filepath.Join(directory, "valid-link")
	broken := filepath.Join(directory, "broken-link")
	loopA := filepath.Join(directory, "loop-a")
	loopB := filepath.Join(directory, "loop-b")
	if err := os.Symlink(filepath.Join(directory, "target.txt"), valid); err != nil {
		t.Skipf("create valid symlink: %v", err)
	}
	if err := os.Symlink(filepath.Join(directory, "missing.txt"), broken); err != nil {
		t.Skipf("create broken symlink: %v", err)
	}
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Skipf("create loop a: %v", err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Skipf("create loop b: %v", err)
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeInvalidSymlinks,
	}, nil)
	if err != nil {
		t.Fatalf("scan invalid symlinks: %v", err)
	}

	findings := map[string]models.DuplicateScanInvalidSymlink{}
	for _, entry := range result.InvalidSymlinks {
		findings[entry.Path] = entry
	}
	if _, ok := findings[valid]; ok {
		t.Fatalf("valid symlink was reported: %+v", result.InvalidSymlinks)
	}
	brokenEntry, ok := findings[broken]
	if !ok || brokenEntry.Reason != models.SymlinkReasonBroken {
		t.Fatalf("broken finding = %+v (all %+v), want reason broken", brokenEntry, result.InvalidSymlinks)
	}
	if brokenEntry.Target != filepath.Join(directory, "missing.txt") {
		t.Fatalf("broken target = %q, want raw target", brokenEntry.Target)
	}
	for _, loop := range []string{loopA, loopB} {
		entry, found := findings[loop]
		if !found || entry.Reason != models.SymlinkReasonLoop {
			t.Fatalf("loop finding %s = %+v (all %+v), want reason loop", loop, entry, result.InvalidSymlinks)
		}
	}
	if result.Totals.Matched != 3 {
		t.Fatalf("matched = %d, want 3", result.Totals.Matched)
	}
}

func TestScanInvalidSymlinksPermissionIsWarning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions differ on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can stat through a mode 000 folder")
	}
	directory := t.TempDir()
	outside := t.TempDir()
	restricted := filepath.Join(outside, "restricted")
	if err := os.MkdirAll(restricted, 0o000); err != nil {
		t.Fatalf("mkdir restricted: %v", err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(restricted, 0o755)
	})
	link := filepath.Join(directory, "blocked-link")
	if err := os.Symlink(filepath.Join(restricted, "file.txt"), link); err != nil {
		t.Skipf("create symlink: %v", err)
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeInvalidSymlinks,
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.InvalidSymlinks) != 0 {
		t.Fatalf("permission error must be a warning, not a finding: %+v", result.InvalidSymlinks)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Path == link {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %+v, want a warning for %s", result.Warnings, link)
	}
}

func TestScanInvalidSymlinksUnsupportedPlatformWarns(t *testing.T) {
	original := symlinkInspectionSupported
	symlinkInspectionSupported = func() bool { return false }
	t.Cleanup(func() {
		symlinkInspectionSupported = original
	})

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{t.TempDir()},
		Mode:        models.ScanModeInvalidSymlinks,
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.InvalidSymlinks) != 0 {
		t.Fatalf("findings = %+v, want none on an unsupported platform", result.InvalidSymlinks)
	}
	found := false
	for _, warning := range result.Warnings {
		if warning.Code == models.WarningCodeSymlinkUnsupported {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %+v, want the typed unsupported warning", result.Warnings)
	}
}

func TestScanBadExtensions(t *testing.T) {
	directory := t.TempDir()
	pngMagic := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00}
	jpegMagic := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10}
	pdfMagic := []byte("%PDF-1.7\n%\xE2\xE3\xCF\xD3\n")
	zipMagic := []byte{'P', 'K', 0x03, 0x04, 0x14, 0x00}
	mp4Magic := append([]byte{0x00, 0x00, 0x00, 0x18}, []byte("ftypisom")...)
	webmMagic := append([]byte{0x1A, 0x45, 0xDF, 0xA3}, []byte("\x9F\x42\x86\x81\x01\x42\xF7\x81\x01\x42\xF2\x81\x04\x42\xF3\x81\x08\x42\x82\x84webm")...)
	mkvMagic := append([]byte{0x1A, 0x45, 0xDF, 0xA3}, []byte("\x9F\x42\x86\x81\x01\x42\xF7\x81\x01\x42\xF2\x81\x04\x42\xF3\x81\x08\x42\x82\x88matroska")...)
	oggMagic := []byte("OggS\x00\x02")
	wavMagic := append([]byte("RIFF"), []byte{0x24, 0x00, 0x00, 0x00}...)
	wavMagic = append(wavMagic, []byte("WAVEfmt ")...)
	flacMagic := []byte("fLaC\x00\x00\x00\x22")
	gifMagic := []byte("GIF89a\x01\x00\x01\x00")
	bmpMagic := make([]byte, 20)
	copy(bmpMagic, []byte("BM"))
	bmpMagic[14] = 40
	tiffMagic := []byte{'I', 'I', 0x2A, 0x00, 0x08, 0x00, 0x00, 0x00}

	type fixture struct {
		name        string
		content     []byte
		actual      string
		suggested   string
		currentExt  string
		expectMatch bool
	}
	fixtures := []fixture{
		{name: "photo.jpg", content: pngMagic, actual: "png", suggested: "png", currentExt: "jpg", expectMatch: true},
		{name: "pic.png", content: jpegMagic, actual: "jpeg", suggested: "jpg", currentExt: "png", expectMatch: true},
		{name: "fake.png", content: pdfMagic, actual: "pdf", suggested: "pdf", currentExt: "png", expectMatch: true},
		{name: "doc.txt", content: pdfMagic, expectMatch: false}, // unknown extension skipped
		{name: "archive.zip", content: zipMagic, expectMatch: false},
		{name: "report.docx", content: zipMagic, expectMatch: false},
		{name: "clip.mkv", content: mp4Magic, actual: "mp4", suggested: "mp4", currentExt: "mkv", expectMatch: true},
		{name: "movie.mp4", content: mp4Magic, expectMatch: false},
		{name: "clip.webm", content: webmMagic, expectMatch: false},
		{name: "wrong.webm", content: mkvMagic, actual: "mkv", suggested: "mkv", currentExt: "webm", expectMatch: true},
		{name: "sound.ogg", content: oggMagic, expectMatch: false},
		{name: "wrong.mp3", content: oggMagic, actual: "ogg", suggested: "ogg", currentExt: "mp3", expectMatch: true},
		{name: "sound.wav", content: wavMagic, expectMatch: false},
		{name: "audio.flac", content: flacMagic, expectMatch: false},
		{name: "anim.png", content: gifMagic, actual: "gif", suggested: "gif", currentExt: "png", expectMatch: true},
		{name: "bitmap.png", content: bmpMagic, actual: "bmp", suggested: "bmp", currentExt: "png", expectMatch: true},
		{name: "scan.jpg", content: tiffMagic, actual: "tiff", suggested: "tiff", currentExt: "jpg", expectMatch: true},
		{name: "unknown.png", content: []byte("not a known format"), expectMatch: false},
		{name: "empty.png", content: nil, expectMatch: false},
		{name: "late-magic.png", content: append(bytes.Repeat([]byte{0x00}, 5000), pngMagic...), expectMatch: false},
	}

	for _, item := range fixtures {
		testutil.WriteFile(t, filepath.Join(directory, item.name), item.content)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.Join(directory, "fake.png"), filepath.Join(directory, "link.png")); err != nil {
			t.Skipf("create symlink: %v", err)
		}
	}

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeBadExtensions,
	}, nil)
	if err != nil {
		t.Fatalf("scan bad extensions: %v", err)
	}

	findings := map[string]models.DuplicateScanBadExtension{}
	for _, entry := range result.BadExtensions {
		findings[filepath.Base(entry.Path)] = entry
	}
	for _, item := range fixtures {
		finding, found := findings[item.name]
		if item.expectMatch != found {
			t.Fatalf("%s: found=%v, want %v (all findings: %+v)", item.name, found, item.expectMatch, result.BadExtensions)
		}
		if !item.expectMatch {
			continue
		}
		if finding.ActualFormat != item.actual || finding.SuggestedExtension != item.suggested || finding.CurrentExtension != item.currentExt {
			t.Fatalf("%s: finding = %+v, want actual=%s suggested=%s current=%s", item.name, finding, item.actual, item.suggested, item.currentExt)
		}
		if finding.SizeBytes != int64(len(item.content)) {
			t.Fatalf("%s: size = %d, want %d", item.name, finding.SizeBytes, len(item.content))
		}
	}
	if _, found := findings["link.png"]; found {
		t.Fatalf("symlink must be skipped by badExtensions: %+v", result.BadExtensions)
	}
	if result.Totals.Matched != len(findings) {
		t.Fatalf("matched = %d, want %d", result.Totals.Matched, len(findings))
	}
}

func TestScanBadExtensionsCap(t *testing.T) {
	directory := t.TempDir()
	pdf := []byte("%PDF-1.4\n")
	testutil.WriteFile(t, filepath.Join(directory, "one.png"), pdf)
	testutil.WriteFile(t, filepath.Join(directory, "two.png"), pdf)
	testutil.WriteFile(t, filepath.Join(directory, "three.png"), pdf)

	result, err := Scan(context.Background(), models.DuplicateScanRequest{
		Directories: []string{directory},
		Mode:        models.ScanModeBadExtensions,
		MaxFiles:    2,
	}, nil)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(result.BadExtensions) != 2 {
		t.Fatalf("bad extensions = %d, want cap of 2", len(result.BadExtensions))
	}
	assertWarningContains(t, result.Warnings, "file cap of 2")
}

func TestNewScanModesAreReadOnly(t *testing.T) {
	directory := t.TempDir()
	testutil.WriteFile(t, filepath.Join(directory, "empty.txt"), nil)
	testutil.WriteFile(t, filepath.Join(directory, "stale.tmp"), []byte("temp"))
	testutil.WriteFile(t, filepath.Join(directory, "fake.png"), []byte("%PDF-1.7\n"))
	if err := os.MkdirAll(filepath.Join(directory, "empty-dir"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	before := snapshotTree(t, directory)

	modes := []string{
		models.ScanModeEmptyFiles,
		models.ScanModeEmptyFolders,
		models.ScanModeTemporaryFiles,
		models.ScanModeBadExtensions,
	}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			if _, err := Scan(context.Background(), models.DuplicateScanRequest{
				Directories: []string{directory},
				Mode:        mode,
			}, nil); err != nil {
				t.Fatalf("scan %s: %v", mode, err)
			}
		})
	}
	assertSnapshotUnchanged(t, before, snapshotTree(t, directory))
}

func assertWarningContains(t *testing.T, warnings []models.DuplicateScanWarning, fragment string) {
	t.Helper()

	for _, warning := range warnings {
		if strings.Contains(warning.Message, fragment) {
			return
		}
	}
	t.Fatalf("warnings = %+v, want one containing %q", warnings, fragment)
}
