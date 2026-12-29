package search

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
)

type recordedEvent struct {
	name    string
	payload any
}

type recordingBus struct {
	mu     sync.Mutex
	events []recordedEvent
}

func (b *recordingBus) Emit(name string, payload any) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, recordedEvent{name: name, payload: payload})
}

func (b *recordingBus) snapshot() []recordedEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]recordedEvent(nil), b.events...)
}

func newTestService(t *testing.T, cfg Config) (*Service, *recordingBus) {
	t.Helper()
	if cfg.Path == "" {
		cfg.Path = filepath.Join(t.TempDir(), "search_index.db")
	}
	bus := cfg.Bus
	if bus == nil {
		bus = &recordingBus{}
		cfg.Bus = bus
	}
	service := NewService(cfg)
	t.Cleanup(func() {
		_ = service.Shutdown(context.Background())
	})
	recorder, _ := bus.(*recordingBus)
	return service, recorder
}

func waitForTerminalState(t *testing.T, service *Service, runID string) models.SearchIndexState {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		status := service.GetStatus()
		if status.Success && status.State != nil && status.State.RunID == runID {
			if status.State.Status != models.JobStatusQueued && status.State.Status != models.JobStatusRunning {
				return *status.State
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("run %s did not reach terminal state; last status = %+v", runID, status)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestServiceRootsLifecycle(t *testing.T) {
	service, _ := newTestService(t, Config{})
	status := service.GetStatus()
	if !status.Success || status.Running || status.State != nil || status.Summary.Roots != 0 {
		t.Fatalf("initial status = %+v", status)
	}
	roots := service.ListRoots()
	if !roots.Success || len(roots.Roots) != 0 {
		t.Fatalf("initial roots = %+v", roots)
	}

	missing := filepath.Join(t.TempDir(), "missing")
	if response := service.AddRoot(missing); response.Success || response.Error == nil || response.Error.Code != CodeRootInvalid {
		t.Fatalf("AddRoot missing = %+v", response)
	}
	dir := t.TempDir()
	added := service.AddRoot(dir)
	if !added.Success || added.Root == nil || added.Root.Path != dir || added.Root.ID == 0 {
		t.Fatalf("AddRoot = %+v", added)
	}
	duplicate := service.AddRoot(dir)
	if duplicate.Success || duplicate.Error == nil || duplicate.Error.Code != CodeRootExists {
		t.Fatalf("duplicate AddRoot = %+v", duplicate)
	}
	roots = service.ListRoots()
	if !roots.Success || len(roots.Roots) != 1 || roots.Roots[0].ID != added.Root.ID {
		t.Fatalf("roots = %+v", roots)
	}
	if removed := service.RemoveRoot(99999); removed.Success || removed.Error == nil || removed.Error.Code != CodeRootNotFound {
		t.Fatalf("RemoveRoot missing = %+v", removed)
	}
	if removed := service.RemoveRoot(added.Root.ID); !removed.Success {
		t.Fatalf("RemoveRoot = %+v", removed)
	}
	if err := service.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	after := service.ListRoots()
	if after.Success || after.Error == nil || after.Error.Code != CodeStoreUnavailable {
		t.Fatalf("ListRoots after shutdown = %+v", after)
	}
}

func TestServiceIndexSearchClearLifecycle(t *testing.T) {
	bus := &recordingBus{}
	service, _ := newTestService(t, Config{Bus: bus})
	rootDir := t.TempDir()
	writeTextFixture(t, rootDir, "alpha.txt", "alpha needle content")
	writeTextFixture(t, rootDir, "beta.md", "beta other content")
	added := service.AddRoot(rootDir)
	if !added.Success {
		t.Fatalf("AddRoot: %+v", added)
	}

	started := service.StartIndex(context.Background(), false)
	if !started.Success || started.RunID == "" {
		t.Fatalf("StartIndex = %+v", started)
	}
	state := waitForTerminalState(t, service, started.RunID)
	if state.Status != models.JobStatusSuccess || !state.Success {
		t.Fatalf("terminal state = %+v", state)
	}
	if state.Totals.FilesIndexed != 2 || state.Totals.FilesScanned != 2 {
		t.Fatalf("totals = %+v", state.Totals)
	}
	status := service.GetStatus()
	if !status.Success || status.Running || status.Summary.IndexedFiles != 2 || status.Summary.TotalTextBytes == 0 {
		t.Fatalf("status after index = %+v", status)
	}

	hits := service.Search(models.SearchRequest{Query: "needle"})
	if !hits.Success || len(hits.Hits) != 1 || hits.Hits[0].Name != "alpha.txt" {
		t.Fatalf("search = %+v", hits)
	}
	filtered := service.Search(models.SearchRequest{Query: "content", Kinds: []string{models.SearchKindHTML}})
	if !filtered.Success || len(filtered.Hits) != 0 {
		t.Fatalf("filtered search = %+v", filtered)
	}

	// A second incremental run skips both files.
	second := service.StartIndex(context.Background(), false)
	if !second.Success {
		t.Fatalf("second StartIndex = %+v", second)
	}
	secondState := waitForTerminalState(t, service, second.RunID)
	if secondState.Totals.FilesUnchanged != 2 || secondState.Totals.FilesIndexed != 0 {
		t.Fatalf("second totals = %+v", secondState.Totals)
	}

	events := bus.snapshot()
	stateEvents := 0
	progressEvents := 0
	for _, event := range events {
		switch event.name {
		case StateEventName:
			payload, ok := event.payload.(models.SearchIndexState)
			if !ok {
				t.Fatalf("state event payload type = %T", event.payload)
			}
			if payload.RunID == "" {
				t.Fatalf("state event without run id: %+v", payload)
			}
			stateEvents++
		case ProgressEventName:
			payload, ok := event.payload.(models.SearchProgressEvent)
			if !ok {
				t.Fatalf("progress event payload type = %T", event.payload)
			}
			if payload.RunID == "" {
				t.Fatalf("progress event without run id: %+v", payload)
			}
			progressEvents++
		}
	}
	if stateEvents < 4 {
		t.Fatalf("state events = %d, want at least 4 (queued+terminal for two runs)", stateEvents)
	}
	if progressEvents == 0 {
		t.Fatal("expected at least one search/progress event")
	}

	cleared := service.ClearIndex()
	if !cleared.Success {
		t.Fatalf("ClearIndex = %+v", cleared)
	}
	afterClear := service.GetStatus()
	if !afterClear.Success || afterClear.Summary.Roots != 0 || afterClear.Summary.Files != 0 || afterClear.State != nil {
		t.Fatalf("status after clear = %+v", afterClear)
	}
	if roots := service.ListRoots(); len(roots.Roots) != 0 {
		t.Fatalf("roots after clear = %+v", roots)
	}
	noRoots := service.StartIndex(context.Background(), false)
	if noRoots.Success || noRoots.Error == nil || noRoots.Error.Code != CodeNoRoots {
		t.Fatalf("StartIndex without roots = %+v", noRoots)
	}
}

func TestServiceBusyCancelAndShutdown(t *testing.T) {
	blocker := &blockingExtractor{started: make(chan struct{})}
	service, bus := newTestService(t, Config{Extractor: blocker})
	rootDir := t.TempDir()
	writeTextFixture(t, rootDir, "slow.txt", "slow needle")
	added := service.AddRoot(rootDir)
	if !added.Success {
		t.Fatalf("AddRoot: %+v", added)
	}
	started := service.StartIndex(context.Background(), false)
	if !started.Success {
		t.Fatalf("StartIndex: %+v", started)
	}
	select {
	case <-blocker.started:
	case <-time.After(5 * time.Second):
		t.Fatal("blocking extractor never started")
	}

	if busy := service.StartIndex(context.Background(), false); busy.Success || busy.Error == nil || busy.Error.Code != CodeIndexBusy {
		t.Fatalf("busy StartIndex = %+v", busy)
	}
	if busy := service.AddRoot(t.TempDir()); busy.Success || busy.Error == nil || busy.Error.Code != CodeIndexBusy {
		t.Fatalf("AddRoot while running = %+v", busy)
	}
	if busy := service.RemoveRoot(added.Root.ID); busy.Success || busy.Error == nil || busy.Error.Code != CodeIndexBusy {
		t.Fatalf("RemoveRoot while running = %+v", busy)
	}
	if busy := service.ClearIndex(); busy.Success || busy.Error == nil || busy.Error.Code != CodeIndexBusy {
		t.Fatalf("ClearIndex while running = %+v", busy)
	}

	if cancel := service.CancelIndex(); !cancel.Success {
		t.Fatalf("CancelIndex = %+v", cancel)
	}
	state := waitForTerminalState(t, service, started.RunID)
	if state.Status != models.JobStatusCancelled || state.Success {
		t.Fatalf("cancelled state = %+v", state)
	}
	if again := service.CancelIndex(); again.Success || again.Error == nil || again.Error.Code != CodeNoRun {
		t.Fatalf("CancelIndex with no run = %+v", again)
	}

	// Capture the state events emitted by the cancelled run.
	foundCancelled := false
	for _, event := range bus.snapshot() {
		if event.name != StateEventName {
			continue
		}
		if state, ok := event.payload.(models.SearchIndexState); ok && state.Status == models.JobStatusCancelled {
			foundCancelled = true
		}
	}
	if !foundCancelled {
		t.Fatal("cancelled state event was not emitted")
	}
}

func TestServiceShutdownCancelsActiveRun(t *testing.T) {
	blocker := &blockingExtractor{started: make(chan struct{})}
	service, _ := newTestService(t, Config{Extractor: blocker})
	rootDir := t.TempDir()
	writeTextFixture(t, rootDir, "slow.txt", "slow content")
	if added := service.AddRoot(rootDir); !added.Success {
		t.Fatalf("AddRoot: %+v", added)
	}
	started := service.StartIndex(context.Background(), false)
	if !started.Success {
		t.Fatalf("StartIndex: %+v", started)
	}
	select {
	case <-blocker.started:
	case <-time.After(5 * time.Second):
		t.Fatal("blocking extractor never started")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := service.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if status := service.GetStatus(); status.Success || status.Error == nil || status.Error.Code != CodeStoreUnavailable {
		t.Fatalf("GetStatus after shutdown = %+v", status)
	}
}

func TestServiceCorruptIndexRecoveryWarning(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "search_index.db")
	if err := os.WriteFile(path, []byte("garbage bytes not sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
	service, _ := newTestService(t, Config{Path: path})
	status := service.GetStatus()
	if !status.Success {
		t.Fatalf("status after recovery = %+v", status)
	}
	if len(status.Warnings) == 0 || !strings.Contains(strings.Join(status.Warnings, " "), "corrupt") {
		t.Fatalf("warnings = %v, want corrupt recovery warning", status.Warnings)
	}
	if added := service.AddRoot(t.TempDir()); !added.Success {
		t.Fatalf("AddRoot after recovery = %+v", added)
	}
}

func TestServiceSearchErrorsAndStoreFailure(t *testing.T) {
	service, _ := newTestService(t, Config{})
	emptyQuery := service.Search(models.SearchRequest{Query: ""})
	if emptyQuery.Success || emptyQuery.Error == nil || emptyQuery.Error.Code != CodeQueryEmpty {
		t.Fatalf("empty query = %+v", emptyQuery)
	}
	noRoots := service.Search(models.SearchRequest{Query: "anything"})
	if !noRoots.Success || len(noRoots.Hits) != 0 {
		t.Fatalf("search on empty index = %+v", noRoots)
	}

	blockerDir := t.TempDir()
	blockerFile := filepath.Join(blockerDir, "not-a-dir")
	if err := os.WriteFile(blockerFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	failed := NewService(Config{Path: filepath.Join(blockerFile, "search_index.db")})
	t.Cleanup(func() {
		_ = failed.Shutdown(context.Background())
	})
	status := failed.GetStatus()
	if status.Success || status.Error == nil || status.Error.Code != CodeStoreFailed {
		t.Fatalf("failed service status = %+v", status)
	}
	if roots := failed.ListRoots(); roots.Success || roots.Error == nil || roots.Error.Code != CodeStoreFailed {
		t.Fatalf("failed service roots = %+v", roots)
	}
	if started := failed.StartIndex(context.Background(), false); started.Success || started.Error == nil || started.Error.Code != CodeStoreFailed {
		t.Fatalf("failed service start = %+v", started)
	}
	if search := failed.Search(models.SearchRequest{Query: "x"}); search.Success || search.Error == nil || search.Error.Code != CodeStoreFailed {
		t.Fatalf("failed service search = %+v", search)
	}
}
