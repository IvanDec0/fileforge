package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"fileforge-desktop/internal/models"
)

type countingExtractor struct {
	mu       sync.Mutex
	calls    map[string]int
	total    int
	delegate FileExtractor
}

func newCountingExtractor() *countingExtractor {
	return &countingExtractor{calls: make(map[string]int), delegate: NewExtractor()}
}

func (c *countingExtractor) Extract(ctx context.Context, path, ext string) Extraction {
	c.mu.Lock()
	c.calls[path]++
	c.total++
	c.mu.Unlock()
	return c.delegate.Extract(ctx, path, ext)
}

func (c *countingExtractor) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.total
}

type blockingExtractor struct {
	started chan struct{}
	once    sync.Once
}

func (b *blockingExtractor) Extract(ctx context.Context, _ string, _ string) Extraction {
	b.once.Do(func() {
		if b.started != nil {
			close(b.started)
		}
	})
	<-ctx.Done()
	return Extraction{State: models.SearchFileStateError, ErrorCode: CodeCancelled}
}

type partialExtractor struct {
	delegate FileExtractor
	calls    atomic.Int32
	blockAt  int32
	started  chan struct{}
	once     sync.Once
}

func (p *partialExtractor) Extract(ctx context.Context, path, ext string) Extraction {
	call := p.calls.Add(1)
	if call >= p.blockAt {
		p.once.Do(func() {
			if p.started != nil {
				close(p.started)
			}
		})
		<-ctx.Done()
		return Extraction{State: models.SearchFileStateError, ErrorCode: CodeCancelled}
	}
	return Extraction{
		Kind:  models.SearchKindText,
		Text:  "partial needle",
		State: models.SearchFileStateIndexed,
	}
}

type slowExtractor struct {
	delegate FileExtractor
	delay    time.Duration
}

func (s *slowExtractor) Extract(ctx context.Context, path, ext string) Extraction {
	select {
	case <-time.After(s.delay):
	case <-ctx.Done():
		return Extraction{State: models.SearchFileStateError, ErrorCode: CodeCancelled}
	}
	return s.delegate.Extract(ctx, path, ext)
}

func TestIndexerIncrementalChangesAndDeletion(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := t.TempDir()
	root, addErr := store.AddRoot(ctx, rootDir)
	if addErr != nil {
		t.Fatal(addErr)
	}
	txtPath := writeTextFixture(t, rootDir, "one.txt", "first needle")
	mdPath := writeTextFixture(t, rootDir, "two.md", "second needle")
	writeTextFixture(t, rootDir, filepath.Join("sub", "page.html"), "<html><body><p>html needle</p></body></html>")

	extractor := newCountingExtractor()
	indexer := &Indexer{Store: store, Extractor: extractor, Workers: 2, BatchSize: 2}

	first, err := indexer.Run(ctx, false, nil)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if extractor.count() != 3 {
		t.Fatalf("extractor calls = %d, want 3", extractor.count())
	}
	if first.Totals.FilesScanned != 3 || first.Totals.FilesIndexed != 3 || first.Totals.FilesUnchanged != 0 {
		t.Fatalf("first totals = %+v", first.Totals)
	}
	firstSearch, searchErr := store.Search(ctx, models.SearchRequest{Query: "needle"})
	if searchErr != nil || len(firstSearch.Hits) != 3 {
		t.Fatalf("search after first = %+v err=%v", firstSearch, searchErr)
	}

	second, err := indexer.Run(ctx, false, nil)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if extractor.count() != 3 {
		t.Fatalf("unchanged second run invoked extractor: calls = %d", extractor.count())
	}
	if second.Totals.FilesIndexed != 0 || second.Totals.FilesUnchanged != 3 || second.Totals.FilesScanned != 3 {
		t.Fatalf("second totals = %+v", second.Totals)
	}

	// Change one file: only that file is re-extracted and old text is replaced.
	if err := os.WriteFile(txtPath, []byte("updated zebra content"), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(txtPath, future, future); err != nil {
		t.Fatal(err)
	}
	third, err := indexer.Run(ctx, false, nil)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if extractor.count() != 4 {
		t.Fatalf("extractor calls after change = %d, want 4", extractor.count())
	}
	if third.Totals.FilesIndexed != 1 || third.Totals.FilesUnchanged != 2 {
		t.Fatalf("third totals = %+v", third.Totals)
	}
	zebra, searchErr := store.Search(ctx, models.SearchRequest{Query: "zebra"})
	if searchErr != nil || len(zebra.Hits) != 1 || zebra.Hits[0].Path != txtPath {
		t.Fatalf("search zebra = %+v err=%v", zebra, searchErr)
	}
	needle, searchErr := store.Search(ctx, models.SearchRequest{Query: "needle"})
	if searchErr != nil || len(needle.Hits) != 2 {
		t.Fatalf("search needle after change = %+v err=%v", needle, searchErr)
	}
	old, searchErr := store.Search(ctx, models.SearchRequest{Query: "first"})
	if searchErr != nil || len(old.Hits) != 0 {
		t.Fatalf("old text still searchable: %+v err=%v", old, searchErr)
	}

	// Deleting a file removes its rows and FTS document.
	if err := os.Remove(mdPath); err != nil {
		t.Fatal(err)
	}
	fourth, err := indexer.Run(ctx, false, nil)
	if err != nil {
		t.Fatalf("fourth run: %v", err)
	}
	if fourth.Totals.FilesRemoved != 1 || fourth.Totals.FilesScanned != 2 || fourth.Totals.FilesUnchanged != 2 {
		t.Fatalf("fourth totals = %+v", fourth.Totals)
	}
	needle, searchErr = store.Search(ctx, models.SearchRequest{Query: "needle"})
	if searchErr != nil || len(needle.Hits) != 1 || needle.Hits[0].Path != filepath.Join(rootDir, "sub", "page.html") {
		t.Fatalf("search needle after delete = %+v err=%v", needle, searchErr)
	}
	if _, found, _ := store.FileByPath(ctx, mdPath); found {
		t.Fatal("deleted file still present in index")
	}

	// Force full re-extracts every candidate even when stat is unchanged.
	beforeForce := extractor.count()
	forced, err := indexer.Run(ctx, true, nil)
	if err != nil {
		t.Fatalf("forced run: %v", err)
	}
	if forced.Totals.FilesIndexed != 2 || forced.Totals.FilesUnchanged != 0 {
		t.Fatalf("forced totals = %+v", forced.Totals)
	}
	if extractor.count()-beforeForce != 2 {
		t.Fatalf("forced extractor calls = %d, want 2", extractor.count()-beforeForce)
	}
	_ = root
}

func TestIndexerSkipsHiddenTempSymlinksIndexDirAndDepth(t *testing.T) {
	rootDir := t.TempDir()
	storePath := filepath.Join(rootDir, "config", "search_index.db")
	if err := os.MkdirAll(filepath.Dir(storePath), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := Open(storePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	ctx := context.Background()
	if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
		t.Fatal(addErr)
	}

	writeTextFixture(t, rootDir, "visible.txt", "visible needle")
	writeTextFixture(t, rootDir, filepath.Join("a", "ok.txt"), "allowed depth needle")
	writeTextFixture(t, rootDir, filepath.Join("a", "b", "deep.txt"), "too deep needle")
	writeTextFixture(t, rootDir, filepath.Join(".hidden", "hidden.txt"), "hidden needle")
	writeTextFixture(t, rootDir, ".dotfile.txt", "dot needle")
	writeTextFixture(t, rootDir, "draft.tmp", "temp needle")
	writeTextFixture(t, rootDir, "~$draft.txt", "draft needle")
	writeTextFixture(t, rootDir, filepath.Join("config", "config-secret.txt"), "config needle")

	outside := t.TempDir()
	writeTextFixture(t, outside, "outside.txt", "outside needle")
	if err := os.Symlink(outside, filepath.Join(rootDir, "linked-dir")); err != nil {
		t.Logf("symlink unavailable: %v", err)
	} else {
		if err := os.Symlink(filepath.Join(outside, "outside.txt"), filepath.Join(rootDir, "linked-file.txt")); err != nil {
			t.Logf("file symlink unavailable: %v", err)
		}
	}

	indexer := &Indexer{Store: store, Extractor: NewExtractor(), MaxDepth: 1}
	result, runErr := indexer.Run(ctx, false, nil)
	if runErr != nil {
		t.Fatalf("Run: %v", runErr)
	}
	if result.Totals.FilesScanned != 2 || result.Totals.FilesIndexed != 2 {
		t.Fatalf("totals = %+v, warnings=%v", result.Totals, result.Warnings)
	}
	for query, want := range map[string]int{
		"visible": 1,
		"allowed": 1,
		"too":     0,
		"hidden":  0,
		"dot":     0,
		"temp":    0,
		"draft":   0,
		"config":  0,
		"outside": 0,
		"secret":  0,
	} {
		response, searchErr := store.Search(ctx, models.SearchRequest{Query: query})
		if searchErr != nil {
			t.Fatalf("search %q: %v", query, searchErr)
		}
		if len(response.Hits) != want {
			t.Fatalf("search %q hits = %d, want %d (%+v)", query, len(response.Hits), want, response.Hits)
		}
	}
	if _, found, _ := store.FileByPath(ctx, storePath); found {
		t.Fatal("index database was indexed")
	}
}

func TestIndexerFileCap(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := t.TempDir()
	if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
		t.Fatal(addErr)
	}
	for index := 0; index < 6; index++ {
		writeTextFixture(t, rootDir, "file"+string(rune('a'+index))+".txt", "cap needle")
	}
	indexer := &Indexer{Store: store, Extractor: NewExtractor(), MaxFiles: 2}
	result, err := indexer.Run(ctx, false, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if result.Totals.FilesScanned != 2 || result.Totals.FilesIndexed != 2 {
		t.Fatalf("totals = %+v", result.Totals)
	}
	foundCapWarning := false
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "cap") {
			foundCapWarning = true
		}
	}
	if !foundCapWarning {
		t.Fatalf("warnings = %v, want cap warning", result.Warnings)
	}
	response, searchErr := store.Search(ctx, models.SearchRequest{Query: "cap"})
	if searchErr != nil || len(response.Hits) != 2 {
		t.Fatalf("search = %+v err=%v", response, searchErr)
	}
}

func TestIndexerRecordsErrorsAndSkips(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := t.TempDir()
	if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
		t.Fatal(addErr)
	}
	validPath := writeTextFixture(t, rootDir, "valid.txt", "searchable needle")
	binaryPath := writeFixture(t, rootDir, "binary.txt", []byte("bin\x00ary"))
	scannedPath := writeFixture(t, rootDir, "scanned.pdf", makePDFBytes(t, ""))
	encryptedPath := writeFixture(t, rootDir, "locked.pdf", makeEncryptedPDFBytes(t))
	corruptDOCXPath := writeTextFixture(t, rootDir, "broken.docx", "not a zip")
	corruptPDFPath := writeTextFixture(t, rootDir, "broken.pdf", "%PDF-1.7 broken")
	corruptEPUBPath := writeTextFixture(t, rootDir, "broken.epub", "not a zip")

	indexer := &Indexer{Store: store, Extractor: NewExtractor(), Workers: 2, BatchSize: 2}
	result, err := indexer.Run(ctx, false, nil)
	if err != nil {
		t.Fatalf("Run must not abort on per-file errors: %v", err)
	}
	if result.Totals.FilesIndexed != 1 {
		t.Fatalf("indexed = %d, want 1 (totals=%+v)", result.Totals.FilesIndexed, result.Totals)
	}
	if result.Totals.FilesErrors != 4 {
		t.Fatalf("errors = %d, want 4 (totals=%+v)", result.Totals.FilesErrors, result.Totals)
	}
	if result.Totals.FilesSkipped != 2 {
		t.Fatalf("skipped = %d, want 2 (totals=%+v)", result.Totals.FilesSkipped, result.Totals)
	}

	expect := []struct {
		path  string
		state string
		code  string
	}{
		{validPath, models.SearchFileStateIndexed, ""},
		{binaryPath, models.SearchFileStateSkipped, FileErrorBinary},
		{scannedPath, models.SearchFileStateSkipped, FileErrorPDFNoText},
		{encryptedPath, models.SearchFileStateError, FileErrorPDFEncrypted},
		{corruptDOCXPath, models.SearchFileStateError, FileErrorDOCXInvalid},
		{corruptPDFPath, models.SearchFileStateError, FileErrorPDFInvalid},
		{corruptEPUBPath, models.SearchFileStateError, FileErrorEPUBInvalid},
	}
	for _, tc := range expect {
		record, found, byPathErr := store.FileByPath(ctx, tc.path)
		if byPathErr != nil || !found {
			t.Fatalf("FileByPath(%s) found=%v err=%v", tc.path, found, byPathErr)
		}
		if record.State != tc.state || record.ErrorCode != tc.code {
			t.Fatalf("FileByPath(%s) = state=%s code=%s, want %s/%s", tc.path, record.State, record.ErrorCode, tc.state, tc.code)
		}
		if len(record.ErrorMessage) > maxErrorMessageBytes {
			t.Fatalf("error message too long: %d bytes", len(record.ErrorMessage))
		}
	}
	response, searchErr := store.Search(ctx, models.SearchRequest{Query: "searchable"})
	if searchErr != nil || len(response.Hits) != 1 || response.Hits[0].Path != validPath {
		t.Fatalf("search = %+v err=%v", response, searchErr)
	}
	secret, searchErr := store.Search(ctx, models.SearchRequest{Query: "secret"})
	if searchErr != nil || len(secret.Hits) != 0 {
		t.Fatalf("encrypted content searchable: %+v err=%v", secret, searchErr)
	}
}

func TestIndexerCancellationMidRunAndReuse(t *testing.T) {
	t.Run("blocks and cancels before commit", func(t *testing.T) {
		store := newTestStore(t)
		ctx := context.Background()
		rootDir := t.TempDir()
		if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
			t.Fatal(addErr)
		}
		writeTextFixture(t, rootDir, "pre.txt", "preexisting needle")
		if _, err := (&Indexer{Store: store, Extractor: NewExtractor()}).Run(ctx, false, nil); err != nil {
			t.Fatal(err)
		}
		writeTextFixture(t, rootDir, "new.txt", "new needle")

		blocker := &blockingExtractor{started: make(chan struct{})}
		// Force full so the preexisting file is re-extracted and blocks too.
		indexer := &Indexer{Store: store, Extractor: blocker, Workers: 1}
		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() {
			_, runErr := indexer.Run(runCtx, true, nil)
			done <- runErr
		}()
		select {
		case <-blocker.started:
		case <-time.After(5 * time.Second):
			t.Fatal("extractor never started")
		}
		cancel()
		select {
		case runErr := <-done:
			if !errors.Is(runErr, context.Canceled) {
				t.Fatalf("Run err = %v, want context.Canceled", runErr)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("cancelled run did not finish")
		}
		// Previously committed index remains searchable and usable.
		response, searchErr := store.Search(ctx, models.SearchRequest{Query: "preexisting"})
		if searchErr != nil || len(response.Hits) != 1 {
			t.Fatalf("search after cancel = %+v err=%v", response, searchErr)
		}
		if _, err := (&Indexer{Store: store, Extractor: NewExtractor()}).Run(ctx, false, nil); err != nil {
			t.Fatalf("run after cancel: %v", err)
		}
	})

	t.Run("commits completed batches before cancel", func(t *testing.T) {
		store := newTestStore(t)
		ctx := context.Background()
		rootDir := t.TempDir()
		if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
			t.Fatal(addErr)
		}
		for index := 0; index < 8; index++ {
			writeTextFixture(t, rootDir, "file"+string(rune('a'+index))+".txt", "file content")
		}
		extractor := &partialExtractor{delegate: NewExtractor(), blockAt: 4, started: make(chan struct{})}
		indexer := &Indexer{Store: store, Extractor: extractor, Workers: 1, BatchSize: 1}
		runCtx, cancel := context.WithCancel(ctx)
		done := make(chan IndexResult, 1)
		errCh := make(chan error, 1)
		go func() {
			result, runErr := indexer.Run(runCtx, false, nil)
			done <- result
			errCh <- runErr
		}()
		select {
		case <-extractor.started:
		case <-time.After(5 * time.Second):
			t.Fatal("4th extraction never started")
		}
		// Wait until the first three batch-of-one commits are visible.
		deadline := time.Now().Add(2 * time.Second)
		for {
			response, searchErr := store.Search(ctx, models.SearchRequest{Query: "partial"})
			if searchErr != nil {
				t.Fatalf("search: %v", searchErr)
			}
			if len(response.Hits) == 3 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("expected 3 committed hits before cancel, got %d", len(response.Hits))
			}
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
		select {
		case runErr := <-errCh:
			if !errors.Is(runErr, context.Canceled) {
				t.Fatalf("Run err = %v, want context.Canceled", runErr)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("run did not return after cancel")
		}
		result := <-done
		if result.Totals.FilesIndexed != 3 {
			t.Fatalf("committed indexed = %d, want 3", result.Totals.FilesIndexed)
		}
	})
}

func TestIndexerWALConcurrentReadWhileIndexing(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := t.TempDir()
	if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
		t.Fatal(addErr)
	}
	const fileCount = 30
	for index := 0; index < fileCount; index++ {
		writeTextFixture(t, rootDir, "doc"+string(rune('a'+index%26))+string(rune('a'+index/26))+".txt", "concurrent needle")
	}
	indexer := &Indexer{
		Store:     store,
		Extractor: &slowExtractor{delegate: NewExtractor(), delay: 2 * time.Millisecond},
		Workers:   2,
		BatchSize: 1,
	}
	done := make(chan error, 1)
	go func() {
		_, runErr := indexer.Run(ctx, false, nil)
		done <- runErr
	}()

	searches := 0
	var searchErr error
	for {
		select {
		case runErr := <-done:
			if runErr != nil {
				t.Fatalf("indexer error: %v", runErr)
			}
			if searchErr != nil {
				t.Fatalf("concurrent search failed: %v", searchErr)
			}
			if searches == 0 {
				t.Fatal("search loop never ran during indexing")
			}
			response, finalErr := store.Search(ctx, models.SearchRequest{Query: "concurrent", Limit: MaxSearchLimit})
			if finalErr != nil || response.Total != fileCount {
				t.Fatalf("final search = %+v err=%v", response, finalErr)
			}
			return
		default:
			response, err := store.Search(ctx, models.SearchRequest{Query: "concurrent", Limit: MaxSearchLimit})
			if err != nil {
				searchErr = err
			} else if !response.Success {
				searchErr = errors.New(response.Message)
			}
			searches++
			time.Sleep(1 * time.Millisecond)
		}
	}
}

func TestIndexerMissingRootKeepsIndexedRows(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := filepath.Join(t.TempDir(), "removable")
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, addErr := store.AddRoot(ctx, rootDir); addErr != nil {
		t.Fatal(addErr)
	}
	writeTextFixture(t, rootDir, "keep.txt", "kept needle")
	if _, err := (&Indexer{Store: store, Extractor: NewExtractor()}).Run(ctx, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(rootDir); err != nil {
		t.Fatal(err)
	}
	result, err := (&Indexer{Store: store, Extractor: NewExtractor()}).Run(ctx, false, nil)
	if err != nil {
		t.Fatalf("Run with missing root: %v", err)
	}
	if len(result.Warnings) == 0 || !strings.Contains(strings.Join(result.Warnings, " "), "no longer available") {
		t.Fatalf("warnings = %v, want unavailable root warning", result.Warnings)
	}
	response, searchErr := store.Search(ctx, models.SearchRequest{Query: "kept"})
	if searchErr != nil || len(response.Hits) != 1 {
		t.Fatalf("missing root dropped indexed files: %+v err=%v", response, searchErr)
	}
}

func TestIndexerNoRootsError(t *testing.T) {
	store := newTestStore(t)
	_, err := (&Indexer{Store: store, Extractor: NewExtractor()}).Run(context.Background(), false, nil)
	var typed *Error
	if !errors.As(err, &typed) || typed.Code != CodeNoRoots {
		t.Fatalf("err = %v, want CodeNoRoots", err)
	}
}
