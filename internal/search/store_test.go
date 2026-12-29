package search

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreOpenSchemaAndPragmas(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested", "search_index.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()
	if store.Path() != path {
		// Open resolves the path, and t.TempDir paths are already absolute.
		t.Fatalf("Path() = %q, want %q", store.Path(), path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("db file missing: %v", err)
	}
	if warnings := store.Warnings(); len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}

	var journal string
	if err := store.writeDB.QueryRow(`PRAGMA journal_mode`).Scan(&journal); err != nil {
		t.Fatalf("journal_mode: %v", err)
	}
	if !strings.EqualFold(journal, "wal") {
		t.Fatalf("journal_mode = %q, want wal", journal)
	}
	var busyTimeout int
	if err := store.readDB.QueryRow(`PRAGMA busy_timeout`).Scan(&busyTimeout); err != nil {
		t.Fatalf("busy_timeout: %v", err)
	}
	if busyTimeout < busyTimeoutMS {
		t.Fatalf("busy_timeout = %d, want >= %d", busyTimeout, busyTimeoutMS)
	}
	var foreignKeys int
	if err := store.writeDB.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatalf("foreign_keys: %v", err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, want 1", foreignKeys)
	}
	var version int
	if err := store.writeDB.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if version != CurrentSchemaVersion {
		t.Fatalf("user_version = %d, want %d", version, CurrentSchemaVersion)
	}
	for _, table := range []string{"meta", "roots", "files", "docs"} {
		var count int
		if err := store.writeDB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = ?`, table).Scan(&count); err != nil {
			t.Fatalf("sqlite_master %s: %v", table, err)
		}
		if count != 1 {
			t.Fatalf("table %s missing", table)
		}
	}
	// Opening an existing healthy database must not report recovery warnings.
	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(reopened.Warnings()) != 0 {
		t.Fatalf("reopen warnings = %v", reopened.Warnings())
	}
	_ = reopened.Close()
}

func TestStoreDefaultPathUsesConfigDir(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)
	path := DefaultPath()
	wantSuffix := filepath.Join("fileforge", DefaultDBFileName)
	if !strings.HasSuffix(filepath.ToSlash(path), filepath.ToSlash(wantSuffix)) {
		t.Fatalf("DefaultPath() = %q, want suffix %q", path, wantSuffix)
	}
	if !strings.HasPrefix(path, configDir) {
		t.Fatalf("DefaultPath() = %q, want prefix %q", path, configDir)
	}
}

func TestStoreCorruptRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "search_index.db")
	if err := os.WriteFile(path, []byte("this is not a sqlite database"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open corrupt db: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()
	if len(store.Warnings()) != 1 || !strings.Contains(store.Warnings()[0], "corrupt") {
		t.Fatalf("warnings = %v, want corrupt recovery warning", store.Warnings())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	backups := 0
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".corrupt-") {
			backups++
		}
	}
	if backups != 1 {
		t.Fatalf("backup files = %d, entries = %v", backups, entries)
	}
	if _, addErr := store.AddRoot(context.Background(), t.TempDir()); addErr != nil {
		t.Fatalf("AddRoot on recovered store: %v", addErr)
	}
}

func TestStoreIncompatibleSchemaRecovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "search_index.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`CREATE TABLE future (id INTEGER); PRAGMA user_version = 99;`); err != nil {
		t.Fatal(err)
	}
	_ = raw.Close()

	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open incompatible db: %v", err)
	}
	defer func() {
		_ = store.Close()
	}()
	if len(store.Warnings()) != 1 {
		t.Fatalf("warnings = %v, want recovery warning", store.Warnings())
	}
	var version int
	if err := store.writeDB.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != CurrentSchemaVersion {
		t.Fatalf("recreated user_version = %d, want %d", version, CurrentSchemaVersion)
	}
}

func TestStoreRootLifecycleAndValidation(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	dir := t.TempDir()
	parent := filepath.Join(dir, "parent")
	nested := filepath.Join(parent, "nested")
	sibling := filepath.Join(dir, "sibling")
	for _, path := range []string{parent, nested, sibling} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	filePath := writeTextFixture(t, dir, "file.txt", "not a folder")

	roots, listErr := store.Roots(ctx)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(roots) != 0 {
		t.Fatalf("initial roots = %+v, want empty", roots)
	}

	if _, addErr := store.AddRoot(ctx, ""); addErr == nil || addErr.Code != CodeRootInvalid {
		t.Fatalf("empty root err = %+v", addErr)
	}
	if _, addErr := store.AddRoot(ctx, filepath.Join(dir, "missing")); addErr == nil || addErr.Code != CodeRootInvalid {
		t.Fatalf("missing root err = %+v", addErr)
	}
	if _, addErr := store.AddRoot(ctx, filePath); addErr == nil || addErr.Code != CodeRootInvalid {
		t.Fatalf("file root err = %+v", addErr)
	}

	first, addErr := store.AddRoot(ctx, parent)
	if addErr != nil {
		t.Fatalf("AddRoot parent: %v", addErr)
	}
	if first.ID == 0 || first.Path != parent {
		t.Fatalf("root = %+v", first)
	}
	if _, addErr := store.AddRoot(ctx, parent+string(os.PathSeparator)); addErr == nil || addErr.Code != CodeRootExists {
		t.Fatalf("duplicate root err = %+v", addErr)
	}
	if _, addErr := store.AddRoot(ctx, nested); addErr == nil || addErr.Code != CodeRootOverlap {
		t.Fatalf("nested root err = %+v", addErr)
	}
	second, addErr := store.AddRoot(ctx, sibling)
	if addErr != nil {
		t.Fatalf("AddRoot sibling: %v", addErr)
	}

	// Adding a folder that contains an existing indexed root is also rejected.
	outer := filepath.Join(dir, "outer")
	inner := filepath.Join(outer, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, addErr := store.AddRoot(ctx, inner); addErr != nil {
		t.Fatalf("AddRoot inner: %v", addErr)
	}
	if _, addErr := store.AddRoot(ctx, outer); addErr == nil || addErr.Code != CodeRootOverlap {
		t.Fatalf("outer root err = %+v", addErr)
	}

	roots, listErr = store.Roots(ctx)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(roots) != 3 || roots[0].ID != first.ID || roots[1].ID != second.ID {
		t.Fatalf("roots = %+v", roots)
	}
	found, ok, byIDErr := store.RootByID(ctx, second.ID)
	if byIDErr != nil || !ok || found.Path != sibling {
		t.Fatalf("RootByID = %+v ok=%v err=%v", found, ok, byIDErr)
	}
	if _, ok, _ := store.RootByID(ctx, 99999); ok {
		t.Fatal("RootByID found nonexistent id")
	}

	// Indexed files and FTS rows are deleted with their root.
	record := testRecord(first.ID, parent, "indexed.txt", "text", "rootbound needle", 12)
	if upsertErr := store.UpsertBatch(ctx, []FileRecord{record}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	before, searchErr := store.Search(ctx, modelsSearchRequest("rootbound"))
	if searchErr != nil || len(before.Hits) != 1 {
		t.Fatalf("search before remove = %+v err=%v", before, searchErr)
	}
	removed, removeErr := store.RemoveRoot(ctx, first.ID)
	if removeErr != nil || !removed {
		t.Fatalf("RemoveRoot = %v err=%v", removed, removeErr)
	}
	if removed, removeErr := store.RemoveRoot(ctx, first.ID); removeErr != nil || removed {
		t.Fatalf("second RemoveRoot = %v err=%v", removed, removeErr)
	}
	after, searchErr := store.Search(ctx, modelsSearchRequest("rootbound"))
	if searchErr != nil || len(after.Hits) != 0 {
		t.Fatalf("search after remove = %+v err=%v", after, searchErr)
	}
	summary, summaryErr := store.Summary(ctx)
	if summaryErr != nil || summary.Files != 0 || summary.IndexedFiles != 0 || summary.Roots != 2 {
		t.Fatalf("summary after remove = %+v err=%v", summary, summaryErr)
	}
}

func TestStoreClearRemovesEverything(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := t.TempDir()
	root, addErr := store.AddRoot(ctx, rootDir)
	if addErr != nil {
		t.Fatal(addErr)
	}
	records := []FileRecord{
		testRecord(root.ID, rootDir, "one.txt", "text", "clearable first needle", 12),
		testRecord(root.ID, rootDir, "two.md", "text", "clearable second needle", 12),
	}
	if upsertErr := store.UpsertBatch(ctx, records); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	response, searchErr := store.Search(ctx, modelsSearchRequest("clearable"))
	if searchErr != nil || len(response.Hits) != 2 {
		t.Fatalf("search before clear = %+v err=%v", response, searchErr)
	}
	if clearErr := store.Clear(ctx); clearErr != nil {
		t.Fatalf("Clear: %v", clearErr)
	}
	roots, listErr := store.Roots(ctx)
	if listErr != nil || len(roots) != 0 {
		t.Fatalf("roots after clear = %+v err=%v", roots, listErr)
	}
	response, searchErr = store.Search(ctx, modelsSearchRequest("clearable"))
	if searchErr != nil || len(response.Hits) != 0 {
		t.Fatalf("search after clear = %+v err=%v", response, searchErr)
	}
	summary, summaryErr := store.Summary(ctx)
	if summaryErr != nil || summary.Roots != 0 || summary.Files != 0 || summary.TotalTextBytes != 0 {
		t.Fatalf("summary after clear = %+v err=%v", summary, summaryErr)
	}
}

func TestStoreFileByPathAndUpsertStateChanges(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	rootDir := t.TempDir()
	root, addErr := store.AddRoot(ctx, rootDir)
	if addErr != nil {
		t.Fatal(addErr)
	}
	record := testRecord(root.ID, rootDir, "note.txt", "text", "first text", 10)
	if upsertErr := store.UpsertBatch(ctx, []FileRecord{record}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	stored, found, byPathErr := store.FileByPath(ctx, filepath.Join(rootDir, "note.txt"))
	if byPathErr != nil || !found {
		t.Fatalf("FileByPath = %+v found=%v err=%v", stored, found, byPathErr)
	}
	if stored.State != "indexed" || stored.TextBytes != int64(len("first text")) {
		t.Fatalf("stored = %+v", stored)
	}

	// Re-upserting the same path updates the same row and replaces its FTS text.
	record.Text = "second text"
	record.TextBytes = int64(len(record.Text))
	record.MTimeNS++
	if upsertErr := store.UpsertBatch(ctx, []FileRecord{record}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	second, searchErr := store.Search(ctx, modelsSearchRequest("second"))
	if searchErr != nil || len(second.Hits) != 1 {
		t.Fatalf("search second = %+v err=%v", second, searchErr)
	}
	first, searchErr := store.Search(ctx, modelsSearchRequest("first"))
	if searchErr != nil || len(first.Hits) != 0 {
		t.Fatalf("search first = %+v err=%v", first, searchErr)
	}

	// Turning an indexed row into an error removes it from search.
	record.State = "error"
	record.ErrorCode = FileErrorReadFailed
	record.ErrorMessage = "gone"
	record.Text = ""
	record.TextBytes = 0
	if upsertErr := store.UpsertBatch(ctx, []FileRecord{record}); upsertErr != nil {
		t.Fatal(upsertErr)
	}
	second, searchErr = store.Search(ctx, modelsSearchRequest("second"))
	if searchErr != nil || len(second.Hits) != 0 {
		t.Fatalf("search after error = %+v err=%v", second, searchErr)
	}
	stored, found, byPathErr = store.FileByPath(ctx, filepath.Join(rootDir, "note.txt"))
	if byPathErr != nil || !found || stored.State != "error" || stored.ErrorCode != FileErrorReadFailed {
		t.Fatalf("error row = %+v found=%v err=%v", stored, found, byPathErr)
	}
}

func TestStoreClosedReportsError(t *testing.T) {
	store := newTestStore(t)
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, listErr := store.Roots(context.Background()); listErr == nil || listErr.Code != CodeStoreUnavailable {
		t.Fatalf("Roots after close err = %+v", listErr)
	}
}
