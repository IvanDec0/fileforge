// Package search owns FileForge's local full-text index: a pure-Go SQLite FTS5
// database, bounded extractors for text-layer formats and an incremental
// folder indexer. Nothing leaves the machine and no external binaries are
// required for the supported text-layer formats.
package search

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"

	_ "modernc.org/sqlite"
)

const (
	// DefaultDBFileName is the unversioned index file name inside the FileForge
	// config directory. The schema version lives in PRAGMA user_version.
	DefaultDBFileName = "search_index.db"

	// CurrentSchemaVersion is the only schema this build creates or reads.
	// Future versions back up the file and rebuild a fresh index.
	CurrentSchemaVersion = 1

	busyTimeoutMS = 5000
)

// DefaultPath returns os.UserConfigDir()/fileforge/search_index.db, with a
// repo-local fallback when the platform config directory is unavailable.
func DefaultPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return filepath.Join(".", ".fileforge", DefaultDBFileName)
	}

	return filepath.Join(configDir, "fileforge", DefaultDBFileName)
}

// Store owns the SQLite index. Mutations go through one writer connection
// (MaxOpenConns=1) serialized by writeMu; queries use a small WAL reader pool
// so search stays responsive while an indexing batch commits.
type Store struct {
	path     string
	writeDB  *sql.DB
	readDB   *sql.DB
	writeMu  sync.Mutex
	closeMu  sync.Mutex
	closed   bool
	warnings []string
}

// FileRecord is one indexed file row plus the extracted text that goes into
// the FTS5 table. Text is not stored in the files table itself.
type FileRecord struct {
	ID           int64
	RootID       int64
	Path         string
	PathKey      string
	Name         string
	Ext          string
	Kind         string
	SizeBytes    int64
	MTimeNS      int64
	TextBytes    int64
	Truncated    bool
	State        string
	ErrorCode    string
	ErrorMessage string
	IndexedAt    int64
	Text         string
}

// StoredFile is the cached stat/state of one indexed path, used by the
// incremental walker to skip unchanged files and detect deletions.
type StoredFile struct {
	ID        int64
	RootID    int64
	PathKey   string
	SizeBytes int64
	MTimeNS   int64
	State     string
}

// Open opens (and creates when missing) the SQLite index at path. A missing or
// unreadable directory is a hard error; a corrupt or incompatible database is
// backed up and replaced with a fresh index, and the recovery is reported by
// Warnings.
func Open(path string) (*Store, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		trimmed = DefaultPath()
	}

	resolved := trimmed
	if trimmed != ":memory:" {
		abs, err := filepath.Abs(trimmed)
		if err != nil {
			return nil, fmt.Errorf("search: resolve index path: %w", err)
		}
		resolved = abs
		if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
			return nil, fmt.Errorf("search: create index directory: %w", err)
		}
	}

	store := &Store{path: resolved}
	if err := store.openAndInit(); err != nil {
		if !store.recoverCorrupt(err) {
			return nil, err
		}
		if retryErr := store.openAndInit(); retryErr != nil {
			store.closeDatabases()
			return nil, fmt.Errorf("search: reopen fresh index: %w", retryErr)
		}
	}

	return store, nil
}

// Path returns the absolute database path.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}

	return s.path
}

// Warnings returns the recovery warnings collected when the store was opened.
func (s *Store) Warnings() []string {
	if s == nil {
		return []string{}
	}

	return append([]string(nil), s.warnings...)
}

func (s *Store) isMemory() bool {
	return s.path == ":memory:"
}

func (s *Store) openAndInit() error {
	if err := s.openDatabases(); err != nil {
		return err
	}
	if err := s.initSchema(); err != nil {
		s.closeDatabases()
		return err
	}

	return nil
}

func (s *Store) openDatabases() error {
	if s.isMemory() {
		dsn := "file::memory:?cache=shared&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			return fmt.Errorf("search: open memory index: %w", err)
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		s.writeDB = db
		s.readDB = db
		return nil
	}

	writerDSN := fileDSN(s.path, true)
	writer, err := sql.Open("sqlite", writerDSN)
	if err != nil {
		return fmt.Errorf("search: open index writer: %w", err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)

	readerDSN := fileDSN(s.path, false)
	reader, err := sql.Open("sqlite", readerDSN)
	if err != nil {
		_ = writer.Close()
		return fmt.Errorf("search: open index reader: %w", err)
	}
	reader.SetMaxOpenConns(4)
	reader.SetMaxIdleConns(4)

	if err := writer.Ping(); err != nil {
		_ = reader.Close()
		_ = writer.Close()
		return fmt.Errorf("search: ping index writer: %w", err)
	}
	if err := reader.Ping(); err != nil {
		_ = reader.Close()
		_ = writer.Close()
		return fmt.Errorf("search: ping index reader: %w", err)
	}

	// Verify the persistent WAL mode; it is set through the DSN on every
	// connection, so this catches a driver option rename instead of silently
	// running in rollback-journal mode.
	var journalMode string
	if err := writer.QueryRowContext(context.Background(), "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		_ = reader.Close()
		_ = writer.Close()
		return fmt.Errorf("search: read journal mode: %w", err)
	}
	if !strings.EqualFold(journalMode, "wal") {
		_ = reader.Close()
		_ = writer.Close()
		return fmt.Errorf("search: index journal mode is %q, want wal", journalMode)
	}

	s.writeDB = writer
	s.readDB = reader
	return nil
}

func fileDSN(path string, writer bool) string {
	slash := filepath.ToSlash(path)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	query := "?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	if writer {
		query += "&_txlock=immediate"
	}

	return "file://" + slash + query
}

func (s *Store) closeDatabases() {
	if s.writeDB != nil {
		_ = s.writeDB.Close()
	}
	if s.readDB != nil && s.readDB != s.writeDB {
		_ = s.readDB.Close()
	}
	s.writeDB = nil
	s.readDB = nil
}

var errIncompatibleSchema = errors.New("search: incompatible index schema")

func (s *Store) initSchema() error {
	tx, err := s.writeDB.BeginTx(context.Background(), nil)
	if err != nil {
		return fmt.Errorf("search: begin schema: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var version int
	if err := tx.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("search: read schema version: %w", err)
	}
	if version > CurrentSchemaVersion {
		return fmt.Errorf("%w: version %d", errIncompatibleSchema, version)
	}

	if version == 0 {
		var existing int
		if err := tx.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM sqlite_master WHERE type IN ('table','index','view') AND name NOT LIKE 'sqlite_%'`).Scan(&existing); err != nil {
			return fmt.Errorf("search: inspect schema: %w", err)
		}
		if existing > 0 {
			return fmt.Errorf("%w: unversioned database", errIncompatibleSchema)
		}
		for _, statement := range schemaStatements {
			if _, err := tx.ExecContext(context.Background(), statement); err != nil {
				return fmt.Errorf("search: create schema: %w", err)
			}
		}
		if _, err := tx.ExecContext(context.Background(), fmt.Sprintf("PRAGMA user_version = %d", CurrentSchemaVersion)); err != nil {
			return fmt.Errorf("search: set schema version: %w", err)
		}
		if _, err := tx.ExecContext(context.Background(), `INSERT INTO meta(key, value) VALUES ('created_at', ?)`, fmt.Sprintf("%d", time.Now().UnixMilli())); err != nil {
			return fmt.Errorf("search: record metadata: %w", err)
		}
	} else {
		for _, table := range []string{"roots", "files", "meta", "docs"} {
			var found int
			if err := tx.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM sqlite_master WHERE name = ?`, table).Scan(&found); err != nil {
				return fmt.Errorf("search: inspect tables: %w", err)
			}
			if found == 0 {
				return fmt.Errorf("%w: missing table %s", errIncompatibleSchema, table)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("search: commit schema: %w", err)
	}

	return nil
}

var schemaStatements = []string{
	`CREATE TABLE IF NOT EXISTS meta (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS roots (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		path TEXT NOT NULL UNIQUE,
		path_key TEXT NOT NULL UNIQUE,
		added_at INTEGER NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS files (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		root_id INTEGER NOT NULL REFERENCES roots(id) ON DELETE CASCADE,
		path TEXT NOT NULL,
		path_key TEXT NOT NULL UNIQUE,
		name TEXT NOT NULL,
		ext TEXT NOT NULL,
		kind TEXT NOT NULL,
		size_bytes INTEGER NOT NULL,
		mtime_ns INTEGER NOT NULL,
		text_bytes INTEGER NOT NULL DEFAULT 0,
		truncated INTEGER NOT NULL DEFAULT 0,
		state TEXT NOT NULL,
		error_code TEXT NOT NULL DEFAULT '',
		error_message TEXT NOT NULL DEFAULT '',
		indexed_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_files_root ON files(root_id)`,
	`CREATE INDEX IF NOT EXISTS idx_files_kind ON files(kind)`,
	`CREATE INDEX IF NOT EXISTS idx_files_ext ON files(ext)`,
	`CREATE INDEX IF NOT EXISTS idx_files_state ON files(state)`,
	// FTS5 stores the searchable title (file name) and extracted text. Prefix
	// indexes are intentionally omitted: queries are explicit submissions that
	// match full tokens, so the index stays compact and fast to build.
	`CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(
		title,
		content,
		tokenize = 'unicode61 remove_diacritics 2'
	)`,
}

// recoverCorrupt backs up the broken database (and its WAL sidecars) and
// records a warning. It returns false when a fresh attempt should not be made
// (for example, when the corrupt file cannot be moved aside).
func (s *Store) recoverCorrupt(_ error) bool {
	if s.isMemory() {
		return false
	}
	if _, err := os.Stat(s.path); err != nil {
		if os.IsNotExist(err) {
			// There is no file to move aside; retry may still help for a
			// transient open failure, without recording a corruption warning.
			return true
		}
		return false
	}

	backup := fmt.Sprintf("%s.corrupt-%d", s.path, time.Now().UTC().UnixNano())
	renamed := false
	if err := os.Rename(s.path, backup); err == nil {
		renamed = true
	} else if removeErr := os.Remove(s.path); removeErr != nil && !os.IsNotExist(removeErr) {
		return false
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		sidecar := s.path + suffix
		if _, err := os.Stat(sidecar); err != nil {
			continue
		}
		if renamed {
			_ = os.Rename(sidecar, backup+suffix)
		} else {
			_ = os.Remove(sidecar)
		}
	}
	if renamed {
		s.warnings = append(s.warnings, fmt.Sprintf(
			"The search index was corrupt or incompatible and was rebuilt. The previous file was kept at %s.",
			backup,
		))
	} else {
		s.warnings = append(s.warnings, "The search index was corrupt or incompatible and was rebuilt.")
	}

	return true
}

// Close closes the reader and writer pools. It is safe to call more than once.
func (s *Store) Close() error {
	if s == nil {
		return nil
	}
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	firstErr := error(nil)
	if s.writeDB != nil {
		if err := s.writeDB.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if s.readDB != nil && s.readDB != s.writeDB {
		if err := s.readDB.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	s.writeDB = nil
	s.readDB = nil

	return firstErr
}

func (s *Store) checkOpen() *Error {
	if s == nil || s.writeDB == nil || s.readDB == nil {
		return &Error{Code: CodeStoreUnavailable, Message: "The search index is not available."}
	}

	return nil
}

// Roots lists the configured folders ordered by when they were added.
func (s *Store) Roots(ctx context.Context) ([]models.SearchRoot, *Error) {
	if err := s.checkOpen(); err != nil {
		return nil, err
	}
	rows, err := s.readDB.QueryContext(ctx, `SELECT id, path, added_at FROM roots ORDER BY added_at ASC, id ASC`)
	if err != nil {
		return nil, storeError("list roots", err)
	}
	defer rows.Close()

	roots := make([]models.SearchRoot, 0)
	for rows.Next() {
		var root models.SearchRoot
		if err := rows.Scan(&root.ID, &root.Path, &root.AddedAt); err != nil {
			return nil, storeError("scan root", err)
		}
		roots = append(roots, root)
	}
	if err := rows.Err(); err != nil {
		return nil, storeError("iterate roots", err)
	}

	return roots, nil
}

// RootByID returns one root.
func (s *Store) RootByID(ctx context.Context, id int64) (models.SearchRoot, bool, *Error) {
	if err := s.checkOpen(); err != nil {
		return models.SearchRoot{}, false, err
	}
	var root models.SearchRoot
	err := s.readDB.QueryRowContext(ctx, `SELECT id, path, added_at FROM roots WHERE id = ?`, id).Scan(&root.ID, &root.Path, &root.AddedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return models.SearchRoot{}, false, nil
	}
	if err != nil {
		return models.SearchRoot{}, false, storeError("find root", err)
	}

	return root, true, nil
}

// AddRoot validates an existing directory, rejects duplicates and overlapping
// folders, and persists the resolved path.
func (s *Store) AddRoot(ctx context.Context, rawPath string) (models.SearchRoot, *Error) {
	if err := s.checkOpen(); err != nil {
		return models.SearchRoot{}, err
	}
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return models.SearchRoot{}, &Error{Code: CodeRootInvalid, Message: "Choose a folder to index."}
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return models.SearchRoot{}, &Error{Code: CodeRootInvalid, Message: "The folder path is not valid."}
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return models.SearchRoot{}, &Error{Code: CodeRootInvalid, Message: "The folder does not exist or cannot be accessed."}
	}
	resolved = filepath.Clean(resolved)
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return models.SearchRoot{}, &Error{Code: CodeRootInvalid, Message: "The selected path is not a folder."}
	}
	pathKey := fsx.HostPathKey(resolved)

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.checkOpen(); err != nil {
		return models.SearchRoot{}, err
	}

	existing, rootErr := s.listRootsLocked(ctx)
	if rootErr != nil {
		return models.SearchRoot{}, rootErr
	}
	for _, root := range existing {
		otherKey := fsx.HostPathKey(root.Path)
		if otherKey == pathKey {
			return models.SearchRoot{}, &Error{
				Code:    CodeRootExists,
				Message: fmt.Sprintf("This folder is already indexed: %s", root.Path),
			}
		}
		if pathWithin(root.Path, resolved) {
			return models.SearchRoot{}, &Error{
				Code:    CodeRootOverlap,
				Message: fmt.Sprintf("This folder is already inside the indexed folder %s.", root.Path),
			}
		}
		if pathWithin(resolved, root.Path) {
			return models.SearchRoot{}, &Error{
				Code:    CodeRootOverlap,
				Message: fmt.Sprintf("The indexed folder %s is inside this folder. Remove it first to avoid overlapping roots.", root.Path),
			}
		}
	}

	now := time.Now().UnixMilli()
	result, err := s.writeDB.ExecContext(ctx, `INSERT INTO roots(path, path_key, added_at) VALUES (?, ?, ?)`, resolved, pathKey, now)
	if err != nil {
		return models.SearchRoot{}, storeError("add root", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return models.SearchRoot{}, storeError("read root id", err)
	}

	return models.SearchRoot{ID: id, Path: resolved, AddedAt: now}, nil
}

func (s *Store) listRootsLocked(ctx context.Context) ([]models.SearchRoot, *Error) {
	rows, err := s.writeDB.QueryContext(ctx, `SELECT id, path, added_at FROM roots ORDER BY added_at ASC, id ASC`)
	if err != nil {
		return nil, storeError("list roots", err)
	}
	defer rows.Close()

	roots := make([]models.SearchRoot, 0)
	for rows.Next() {
		var root models.SearchRoot
		if err := rows.Scan(&root.ID, &root.Path, &root.AddedAt); err != nil {
			return nil, storeError("scan root", err)
		}
		roots = append(roots, root)
	}
	if err := rows.Err(); err != nil {
		return nil, storeError("iterate roots", err)
	}

	return roots, nil
}

// RemoveRoot deletes a root and every indexed file and FTS row that belongs to
// it. It returns false when the root does not exist.
func (s *Store) RemoveRoot(ctx context.Context, id int64) (bool, *Error) {
	if err := s.checkOpen(); err != nil {
		return false, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.checkOpen(); err != nil {
		return false, err
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return false, storeError("begin remove root", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM roots WHERE id = ?`, id).Scan(&exists); err != nil {
		return false, storeError("check root", err)
	}
	if exists == 0 {
		return false, nil
	}
	if err := deleteDocsForRoot(ctx, tx, id); err != nil {
		return false, storeError("delete root documents", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM files WHERE root_id = ?`, id); err != nil {
		return false, storeError("delete root files", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM roots WHERE id = ?`, id); err != nil {
		return false, storeError("delete root", err)
	}
	if err := tx.Commit(); err != nil {
		return false, storeError("commit remove root", err)
	}

	return true, nil
}

func deleteDocsForRoot(ctx context.Context, tx *sql.Tx, rootID int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM files WHERE root_id = ?`, rootID)
	if err != nil {
		return err
	}
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if scanErr := rows.Scan(&id); scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return err
	}
	_ = rows.Close()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM docs WHERE rowid = ?`, id); err != nil {
			return err
		}
	}

	return nil
}

// Clear removes every root, file and FTS document and compacts the database.
// The schema itself stays in place with PRAGMA user_version unchanged.
func (s *Store) Clear(ctx context.Context) *Error {
	if err := s.checkOpen(); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.checkOpen(); err != nil {
		return err
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return storeError("begin clear", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM docs`); err != nil {
		_ = tx.Rollback()
		return storeError("clear documents", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM files`); err != nil {
		_ = tx.Rollback()
		return storeError("clear files", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM roots`); err != nil {
		_ = tx.Rollback()
		return storeError("clear roots", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sqlite_sequence WHERE name IN ('files', 'roots')`); err != nil {
		// sqlite_sequence only exists after an AUTOINCREMENT insert; a missing
		// row is fine, but a real error should still surface.
		if !strings.Contains(strings.ToLower(err.Error()), "no such table") {
			_ = tx.Rollback()
			return storeError("reset sequences", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return storeError("commit clear", err)
	}
	if _, err := s.writeDB.ExecContext(ctx, `VACUUM`); err != nil {
		return storeError("vacuum index", err)
	}

	return nil
}

// ExistingFiles returns the cached file states for one root keyed by path_key.
func (s *Store) ExistingFiles(ctx context.Context, rootID int64) (map[string]StoredFile, *Error) {
	if err := s.checkOpen(); err != nil {
		return nil, err
	}
	rows, err := s.readDB.QueryContext(ctx, `
		SELECT id, root_id, path_key, size_bytes, mtime_ns, state
		FROM files WHERE root_id = ?`, rootID)
	if err != nil {
		return nil, storeError("list indexed files", err)
	}
	defer rows.Close()

	result := make(map[string]StoredFile)
	for rows.Next() {
		var file StoredFile
		if err := rows.Scan(&file.ID, &file.RootID, &file.PathKey, &file.SizeBytes, &file.MTimeNS, &file.State); err != nil {
			return nil, storeError("scan indexed file", err)
		}
		result[file.PathKey] = file
	}
	if err := rows.Err(); err != nil {
		return nil, storeError("iterate indexed files", err)
	}

	return result, nil
}

// UpsertBatch writes a batch of file rows and their FTS documents in one
// transaction. Records whose state is not indexed have any stale FTS row
// removed. Every batch gets a new indexed_at timestamp.
func (s *Store) UpsertBatch(ctx context.Context, records []FileRecord) *Error {
	if len(records) == 0 {
		return nil
	}
	if err := s.checkOpen(); err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.checkOpen(); err != nil {
		return err
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return storeError("begin index batch", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	upsert, err := tx.PrepareContext(ctx, `
		INSERT INTO files (
			root_id, path, path_key, name, ext, kind, size_bytes, mtime_ns,
			text_bytes, truncated, state, error_code, error_message, indexed_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path_key) DO UPDATE SET
			root_id = excluded.root_id,
			path = excluded.path,
			name = excluded.name,
			ext = excluded.ext,
			kind = excluded.kind,
			size_bytes = excluded.size_bytes,
			mtime_ns = excluded.mtime_ns,
			text_bytes = excluded.text_bytes,
			truncated = excluded.truncated,
			state = excluded.state,
			error_code = excluded.error_code,
			error_message = excluded.error_message,
			indexed_at = excluded.indexed_at
		RETURNING id`)
	if err != nil {
		return storeError("prepare file upsert", err)
	}
	defer upsert.Close()

	deleteDoc, err := tx.PrepareContext(ctx, `DELETE FROM docs WHERE rowid = ?`)
	if err != nil {
		return storeError("prepare document delete", err)
	}
	defer deleteDoc.Close()

	insertDoc, err := tx.PrepareContext(ctx, `INSERT INTO docs(rowid, title, content) VALUES (?, ?, ?)`)
	if err != nil {
		return storeError("prepare document insert", err)
	}
	defer insertDoc.Close()

	for _, record := range records {
		state := record.State
		if state == "" {
			state = models.SearchFileStateIndexed
		}
		truncated := 0
		if record.Truncated {
			truncated = 1
		}
		textBytes := record.TextBytes
		if textBytes < 0 {
			textBytes = 0
		}
		var id int64
		if err := upsert.QueryRowContext(ctx,
			record.RootID,
			record.Path,
			record.PathKey,
			record.Name,
			record.Ext,
			record.Kind,
			record.SizeBytes,
			record.MTimeNS,
			textBytes,
			truncated,
			state,
			record.ErrorCode,
			record.ErrorMessage,
			record.IndexedAt,
		).Scan(&id); err != nil {
			return storeError("upsert file", err)
		}
		if _, err := deleteDoc.ExecContext(ctx, id); err != nil {
			return storeError("delete document", err)
		}
		if state == models.SearchFileStateIndexed {
			if _, err := insertDoc.ExecContext(ctx, id, record.Name, record.Text); err != nil {
				return storeError("insert document", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return storeError("commit index batch", err)
	}

	return nil
}

// DeleteFiles removes files and their FTS documents in one transaction. It
// returns how many rows were removed.
func (s *Store) DeleteFiles(ctx context.Context, ids []int64) (int, *Error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if err := s.checkOpen(); err != nil {
		return 0, err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if err := s.checkOpen(); err != nil {
		return 0, err
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return 0, storeError("begin delete batch", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()
	deleteDoc, err := tx.PrepareContext(ctx, `DELETE FROM docs WHERE rowid = ?`)
	if err != nil {
		return 0, storeError("prepare document delete", err)
	}
	defer deleteDoc.Close()
	deleteFile, err := tx.PrepareContext(ctx, `DELETE FROM files WHERE id = ?`)
	if err != nil {
		return 0, storeError("prepare file delete", err)
	}
	defer deleteFile.Close()

	removed := 0
	for _, id := range ids {
		if _, err := deleteDoc.ExecContext(ctx, id); err != nil {
			return 0, storeError("delete document", err)
		}
		result, err := deleteFile.ExecContext(ctx, id)
		if err != nil {
			return 0, storeError("delete file", err)
		}
		affected, _ := result.RowsAffected()
		removed += int(affected)
	}
	if err := tx.Commit(); err != nil {
		return 0, storeError("commit delete batch", err)
	}

	return removed, nil
}

// Summary returns the persisted index counters.
func (s *Store) Summary(ctx context.Context) (models.SearchIndexSummary, *Error) {
	if err := s.checkOpen(); err != nil {
		return models.SearchIndexSummary{}, err
	}
	var summary models.SearchIndexSummary
	if err := s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM roots`).Scan(&summary.Roots); err != nil {
		return summary, storeError("count roots", err)
	}
	if err := s.readDB.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN state = 'indexed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN state = 'skipped' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN state = 'error' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN state = 'indexed' THEN text_bytes ELSE 0 END), 0),
			COALESCE(MAX(CASE WHEN state = 'indexed' THEN indexed_at ELSE 0 END), 0)
		FROM files`).Scan(
		&summary.Files,
		&summary.IndexedFiles,
		&summary.SkippedFiles,
		&summary.ErrorFiles,
		&summary.TotalTextBytes,
		&summary.LastIndexedAt,
	); err != nil {
		return summary, storeError("summarize index", err)
	}

	return summary, nil
}

// FileByPath returns the indexed row for a path, if any. It is used by tests
// and diagnostics to verify per-file states without exposing SQL.
func (s *Store) FileByPath(ctx context.Context, path string) (FileRecord, bool, *Error) {
	if err := s.checkOpen(); err != nil {
		return FileRecord{}, false, err
	}
	key := fsx.HostPathKey(filepath.Clean(path))
	var record FileRecord
	var truncated int
	err := s.readDB.QueryRowContext(ctx, `
		SELECT id, root_id, path, path_key, name, ext, kind, size_bytes, mtime_ns,
		       text_bytes, truncated, state, error_code, error_message, indexed_at
		FROM files WHERE path_key = ?`, key).Scan(
		new(int64),
		&record.RootID,
		&record.Path,
		&record.PathKey,
		&record.Name,
		&record.Ext,
		&record.Kind,
		&record.SizeBytes,
		&record.MTimeNS,
		&record.TextBytes,
		&truncated,
		&record.State,
		&record.ErrorCode,
		&record.ErrorMessage,
		&record.IndexedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return FileRecord{}, false, nil
	}
	if err != nil {
		return FileRecord{}, false, storeError("find file", err)
	}
	record.Truncated = truncated != 0

	return record, true, nil
}

// pathWithin reports whether child is parent or lives inside parent.
func pathWithin(parent, child string) bool {
	parent = filepath.Clean(parent)
	child = filepath.Clean(child)
	if fsx.HostPathKey(parent) == fsx.HostPathKey(child) {
		return true
	}
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}

	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func storeError(action string, err error) *Error {
	if err == nil {
		return nil
	}

	return &Error{Code: CodeStoreFailed, Message: fmt.Sprintf("The search index could not %s: %v", action, err)}
}
