package toolchain

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// statFile wraps os.Stat so callers can treat "missing" uniformly.
func statFile(path string) (os.FileInfo, error) {
	return os.Stat(path)
}

// fileWithContent reports whether path is a non-empty regular file. A zero-byte
// download left by an interrupted process must be repaired, not trusted.
func fileWithContent(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

// fileHasExactSize reports whether path is a regular file with exactly size
// bytes. Pinned model files use it as a cheap readiness check.
func fileHasExactSize(path string, size int64) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() == size
}

// directoryExists reports whether path is an existing directory.
func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// moveEntry renames one extracted entry into its final location. Extraction and
// installation both happen inside the toolchain folder, so a rename never
// crosses filesystems.
func moveEntry(sourcePath, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(destPath), err)
	}

	return os.Rename(sourcePath, destPath)
}

// withEnvironment returns base with the additions applied, replacing any
// existing value for the same key. A duplicate key in the child environment is
// ambiguous (getenv usually returns the first match), so the old entry is
// removed instead of appended.
func withEnvironment(base []string, additions map[string]string) []string {
	if len(additions) == 0 {
		return append([]string{}, base...)
	}

	keys := make([]string, 0, len(additions))
	overridden := make(map[string]struct{}, len(additions))
	for key := range additions {
		keys = append(keys, key)
		overridden[key] = struct{}{}
	}
	sort.Strings(keys)

	merged := make([]string, 0, len(base)+len(additions))
	for _, entry := range base {
		key, _, found := strings.Cut(entry, "=")
		if found {
			if _, skip := overridden[key]; skip {
				continue
			}
		}

		merged = append(merged, entry)
	}
	for _, key := range keys {
		merged = append(merged, key+"="+additions[key])
	}

	return merged
}
