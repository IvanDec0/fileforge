// Package cleanup plans and executes explicit, undoable Library cleanup
// actions over a recent read-only scan. The only supported action is moving
// selected files and symlinks to the app Trash (plus removing empty folders
// that Restore recreates); every operation is recorded in jobhistory so the
// existing Trash and history panel can restore it. Nothing is permanently
// deleted, symlinks are never followed, and fingerprints are re-checked before
// every change.
package cleanup

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	// MaxPlanPreviewItems bounds the Items preview returned by PlanCleanup.
	MaxPlanPreviewItems = 200
	// MaxCleanupItems bounds how many items one cleanup request may process.
	MaxCleanupItems = 10_000
)

// ScanProvider returns the immutable metadata of a finished scan. The
// duplicates service implements it over its in-memory scan registry.
type ScanProvider interface {
	CleanupSnapshot(scanID string) (models.CleanupScanSnapshot, bool)
}

// Config configures a cleanup service.
type Config struct {
	// Scans resolves a recent scan id to its cleanup metadata.
	Scans ScanProvider
	// History records the trash entry so Restore and EmptyTrash work.
	History *jobhistory.Store
}

// Service plans and executes library cleanups against one jobhistory store.
type Service struct {
	scans   ScanProvider
	history *jobhistory.Store

	// execMu serializes cleanup executions so two RPCs cannot interleave
	// stat/move/record steps. Plan remains read-only and lock-free.
	execMu sync.Mutex
}

// NewService builds a cleanup service.
func NewService(cfg Config) *Service {
	return &Service{scans: cfg.Scans, history: cfg.History}
}

type actionableItem struct {
	entry models.CleanupScanEntry
	depth int
}

type preparedCleanup struct {
	snapshot models.CleanupScanSnapshot
	action   string
	items    []actionableItem
	skipped  []models.CleanupSkippedItem
}

// Plan validates the request, resolves selection policies and reference
// protection, and re-stats every candidate without writing anything. Skipped
// items are reported as warnings; Items is a bounded preview.
func (s *Service) Plan(request models.CleanupRequest) models.CleanupPlanResponse {
	response := models.CleanupPlanResponse{
		Action:   models.CleanupActionTrash,
		Items:    []models.CleanupItem{},
		Warnings: []models.CleanupWarning{},
		MaxItems: MaxCleanupItems,
	}

	prepared, code, message := s.prepare(request)
	if code != "" {
		response.Code = code
		response.Message = message

		return response
	}

	response.Success = true
	response.ScanID = prepared.snapshot.ScanID
	response.Action = prepared.action
	response.TotalItems = len(prepared.items)
	previewCount := len(prepared.items)
	if previewCount > MaxPlanPreviewItems {
		previewCount = MaxPlanPreviewItems
		response.ItemsTruncated = true
	}
	for index, candidate := range prepared.items {
		if candidate.entry.Kind == models.CleanupKindFile {
			response.TotalBytes += candidate.entry.SizeBytes
		}
		if index < previewCount {
			response.Items = append(response.Items, cleanupItemFromEntry(candidate.entry))
		}
	}
	response.Warnings = warningsFromSkipped(prepared.skipped)
	if response.TotalItems == 0 {
		response.Message = "Nothing to clean up: every selected item was skipped."
	} else {
		response.Message = fmt.Sprintf(
			"Ready to move %d %s (%s) to the app Trash; undo is available from Trash and history.",
			response.TotalItems,
			pluralize("item", response.TotalItems),
			formatBytes(response.TotalBytes),
		)
	}

	return response
}

// Execute re-validates the request and moves the actionable items to the app
// Trash, recording one history entry for Restore. Errors are reported through
// the typed Code/Message fields; per-item skips are returned in Skipped.
func (s *Service) Execute(request models.CleanupRequest) models.CleanupExecuteResponse {
	response := models.CleanupExecuteResponse{
		Action:   models.CleanupActionTrash,
		Trashed:  []models.CleanupItem{},
		Skipped:  []models.CleanupSkippedItem{},
		Warnings: []models.CleanupWarning{},
		MaxItems: MaxCleanupItems,
	}
	if s == nil || s.history == nil {
		response.Code = models.CleanupCodeUnavailable
		response.Message = "the cleanup service is not available"

		return response
	}

	s.execMu.Lock()
	defer s.execMu.Unlock()

	prepared, code, message := s.prepare(request)
	if code != "" {
		response.Code = code
		response.Message = message

		return response
	}
	response.ScanID = prepared.snapshot.ScanID
	response.Action = prepared.action
	skipped := append([]models.CleanupSkippedItem{}, prepared.skipped...)
	if len(prepared.items) == 0 {
		response.Success = true
		response.Skipped = ensureNonNilSkipped(skipped)
		response.Message = nothingMovedMessage(len(skipped))

		return response
	}

	historyItems := make([]jobhistory.CleanupTrashItem, 0, len(prepared.items))
	for _, candidate := range prepared.items {
		historyItems = append(historyItems, jobhistory.CleanupTrashItem{
			Path:       candidate.entry.Path,
			Kind:       candidate.entry.Kind,
			SizeBytes:  candidate.entry.SizeBytes,
			ModifiedAt: candidate.entry.ModifiedAt,
			Mode:       candidate.entry.Mode,
			LinkTarget: candidate.entry.LinkTarget,
		})
	}

	entryID, idErr := newCleanupID()
	if idErr != nil {
		response.Code = models.CleanupCodeExecuteFailed
		response.Message = fmt.Sprintf("the cleanup could not start: %v", idErr)

		return response
	}
	outcomes, moveErr := s.history.MoveCleanupToTrash(entryID, jobhistory.CleanupToolID, historyItems)
	if moveErr != nil {
		response.Code = models.CleanupCodeExecuteFailed
		response.Message = fmt.Sprintf("the cleanup could not start: %v", moveErr)
		response.Skipped = ensureNonNilSkipped(skipped)

		return response
	}

	for _, outcome := range outcomes {
		if outcome.Moved {
			item := models.CleanupItem{
				Path:      outcome.Path,
				Kind:      normalizeItemKind(outcome.Kind),
				SizeBytes: outcome.FileSize,
			}
			if item.Kind != models.CleanupKindFile {
				item.SizeBytes = 0
			}
			response.Trashed = append(response.Trashed, item)
			response.TrashedCount++
			switch item.Kind {
			case models.CleanupKindDirectory:
				response.TrashedDirs++
			case models.CleanupKindSymlink:
				response.TrashedSymlinks++
			default:
				response.TrashedBytes += outcome.FileSize
			}
			continue
		}
		if outcome.Skipped {
			skipped = append(skipped, models.CleanupSkippedItem{
				Path:   outcome.Path,
				Kind:   normalizeItemKind(outcome.Kind),
				Code:   skipCodeForReason(outcome.Reason),
				Reason: outcome.Reason,
			})
		}
	}
	sortSkipped(skipped)
	response.Skipped = ensureNonNilSkipped(skipped)
	response.Success = true

	if response.TrashedCount == 0 {
		response.Message = nothingMovedMessage(len(skipped))

		return response
	}
	response.HistoryEntryID = entryID
	response.Message = fmt.Sprintf(
		"Moved %d %s (%s) to the app Trash; restore from Trash and history.",
		response.TrashedCount,
		pluralize("item", response.TrashedCount),
		formatBytes(response.TrashedBytes),
	)

	return response
}

// prepare validates the request and returns the actionable items plus skipped
// items. A non-empty failure code means the request itself is rejected.
func (s *Service) prepare(request models.CleanupRequest) (preparedCleanup, string, string) {
	if s == nil || s.scans == nil {
		return preparedCleanup{}, models.CleanupCodeUnavailable, "the cleanup service is not available"
	}

	scanID := strings.TrimSpace(request.ScanID)
	if scanID == "" {
		return preparedCleanup{}, models.CleanupCodeInvalidRequest, "a scan id is required"
	}
	action := strings.ToLower(strings.TrimSpace(request.Action))
	if action == "" {
		action = models.CleanupActionTrash
	}
	if action != models.CleanupActionTrash {
		return preparedCleanup{}, models.CleanupCodeUnsupportedAction, fmt.Sprintf(
			"unsupported cleanup action %q; only moving items to the app Trash is supported", request.Action,
		)
	}

	snapshot, ok := s.scans.CleanupSnapshot(scanID)
	if !ok {
		return preparedCleanup{}, models.CleanupCodeStaleScan, "the scan is no longer available; run a new scan and try again"
	}
	if len(snapshot.Entries) == 0 && len(snapshot.Groups) == 0 && len(snapshot.SimilarGroups) == 0 {
		// An empty successful scan still needs an explicit selection failure,
		// which the selection validation below returns.
		snapshot.Entries = []models.CleanupScanEntry{}
	}

	entriesByKey := make(map[string]models.CleanupScanEntry, len(snapshot.Entries))
	for _, entry := range snapshot.Entries {
		entriesByKey[fsx.HostPathKey(entry.Path)] = entry
	}

	selected := make(map[string]models.CleanupScanEntry)
	skipped := make([]models.CleanupSkippedItem, 0)

	for _, selection := range request.GroupSelections {
		policy := strings.TrimSpace(selection.Policy)
		if !validKeepPolicy(policy) {
			return preparedCleanup{}, models.CleanupCodeInvalidSelection, fmt.Sprintf("unknown keep policy %q", selection.Policy)
		}
		groupKey := strings.TrimSpace(selection.GroupKey)
		if groupKey == "" {
			return preparedCleanup{}, models.CleanupCodeInvalidSelection, "a group key is required for a keep policy"
		}
		members, found := groupMembers(snapshot, groupKey)
		if !found {
			return preparedCleanup{}, models.CleanupCodeInvalidSelection, fmt.Sprintf("group %q is not part of this scan", selection.GroupKey)
		}
		if len(members) == 0 {
			return preparedCleanup{}, models.CleanupCodeInvalidSelection, fmt.Sprintf("group %q has no members", selection.GroupKey)
		}
		kept := chooseKeeper(policy, members, entriesByKey)
		keptKey := fsx.HostPathKey(kept)
		for _, member := range members {
			key := fsx.HostPathKey(member)
			if key == keptKey {
				continue
			}
			entry, recorded := entriesByKey[key]
			if !recorded {
				skipped = append(skipped, models.CleanupSkippedItem{
					Path:   member,
					Kind:   models.CleanupKindFile,
					Code:   models.CleanupSkipMissing,
					Reason: "the path was not recorded by the scan",
				})
				continue
			}
			selected[key] = entry
		}
	}

	for _, raw := range request.SelectedPaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		key := fsx.HostPathKey(trimmed)
		entry, found := entriesByKey[key]
		if !found {
			return preparedCleanup{}, models.CleanupCodeInvalidSelection, fmt.Sprintf("path is not part of this scan: %s", raw)
		}
		selected[key] = entry
	}

	if len(selected) == 0 && len(skipped) == 0 {
		return preparedCleanup{}, models.CleanupCodeNothingSelected, "select at least one item or keep policy to clean up"
	}
	if len(selected) > MaxCleanupItems {
		return preparedCleanup{}, models.CleanupCodeLimitExceeded, fmt.Sprintf(
			"cleanup selection has %d items; the limit is %d per run", len(selected), MaxCleanupItems,
		)
	}

	referenceKeys := make([]string, 0, len(request.ReferencePaths))
	for _, raw := range request.ReferencePaths {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		referenceKeys = append(referenceKeys, fsx.HostPathKey(trimmed))
	}

	ordered := make([]models.CleanupScanEntry, 0, len(selected))
	for _, entry := range selected {
		ordered = append(ordered, entry)
	}
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].Path < ordered[j].Path
	})

	nonDirs := make([]actionableItem, 0, len(ordered))
	dirCandidates := make([]actionableItem, 0)
	for _, entry := range ordered {
		key := fsx.HostPathKey(entry.Path)
		if protectedByReference(key, referenceKeys) {
			skipped = append(skipped, models.CleanupSkippedItem{
				Path:   entry.Path,
				Kind:   entry.Kind,
				Code:   models.CleanupSkipProtected,
				Reason: "skipped: protected by a reference path",
			})
			continue
		}
		if !pathWithinRoots(entry.Path, snapshot.Roots) {
			skipped = append(skipped, models.CleanupSkippedItem{
				Path:   entry.Path,
				Kind:   entry.Kind,
				Code:   models.CleanupSkipOutsideRoot,
				Reason: "skipped: path is outside the scanned folder",
			})
			continue
		}

		info, err := os.Lstat(entry.Path)
		if err != nil {
			code := models.CleanupSkipMissing
			reason := "item no longer exists"
			if !errors.Is(err, os.ErrNotExist) {
				code = models.CleanupSkipUnreadable
				reason = fmt.Sprintf("item cannot be accessed: %v", err)
			}
			skipped = append(skipped, models.CleanupSkippedItem{Path: entry.Path, Kind: entry.Kind, Code: code, Reason: reason})
			continue
		}

		switch entry.Kind {
		case models.CleanupKindFile:
			if !info.Mode().IsRegular() {
				skipped = append(skipped, models.CleanupSkippedItem{
					Path:   entry.Path,
					Kind:   entry.Kind,
					Code:   models.CleanupSkipNotRegular,
					Reason: "skipped: path is no longer a regular file",
				})
				continue
			}
			if info.Size() != entry.SizeBytes || (entry.ModifiedAt > 0 && info.ModTime().UnixMilli() != entry.ModifiedAt) {
				skipped = append(skipped, models.CleanupSkippedItem{
					Path:   entry.Path,
					Kind:   entry.Kind,
					Code:   models.CleanupSkipModified,
					Reason: "skipped: file changed since the scan",
				})
				continue
			}
			nonDirs = append(nonDirs, actionableItem{entry: entry})
		case models.CleanupKindSymlink:
			if info.Mode()&os.ModeSymlink == 0 {
				skipped = append(skipped, models.CleanupSkippedItem{
					Path:   entry.Path,
					Kind:   entry.Kind,
					Code:   models.CleanupSkipNotSymlink,
					Reason: "skipped: path is no longer a symbolic link",
				})
				continue
			}
			target, readErr := os.Readlink(entry.Path)
			if readErr != nil {
				skipped = append(skipped, models.CleanupSkippedItem{
					Path:   entry.Path,
					Kind:   entry.Kind,
					Code:   models.CleanupSkipUnreadable,
					Reason: fmt.Sprintf("skipped: symlink cannot be read: %v", readErr),
				})
				continue
			}
			if entry.LinkTarget != "" && target != entry.LinkTarget {
				skipped = append(skipped, models.CleanupSkippedItem{
					Path:   entry.Path,
					Kind:   entry.Kind,
					Code:   models.CleanupSkipModified,
					Reason: "skipped: symlink target changed since the scan",
				})
				continue
			}
			nonDirs = append(nonDirs, actionableItem{entry: entry})
		case models.CleanupKindDirectory:
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				skipped = append(skipped, models.CleanupSkippedItem{
					Path:   entry.Path,
					Kind:   entry.Kind,
					Code:   models.CleanupSkipNotDirectory,
					Reason: "skipped: path is no longer a folder",
				})
				continue
			}
			dirCandidates = append(dirCandidates, actionableItem{
				entry: entry,
				depth: pathDepthRelative(entry.Path, snapshot.Roots),
			})
		default:
			skipped = append(skipped, models.CleanupSkippedItem{
				Path:   entry.Path,
				Kind:   entry.Kind,
				Code:   models.CleanupSkipFailed,
				Reason: "skipped: unsupported item kind",
			})
		}
	}

	sort.Slice(dirCandidates, func(i, j int) bool {
		if dirCandidates[i].depth != dirCandidates[j].depth {
			return dirCandidates[i].depth > dirCandidates[j].depth
		}

		return dirCandidates[i].entry.Path < dirCandidates[j].entry.Path
	})
	sort.Slice(nonDirs, func(i, j int) bool {
		return nonDirs[i].entry.Path < nonDirs[j].entry.Path
	})

	removableDirs := make(map[string]struct{}, len(dirCandidates))
	actionableDirs := make([]actionableItem, 0, len(dirCandidates))
	for _, candidate := range dirCandidates {
		empty, err := folderEmptyForCleanup(candidate.entry.Path, removableDirs)
		if err != nil {
			skipped = append(skipped, models.CleanupSkippedItem{
				Path:   candidate.entry.Path,
				Kind:   candidate.entry.Kind,
				Code:   models.CleanupSkipUnreadable,
				Reason: fmt.Sprintf("skipped: folder cannot be inspected: %v", err),
			})
			continue
		}
		if !empty {
			skipped = append(skipped, models.CleanupSkippedItem{
				Path:   candidate.entry.Path,
				Kind:   candidate.entry.Kind,
				Code:   models.CleanupSkipNotEmpty,
				Reason: "skipped: folder is still not empty",
			})
			continue
		}
		removableDirs[fsx.HostPathKey(candidate.entry.Path)] = struct{}{}
		actionableDirs = append(actionableDirs, candidate)
	}

	items := make([]actionableItem, 0, len(actionableDirs)+len(nonDirs))
	items = append(items, actionableDirs...)
	items = append(items, nonDirs...)
	if len(items) > MaxCleanupItems {
		return preparedCleanup{}, models.CleanupCodeLimitExceeded, fmt.Sprintf(
			"cleanup selection has %d items; the limit is %d per run", len(items), MaxCleanupItems,
		)
	}
	sortSkipped(skipped)

	return preparedCleanup{
		snapshot: snapshot,
		action:   action,
		items:    items,
		skipped:  skipped,
	}, "", ""
}

func validKeepPolicy(policy string) bool {
	switch policy {
	case models.KeepPolicyOldest,
		models.KeepPolicyNewest,
		models.KeepPolicyLargest,
		models.KeepPolicySmallest,
		models.KeepPolicyShortestPath:
		return true
	default:
		return false
	}
}

func groupMembers(snapshot models.CleanupScanSnapshot, groupKey string) ([]string, bool) {
	for _, group := range snapshot.Groups {
		if group.Hash == groupKey {
			return append([]string(nil), group.Paths...), true
		}
	}
	for _, group := range snapshot.SimilarGroups {
		if group.Hash != groupKey && group.Representative != groupKey {
			continue
		}
		members := make([]string, 0, len(group.Members))
		for _, member := range group.Members {
			members = append(members, member.Path)
		}
		if len(members) == 0 && group.Representative != "" {
			members = append(members, group.Representative)
		}

		return members, true
	}

	return nil, false
}

func chooseKeeper(policy string, members []string, entries map[string]models.CleanupScanEntry) string {
	if len(members) == 0 {
		return ""
	}
	kept := members[0]
	for _, candidate := range members[1:] {
		if keepCandidateBetter(policy, candidate, kept, entries) {
			kept = candidate
		}
	}

	return kept
}

func keepCandidateBetter(policy, candidate, current string, entries map[string]models.CleanupScanEntry) bool {
	candidateEntry := entries[fsx.HostPathKey(candidate)]
	currentEntry := entries[fsx.HostPathKey(current)]
	switch policy {
	case models.KeepPolicyOldest:
		if candidateEntry.ModifiedAt != currentEntry.ModifiedAt {
			return candidateEntry.ModifiedAt < currentEntry.ModifiedAt
		}
	case models.KeepPolicyNewest:
		if candidateEntry.ModifiedAt != currentEntry.ModifiedAt {
			return candidateEntry.ModifiedAt > currentEntry.ModifiedAt
		}
	case models.KeepPolicyLargest:
		if candidateEntry.SizeBytes != currentEntry.SizeBytes {
			return candidateEntry.SizeBytes > currentEntry.SizeBytes
		}
	case models.KeepPolicySmallest:
		if candidateEntry.SizeBytes != currentEntry.SizeBytes {
			return candidateEntry.SizeBytes < currentEntry.SizeBytes
		}
	case models.KeepPolicyShortestPath:
		if len(candidate) != len(current) {
			return len(candidate) < len(current)
		}
	}

	return candidate < current
}

// protectedByReference reports whether path is the same as, inside, or an
// ancestor of any reference path. The reverse check protects a selected folder
// that still contains a reference file.
func protectedByReference(pathKey string, referenceKeys []string) bool {
	for _, referenceKey := range referenceKeys {
		if pathContains(referenceKey, pathKey) || pathContains(pathKey, referenceKey) {
			return true
		}
	}

	return false
}

func pathWithinRoots(path string, roots []string) bool {
	pathKey := fsx.HostPathKey(path)
	for _, root := range roots {
		if pathContains(fsx.HostPathKey(root), pathKey) {
			return true
		}
	}

	return false
}

// pathContains reports whether child is parent itself or below parent. Both
// keys are host path keys, so the separator is the host separator.
func pathContains(parent, child string) bool {
	if parent == "" || child == "" {
		return false
	}
	if parent == child {
		return true
	}
	if strings.HasSuffix(parent, string(filepath.Separator)) {
		return strings.HasPrefix(child, parent)
	}
	prefix := parent + string(filepath.Separator)

	return strings.HasPrefix(child, prefix)
}

func folderEmptyForCleanup(path string, removableDirs map[string]struct{}) (bool, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			childPath := filepath.Join(path, entry.Name())
			if _, selected := removableDirs[fsx.HostPathKey(childPath)]; selected {
				continue
			}
		}

		return false, nil
	}

	return true, nil
}

func pathDepthRelative(path string, roots []string) int {
	pathKey := fsx.HostPathKey(path)
	for _, root := range roots {
		rootKey := fsx.HostPathKey(root)
		if !pathContains(rootKey, pathKey) {
			continue
		}
		if rootKey == pathKey {
			return 0
		}
		rel := strings.TrimPrefix(pathKey, rootKey)
		rel = strings.TrimLeft(rel, `/\`)
		if rel == "" {
			return 0
		}

		return len(strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }))
	}
	cleaned := filepath.Clean(path)

	return strings.Count(cleaned, string(filepath.Separator))
}

func cleanupItemFromEntry(entry models.CleanupScanEntry) models.CleanupItem {
	item := models.CleanupItem{
		Path:       entry.Path,
		Kind:       normalizeItemKind(entry.Kind),
		ModifiedAt: entry.ModifiedAt,
	}
	if item.Kind == models.CleanupKindFile {
		item.SizeBytes = entry.SizeBytes
	}

	return item
}

func normalizeItemKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case models.CleanupKindDirectory, "dir", "folder":
		return models.CleanupKindDirectory
	case models.CleanupKindSymlink, "link":
		return models.CleanupKindSymlink
	default:
		return models.CleanupKindFile
	}
}

func warningsFromSkipped(skipped []models.CleanupSkippedItem) []models.CleanupWarning {
	warnings := make([]models.CleanupWarning, 0, len(skipped))
	for _, item := range skipped {
		warnings = append(warnings, models.CleanupWarning{
			Path:    item.Path,
			Code:    item.Code,
			Message: item.Reason,
		})
	}

	return warnings
}

func ensureNonNilSkipped(skipped []models.CleanupSkippedItem) []models.CleanupSkippedItem {
	if skipped == nil {
		return []models.CleanupSkippedItem{}
	}

	return skipped
}

func sortSkipped(skipped []models.CleanupSkippedItem) {
	sort.SliceStable(skipped, func(i, j int) bool {
		if skipped[i].Path != skipped[j].Path {
			return skipped[i].Path < skipped[j].Path
		}
		if skipped[i].Code != skipped[j].Code {
			return skipped[i].Code < skipped[j].Code
		}

		return skipped[i].Reason < skipped[j].Reason
	})
}

func skipCodeForReason(reason string) string {
	lower := strings.ToLower(reason)
	switch {
	case strings.Contains(lower, "not empty"):
		return models.CleanupSkipNotEmpty
	case strings.Contains(lower, "changed") || strings.Contains(lower, "modified"):
		return models.CleanupSkipModified
	case strings.Contains(lower, "missing") || strings.Contains(lower, "no longer exists"):
		return models.CleanupSkipMissing
	case strings.Contains(lower, "not a regular file") || strings.Contains(lower, "not a folder") || strings.Contains(lower, "no longer a folder"):
		return models.CleanupSkipNotRegular
	case strings.Contains(lower, "not a symbolic link"):
		return models.CleanupSkipNotSymlink
	default:
		return models.CleanupSkipFailed
	}
}

func newCleanupID() (string, error) {
	var buffer [16]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return "", fmt.Errorf("cleanup: generate id: %w", err)
	}

	return "cleanup_" + hex.EncodeToString(buffer[:]), nil
}

func nothingMovedMessage(skipped int) string {
	if skipped == 0 {
		return "Nothing to clean up."
	}

	return fmt.Sprintf("Nothing was moved; %d %s skipped.", skipped, pluralize("item", skipped))
}

func pluralize(word string, count int) string {
	if count == 1 {
		return word
	}

	return word + "s"
}

func formatBytes(bytes int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB", "PB", "EB"}
	value := float64(bytes)
	index := 0
	for value >= 1024 && index < len(units)-1 {
		value /= 1024
		index++
	}
	if index == 0 {
		return fmt.Sprintf("%d B", bytes)
	}

	return fmt.Sprintf("%.1f %s", value, units[index])
}
