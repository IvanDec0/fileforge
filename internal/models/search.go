package models

// Search document kinds. A kind groups the extensions one extractor handles,
// so the UI can filter the library without naming every extension.
const (
	SearchKindText     = "text"
	SearchKindHTML     = "html"
	SearchKindEPUB     = "epub"
	SearchKindDOCX     = "docx"
	SearchKindPDF      = "pdf"
	SearchKindSubtitle = "subtitle"
)

// Indexed file states stored in the index. Only indexed files have a searchable
// FTS row; skipped and error rows remember size and mtime so unchanged files
// are not read again on every run.
const (
	SearchFileStateIndexed = "indexed"
	SearchFileStateSkipped = "skipped"
	SearchFileStateError   = "error"
)

// SearchError is a typed search failure. Code is stable for the UI and tests;
// Message is safe to show to the user.
type SearchError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// SearchRoot is one indexed folder. Path is absolute and cleaned; AddedAt is
// Unix milliseconds.
type SearchRoot struct {
	ID      int64  `json:"id"`
	Path    string `json:"path"`
	AddedAt int64  `json:"addedAt"`
}

// SearchIndexRequest configures one indexing run. ForceFull ignores the
// size+mtime cache and re-extracts every supported file under the roots.
type SearchIndexRequest struct {
	ForceFull bool `json:"forceFull,omitempty"`
}

// SearchIndexTotals are the counters of one indexing run.
type SearchIndexTotals struct {
	Roots          int   `json:"roots"`
	FilesScanned   int   `json:"filesScanned"`
	FilesIndexed   int   `json:"filesIndexed"`
	FilesUnchanged int   `json:"filesUnchanged"`
	FilesSkipped   int   `json:"filesSkipped"`
	FilesRemoved   int   `json:"filesRemoved"`
	FilesErrors    int   `json:"filesErrors"`
	TextBytes      int64 `json:"textBytes"`
}

// SearchIndexState is the live or last snapshot of the indexer.
type SearchIndexState struct {
	RunID     string            `json:"runId,omitempty"`
	Status    string            `json:"status"`
	Success   bool              `json:"success"`
	Message   string            `json:"message"`
	Progress  JobProgress       `json:"progress"`
	Totals    SearchIndexTotals `json:"totals"`
	StartedAt int64             `json:"startedAt"`
	EndedAt   int64             `json:"endedAt,omitempty"`
	Warnings  []string          `json:"warnings"`
}

// SearchIndexSummary is the persisted index counters read from SQLite.
type SearchIndexSummary struct {
	Roots          int   `json:"roots"`
	Files          int   `json:"files"`
	IndexedFiles   int   `json:"indexedFiles"`
	SkippedFiles   int   `json:"skippedFiles"`
	ErrorFiles     int   `json:"errorFiles"`
	TotalTextBytes int64 `json:"totalTextBytes"`
	LastIndexedAt  int64 `json:"lastIndexedAt,omitempty"`
}

// SearchProgressEvent is emitted while an indexing run walks or extracts.
type SearchProgressEvent struct {
	RunID    string            `json:"runId,omitempty"`
	Status   string            `json:"status"`
	Progress JobProgress       `json:"progress"`
	Totals   SearchIndexTotals `json:"totals"`
}

// SearchRootsResponse lists configured roots.
type SearchRootsResponse struct {
	Success bool         `json:"success"`
	Message string       `json:"message"`
	Roots   []SearchRoot `json:"roots"`
	Error   *SearchError `json:"error,omitempty"`
}

// SearchRootActionResponse is the result of adding or removing a root.
type SearchRootActionResponse struct {
	Success bool         `json:"success"`
	Message string       `json:"message"`
	Root    *SearchRoot  `json:"root,omitempty"`
	Error   *SearchError `json:"error,omitempty"`
}

// SearchIndexStartResponse is returned when an indexing run is accepted.
type SearchIndexStartResponse struct {
	Success bool         `json:"success"`
	Message string       `json:"message"`
	RunID   string       `json:"runId,omitempty"`
	Error   *SearchError `json:"error,omitempty"`
}

// SearchActionResponse is the result of a control action such as cancel or
// clear.
type SearchActionResponse struct {
	Success bool         `json:"success"`
	Message string       `json:"message"`
	Error   *SearchError `json:"error,omitempty"`
}

// SearchIndexStatusResponse reports the current run (when any) and the
// persisted index summary plus any store recovery warnings.
type SearchIndexStatusResponse struct {
	Success  bool               `json:"success"`
	Message  string             `json:"message"`
	Running  bool               `json:"running"`
	State    *SearchIndexState  `json:"state,omitempty"`
	Summary  SearchIndexSummary `json:"summary"`
	Warnings []string           `json:"warnings"`
	Error    *SearchError       `json:"error,omitempty"`
}

// SearchRequest is one bounded full-text query. Query supports quoted phrases
// and leading-minus negation; terms are ANDed. Filters are optional.
type SearchRequest struct {
	Query        string   `json:"query"`
	Kinds        []string `json:"kinds,omitempty"`
	Extensions   []string `json:"extensions,omitempty"`
	RootID       *int64   `json:"rootId,omitempty"`
	Folder       string   `json:"folder,omitempty"`
	MinSizeBytes *int64   `json:"minSizeBytes,omitempty"`
	MaxSizeBytes *int64   `json:"maxSizeBytes,omitempty"`
	Limit        int      `json:"limit,omitempty"`
	Offset       int      `json:"offset,omitempty"`
}

// SearchHit is one matched file. Snippet contains the FTS5 highlight markers
// U+0001 and U+0002 around matched terms; the UI renders them as text spans.
type SearchHit struct {
	ID         int64   `json:"id"`
	RootID     int64   `json:"rootId"`
	Path       string  `json:"path"`
	Name       string  `json:"name"`
	Kind       string  `json:"kind"`
	Extension  string  `json:"extension"`
	SizeBytes  int64   `json:"sizeBytes"`
	ModifiedAt int64   `json:"modifiedAt"`
	TextBytes  int64   `json:"textBytes"`
	Truncated  bool    `json:"truncated"`
	Snippet    string  `json:"snippet"`
	Rank       float64 `json:"rank"`
}

// SearchResponse is the bounded result of one query.
type SearchResponse struct {
	Success     bool         `json:"success"`
	Message     string       `json:"message"`
	Hits        []SearchHit  `json:"hits"`
	Total       int          `json:"total"`
	TotalCapped bool         `json:"totalCapped"`
	Limit       int          `json:"limit"`
	Offset      int          `json:"offset"`
	Error       *SearchError `json:"error,omitempty"`
}
