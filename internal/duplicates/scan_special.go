package duplicates

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"fileforge-desktop/internal/models"
)

const (
	// specialProgressEvery throttles walking progress events for the report
	// modes so a large folder emits tens of events instead of one per entry.
	specialProgressEvery = 256
)

// temporarySuffixes is the conservative temporary-file suffix list. It is
// deliberately narrow: a broad name such as ".cache" would flag ordinary data
// files, and every match here is an explicit temporary/download artifact. A
// trailing "~" matches editor backup names such as "notes.txt~".
var temporarySuffixes = []string{
	".tmp",
	".temp",
	".bak",
	".old",
	".part",
	".partial",
	".crdownload",
	".download",
	"~",
	".swp",
}

// TemporarySuffixes returns a copy of the suffix list used by temporaryFiles.
// The plan warning and README document the same list.
func TemporarySuffixes() []string {
	return append([]string(nil), temporarySuffixes...)
}

// symlinkInspectionSupported reports whether the platform can inspect
// symlinks safely. It is a variable so tests can exercise the graceful
// unsupported-platform warning.
var symlinkInspectionSupported = func() bool {
	return runtime.GOOS != "windows"
}

func symlinksSupported() bool {
	return symlinkInspectionSupported()
}

// temporaryFileSuffix reports whether name ends with one of the conservative
// temporary suffixes. Matching is case-insensitive.
func temporaryFileSuffix(name string) (string, bool) {
	lower := strings.ToLower(name)
	for _, suffix := range temporarySuffixes {
		if strings.HasSuffix(lower, suffix) {
			return suffix, true
		}
	}

	return "", false
}

func isSymlinkLoopError(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())

	return strings.Contains(message, "too many levels of symbolic links") ||
		strings.Contains(message, "too many symbolic links") ||
		strings.Contains(message, "symbolic link loop")
}

func fileCapWarning(limit int) string {
	return fmt.Sprintf("stopped after the file cap of %d files; some matching files were not reported", limit)
}

var errSpecialCapReached = errors.New("duplicates: special scan cap reached")

// specialWalker walks the requested folders once without following symlinks.
// It enforces the recursive and ignored-directory rules of walkFiles while
// letting each report mode decide which non-directory entries it counts.
type specialWalker struct {
	ctx                 context.Context
	plan                scanPlan
	emit                func(models.JobProgress)
	includeIgnoredFiles bool
	capMessage          string
	warnings            []models.DuplicateScanWarning
	inspected           int
	capReached          bool
}

func (w *specialWalker) run(onEntry func(path string, entry fs.DirEntry) error) error {
	for _, root := range w.plan.directories {
		walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if ctxErr := w.ctx.Err(); ctxErr != nil {
				return ctxErr
			}

			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					w.warnings = append(w.warnings, models.DuplicateScanWarning{Path: path, Message: "the path changed during the scan"})
					if entry != nil && entry.IsDir() {
						return fs.SkipDir
					}

					return nil
				}
				w.warnings = append(w.warnings, models.DuplicateScanWarning{
					Path:    path,
					Message: fmt.Sprintf("could not inspect path: %v", err),
				})
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}

				return nil
			}

			if entry.IsDir() {
				if path == root {
					return nil
				}
				if !w.plan.recursive || isIgnoredName(entry.Name()) {
					return fs.SkipDir
				}

				return nil
			}

			if !w.includeIgnoredFiles && isIgnoredName(entry.Name()) {
				return nil
			}

			return onEntry(path, entry)
		})
		if walkErr != nil {
			if ctxErr := w.ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if errors.Is(walkErr, errSpecialCapReached) {
				return nil
			}
			w.warnings = append(w.warnings, models.DuplicateScanWarning{
				Path:    root,
				Message: fmt.Sprintf("could not scan folder: %v", walkErr),
			})
		}
	}

	return nil
}

func (w *specialWalker) noteInspected() {
	w.inspected++
	if w.inspected%specialProgressEvery == 0 {
		w.emit(models.JobProgress{
			Current: w.inspected,
			Stage:   StageWalking,
			Message: fmt.Sprintf("Inspected %d entries", w.inspected),
		})
	}
}

func (w *specialWalker) hitCap() error {
	w.capReached = true

	return errSpecialCapReached
}

func (w *specialWalker) finishWarnings() []models.DuplicateScanWarning {
	warnings := w.warnings
	if w.capReached && w.capMessage != "" {
		warnings = append(warnings, models.DuplicateScanWarning{Message: w.capMessage})
	}

	return warnings
}

// scanEmptyFiles reports regular 0-byte files. Folders and symlinks are never
// reported, and the request minimum size is ignored because zero is the
// finding condition.
func scanEmptyFiles(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
	result := newResult(plan.mode)
	result.Warnings = append(result.Warnings, plan.warnings...)
	emit(models.JobProgress{Stage: StageWalking, Message: "Scanning folders"})

	walker := &specialWalker{
		ctx:        ctx,
		plan:       plan,
		emit:       emit,
		capMessage: fileCapWarning(plan.maxFiles),
	}
	walkErr := walker.run(func(path string, entry fs.DirEntry) error {
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			walker.warnings = append(walker.warnings, models.DuplicateScanWarning{
				Path:    path,
				Message: fmt.Sprintf("could not inspect file: %v", err),
			})

			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		walker.noteInspected()
		if info.Size() != 0 || !plan.acceptsExtension(entry.Name()) {
			return nil
		}
		if plan.maxFiles > 0 && len(result.EmptyFiles) >= plan.maxFiles {
			return walker.hitCap()
		}
		result.EmptyFiles = append(result.EmptyFiles, models.DuplicateScanEmptyFile{
			Path:      path,
			Directory: filepath.Dir(path),
		})

		return nil
	})
	result.Warnings = append(result.Warnings, walker.finishWarnings()...)
	result.Totals.FilesScanned = walker.inspected
	result.Totals.Matched = len(result.EmptyFiles)
	sortWarnings(result.Warnings)
	if walkErr != nil {
		return result, walkErr
	}

	emit(models.JobProgress{
		Current: result.Totals.FilesScanned,
		Total:   result.Totals.FilesScanned,
		Stage:   StageDone,
		Message: resultMessage(result),
	})

	return result, nil
}

// scanTemporaryFiles reports regular files whose lowercase name ends with one
// of the conservative temporary suffixes. Hidden files inside non-hidden
// folders are included because editor swap files are usually dotfiles; hidden
// folders are still skipped.
func scanTemporaryFiles(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
	result := newResult(plan.mode)
	result.Warnings = append(result.Warnings, plan.warnings...)
	emit(models.JobProgress{Stage: StageWalking, Message: "Scanning folders"})

	walker := &specialWalker{
		ctx:                 ctx,
		plan:                plan,
		emit:                emit,
		includeIgnoredFiles: true,
		capMessage:          fileCapWarning(plan.maxFiles),
	}
	walkErr := walker.run(func(path string, entry fs.DirEntry) error {
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			walker.warnings = append(walker.warnings, models.DuplicateScanWarning{
				Path:    path,
				Message: fmt.Sprintf("could not inspect file: %v", err),
			})

			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		walker.noteInspected()
		suffix, matched := temporaryFileSuffix(entry.Name())
		if !matched || !plan.acceptsExtension(entry.Name()) {
			return nil
		}
		if plan.maxFiles > 0 && len(result.TemporaryFiles) >= plan.maxFiles {
			return walker.hitCap()
		}
		result.TemporaryFiles = append(result.TemporaryFiles, models.DuplicateScanTemporaryFile{
			Path:      path,
			Directory: filepath.Dir(path),
			Suffix:    suffix,
			SizeBytes: info.Size(),
		})
		result.Totals.BytesScanned += info.Size()

		return nil
	})
	result.Warnings = append(result.Warnings, walker.finishWarnings()...)
	result.Totals.FilesScanned = walker.inspected
	result.Totals.Matched = len(result.TemporaryFiles)
	sortWarnings(result.Warnings)
	if walkErr != nil {
		return result, walkErr
	}

	emit(models.JobProgress{
		Current: result.Totals.FilesScanned,
		Total:   result.Totals.FilesScanned,
		Stage:   StageDone,
		Message: resultMessage(result),
	})

	return result, nil
}

// scanInvalidSymlinks reports symbolic links whose target cannot be stat'ed.
// The walk never follows links: entry.Type() is the link type from Lstat, the
// target is read with os.Readlink and only the final os.Stat probe follows it.
// Permission errors become warnings instead of findings.
func scanInvalidSymlinks(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
	result := newResult(plan.mode)
	result.Warnings = append(result.Warnings, plan.warnings...)
	emit(models.JobProgress{Stage: StageWalking, Message: "Scanning folders"})

	if !symlinksSupported() {
		result.Warnings = append(result.Warnings, models.DuplicateScanWarning{
			Code:    models.WarningCodeSymlinkUnsupported,
			Message: "symlink inspection is not supported on this platform; no symlinks were checked",
		})
		sortWarnings(result.Warnings)
		emit(models.JobProgress{Stage: StageDone, Message: resultMessage(result)})

		return result, nil
	}

	walker := &specialWalker{
		ctx:                 ctx,
		plan:                plan,
		emit:                emit,
		includeIgnoredFiles: true,
		capMessage:          fmt.Sprintf("stopped after the symlink cap of %d links; some invalid symlinks were not reported", plan.maxFiles),
	}
	walkErr := walker.run(func(path string, entry fs.DirEntry) error {
		if entry.Type()&fs.ModeSymlink == 0 {
			return nil
		}
		if _, err := entry.Info(); err != nil {
			walker.warnings = append(walker.warnings, models.DuplicateScanWarning{
				Path:    path,
				Message: fmt.Sprintf("could not inspect symlink: %v", err),
			})

			return nil
		}
		walker.noteInspected()
		target, readErr := os.Readlink(path)
		if readErr != nil {
			walker.warnings = append(walker.warnings, models.DuplicateScanWarning{
				Path:    path,
				Message: fmt.Sprintf("could not read symlink: %v", readErr),
			})

			return nil
		}

		_, statErr := os.Stat(path)
		if statErr == nil {
			return nil
		}
		if errors.Is(statErr, fs.ErrPermission) {
			walker.warnings = append(walker.warnings, models.DuplicateScanWarning{
				Path:    path,
				Message: fmt.Sprintf("could not inspect symlink target: %v", statErr),
			})

			return nil
		}

		reason := models.SymlinkReasonUnresolvable
		switch {
		case isSymlinkLoopError(statErr):
			reason = models.SymlinkReasonLoop
		case errors.Is(statErr, os.ErrNotExist), strings.Contains(strings.ToLower(statErr.Error()), "not a directory"):
			reason = models.SymlinkReasonBroken
		}
		if plan.maxFiles > 0 && len(result.InvalidSymlinks) >= plan.maxFiles {
			return walker.hitCap()
		}
		result.InvalidSymlinks = append(result.InvalidSymlinks, models.DuplicateScanInvalidSymlink{
			Path:   path,
			Target: target,
			Reason: reason,
		})

		return nil
	})
	result.Warnings = append(result.Warnings, walker.finishWarnings()...)
	result.Totals.FilesScanned = walker.inspected
	result.Totals.Matched = len(result.InvalidSymlinks)
	sortWarnings(result.Warnings)
	if walkErr != nil {
		return result, walkErr
	}

	emit(models.JobProgress{
		Current: result.Totals.FilesScanned,
		Total:   result.Totals.FilesScanned,
		Stage:   StageDone,
		Message: resultMessage(result),
	})

	return result, nil
}

// extensionAllowedFormats maps a known extension to the detected formats that
// are acceptable for it. Extensions missing from this table are skipped by
// badExtensions so unknown or ambiguous names never produce false positives.
var extensionAllowedFormats = map[string][]string{
	"jpg":  {"jpeg"},
	"jpeg": {"jpeg"},
	"jpe":  {"jpeg"},
	"png":  {"png"},
	"gif":  {"gif"},
	"webp": {"webp"},
	"bmp":  {"bmp"},
	"tif":  {"tiff"},
	"tiff": {"tiff"},
	"pdf":  {"pdf"},
	"zip":  {"zip"},
	"docx": {"zip"},
	"xlsx": {"zip"},
	"pptx": {"zip"},
	"epub": {"zip"},
	"odt":  {"zip"},
	"ods":  {"zip"},
	"odp":  {"zip"},
	"jar":  {"zip"},
	"mp4":  {"mp4", "mov"},
	"m4v":  {"mp4"},
	"mov":  {"mov", "mp4"},
	"3gp":  {"mp4"},
	"m4a":  {"m4a"},
	"heic": {"heic"},
	"heif": {"heic"},
	"avif": {"avif"},
	"mkv":  {"mkv"},
	"webm": {"webm"},
	"avi":  {"avi"},
	"mp3":  {"mp3"},
	"ogg":  {"ogg"},
	"oga":  {"ogg"},
	"opus": {"ogg"},
	"flac": {"flac"},
	"wav":  {"wav"},
	"7z":   {"7z"},
	"rar":  {"rar"},
	"gz":   {"gzip"},
	"tgz":  {"gzip"},
	"tar":  {"tar"},
}

var canonicalFormatExtension = map[string]string{
	"jpeg": "jpg",
	"png":  "png",
	"gif":  "gif",
	"webp": "webp",
	"bmp":  "bmp",
	"tiff": "tiff",
	"pdf":  "pdf",
	"zip":  "zip",
	"mp4":  "mp4",
	"mov":  "mov",
	"m4a":  "m4a",
	"heic": "heic",
	"avif": "avif",
	"mkv":  "mkv",
	"webm": "webm",
	"avi":  "avi",
	"mp3":  "mp3",
	"ogg":  "ogg",
	"flac": "flac",
	"wav":  "wav",
	"7z":   "7z",
	"rar":  "rar",
	"gzip": "gz",
	"tar":  "tar",
}

func formatAllowed(format string, allowed []string) bool {
	for _, candidate := range allowed {
		if candidate == format {
			return true
		}
	}

	return false
}

// detectLeadingFormat sniffs a known container/imagic from at most the leading
// bytes of a file. Unknown or low-confidence content returns ok=false so the
// caller can skip it instead of guessing.
func detectLeadingFormat(data []byte) (string, bool) {
	if len(data) == 0 {
		return "", false
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "jpeg", true
	}
	if len(data) >= 8 && data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4E && data[3] == 0x47 &&
		data[4] == 0x0D && data[5] == 0x0A && data[6] == 0x1A && data[7] == 0x0A {
		return "png", true
	}
	if len(data) >= 6 {
		header := string(data[:6])
		if header == "GIF87a" || header == "GIF89a" {
			return "gif", true
		}
	}
	if len(data) >= 2 && data[0] == 'B' && data[1] == 'M' && looksLikeBMP(data) {
		return "bmp", true
	}
	if len(data) >= 4 {
		if (data[0] == 'I' && data[1] == 'I' && data[2] == 0x2A && data[3] == 0x00) ||
			(data[0] == 'M' && data[1] == 'M' && data[2] == 0x00 && data[3] == 0x2A) {
			return "tiff", true
		}
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" {
		switch string(data[8:12]) {
		case "WEBP":
			return "webp", true
		case "WAVE":
			return "wav", true
		case "AVI ":
			return "avi", true
		}
	}
	if len(data) >= 5 && string(data[:5]) == "%PDF-" {
		return "pdf", true
	}
	if len(data) >= 4 && data[0] == 'P' && data[1] == 'K' &&
		((data[2] == 3 && data[3] == 4) || (data[2] == 5 && data[3] == 6) || (data[2] == 7 && data[3] == 8)) {
		return "zip", true
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" {
		return detectISOBaseMedia(data[8:12])
	}
	if len(data) >= 4 && data[0] == 0x1A && data[1] == 0x45 && data[2] == 0xDF && data[3] == 0xA3 {
		return detectEBML(data)
	}
	if len(data) >= 3 && data[0] == 'I' && data[1] == 'D' && data[2] == '3' {
		return "mp3", true
	}
	if len(data) >= 3 && data[0] == 0xFF && isMP3FrameHeader(data) {
		return "mp3", true
	}
	if len(data) >= 4 && string(data[:4]) == "OggS" {
		return "ogg", true
	}
	if len(data) >= 4 && string(data[:4]) == "fLaC" {
		return "flac", true
	}
	if len(data) >= 6 && data[0] == 0x37 && data[1] == 0x7A && data[2] == 0xBC &&
		data[3] == 0xAF && data[4] == 0x27 && data[5] == 0x1C {
		return "7z", true
	}
	if len(data) >= 7 && string(data[:5]) == "Rar!" && data[5] == 0x1A && data[6] == 0x07 {
		return "rar", true
	}
	if len(data) >= 2 && data[0] == 0x1F && data[1] == 0x8B {
		return "gzip", true
	}
	if len(data) >= 262 && string(data[257:262]) == "ustar" {
		return "tar", true
	}

	return "", false
}

func looksLikeBMP(data []byte) bool {
	if len(data) < 18 {
		return false
	}
	if data[6] != 0 || data[7] != 0 || data[8] != 0 || data[9] != 0 {
		return false
	}
	switch binary.LittleEndian.Uint32(data[14:18]) {
	case 12, 40, 52, 56, 64, 108, 124:
		return true
	default:
		return false
	}
}

func detectISOBaseMedia(brandBytes []byte) (string, bool) {
	brand := strings.ToLower(strings.TrimSpace(string(brandBytes)))
	switch {
	case brand == "qt":
		return "mov", true
	case brand == "m4a" || brand == "m4b":
		return "m4a", true
	case brand == "avif" || brand == "avis":
		return "avif", true
	case brand == "heic" || brand == "heix" || brand == "hevc" || brand == "hevx" || brand == "mif1" || brand == "msf1":
		return "heic", true
	case brand == "isom" || brand == "iso2" || brand == "mp41" || brand == "mp42" || brand == "avc1" ||
		brand == "dash" || brand == "m4v" || strings.HasPrefix(brand, "3gp"):
		return "mp4", true
	default:
		return "", false
	}
}

func detectEBML(data []byte) (string, bool) {
	limit := len(data)
	if limit > 512 {
		limit = 512
	}
	window := string(data[:limit])
	lower := strings.ToLower(window)
	switch {
	case strings.Contains(lower, "webm"):
		return "webm", true
	case strings.Contains(lower, "matroska"):
		return "mkv", true
	default:
		return "", false
	}
}

// isMP3FrameHeader checks an MPEG audio frame sync plus Layer III markers and
// rejects the all-ones bitrate/sample-rate sentinels, so random binary that
// starts with 0xFF is not confidently called MP3.
func isMP3FrameHeader(data []byte) bool {
	if len(data) < 3 {
		return false
	}
	if data[0] != 0xFF || (data[1]&0xE0) != 0xE0 {
		return false
	}
	if (data[1] & 0x06) != 0x02 {
		return false
	}
	if (data[2]&0xF0) == 0xF0 || (data[2]&0x0C) == 0x0C {
		return false
	}

	return true
}

// scanBadExtensions compares the leading-byte format of known extensions
// against the declared extension. Unknown extensions and unknown content are
// skipped, and the file is never read past MaxSniffBytes.
func scanBadExtensions(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
	result := newResult(plan.mode)
	result.Warnings = append(result.Warnings, plan.warnings...)
	emit(models.JobProgress{Stage: StageWalking, Message: "Scanning folders"})

	walker := &specialWalker{
		ctx:        ctx,
		plan:       plan,
		emit:       emit,
		capMessage: fileCapWarning(plan.maxFiles),
	}
	buffer := make([]byte, MaxSniffBytes)
	walkErr := walker.run(func(path string, entry fs.DirEntry) error {
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		extension := extensionOf(path)
		allowed, known := extensionAllowedFormats[extension]
		if !known {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			walker.warnings = append(walker.warnings, models.DuplicateScanWarning{
				Path:    path,
				Message: fmt.Sprintf("could not inspect file: %v", err),
			})

			return nil
		}
		if !info.Mode().IsRegular() || info.Size() == 0 || !plan.acceptsExtension(entry.Name()) {
			return nil
		}
		walker.noteInspected()

		readSize := int64(len(buffer))
		if info.Size() < readSize {
			readSize = info.Size()
		}
		file, openErr := os.Open(path)
		if openErr != nil {
			walker.warnings = append(walker.warnings, models.DuplicateScanWarning{
				Path:    path,
				Message: fmt.Sprintf("could not read file: %v", openErr),
			})

			return nil
		}
		n, readErr := io.ReadFull(file, buffer[:readSize])
		_ = file.Close()
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			walker.warnings = append(walker.warnings, models.DuplicateScanWarning{
				Path:    path,
				Message: fmt.Sprintf("could not read file: %v", readErr),
			})

			return nil
		}
		actual, detected := detectLeadingFormat(buffer[:n])
		if !detected || formatAllowed(actual, allowed) {
			return nil
		}
		if plan.maxFiles > 0 && len(result.BadExtensions) >= plan.maxFiles {
			return walker.hitCap()
		}
		suggested := canonicalFormatExtension[actual]
		if suggested == "" {
			suggested = actual
		}
		result.BadExtensions = append(result.BadExtensions, models.DuplicateScanBadExtension{
			Path:               path,
			CurrentExtension:   extension,
			ActualFormat:       actual,
			SuggestedExtension: suggested,
			SizeBytes:          info.Size(),
		})

		return nil
	})
	result.Warnings = append(result.Warnings, walker.finishWarnings()...)
	result.Totals.FilesScanned = walker.inspected
	result.Totals.Matched = len(result.BadExtensions)
	sortWarnings(result.Warnings)
	if walkErr != nil {
		return result, walkErr
	}

	emit(models.JobProgress{
		Current: result.Totals.FilesScanned,
		Total:   result.Totals.FilesScanned,
		Stage:   StageDone,
		Message: resultMessage(result),
	})

	return result, nil
}

// emptyFolderScan computes emptiness bottom-up. The scanned root itself is
// never reported: removing the folder the user picked would be surprising and
// makes the scan root unusable for a follow-up scan. Nested folders are
// reported deepest first so a cleanup can remove children before parents.
type emptyFolderScan struct {
	ctx            context.Context
	plan           scanPlan
	emit           func(models.JobProgress)
	findings       []models.DuplicateScanEmptyFolder
	warnings       []models.DuplicateScanWarning
	foldersScanned int
	capReached     bool
}

func (s *emptyFolderScan) noteFolder() {
	s.foldersScanned++
	if s.foldersScanned%specialProgressEvery == 0 {
		s.emit(models.JobProgress{
			Current: s.foldersScanned,
			Stage:   StageWalking,
			Message: fmt.Sprintf("Inspected %d folders", s.foldersScanned),
		})
	}
}

func (s *emptyFolderScan) appendFinding(path string, depth int) error {
	if s.plan.maxFiles > 0 && len(s.findings) >= s.plan.maxFiles {
		s.capReached = true

		return errSpecialCapReached
	}
	s.findings = append(s.findings, models.DuplicateScanEmptyFolder{Path: path, Depth: depth})

	return nil
}

// inspect returns whether path is empty after considering children. Any entry
// that is not a directory (file, symlink, special) makes the folder non-empty,
// and an excluded directory also makes its parent non-empty because it still
// exists on disk and would block removal.
func (s *emptyFolderScan) inspect(path string, depth int) (bool, error) {
	if err := s.ctx.Err(); err != nil {
		return false, err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		message := fmt.Sprintf("could not inspect folder: %v", err)
		if errors.Is(err, os.ErrNotExist) {
			message = "the path changed during the scan"
		}
		s.warnings = append(s.warnings, models.DuplicateScanWarning{Path: path, Message: message})

		return false, nil
	}
	s.noteFolder()

	empty := true
	for _, entry := range entries {
		if !entry.IsDir() {
			empty = false
			continue
		}
		if isIgnoredName(entry.Name()) {
			empty = false
			continue
		}
		childEmpty, childErr := s.inspect(filepath.Join(path, entry.Name()), depth+1)
		if childErr != nil {
			return false, childErr
		}
		if !childEmpty {
			empty = false
		}
	}
	if empty && depth >= 1 {
		if err := s.appendFinding(path, depth); err != nil {
			return false, err
		}
	}

	return empty, nil
}

// inspectShallow handles a non-recursive emptyFolders request: only direct
// subfolders of each root are checked, and only when they contain no entries
// at all.
func (s *emptyFolderScan) inspectShallow(root string) error {
	if err := s.ctx.Err(); err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		message := fmt.Sprintf("could not inspect folder: %v", err)
		if errors.Is(err, os.ErrNotExist) {
			message = "the path changed during the scan"
		}
		s.warnings = append(s.warnings, models.DuplicateScanWarning{Path: root, Message: message})

		return nil
	}
	for _, entry := range entries {
		if !entry.IsDir() || isIgnoredName(entry.Name()) {
			continue
		}
		childPath := filepath.Join(root, entry.Name())
		children, childErr := os.ReadDir(childPath)
		if childErr != nil {
			s.warnings = append(s.warnings, models.DuplicateScanWarning{
				Path:    childPath,
				Message: fmt.Sprintf("could not inspect folder: %v", childErr),
			})
			continue
		}
		s.noteFolder()
		if len(children) != 0 {
			continue
		}
		if err := s.appendFinding(childPath, 1); err != nil {
			return err
		}
	}

	return nil
}

func scanEmptyFolders(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
	result := newResult(plan.mode)
	result.Warnings = append(result.Warnings, plan.warnings...)
	emit(models.JobProgress{Stage: StageWalking, Message: "Scanning folders"})

	scan := &emptyFolderScan{ctx: ctx, plan: plan, emit: emit}
	var scanErr error
	for _, root := range plan.directories {
		if plan.recursive {
			_, scanErr = scan.inspect(root, 0)
		} else {
			scanErr = scan.inspectShallow(root)
		}
		if scanErr != nil {
			if errors.Is(scanErr, errSpecialCapReached) {
				break
			}

			result.Warnings = append(result.Warnings, scan.warnings...)
			result.Totals.FoldersScanned = scan.foldersScanned
			sortWarnings(result.Warnings)
			return result, scanErr
		}
	}

	sort.Slice(scan.findings, func(i, j int) bool {
		if scan.findings[i].Depth != scan.findings[j].Depth {
			return scan.findings[i].Depth > scan.findings[j].Depth
		}

		return scan.findings[i].Path < scan.findings[j].Path
	})
	result.EmptyFolders = scan.findings
	result.Warnings = append(result.Warnings, scan.warnings...)
	if scan.capReached {
		result.Warnings = append(result.Warnings, models.DuplicateScanWarning{
			Message: fmt.Sprintf("stopped after the folder cap of %d folders; some folders were not scanned", plan.maxFiles),
		})
	}
	result.Totals.FilesScanned = 0
	result.Totals.FoldersScanned = scan.foldersScanned
	result.Totals.Matched = len(result.EmptyFolders)
	sortWarnings(result.Warnings)

	emit(models.JobProgress{
		Current: result.Totals.FoldersScanned,
		Total:   result.Totals.FoldersScanned,
		Stage:   StageDone,
		Message: resultMessage(result),
	})

	return result, nil
}
