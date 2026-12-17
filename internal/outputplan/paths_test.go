package outputplan

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUniqueFilePathReturnsNaturalName(t *testing.T) {
	dir := t.TempDir()

	got, adjusted := UniqueFilePath(dir, "photo", "webp", map[string]struct{}{})
	want := filepath.Join(dir, "photo.webp")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if adjusted {
		t.Fatal("expected no adjustment for a free name")
	}
}

func TestUniqueFilePathSuffixesExistingFile(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "photo.webp")
	if err := os.WriteFile(existing, []byte("existing"), 0o644); err != nil {
		t.Fatalf("write existing file: %v", err)
	}

	got, adjusted := UniqueFilePath(dir, "photo", "webp", map[string]struct{}{})
	want := filepath.Join(dir, "photo-2.webp")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if !adjusted {
		t.Fatal("expected adjustment when the natural name exists")
	}

	second, adjusted := UniqueFilePath(dir, "photo", "webp", map[string]struct{}{})
	if second != want {
		t.Fatalf("expected stat-only planning to be deterministic, got %q", second)
	}
	if !adjusted {
		t.Fatal("expected adjustment on the second call")
	}
}

func TestUniqueFilePathSkipsUsedNames(t *testing.T) {
	dir := t.TempDir()
	used := map[string]struct{}{}
	MarkUsed(used, filepath.Join(dir, "photo.webp"))
	MarkUsed(used, filepath.Join(dir, "photo-2.webp"))

	got, adjusted := UniqueFilePath(dir, "photo", "webp", used)
	want := filepath.Join(dir, "photo-3.webp")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if !adjusted {
		t.Fatal("expected adjustment when names are reserved")
	}
}

func TestUniqueFilePathNormalizesExtension(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "scan.tiff"), []byte("existing"), 0o644); err != nil {
		t.Fatalf("write existing file: %v", err)
	}

	withDot, _ := UniqueFilePath(dir, "scan", ".TIFF", map[string]struct{}{})
	withoutDot, _ := UniqueFilePath(dir, "scan", "tiff", map[string]struct{}{})

	want := filepath.Join(dir, "scan-2.tiff")
	if withDot != want || withoutDot != want {
		t.Fatalf("expected %q from both spellings, got %q and %q", want, withDot, withoutDot)
	}
}

func TestUniqueDirPathReturnsNaturalName(t *testing.T) {
	dir := t.TempDir()

	got, adjusted := UniqueDirPath(dir, "pages", map[string]struct{}{})
	want := filepath.Join(dir, "pages")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if adjusted {
		t.Fatal("expected no adjustment for a free directory name")
	}
}

func TestUniqueDirPathSuffixesExistingDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "pages"), 0o755); err != nil {
		t.Fatalf("create existing directory: %v", err)
	}

	got, adjusted := UniqueDirPath(dir, "pages", map[string]struct{}{})
	want := filepath.Join(dir, "pages-2")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if !adjusted {
		t.Fatal("expected adjustment when the directory exists")
	}
}

func TestUniqueDirPathSkipsUsedNames(t *testing.T) {
	dir := t.TempDir()
	used := map[string]struct{}{}
	MarkUsed(used, filepath.Join(dir, "pages"))

	got, adjusted := UniqueDirPath(dir, "pages", used)
	want := filepath.Join(dir, "pages-2")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if !adjusted {
		t.Fatal("expected adjustment when the name is reserved")
	}
}

func TestUniqueFilePathKeepsCaseDistinctNamesOnPOSIX(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows filesystems are usually case-insensitive")
	}

	dir := t.TempDir()
	used := map[string]struct{}{}
	first, adjusted := UniqueFilePath(dir, "photo", "png", used)
	if adjusted {
		t.Fatal("expected the first name to be free")
	}
	MarkUsed(used, first)

	second, adjusted := UniqueFilePath(dir, "PHOTO", "png", used)
	if adjusted {
		t.Fatalf("expected a case-distinct POSIX name to stay free, got %q", second)
	}
}

func TestAutoOutputPathUsesNaturalNameNextToInput(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.wav")

	got, naturalBase, adjusted := AutoOutputPath(inputPath, "", "_converted", "mp3", "audio", map[string]struct{}{})
	want := filepath.Join(dir, "clip_converted.mp3")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if naturalBase != "clip_converted.mp3" {
		t.Fatalf("expected natural base %q, got %q", "clip_converted.mp3", naturalBase)
	}
	if adjusted {
		t.Fatal("expected no adjustment for a free name")
	}
}

func TestAutoOutputPathHonorsOutputDir(t *testing.T) {
	root := t.TempDir()
	outputDir := filepath.Join(root, "exports")
	inputPath := filepath.Join(root, "src", "clip.wav")

	got, naturalBase, adjusted := AutoOutputPath(inputPath, outputDir, "_normalized", "webm", "video", map[string]struct{}{})
	want := filepath.Join(outputDir, "clip_normalized.webm")
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
	if naturalBase != "clip_normalized.webm" {
		t.Fatalf("expected natural base %q, got %q", "clip_normalized.webm", naturalBase)
	}
	if adjusted {
		t.Fatal("expected no adjustment for a free name")
	}
}

func TestAutoOutputPathSuffixesCollisions(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.wav")
	used := map[string]struct{}{}
	MarkUsed(used, filepath.Join(dir, "clip_converted.mp3"))

	got, naturalBase, adjusted := AutoOutputPath(inputPath, "", "_converted", "mp3", "audio", used)
	want := filepath.Join(dir, "clip_converted-2.mp3")
	if got != want {
		t.Fatalf("expected collision-safe path %q, got %q", want, got)
	}
	if naturalBase != "clip_converted.mp3" {
		t.Fatalf("expected natural base %q, got %q", "clip_converted.mp3", naturalBase)
	}
	if !adjusted {
		t.Fatal("expected adjustment when the natural name is reserved")
	}
}

func TestAutoOutputPathSkipsReservedInputPath(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "clip.wav")
	used := ReserveInputPaths([]string{inputPath})

	got, naturalBase, adjusted := AutoOutputPath(inputPath, "", "", "wav", "audio", used)
	want := filepath.Join(dir, "clip-2.wav")
	if got != want {
		t.Fatalf("expected reserved input path to force %q, got %q", want, got)
	}
	if naturalBase != "clip.wav" {
		t.Fatalf("expected natural base %q, got %q", "clip.wav", naturalBase)
	}
	if !adjusted {
		t.Fatal("expected adjustment when the output would overwrite an input")
	}
}

func TestAutoOutputPathFallsBackWhenStemIsEmpty(t *testing.T) {
	dir := t.TempDir()
	inputPath := filepath.Join(dir, ".wav")

	got, naturalBase, adjusted := AutoOutputPath(inputPath, "", "_copy", "mp3", "audio", map[string]struct{}{})
	want := filepath.Join(dir, "audio_copy.mp3")
	if got != want {
		t.Fatalf("expected fallback name %q, got %q", want, got)
	}
	if naturalBase != "audio_copy.mp3" {
		t.Fatalf("expected natural base %q, got %q", "audio_copy.mp3", naturalBase)
	}
	if adjusted {
		t.Fatal("expected no adjustment for a free fallback name")
	}
}
