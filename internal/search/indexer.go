package search

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	// DefaultMaxFiles bounds one indexing run. It keeps the candidate slice
	// and the per-run state maps bounded on very large trees.
	DefaultMaxFiles = 200_000
	// DefaultMaxDepth limits directory recursion depth under each root.
	DefaultMaxDepth = 32
	// DefaultBatchSize is how many file rows and FTS documents commit per
	// transaction. One transaction keeps WAL churn and fsyncs low without
	// holding a writer lock for long.
	DefaultBatchSize = 250
	// DefaultProgressEvery throttles progress callbacks during extraction.
	DefaultProgressEvery = 50

	// Indexer progress stages.
	StageWalking    = "walking"
	StageExtracting = "extracting"
	StageFinalizing = "finalizing"
	StageDone       = "done"

	maxIndexWarnings = 50
)

// IndexResult is the outcome of one indexing run. Every per-file problem is
// stored as a row state instead of failing the run; only store errors,
// invalid configuration and cancellation abort it.
type IndexResult struct {
	Totals   models.SearchIndexTotals
	Warnings []string
}

// Indexer walks the configured roots, extracts changed files and writes the
// results through the store's single-writer path.
type Indexer struct {
	Store         *Store
	Extractor     FileExtractor
	Workers       int
	MaxFiles      int
	MaxDepth      int
	BatchSize     int
	ProgressEvery int
}

// NewIndexer builds an indexer with default extraction and bounds.
func NewIndexer(store *Store, extractor FileExtractor) *Indexer {
	if extractor == nil {
		extractor = NewExtractor()
	}

	return &Indexer{Store: store, Extractor: extractor}
}

func defaultWorkerCount() int {
	workers := runtime.NumCPU() / 2
	if workers < 1 {
		workers = 1
	}
	if workers > 4 {
		workers = 4
	}

	return workers
}

func (idx *Indexer) workers() int {
	if idx == nil || idx.Workers <= 0 {
		return defaultWorkerCount()
	}
	if idx.Workers > 16 {
		return 16
	}

	return idx.Workers
}

func (idx *Indexer) maxFiles() int {
	if idx == nil || idx.MaxFiles <= 0 {
		return DefaultMaxFiles
	}

	return idx.MaxFiles
}

func (idx *Indexer) maxDepth() int {
	if idx == nil || idx.MaxDepth <= 0 {
		return DefaultMaxDepth
	}

	return idx.MaxDepth
}

func (idx *Indexer) batchSize() int {
	if idx == nil || idx.BatchSize <= 0 {
		return DefaultBatchSize
	}

	return idx.BatchSize
}

func (idx *Indexer) progressEvery() int {
	if idx == nil || idx.ProgressEvery <= 0 {
		return DefaultProgressEvery
	}

	return idx.ProgressEvery
}

func (idx *Indexer) extractor() FileExtractor {
	if idx == nil || idx.Extractor == nil {
		return NewExtractor()
	}

	return idx.Extractor
}

type indexCandidate struct {
	rootID    int64
	path      string
	pathKey   string
	name      string
	ext       string
	sizeBytes int64
	mtimeNS   int64
}

type extractionResult struct {
	candidate  indexCandidate
	extraction Extraction
}

// Run executes one incremental (or forced) indexing pass. Unchanged files are
// skipped by size+mtime unless forceFull is set; files missing from a walked
// root are removed; per-file extraction errors are stored and counted without
// aborting the run. Cancellation returns ctx.Err() with the committed partial
// result.
func (idx *Indexer) Run(ctx context.Context, forceFull bool, onProgress func(models.JobProgress, models.SearchIndexTotals)) (IndexResult, error) {
	result := IndexResult{Warnings: []string{}}
	if ctx == nil {
		ctx = context.Background()
	}
	if idx == nil || idx.Store == nil {
		return result, &Error{Code: CodeStoreUnavailable, Message: "The search index is not available."}
	}
	store := idx.Store

	roots, rootErr := store.Roots(ctx)
	if rootErr != nil {
		return result, rootErr
	}
	if len(roots) == 0 {
		return result, &Error{Code: CodeNoRoots, Message: "Add at least one folder to index."}
	}
	result.Totals.Roots = len(roots)

	warningsTruncated := false
	addWarning := func(message string) {
		if len(result.Warnings) >= maxIndexWarnings {
			if !warningsTruncated {
				result.Warnings = append(result.Warnings, "Additional indexing warnings were omitted.")
				warningsTruncated = true
			}
			return
		}
		result.Warnings = append(result.Warnings, message)
	}
	emit := func(progress models.JobProgress) {
		if onProgress != nil {
			onProgress(progress, result.Totals)
		}
	}

	emit(models.JobProgress{Stage: StageWalking, Message: "Scanning folders"})

	batchSize := idx.batchSize()
	maxFiles := idx.maxFiles()
	maxDepth := idx.maxDepth()
	var toExtract []indexCandidate
	scanned := 0
	capReached := false
	indexDir, dbPath := idx.indexLocation()

	for _, root := range roots {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return result, ctxErr
		}
		if capReached {
			break
		}
		rootPath := filepath.Clean(root.Path)
		rootInfo, statErr := os.Stat(rootPath)
		if statErr != nil || !rootInfo.IsDir() {
			addWarning(fmt.Sprintf("Folder %s is no longer available; its indexed files were kept.", root.Path))
			continue
		}
		if indexDir != "" && pathWithin(indexDir, rootPath) {
			addWarning(fmt.Sprintf("Folder %s is inside the index configuration folder and was skipped.", root.Path))
			continue
		}
		existing, existingErr := store.ExistingFiles(ctx, root.ID)
		if existingErr != nil {
			return result, existingErr
		}
		seen := make(map[string]struct{})

		walkErr := filepath.WalkDir(rootPath, func(path string, entry fs.DirEntry, walkErr error) error {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			if walkErr != nil {
				if errors.Is(walkErr, os.ErrNotExist) {
					if entry != nil && entry.IsDir() {
						return fs.SkipDir
					}
					return nil
				}
				addWarning(fmt.Sprintf("Could not inspect %s.", path))
				if entry != nil && entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if path == rootPath {
				return nil
			}
			if entry.Type()&os.ModeSymlink != 0 {
				// Symlinks are never followed; WalkDir also does not descend
				// into a symlinked directory.
				return nil
			}
			if entry.IsDir() {
				if isIgnoredDirName(entry.Name()) {
					return fs.SkipDir
				}
				if indexDir != "" && fsx.HostPathKey(filepath.Clean(path)) == fsx.HostPathKey(indexDir) {
					return fs.SkipDir
				}
				rel, relErr := filepath.Rel(rootPath, path)
				if relErr == nil && strings.Count(rel, string(filepath.Separator))+1 > maxDepth {
					return fs.SkipDir
				}
				return nil
			}
			if isIgnoredName(entry.Name()) {
				return nil
			}
			if dbPath != "" && fsx.HostPathKey(filepath.Clean(path)) == fsx.HostPathKey(dbPath) {
				return nil
			}
			ext := extensionOf(entry.Name())
			if !IsSupportedExtension(ext) {
				return nil
			}
			info, infoErr := entry.Info()
			if infoErr != nil {
				addWarning(fmt.Sprintf("Could not inspect %s.", path))
				return nil
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			if scanned >= maxFiles {
				capReached = true
				addWarning(fmt.Sprintf("File cap of %d files reached; some files were not scanned.", maxFiles))
				return fs.SkipAll
			}
			key := fsx.HostPathKey(path)
			if _, duplicate := seen[key]; duplicate {
				return nil
			}
			seen[key] = struct{}{}
			candidate := indexCandidate{
				rootID:    root.ID,
				path:      path,
				pathKey:   key,
				name:      entry.Name(),
				ext:       ext,
				sizeBytes: info.Size(),
				mtimeNS:   info.ModTime().UnixNano(),
			}
			prev, found := existing[key]
			if !forceFull && found &&
				prev.SizeBytes == candidate.sizeBytes &&
				prev.MTimeNS == candidate.mtimeNS &&
				prev.State != models.SearchFileStateError {
				result.Totals.FilesUnchanged++
			} else {
				toExtract = append(toExtract, candidate)
			}
			scanned++
			result.Totals.FilesScanned++
			if scanned%256 == 0 {
				emit(models.JobProgress{
					Stage:   StageWalking,
					Current: scanned,
					Message: fmt.Sprintf("Scanned %d files", scanned),
				})
			}
			return nil
		})
		if walkErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return result, ctxErr
			}
			if !capReached {
				addWarning(fmt.Sprintf("Folder %s could not be scanned completely.", root.Path))
			}
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			return result, ctxErr
		}
		if len(existing) > 0 {
			stale := make([]int64, 0)
			for key, prev := range existing {
				if _, ok := seen[key]; !ok {
					stale = append(stale, prev.ID)
				}
			}
			if len(stale) > 0 {
				sort.Slice(stale, func(i, j int) bool { return stale[i] < stale[j] })
				for start := 0; start < len(stale); start += batchSize {
					end := start + batchSize
					if end > len(stale) {
						end = len(stale)
					}
					removed, deleteErr := store.DeleteFiles(ctx, stale[start:end])
					if deleteErr != nil {
						return result, deleteErr
					}
					result.Totals.FilesRemoved += removed
				}
			}
		}
	}

	emit(models.JobProgress{
		Stage:   StageWalking,
		Current: scanned,
		Message: fmt.Sprintf("Scanned %d files", scanned),
	})

	if ctxErr := ctx.Err(); ctxErr != nil {
		return result, ctxErr
	}

	if len(toExtract) > 0 {
		emit(models.JobProgress{
			Stage:   StageExtracting,
			Current: 0,
			Total:   len(toExtract),
			Message: fmt.Sprintf("Extracting %d files", len(toExtract)),
		})
		extractErr := idx.extractAll(ctx, toExtract, batchSize, onProgress, &result)
		if extractErr != nil {
			return result, extractErr
		}
	} else if onProgress != nil {
		onProgress(models.JobProgress{
			Stage:   StageFinalizing,
			Message: "Index is up to date",
		}, result.Totals)
	}

	if ctxErr := ctx.Err(); ctxErr != nil {
		return result, ctxErr
	}

	return result, nil
}

func (idx *Indexer) indexLocation() (string, string) {
	if idx == nil || idx.Store == nil {
		return "", ""
	}
	storePath := idx.Store.Path()
	if storePath == "" || storePath == ":memory:" {
		return "", storePath
	}
	abs, err := filepath.Abs(storePath)
	if err != nil {
		return filepath.Dir(storePath), storePath
	}
	dir := filepath.Dir(abs)
	if resolved, evalErr := filepath.EvalSymlinks(dir); evalErr == nil {
		dir = resolved
	}

	return dir, abs
}

func (idx *Indexer) extractAll(ctx context.Context, jobsList []indexCandidate, batchSize int, onProgress func(models.JobProgress, models.SearchIndexTotals), result *IndexResult) error {
	workers := idx.workers()
	extractor := idx.extractor()
	progressEvery := idx.progressEvery()
	store := idx.Store

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan indexCandidate)
	results := make(chan extractionResult, workers*2)

	var workersWG sync.WaitGroup
	for workerIndex := 0; workerIndex < workers; workerIndex++ {
		workersWG.Add(1)
		go func() {
			defer workersWG.Done()
			for {
				select {
				case <-runCtx.Done():
					return
				case job, ok := <-jobs:
					if !ok {
						return
					}
					if runCtx.Err() != nil {
						return
					}
					extraction := extractor.Extract(runCtx, job.path, job.ext)
					if runCtx.Err() != nil {
						return
					}
					select {
					case results <- extractionResult{candidate: job, extraction: extraction}:
					case <-runCtx.Done():
						return
					}
				}
			}
		}()
	}

	feederDone := make(chan struct{})
	go func() {
		defer close(feederDone)
		defer close(jobs)
		for _, job := range jobsList {
			select {
			case <-runCtx.Done():
				return
			case jobs <- job:
			}
		}
	}()
	go func() {
		workersWG.Wait()
		close(results)
	}()

	batch := make([]extractionResult, 0, batchSize)
	processed := 0
	var firstErr error
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if firstErr == nil && ctx.Err() == nil && runCtx.Err() == nil {
			records := make([]FileRecord, 0, len(batch))
			now := time.Now().UnixMilli()
			for _, item := range batch {
				records = append(records, fileRecordFromExtraction(item, now))
			}
			if storeErr := store.UpsertBatch(runCtx, records); storeErr != nil {
				firstErr = storeErr
				cancel()
			} else {
				for _, item := range batch {
					addExtractionTotals(&result.Totals, item.extraction)
				}
			}
		}
		batch = batch[:0]
	}

	for item := range results {
		processed++
		if ctx.Err() == nil && runCtx.Err() == nil {
			batch = append(batch, item)
			if len(batch) >= batchSize {
				flush()
			}
		}
		if processed%progressEvery == 0 || processed == len(jobsList) {
			if onProgress != nil {
				onProgress(models.JobProgress{
					Stage:   StageExtracting,
					Current: processed,
					Total:   len(jobsList),
					Message: fmt.Sprintf("Extracting %d of %d files", processed, len(jobsList)),
				}, result.Totals)
			}
		}
	}
	if onProgress != nil {
		onProgress(models.JobProgress{
			Stage:   StageFinalizing,
			Current: processed,
			Total:   len(jobsList),
			Message: "Saving index",
		}, result.Totals)
	}
	flush()
	<-feederDone
	if firstErr != nil {
		return firstErr
	}
	if firstErr == nil && ctx.Err() != nil {
		return ctx.Err()
	}

	return nil
}

func fileRecordFromExtraction(item extractionResult, now int64) FileRecord {
	extraction := item.extraction
	state := extraction.State
	if state == "" {
		state = models.SearchFileStateIndexed
	}
	kind := extraction.Kind
	if kind == "" {
		if inferred, ok := KindForExtension(item.candidate.ext); ok {
			kind = inferred
		}
	}

	return FileRecord{
		RootID:       item.candidate.rootID,
		Path:         item.candidate.path,
		PathKey:      item.candidate.pathKey,
		Name:         item.candidate.name,
		Ext:          item.candidate.ext,
		Kind:         kind,
		SizeBytes:    item.candidate.sizeBytes,
		MTimeNS:      item.candidate.mtimeNS,
		TextBytes:    int64(len(extraction.Text)),
		Truncated:    extraction.Truncated,
		State:        state,
		ErrorCode:    extraction.ErrorCode,
		ErrorMessage: clipMessage(extraction.ErrorMessage),
		IndexedAt:    now,
		Text:         extraction.Text,
	}
}

func addExtractionTotals(totals *models.SearchIndexTotals, extraction Extraction) {
	switch extraction.State {
	case models.SearchFileStateSkipped:
		totals.FilesSkipped++
	case models.SearchFileStateError:
		totals.FilesErrors++
	default:
		totals.FilesIndexed++
		totals.TextBytes += int64(len(extraction.Text))
	}
}

// isIgnoredName mirrors the duplicates scanner and automation watcher: hidden
// and in-progress names are skipped at any depth.
func isIgnoredName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return true
	}
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "~$") {
		return true
	}
	if strings.HasSuffix(name, "~") {
		return true
	}
	lower := strings.ToLower(name)
	for _, suffix := range []string{".tmp", ".part", ".crdownload"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}

	return false
}

func isIgnoredDirName(name string) bool {
	if isIgnoredName(name) {
		return true
	}
	switch strings.ToLower(name) {
	case "$recycle.bin", "system volume information", "lost+found":
		return true
	default:
		return false
	}
}
