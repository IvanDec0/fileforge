package models

// Scan modes. The exact mode is the original SHA-256 scanner; the other modes
// are read-only reports over the same folders. Cleanup is a separate explicit
// step: a scan never deletes, moves or writes anything.
const (
	ScanModeExact           = "exact"
	ScanModeSimilarImages   = "similarImages"
	ScanModeSimilarVideos   = "similarVideos"
	ScanModeBigFiles        = "bigFiles"
	ScanModeBrokenFiles     = "brokenFiles"
	ScanModeEmptyFiles      = "emptyFiles"
	ScanModeEmptyFolders    = "emptyFolders"
	ScanModeTemporaryFiles  = "temporaryFiles"
	ScanModeInvalidSymlinks = "invalidSymlinks"
	ScanModeBadExtensions   = "badExtensions"
	ScanModeDiskUsage       = "diskUsage"
)

// Disk-usage node kinds.
const (
	DiskUsageKindDirectory = "directory"
	DiskUsageKindFile      = "file"
)

// Disk-usage lazy-children error codes.
const (
	DiskUsageCodeScanNotFound = "scan_not_found"
	DiskUsageCodeScanNotReady = "scan_not_ready"
	DiskUsageCodeInvalidPath  = "invalid_path"
	DiskUsageCodeNotDirectory = "not_a_directory"
)

// Invalid-symlink reason codes.
const (
	SymlinkReasonBroken       = "broken"
	SymlinkReasonLoop         = "loop"
	SymlinkReasonUnresolvable = "unresolvable"
)

// Scan warning codes. A warning without a code is a generic path or cap
// warning; coded warnings let the UI explain platform limits.
const (
	WarningCodeSymlinkUnsupported = "symlink_unsupported"
)

// Broken-file reason codes. A broken result always carries one of these; the
// message explains the underlying error and the code is stable for the UI.
const (
	BrokenReasonEmptyFile          = "empty_file"
	BrokenReasonUnreadable         = "unreadable"
	BrokenReasonImageDecode        = "image_decode_failed"
	BrokenReasonImageTooLarge      = "image_too_large"
	BrokenReasonPDFInvalid         = "pdf_invalid"
	BrokenReasonPDFEncrypted       = "pdf_encrypted"
	BrokenReasonMediaProbe         = "media_probe_failed"
	BrokenReasonMediaNoStream      = "media_no_stream"
	BrokenReasonProbeTimeout       = "probe_timeout"
	BrokenReasonRuntimeUnavailable = "runtime_unavailable"
)

// DuplicateScanRequest describes a read-only folder scan. It is not a job
// request: the inputs are folders, not files, and nothing is ever written.
type DuplicateScanRequest struct {
	// Directories are the folders to scan. The same folder listed twice (or a
	// folder that contains another requested folder) is scanned once.
	Directories []string `json:"directories"`
	// Recursive walks subfolders. Omitted means true.
	Recursive *bool `json:"recursive,omitempty"`
	// MinSizeBytes skips files smaller than this. Zero uses the mode default;
	// a negative value skips only empty files.
	MinSizeBytes int64 `json:"minSizeBytes,omitempty"`
	// Extensions limits candidates to the listed extensions. Entries may be
	// written with or without the leading dot; an empty list accepts any file.
	Extensions []string `json:"extensions,omitempty"`
	// MaxFiles bounds how many files one scan records. Zero uses the mode
	// default; a negative value disables the cap.
	MaxFiles int `json:"maxFiles,omitempty"`
	// Workers is the hashing/probing concurrency. Zero uses the service default.
	Workers int `json:"workers,omitempty"`
	// Mode is exact, similarImages, similarVideos, bigFiles, brokenFiles,
	// emptyFiles, emptyFolders, temporaryFiles, invalidSymlinks, badExtensions
	// or diskUsage. Omitted means exact. diskUsage accepts exactly one folder
	// and ignores MinSizeBytes, Extensions and Workers.
	Mode string `json:"mode,omitempty"`
	// MaxDistance is the dHash Hamming threshold for the similarity modes.
	// Omitted uses 5; 0 is a valid threshold and is honoured through the
	// pointer.
	MaxDistance *int `json:"maxDistance,omitempty"`
	// BigFilesLimit is how many of the largest files bigFiles reports. Zero
	// uses 100.
	BigFilesLimit int `json:"bigFilesLimit,omitempty"`
}

// DuplicateScanGroup is one set of files with identical content. Paths are
// sorted; WastedBytes is the space recoverable by keeping a single copy.
type DuplicateScanGroup struct {
	Hash        string   `json:"hash"`
	SizeBytes   int64    `json:"sizeBytes"`
	Count       int      `json:"count"`
	WastedBytes int64    `json:"wastedBytes"`
	Paths       []string `json:"paths"`
}

// DuplicateScanSimilarMember is one file inside a perceptual group. Distance
// is the Hamming distance to the group's representative. FrameA and FrameB are
// the matched sample times in seconds for videos and are nil for images.
type DuplicateScanSimilarMember struct {
	Path      string   `json:"path"`
	SizeBytes int64    `json:"sizeBytes"`
	Distance  int      `json:"distance"`
	FrameA    *float64 `json:"frameA,omitempty"`
	FrameB    *float64 `json:"frameB,omitempty"`
}

// DuplicateScanSimilarGroup is one set of perceptually similar files. The
// representative is the largest member (the copy worth keeping), and
// WastedBytes is the total size minus the representative's size.
type DuplicateScanSimilarGroup struct {
	Hash                    string                       `json:"hash"`
	Representative          string                       `json:"representative"`
	RepresentativeSizeBytes int64                        `json:"representativeSizeBytes"`
	Count                   int                          `json:"count"`
	WastedBytes             int64                        `json:"wastedBytes"`
	MaxDistance             int                          `json:"maxDistance"`
	Members                 []DuplicateScanSimilarMember `json:"members"`
}

// DuplicateScanBigFile is one entry in the bigFiles report.
type DuplicateScanBigFile struct {
	Path      string `json:"path"`
	Directory string `json:"directory"`
	SizeBytes int64  `json:"sizeBytes"`
}

// DuplicateScanFolderRollup aggregates the scanned files of one folder.
type DuplicateScanFolderRollup struct {
	Directory string `json:"directory"`
	Files     int    `json:"files"`
	SizeBytes int64  `json:"sizeBytes"`
}

// DuplicateScanBrokenFile is a file that failed its decode probe. Reason is a
// stable code; Message is the bounded underlying error and never plain
// "corrupt".
type DuplicateScanBrokenFile struct {
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	SizeBytes int64  `json:"sizeBytes"`
	Reason    string `json:"reason"`
	Message   string `json:"message"`
}

// DuplicateScanEmptyFile is one 0-byte regular file found by emptyFiles.
type DuplicateScanEmptyFile struct {
	Path      string `json:"path"`
	Directory string `json:"directory"`
}

// DuplicateScanEmptyFolder is one folder with no files and only empty
// subfolders. Depth is the number of path components below the scanned root;
// results are ordered deepest first.
type DuplicateScanEmptyFolder struct {
	Path  string `json:"path"`
	Depth int    `json:"depth"`
}

// DuplicateScanTemporaryFile is one regular file whose name ends with one of
// the scan's temporary suffixes. Suffix is the matched lowercase suffix.
type DuplicateScanTemporaryFile struct {
	Path      string `json:"path"`
	Directory string `json:"directory"`
	Suffix    string `json:"suffix"`
	SizeBytes int64  `json:"sizeBytes"`
}

// DuplicateScanInvalidSymlink is one symbolic link whose target cannot be
// resolved. Target is the raw link target from os.Readlink; Reason is a stable
// code (broken, loop or unresolvable).
type DuplicateScanInvalidSymlink struct {
	Path   string `json:"path"`
	Target string `json:"target"`
	Reason string `json:"reason"`
}

// DuplicateScanBadExtension is one file whose leading bytes identify a known
// format that does not match its extension.
type DuplicateScanBadExtension struct {
	Path               string `json:"path"`
	CurrentExtension   string `json:"currentExtension"`
	ActualFormat       string `json:"actualFormat"`
	SuggestedExtension string `json:"suggestedExtension"`
	SizeBytes          int64  `json:"sizeBytes"`
}

// DuplicateScanDiskUsageNode is one folder or file in a diskUsage tree. Sizes
// are apparent regular-file sizes (Info().Size()); hardlinks are counted once
// per path and sparse files use their apparent size. Path is absolute and
// resolved. ChildCount is the number of direct files and folders measured
// (beyond the payload listing cap). Truncated is true when this folder has
// more children than the payload lists, in which case OtherBytes,
// OtherFileCount and OtherChildren aggregate the remaining direct children.
// Children is only populated for the root in the scan snapshot and by
// GetDiskUsageChildren; every other listed node is shallow.
type DuplicateScanDiskUsageNode struct {
	Path           string                       `json:"path"`
	Name           string                       `json:"name"`
	Kind           string                       `json:"kind"`
	SizeBytes      int64                        `json:"sizeBytes"`
	FileCount      int                          `json:"fileCount"`
	ChildCount     int                          `json:"childCount,omitempty"`
	Truncated      bool                         `json:"truncated,omitempty"`
	OtherBytes     int64                        `json:"otherBytes,omitempty"`
	OtherFileCount int                          `json:"otherFileCount,omitempty"`
	OtherChildren  int                          `json:"otherChildren,omitempty"`
	Children       []DuplicateScanDiskUsageNode `json:"children,omitempty"`
}

// DuplicateScanDiskUsage is the bounded diskUsage report. Root carries the
// scanned folder summary and its largest direct children; deeper folders are
// fetched lazily with GetDiskUsageChildren. Partial is true when a walk or
// node cap stopped the measurement early.
type DuplicateScanDiskUsage struct {
	Root         DuplicateScanDiskUsageNode `json:"root"`
	TotalBytes   int64                      `json:"totalBytes"`
	TotalFiles   int                        `json:"totalFiles"`
	TotalFolders int                        `json:"totalFolders"`
	Partial      bool                       `json:"partial,omitempty"`
	MaxNodes     int                        `json:"maxNodes"`
	MaxChildren  int                        `json:"maxChildren"`
}

// DuplicateScanDiskUsageChildrenResponse is the lazy drill-down payload for
// one folder of a retained diskUsage scan. Code is a stable typed error when
// Success is false.
type DuplicateScanDiskUsageChildrenResponse struct {
	Success        bool                         `json:"success"`
	Message        string                       `json:"message"`
	Code           string                       `json:"code,omitempty"`
	ScanID         string                       `json:"scanId,omitempty"`
	Path           string                       `json:"path,omitempty"`
	Children       []DuplicateScanDiskUsageNode `json:"children"`
	ChildCount     int                          `json:"childCount,omitempty"`
	Truncated      bool                         `json:"truncated,omitempty"`
	OtherBytes     int64                        `json:"otherBytes,omitempty"`
	OtherFileCount int                          `json:"otherFileCount,omitempty"`
	OtherChildren  int                          `json:"otherChildren,omitempty"`
}

// DuplicateScanTotals summarises one scan. FilesScanned counts the files that
// passed the name, extension and size filters; FilesHashed counts the subset
// that a similarity mode hashed. FilesProbed counts the files a brokenFiles
// scan decoded. Matched counts the findings of the report modes, and
// FoldersScanned counts the folders inspected by emptyFolders.
type DuplicateScanTotals struct {
	FilesScanned   int   `json:"filesScanned"`
	FilesHashed    int   `json:"filesHashed"`
	FilesProbed    int   `json:"filesProbed"`
	Groups         int   `json:"groups"`
	WastedBytes    int64 `json:"wastedBytes"`
	BytesScanned   int64 `json:"bytesScanned"`
	BytesHashed    int64 `json:"bytesHashed"`
	Comparisons    int64 `json:"comparisons"`
	Matched        int   `json:"matched,omitempty"`
	FoldersScanned int   `json:"foldersScanned,omitempty"`
}

// DuplicateScanWarning is a non-fatal problem: an unreadable file or folder, or
// a cap that stopped the walk. Path is empty for scan-wide warnings. Code is an
// optional stable code for typed warnings such as an unsupported platform.
type DuplicateScanWarning struct {
	Path    string `json:"path,omitempty"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message"`
}

// DuplicateScanProgressEvent is emitted on duplicates/progress. Its shape
// mirrors JobProgressEvent so the activity drawer can merge it the same way;
// ScanID replaces JobID because the work is not a job-engine job.
type DuplicateScanProgressEvent struct {
	ScanID   string      `json:"scanId"`
	Kind     string      `json:"kind,omitempty"`
	Status   string      `json:"status"`
	Progress JobProgress `json:"progress"`
}

// DuplicateScanState is the full snapshot emitted on duplicates/state and
// returned by GetScan. Status uses the shared job status vocabulary so terminal
// states (success, cancelled, failed) render like any other background task.
type DuplicateScanState struct {
	ScanID          string                        `json:"scanId"`
	Kind            string                        `json:"kind,omitempty"`
	Mode            string                        `json:"mode"`
	Success         bool                          `json:"success"`
	Message         string                        `json:"message"`
	Status          string                        `json:"status"`
	Progress        JobProgress                   `json:"progress"`
	Groups          []DuplicateScanGroup          `json:"groups"`
	SimilarGroups   []DuplicateScanSimilarGroup   `json:"similarGroups"`
	BigFiles        []DuplicateScanBigFile        `json:"bigFiles"`
	FolderRollup    []DuplicateScanFolderRollup   `json:"folderRollup"`
	BrokenFiles     []DuplicateScanBrokenFile     `json:"brokenFiles"`
	EmptyFiles      []DuplicateScanEmptyFile      `json:"emptyFiles"`
	EmptyFolders    []DuplicateScanEmptyFolder    `json:"emptyFolders"`
	TemporaryFiles  []DuplicateScanTemporaryFile  `json:"temporaryFiles"`
	InvalidSymlinks []DuplicateScanInvalidSymlink `json:"invalidSymlinks"`
	BadExtensions   []DuplicateScanBadExtension   `json:"badExtensions"`
	DiskUsage       *DuplicateScanDiskUsage       `json:"diskUsage,omitempty"`
	Totals          DuplicateScanTotals           `json:"totals"`
	Warnings        []DuplicateScanWarning        `json:"warnings"`
	StartedAt       int64                         `json:"startedAt"`
	EndedAt         int64                         `json:"endedAt,omitempty"`
}

// DuplicateScanCaps are the effective limits of one scan. They are returned by
// PreviewScan so the form can warn before anything is read.
type DuplicateScanCaps struct {
	MaxFiles           int   `json:"maxFiles"`
	MaxCandidates      int   `json:"maxCandidates"`
	FrameSamples       int   `json:"frameSamples"`
	MaxDistance        int   `json:"maxDistance"`
	BigFilesLimit      int   `json:"bigFilesLimit"`
	MaxHashedBytes     int64 `json:"maxHashedBytes"`
	MaxProbeImageBytes int64 `json:"maxProbeImageBytes"`
	// MaxFolders bounds reported empty folders; zero means not applicable.
	MaxFolders int `json:"maxFolders,omitempty"`
	// MaxSniffBytes bounds the leading bytes read by badExtensions.
	MaxSniffBytes int64 `json:"maxSniffBytes,omitempty"`
	// MaxNodes bounds the diskUsage tree stored for lazy drill-down.
	MaxNodes int `json:"maxNodes,omitempty"`
	// MaxChildren bounds how many direct children each folder lists in a
	// diskUsage payload; the rest are aggregated as other.
	MaxChildren int `json:"maxChildren,omitempty"`
}

// DuplicateScanPlanResponse validates a request without reading file contents.
// It reports the effective limits and the warnings the run would carry.
type DuplicateScanPlanResponse struct {
	Success     bool              `json:"success"`
	Message     string            `json:"message"`
	Mode        string            `json:"mode"`
	Caps        DuplicateScanCaps `json:"caps"`
	Comparisons int64             `json:"comparisons"`
	Warnings    []string          `json:"warnings"`
}

// DuplicateStartResponse is returned when a scan is accepted.
type DuplicateStartResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	ScanID  string `json:"scanId,omitempty"`
}

// DuplicateScanStatusResponse returns one scan snapshot.
type DuplicateScanStatusResponse struct {
	Success bool                `json:"success"`
	Message string              `json:"message"`
	Found   bool                `json:"found"`
	Scan    *DuplicateScanState `json:"scan,omitempty"`
}

// DuplicateScanListResponse lists retained scans, newest first.
type DuplicateScanListResponse struct {
	Success bool                 `json:"success"`
	Message string               `json:"message"`
	Scans   []DuplicateScanState `json:"scans"`
}

// DuplicateScanActionResponse is the result of cancelling a scan.
type DuplicateScanActionResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	ScanID  string `json:"scanId,omitempty"`
}
