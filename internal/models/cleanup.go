package models

// Cleanup actions. Only moving items to the app Trash (or removing empty
// folders, recreated on restore) is supported; permanent deletion is never a
// cleanup action.
const (
	CleanupActionTrash = "trash"
)

// Keep policies select every member of a group except the one kept. They are
// computed from the scan metadata (size and modification time) at plan time.
const (
	KeepPolicyOldest       = "keepOldest"
	KeepPolicyNewest       = "keepNewest"
	KeepPolicyLargest      = "keepLargest"
	KeepPolicySmallest     = "keepSmallest"
	KeepPolicyShortestPath = "keepShortestPath"
)

// Cleanup item kinds mirror the scan entry kind.
const (
	CleanupKindFile      = "file"
	CleanupKindDirectory = "directory"
	CleanupKindSymlink   = "symlink"
)

// Cleanup response error codes.
const (
	CleanupCodeUnavailable       = "unavailable"
	CleanupCodeInvalidRequest    = "invalid_request"
	CleanupCodeStaleScan         = "stale_scan"
	CleanupCodeUnsupportedAction = "unsupported_action"
	CleanupCodeNothingSelected   = "nothing_selected"
	CleanupCodeInvalidSelection  = "invalid_selection"
	CleanupCodeLimitExceeded     = "limit_exceeded"
	CleanupCodeExecuteFailed     = "execute_failed"
)

// Cleanup skip codes explain why one selected item was not touched.
const (
	CleanupSkipMissing      = "missing"
	CleanupSkipModified     = "modified"
	CleanupSkipNotRegular   = "not_regular"
	CleanupSkipNotSymlink   = "not_symlink"
	CleanupSkipNotDirectory = "not_directory"
	CleanupSkipNotEmpty     = "not_empty"
	CleanupSkipProtected    = "reference_protected"
	CleanupSkipOutsideRoot  = "outside_root"
	CleanupSkipChanged      = "changed"
	CleanupSkipUnreadable   = "unreadable"
	CleanupSkipFailed       = "failed"
)

// CleanupGroupSelection applies a keep policy to one scan group. GroupKey is
// the group hash for exact-mode groups and either the hash or the
// representative path for similarity groups.
type CleanupGroupSelection struct {
	GroupKey string `json:"groupKey"`
	Policy   string `json:"policy"`
}

// CleanupRequest selects items from a recent in-memory scan. SelectedPaths are
// explicit scan paths; GroupSelections resolve a keep policy per group;
// ReferencePaths are files or folders that are never trashed (containment is
// checked both ways). Action defaults to "trash" and no other action exists.
type CleanupRequest struct {
	ScanID          string                  `json:"scanId"`
	Action          string                  `json:"action,omitempty"`
	SelectedPaths   []string                `json:"selectedPaths,omitempty"`
	GroupSelections []CleanupGroupSelection `json:"groupSelections,omitempty"`
	ReferencePaths  []string                `json:"referencePaths,omitempty"`
}

// CleanupItem is one actionable (or already trashed) item in a cleanup plan or
// result.
type CleanupItem struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	SizeBytes  int64  `json:"sizeBytes"`
	ModifiedAt int64  `json:"modifiedAt,omitempty"`
}

// CleanupWarning reports an item skipped while planning a cleanup. Path is
// empty for scan-wide warnings; Code is a stable skip code.
type CleanupWarning struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

// CleanupPlanResponse is the read-only dry run. Items is a bounded preview
// (first MaxPlanPreviewItems actionable items); TotalItems and TotalBytes cover
// every actionable item.
type CleanupPlanResponse struct {
	Success        bool             `json:"success"`
	Code           string           `json:"code,omitempty"`
	Message        string           `json:"message"`
	ScanID         string           `json:"scanId,omitempty"`
	Action         string           `json:"action"`
	Items          []CleanupItem    `json:"items"`
	TotalItems     int              `json:"totalItems"`
	TotalBytes     int64            `json:"totalBytes"`
	ItemsTruncated bool             `json:"itemsTruncated,omitempty"`
	MaxItems       int              `json:"maxItems"`
	Warnings       []CleanupWarning `json:"warnings"`
}

// CleanupSkippedItem reports one selected item left untouched during execute,
// with a stable code and a human reason.
type CleanupSkippedItem struct {
	Path   string `json:"path"`
	Kind   string `json:"kind,omitempty"`
	Code   string `json:"code,omitempty"`
	Reason string `json:"reason"`
}

// CleanupExecuteResponse reports what a cleanup actually changed. HistoryEntryID
// is the id of the jobhistory entry whose Restore puts files back (and recreates
// removed empty folders); it is empty when nothing was changed.
type CleanupExecuteResponse struct {
	Success         bool                 `json:"success"`
	Code            string               `json:"code,omitempty"`
	Message         string               `json:"message"`
	ScanID          string               `json:"scanId,omitempty"`
	Action          string               `json:"action"`
	Trashed         []CleanupItem        `json:"trashed"`
	TrashedCount    int                  `json:"trashedCount"`
	TrashedBytes    int64                `json:"trashedBytes"`
	TrashedDirs     int                  `json:"trashedDirs"`
	TrashedSymlinks int                  `json:"trashedSymlinks"`
	Skipped         []CleanupSkippedItem `json:"skipped"`
	Warnings        []CleanupWarning     `json:"warnings"`
	HistoryEntryID  string               `json:"historyEntryId,omitempty"`
	MaxItems        int                  `json:"maxItems"`
}

// CleanupScanEntry is the scan-time fingerprint metadata kept for one result
// path. Cleanup re-stats the path and compares size and modification time (or
// the symlink target) before touching it. Directories only need their mode to
// recreate them on restore.
type CleanupScanEntry struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	SizeBytes  int64  `json:"sizeBytes,omitempty"`
	ModifiedAt int64  `json:"modifiedAt,omitempty"`
	Mode       uint32 `json:"mode,omitempty"`
	LinkTarget string `json:"linkTarget,omitempty"`
}

// CleanupScanSnapshot is the immutable cleanup metadata of one finished scan.
// It is an internal backend contract, not a Wails RPC model.
type CleanupScanSnapshot struct {
	ScanID        string                      `json:"scanId"`
	Mode          string                      `json:"mode"`
	Roots         []string                    `json:"roots"`
	Entries       []CleanupScanEntry          `json:"entries"`
	Groups        []DuplicateScanGroup        `json:"groups,omitempty"`
	SimilarGroups []DuplicateScanSimilarGroup `json:"similarGroups,omitempty"`
}
