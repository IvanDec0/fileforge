package duplicates

import (
	"os"
	"sort"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

type scanEntryCandidate struct {
	path       string
	kind       string
	linkTarget string
}

// collectScanEntries builds the immutable cleanup metadata for one finished
// scan. Only paths that appear in the scan's result sections are included, so
// cleanup cannot select an arbitrary file from the scanned folders. Each path
// is re-stated with Lstat so the fingerprint reflects the file at scan
// completion; missing or type-changed paths are dropped.
func collectScanEntries(result Result) []models.CleanupScanEntry {
	candidates := make([]scanEntryCandidate, 0)
	seen := make(map[string]struct{})
	add := func(path string, kind string, linkTarget string) {
		if path == "" {
			return
		}
		key := fsx.HostPathKey(path)
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, scanEntryCandidate{path: path, kind: kind, linkTarget: linkTarget})
	}

	for _, group := range result.Groups {
		for _, path := range group.Paths {
			add(path, models.CleanupKindFile, "")
		}
	}
	for _, group := range result.SimilarGroups {
		for _, member := range group.Members {
			add(member.Path, models.CleanupKindFile, "")
		}
	}
	for _, file := range result.BigFiles {
		add(file.Path, models.CleanupKindFile, "")
	}
	for _, file := range result.BrokenFiles {
		add(file.Path, models.CleanupKindFile, "")
	}
	for _, file := range result.EmptyFiles {
		add(file.Path, models.CleanupKindFile, "")
	}
	for _, folder := range result.EmptyFolders {
		add(folder.Path, models.CleanupKindDirectory, "")
	}
	for _, file := range result.TemporaryFiles {
		add(file.Path, models.CleanupKindFile, "")
	}
	for _, link := range result.InvalidSymlinks {
		add(link.Path, models.CleanupKindSymlink, link.Target)
	}
	for _, file := range result.BadExtensions {
		add(file.Path, models.CleanupKindFile, "")
	}

	entries := make([]models.CleanupScanEntry, 0, len(candidates))
	for _, candidate := range candidates {
		info, err := os.Lstat(candidate.path)
		if err != nil {
			continue
		}
		if candidate.kind == models.CleanupKindSymlink {
			if info.Mode()&os.ModeSymlink == 0 {
				continue
			}
			target := candidate.linkTarget
			if target == "" {
				if readTarget, readErr := os.Readlink(candidate.path); readErr == nil {
					target = readTarget
				}
			}
			if target == "" {
				continue
			}
			entries = append(entries, models.CleanupScanEntry{
				Path:       candidate.path,
				Kind:       models.CleanupKindSymlink,
				ModifiedAt: info.ModTime().UnixMilli(),
				Mode:       uint32(info.Mode().Perm()),
				LinkTarget: target,
			})
			continue
		}
		if candidate.kind == models.CleanupKindDirectory {
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				continue
			}
			entries = append(entries, models.CleanupScanEntry{
				Path:       candidate.path,
				Kind:       models.CleanupKindDirectory,
				ModifiedAt: info.ModTime().UnixMilli(),
				Mode:       uint32(info.Mode().Perm()),
			})
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		entries = append(entries, models.CleanupScanEntry{
			Path:       candidate.path,
			Kind:       models.CleanupKindFile,
			SizeBytes:  info.Size(),
			ModifiedAt: info.ModTime().UnixMilli(),
			Mode:       uint32(info.Mode().Perm()),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Path < entries[j].Path
	})

	return entries
}
