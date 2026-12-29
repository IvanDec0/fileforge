package duplicates

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	// MaxDiskUsageNodes bounds the in-memory diskUsage tree kept for lazy
	// drill-down. The scan stops when the tree reaches this many nodes so a
	// huge folder cannot exhaust memory.
	MaxDiskUsageNodes = 200_000
	// MaxDiskUsageChildren bounds how many direct children each folder lists
	// in a payload. Larger folders aggregate the remaining children into the
	// node's other fields; totals still cover every measured child.
	MaxDiskUsageChildren = 100
)

// diskUsageNodeCap is the effective node cap; it is a variable so tests can
// exercise the cap without building a 200k-node fixture.
var diskUsageNodeCap = MaxDiskUsageNodes

// diskUsageNode is one measured folder or regular file. Folders keep their
// children sorted by size descending (path ascending on ties) and cache the
// aggregate of children beyond the payload cap.
type diskUsageNode struct {
	path           string
	name           string
	isDir          bool
	size           int64
	fileCount      int
	children       []*diskUsageNode
	truncated      bool
	otherBytes     int64
	otherFileCount int
	otherChildren  int
}

// diskUsageTree is the retained in-memory tree of one completed scan. The
// snapshot payload is derived from it; drill-down calls read it under the
// service lock.
type diskUsageTree struct {
	root        *diskUsageNode
	dirs        map[string]*diskUsageNode
	maxNodes    int
	maxChildren int
	folders     int
	partial     bool
}

// diskUsageScan holds the walk state. The walk never follows symlinks, never
// writes and turns every unreadable path into a warning.
type diskUsageScan struct {
	ctx         context.Context
	plan        scanPlan
	emit        func(models.JobProgress)
	maxNodes    int
	maxChildren int
	nodes       int
	files       int
	folders     int
	bytes       int64
	dirs        map[string]*diskUsageNode
	warnings    []models.DuplicateScanWarning

	fileCapReached bool
	nodeCapReached bool
}

// scanDiskUsage measures one folder bottom-up for the treemap report. Sizes
// are apparent regular-file sizes from Info().Size(): hardlinks are counted
// once per path and sparse files use their apparent size. Symlinks and other
// non-regular entries are skipped and never followed, and the same hidden and
// temporary name rules as the other Library modes apply to children (the
// requested root itself is always included).
func scanDiskUsage(ctx context.Context, plan scanPlan, emit func(models.JobProgress)) (Result, error) {
	result := newResult(plan.mode)
	result.Warnings = append(result.Warnings, plan.warnings...)
	emit(models.JobProgress{Stage: StageWalking, Message: "Measuring folders"})

	if len(plan.directories) != 1 {
		return result, errors.New("duplicates: disk-usage scans require exactly one folder")
	}

	rootPath := plan.directories[0]
	scan := &diskUsageScan{
		ctx:         ctx,
		plan:        plan,
		emit:        emit,
		maxNodes:    diskUsageNodeCap,
		maxChildren: MaxDiskUsageChildren,
		dirs:        make(map[string]*diskUsageNode),
	}

	root, err := scan.walkDir(rootPath, filepath.Base(rootPath))
	if err != nil {
		result.Warnings = append(result.Warnings, scan.warnings...)
		sortWarnings(result.Warnings)
		result.Totals.FilesScanned = scan.files
		result.Totals.FoldersScanned = scan.folders
		result.Totals.BytesScanned = scan.bytes

		return result, err
	}

	result.Warnings = append(result.Warnings, scan.warnings...)
	if scan.fileCapReached {
		result.Warnings = append(result.Warnings, models.DuplicateScanWarning{
			Message: fmt.Sprintf("stopped after the file cap of %d files; some files were not measured", plan.maxFiles),
		})
	}
	if scan.nodeCapReached {
		result.Warnings = append(result.Warnings, models.DuplicateScanWarning{
			Message: fmt.Sprintf("stopped after the tree cap of %d nodes; some files and folders were not measured", scan.maxNodes),
		})
	}
	sortWarnings(result.Warnings)

	tree := &diskUsageTree{
		root:        root,
		dirs:        scan.dirs,
		maxNodes:    scan.maxNodes,
		maxChildren: scan.maxChildren,
		folders:     scan.folders,
		partial:     scan.fileCapReached || scan.nodeCapReached,
	}
	result.DiskUsage = tree.snapshot()
	result.diskUsageTree = tree
	result.Totals.FilesScanned = root.fileCount
	result.Totals.FoldersScanned = scan.folders
	result.Totals.BytesScanned = root.size

	emit(models.JobProgress{
		Current: result.Totals.FilesScanned,
		Total:   result.Totals.FilesScanned,
		Stage:   StageDone,
		Message: resultMessage(result),
	})

	return result, nil
}

// walkDir walks one folder recursively. Caps stop the whole walk cleanly: the
// returned tree only contains the entries that were measured before the cap.
func (s *diskUsageScan) walkDir(path string, name string) (*diskUsageNode, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}

	node := &diskUsageNode{path: path, name: name, isDir: true}
	s.nodes++
	s.folders++
	s.dirs[fsx.HostPathKey(path)] = node

	entries, err := os.ReadDir(path)
	if err != nil {
		message := fmt.Sprintf("could not inspect folder: %v", err)
		if errors.Is(err, os.ErrNotExist) {
			message = "the path changed during the scan"
		}
		s.warnings = append(s.warnings, models.DuplicateScanWarning{Path: path, Message: message})
		s.finalizeDir(node)

		return node, nil
	}

	for _, entry := range entries {
		if ctxErr := s.ctx.Err(); ctxErr != nil {
			return node, ctxErr
		}
		if s.fileCapReached || s.nodeCapReached {
			break
		}

		entryName := entry.Name()
		// Hidden and temporary names are skipped at every depth, matching the
		// other Library modes. The requested root itself is always included.
		if isIgnoredName(entryName) {
			continue
		}
		childPath := filepath.Join(path, entryName)

		if entry.IsDir() {
			if !s.plan.recursive {
				continue
			}
			if s.maxNodes > 0 && s.nodes >= s.maxNodes {
				s.nodeCapReached = true
				break
			}
			child, childErr := s.walkDir(childPath, entryName)
			if childErr != nil {
				return node, childErr
			}
			node.children = append(node.children, child)

			continue
		}

		// Symlinks and special files are skipped and never followed. Info on
		// a non-directory entry is lstat-style metadata, so a symlink is
		// never resolved.
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			s.warnings = append(s.warnings, models.DuplicateScanWarning{
				Path:    childPath,
				Message: fmt.Sprintf("could not inspect file: %v", infoErr),
			})
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if s.plan.maxFiles > 0 && s.files >= s.plan.maxFiles {
			s.fileCapReached = true
			break
		}
		if s.maxNodes > 0 && s.nodes >= s.maxNodes {
			s.nodeCapReached = true
			break
		}

		size := info.Size()
		if size < 0 {
			size = 0
		}
		child := &diskUsageNode{
			path:      childPath,
			name:      entryName,
			size:      size,
			fileCount: 1,
		}
		s.nodes++
		s.files++
		s.bytes += size
		node.children = append(node.children, child)
		if s.files%specialProgressEvery == 0 {
			s.emit(models.JobProgress{
				Current: s.files,
				Stage:   StageWalking,
				Message: fmt.Sprintf("Measured %d files", s.files),
			})
		}
	}

	s.finalizeDir(node)

	return node, nil
}

// finalizeDir aggregates children bottom-up, sorts them deterministically and
// caches the aggregate of children beyond the payload listing cap.
func (s *diskUsageScan) finalizeDir(node *diskUsageNode) {
	var size int64
	var fileCount int
	for _, child := range node.children {
		size += child.size
		fileCount += child.fileCount
	}
	node.size = size
	node.fileCount = fileCount

	sort.Slice(node.children, func(i, j int) bool {
		if node.children[i].size != node.children[j].size {
			return node.children[i].size > node.children[j].size
		}

		return node.children[i].path < node.children[j].path
	})

	if len(node.children) > s.maxChildren {
		node.truncated = true
		node.otherChildren = len(node.children) - s.maxChildren
		for _, child := range node.children[s.maxChildren:] {
			node.otherBytes += child.size
			node.otherFileCount += child.fileCount
		}
	}
}

// snapshot builds the bounded state payload: the root folder with its largest
// direct children. Deeper folders are fetched lazily.
func (t *diskUsageTree) snapshot() *models.DuplicateScanDiskUsage {
	if t == nil || t.root == nil {
		return nil
	}

	return &models.DuplicateScanDiskUsage{
		Root:         t.nodePayload(t.root, true),
		TotalBytes:   t.root.size,
		TotalFiles:   t.root.fileCount,
		TotalFolders: t.folders,
		Partial:      t.partial,
		MaxNodes:     t.maxNodes,
		MaxChildren:  t.maxChildren,
	}
}

// nodePayload maps one node to its wire shape. withChildren is only set for
// the snapshot root and lazy drill-down payloads; every listed child is
// shallow so a payload stays small regardless of tree depth.
func (t *diskUsageTree) nodePayload(node *diskUsageNode, withChildren bool) models.DuplicateScanDiskUsageNode {
	kind := models.DiskUsageKindFile
	if node.isDir {
		kind = models.DiskUsageKindDirectory
	}
	payload := models.DuplicateScanDiskUsageNode{
		Path:           node.path,
		Name:           node.name,
		Kind:           kind,
		SizeBytes:      node.size,
		FileCount:      node.fileCount,
		ChildCount:     len(node.children),
		Truncated:      node.truncated,
		OtherBytes:     node.otherBytes,
		OtherFileCount: node.otherFileCount,
		OtherChildren:  node.otherChildren,
	}
	if withChildren && node.isDir {
		limit := len(node.children)
		if limit > t.maxChildren {
			limit = t.maxChildren
		}
		children := make([]models.DuplicateScanDiskUsageNode, 0, limit)
		for _, child := range node.children[:limit] {
			children = append(children, t.nodePayload(child, false))
		}
		payload.Children = children
	}

	return payload
}

// childrenPayload builds the lazy response for one directory node.
func (t *diskUsageTree) childrenPayload(dir *diskUsageNode) models.DuplicateScanDiskUsageChildrenResponse {
	limit := len(dir.children)
	if limit > t.maxChildren {
		limit = t.maxChildren
	}
	children := make([]models.DuplicateScanDiskUsageNode, 0, limit)
	for _, child := range dir.children[:limit] {
		children = append(children, t.nodePayload(child, false))
	}

	return models.DuplicateScanDiskUsageChildrenResponse{
		Success:        true,
		Message:        "children listed",
		Path:           dir.path,
		Children:       children,
		ChildCount:     len(dir.children),
		Truncated:      dir.truncated,
		OtherBytes:     dir.otherBytes,
		OtherFileCount: dir.otherFileCount,
		OtherChildren:  dir.otherChildren,
	}
}

// findNode resolves a file path for typed error reporting. Directory paths
// are resolved through the dirs index before this fallback runs.
func (t *diskUsageTree) findNode(key string) *diskUsageNode {
	if t == nil || t.root == nil {
		return nil
	}
	if dir, found := t.dirs[key]; found {
		return dir
	}

	stack := []*diskUsageNode{t.root}
	for len(stack) > 0 {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if fsx.HostPathKey(node.path) == key {
			return node
		}
		if node.isDir {
			stack = append(stack, node.children...)
		}
	}

	return nil
}
