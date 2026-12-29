package search

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/eventbus"
)

const (
	// ProgressEventName is emitted while an indexing run walks or extracts.
	ProgressEventName = "search/progress"
	// StateEventName carries the full indexer snapshot on start and terminal
	// status.
	StateEventName = "search/state"
)

// Config configures one search service instance.
type Config struct {
	// Bus delivers progress and state events. A nil bus drops them.
	Bus eventbus.Bus
	// Path overrides the SQLite index location. Empty uses DefaultPath().
	Path string
	// Workers bounds extraction concurrency. Zero uses min(4, NumCPU/2).
	Workers int
	// MaxFiles bounds one indexing run. Zero uses DefaultMaxFiles.
	MaxFiles int
	// BatchSize bounds rows committed per transaction. Zero uses
	// DefaultBatchSize.
	BatchSize int
	// Extractor overrides the default text extractor (tests).
	Extractor FileExtractor
}

// Service owns the search store, roots, indexer lifecycle and event emission.
type Service struct {
	bus       eventbus.Bus
	store     *Store
	extractor FileExtractor
	workers   int
	maxFiles  int
	batchSize int
	initErr   *Error
	warnings  []string

	mu         sync.Mutex
	state      *models.SearchIndexState
	cancel     context.CancelFunc
	running    bool
	cancelling bool
	closed     bool
	wg         sync.WaitGroup
}

// NewService opens the index store and prepares the service. A store failure is
// kept as a typed error so every RPC reports it without crashing startup.
func NewService(cfg Config) *Service {
	path := cfg.Path
	if path == "" {
		path = DefaultPath()
	}
	service := &Service{
		bus:       cfg.Bus,
		extractor: cfg.Extractor,
		workers:   cfg.Workers,
		maxFiles:  cfg.MaxFiles,
		batchSize: cfg.BatchSize,
		warnings:  []string{},
	}
	if service.extractor == nil {
		service.extractor = NewExtractor()
	}
	store, err := Open(path)
	if err != nil {
		service.initErr = &Error{
			Code:    CodeStoreFailed,
			Message: fmt.Sprintf("The search index could not be opened: %v", err),
		}
		return service
	}
	service.store = store
	service.warnings = append(service.warnings, store.Warnings()...)

	return service
}

// Path returns the configured database path (empty when the store failed).
func (s *Service) Path() string {
	if s == nil || s.store == nil {
		return ""
	}

	return s.store.Path()
}

// Store exposes the underlying store for package-level diagnostics and tests.
func (s *Service) Store() *Store {
	if s == nil {
		return nil
	}

	return s.store
}

func (s *Service) initFailureLocked() *Error {
	if s == nil {
		return &Error{Code: CodeUnavailable, Message: "The search service is not available."}
	}
	if s.initErr != nil {
		return s.initErr
	}
	if s.closed {
		return &Error{Code: CodeStoreUnavailable, Message: "The search service is shutting down."}
	}
	if s.store == nil {
		return &Error{Code: CodeStoreUnavailable, Message: "The search index is not available."}
	}

	return nil
}

func (s *Service) emit(name string, payload any) {
	if s == nil || s.bus == nil {
		return
	}
	s.bus.Emit(name, payload)
}

// GetStatus returns the live/last run snapshot plus persisted summary counters.
func (s *Service) GetStatus() models.SearchIndexStatusResponse {
	response := models.SearchIndexStatusResponse{
		Warnings: []string{},
		Summary:  models.SearchIndexSummary{},
	}
	if s == nil {
		response.Error = &models.SearchError{Code: CodeUnavailable, Message: "The search service is not available."}
		response.Message = response.Error.Message
		return response
	}

	s.mu.Lock()
	if failure := s.initFailureLocked(); failure != nil {
		s.mu.Unlock()
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	var stateCopy *models.SearchIndexState
	if s.state != nil {
		cloned := cloneState(*s.state)
		stateCopy = &cloned
	}
	response.Running = s.running
	response.Warnings = append(response.Warnings, s.warnings...)
	if stateCopy != nil {
		response.Warnings = append(response.Warnings, stateCopy.Warnings...)
	}
	store := s.store
	s.mu.Unlock()

	response.State = stateCopy
	summary, summaryErr := store.Summary(context.Background())
	if summaryErr != nil {
		response.Error = summaryErr.ToModel()
		response.Message = summaryErr.Message
		return response
	}
	response.Success = true
	response.Message = "index status"
	response.Summary = summary
	return response
}

// ListRoots returns the configured indexed folders.
func (s *Service) ListRoots() models.SearchRootsResponse {
	response := models.SearchRootsResponse{Roots: []models.SearchRoot{}}
	if s == nil {
		response.Error = &models.SearchError{Code: CodeUnavailable, Message: "The search service is not available."}
		response.Message = response.Error.Message
		return response
	}
	s.mu.Lock()
	if failure := s.initFailureLocked(); failure != nil {
		s.mu.Unlock()
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	store := s.store
	s.mu.Unlock()
	roots, listErr := store.Roots(context.Background())
	if listErr != nil {
		response.Error = listErr.ToModel()
		response.Message = listErr.Message
		return response
	}
	response.Success = true
	response.Message = "roots listed"
	response.Roots = roots
	return response
}

// AddRoot validates and persists one folder. Roots cannot overlap; exact
// duplicates are rejected with a typed error.
func (s *Service) AddRoot(dir string) models.SearchRootActionResponse {
	response := models.SearchRootActionResponse{}
	if s == nil {
		response.Error = &models.SearchError{Code: CodeUnavailable, Message: "The search service is not available."}
		response.Message = response.Error.Message
		return response
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if failure := s.initFailureLocked(); failure != nil {
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	if s.running {
		failure := &Error{Code: CodeIndexBusy, Message: "Cancel the running index before changing folders."}
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	root, addErr := s.store.AddRoot(context.Background(), dir)
	if addErr != nil {
		response.Error = addErr.ToModel()
		response.Message = addErr.Message
		return response
	}
	response.Success = true
	response.Message = "folder added"
	response.Root = &root
	return response
}

// RemoveRoot deletes one configured folder and its indexed files.
func (s *Service) RemoveRoot(rootID int64) models.SearchRootActionResponse {
	response := models.SearchRootActionResponse{}
	if s == nil {
		response.Error = &models.SearchError{Code: CodeUnavailable, Message: "The search service is not available."}
		response.Message = response.Error.Message
		return response
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if failure := s.initFailureLocked(); failure != nil {
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	if s.running {
		failure := &Error{Code: CodeIndexBusy, Message: "Cancel the running index before removing folders."}
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	removed, removeErr := s.store.RemoveRoot(context.Background(), rootID)
	if removeErr != nil {
		response.Error = removeErr.ToModel()
		response.Message = removeErr.Message
		return response
	}
	if !removed {
		failure := &Error{Code: CodeRootNotFound, Message: "The selected folder is not in the index."}
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	response.Success = true
	response.Message = "folder removed"
	return response
}

// StartIndex starts one background indexing run. forceFull ignores the
// size+mtime cache and re-extracts every supported file.
func (s *Service) StartIndex(parent context.Context, forceFull bool) models.SearchIndexStartResponse {
	response := models.SearchIndexStartResponse{}
	if s == nil {
		response.Error = &models.SearchError{Code: CodeUnavailable, Message: "The search service is not available."}
		response.Message = response.Error.Message
		return response
	}
	if parent == nil {
		parent = context.Background()
	}

	s.mu.Lock()
	if failure := s.initFailureLocked(); failure != nil {
		s.mu.Unlock()
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	if s.running {
		failure := &Error{Code: CodeIndexBusy, Message: "An indexing run is already in progress."}
		s.mu.Unlock()
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	roots, rootsErr := s.store.Roots(parent)
	if rootsErr != nil {
		s.mu.Unlock()
		response.Error = rootsErr.ToModel()
		response.Message = rootsErr.Message
		return response
	}
	if len(roots) == 0 {
		failure := &Error{Code: CodeNoRoots, Message: "Add at least one folder to index."}
		s.mu.Unlock()
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	runID, idErr := newRunID()
	if idErr != nil {
		s.mu.Unlock()
		response.Error = &models.SearchError{Code: CodeStoreFailed, Message: idErr.Error()}
		response.Message = idErr.Error()
		return response
	}
	ctx, cancel := context.WithCancel(parent)
	now := time.Now().UnixMilli()
	state := models.SearchIndexState{
		RunID:     runID,
		Status:    models.JobStatusQueued,
		Progress:  models.JobProgress{Stage: StageWalking, Message: "Queued"},
		Totals:    models.SearchIndexTotals{Roots: len(roots)},
		StartedAt: now,
		Warnings:  []string{},
	}
	s.state = &state
	s.cancel = cancel
	s.running = true
	s.cancelling = false
	s.wg.Add(1)
	s.mu.Unlock()

	s.emitState(runID)
	go func() {
		defer s.wg.Done()
		s.run(ctx, cancel, runID, forceFull)
	}()

	response.Success = true
	response.Message = "indexing started"
	response.RunID = runID
	return response
}

func (s *Service) run(ctx context.Context, cancel context.CancelFunc, runID string, forceFull bool) {
	defer cancel()
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("search.index.panic runId=%s err=%v", runID, recovered)
			s.complete(runID, IndexResult{Totals: models.SearchIndexTotals{}, Warnings: []string{}}, fmt.Errorf("the indexing run stopped unexpectedly: %v", recovered))
		}
	}()

	indexer := &Indexer{
		Store:     s.store,
		Extractor: s.extractor,
		Workers:   s.workers,
		MaxFiles:  s.maxFiles,
		BatchSize: s.batchSize,
	}
	result, err := indexer.Run(ctx, forceFull, func(progress models.JobProgress, totals models.SearchIndexTotals) {
		s.reportProgress(runID, progress, totals)
	})
	s.complete(runID, result, err)
}

func (s *Service) reportProgress(runID string, progress models.JobProgress, totals models.SearchIndexTotals) {
	s.mu.Lock()
	if s.state == nil || s.state.RunID != runID || isTerminalStatus(s.state.Status) {
		s.mu.Unlock()
		return
	}
	s.state.Status = models.JobStatusRunning
	s.state.Progress = progress
	s.state.Totals = totals
	s.mu.Unlock()

	s.emit(ProgressEventName, models.SearchProgressEvent{
		RunID:    runID,
		Status:   models.JobStatusRunning,
		Progress: progress,
		Totals:   totals,
	})
}

func (s *Service) complete(runID string, result IndexResult, runErr error) {
	s.mu.Lock()
	if s.state == nil || s.state.RunID != runID {
		s.mu.Unlock()
		return
	}
	status := models.JobStatusSuccess
	success := true
	message := fmt.Sprintf(
		"Indexed %d of %d files (%d unchanged, %d skipped, %d removed, %d errors).",
		result.Totals.FilesIndexed,
		result.Totals.FilesScanned,
		result.Totals.FilesUnchanged,
		result.Totals.FilesSkipped,
		result.Totals.FilesRemoved,
		result.Totals.FilesErrors,
	)
	switch {
	case errors.Is(runErr, context.Canceled), errors.Is(runErr, context.DeadlineExceeded):
		status = models.JobStatusCancelled
		success = false
		message = "indexing cancelled"
	case runErr != nil:
		status = models.JobStatusFailed
		success = false
		message = runErr.Error()
	}

	s.state.Status = status
	s.state.Success = success
	s.state.Message = message
	s.state.Totals = result.Totals
	s.state.Warnings = append([]string(nil), result.Warnings...)
	if s.state.Warnings == nil {
		s.state.Warnings = []string{}
	}
	s.state.Progress = models.JobProgress{
		Current: result.Totals.FilesScanned,
		Total:   result.Totals.FilesScanned,
		Stage:   StageDone,
		Message: message,
	}
	s.state.EndedAt = time.Now().UnixMilli()
	s.cancel = nil
	s.running = false
	s.cancelling = false
	s.mu.Unlock()

	s.emitState(runID)
}

// CancelIndex asks the active run to stop; the run emits its cancelled state.
func (s *Service) CancelIndex() models.SearchActionResponse {
	response := models.SearchActionResponse{}
	if s == nil {
		response.Error = &models.SearchError{Code: CodeUnavailable, Message: "The search service is not available."}
		response.Message = response.Error.Message
		return response
	}
	s.mu.Lock()
	if failure := s.initFailureLocked(); failure != nil {
		s.mu.Unlock()
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	if !s.running || s.cancel == nil {
		failure := &Error{Code: CodeNoRun, Message: "No indexing run is active."}
		s.mu.Unlock()
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	if s.cancelling {
		s.mu.Unlock()
		response.Success = true
		response.Message = "cancellation already requested"
		return response
	}
	s.cancelling = true
	cancel := s.cancel
	s.mu.Unlock()
	cancel()

	response.Success = true
	response.Message = "cancellation requested"
	return response
}

// ClearIndex removes every root, indexed file and FTS document.
func (s *Service) ClearIndex() models.SearchActionResponse {
	response := models.SearchActionResponse{}
	if s == nil {
		response.Error = &models.SearchError{Code: CodeUnavailable, Message: "The search service is not available."}
		response.Message = response.Error.Message
		return response
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if failure := s.initFailureLocked(); failure != nil {
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	if s.running {
		failure := &Error{Code: CodeIndexBusy, Message: "Cancel the running index before clearing it."}
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	if clearErr := s.store.Clear(context.Background()); clearErr != nil {
		response.Error = clearErr.ToModel()
		response.Message = clearErr.Message
		return response
	}
	s.state = nil
	response.Success = true
	response.Message = "index cleared"
	return response
}

// Search runs one bounded query against the index.
func (s *Service) Search(request models.SearchRequest) models.SearchResponse {
	if s == nil {
		response := models.SearchResponse{Hits: []models.SearchHit{}}
		response.Error = &models.SearchError{Code: CodeUnavailable, Message: "The search service is not available."}
		response.Message = response.Error.Message
		return response
	}
	s.mu.Lock()
	if failure := s.initFailureLocked(); failure != nil {
		s.mu.Unlock()
		response := models.SearchResponse{Hits: []models.SearchHit{}}
		response.Error = failure.ToModel()
		response.Message = failure.Message
		return response
	}
	store := s.store
	s.mu.Unlock()

	response, searchErr := store.Search(context.Background(), request)
	if searchErr != nil {
		response.Hits = []models.SearchHit{}
		response.Error = searchErr.ToModel()
		response.Message = searchErr.Message
		return response
	}
	response.Error = nil
	return response
}

// Shutdown cancels the active run, waits for it to exit and closes the store.
func (s *Service) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	cancel := s.cancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	var waitErr error
	select {
	case <-done:
	case <-ctx.Done():
		waitErr = ctx.Err()
	}
	if s.store != nil {
		if closeErr := s.store.Close(); closeErr != nil && waitErr == nil {
			waitErr = closeErr
		}
	}

	return waitErr
}

func (s *Service) emitState(runID string) {
	s.mu.Lock()
	if s.state == nil || s.state.RunID != runID {
		s.mu.Unlock()
		return
	}
	state := cloneState(*s.state)
	s.mu.Unlock()

	s.emit(StateEventName, state)
}

func cloneState(state models.SearchIndexState) models.SearchIndexState {
	cloned := state
	cloned.Warnings = append([]string(nil), state.Warnings...)
	if cloned.Warnings == nil {
		cloned.Warnings = []string{}
	}

	return cloned
}

func isTerminalStatus(status string) bool {
	switch status {
	case models.JobStatusSuccess, models.JobStatusPartialSuccess,
		models.JobStatusFailed, models.JobStatusCancelled, models.JobStatusInterrupted:
		return true
	default:
		return false
	}
}

func newRunID() (string, error) {
	var buffer [16]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return "", fmt.Errorf("search: generate run id: %w", err)
	}

	return hex.EncodeToString(buffer[:]), nil
}
