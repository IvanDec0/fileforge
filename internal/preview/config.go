package preview

import (
	"runtime"
	"time"
)

// Config keys and defaults for preview subsystem
const (
	// Default settings used when constructing PreviewService
	DefaultMaxQueue          = 1024
	DefaultJobTTL            = 10 * time.Minute
	DefaultCleanupInterval   = 1 * time.Minute
	DefaultJobTimeout        = 30 * time.Second
	defaultPreviewMinWorkers = 2
	defaultPreviewMaxWorkers = 4
)

// Config holds preview service configuration used at construction.
type Config struct {
	AllowedRoots    []string
	MaxQueue        int
	Workers         int
	JobTTL          time.Duration
	CleanupInterval time.Duration
	JobTimeout      time.Duration
}

// defaultPreviewWorkers keeps one preview job per pair of cores on small
// machines, while capping heavy ffmpeg/pdftoppm/doc renders at four on large
// desktops so the UI and other job classes keep CPU headroom.
func defaultPreviewWorkers() int {
	return previewWorkerCount(runtime.NumCPU())
}

func previewWorkerCount(cpus int) int {
	workers := cpus / 2
	if workers < defaultPreviewMinWorkers {
		workers = defaultPreviewMinWorkers
	}
	if workers > defaultPreviewMaxWorkers {
		workers = defaultPreviewMaxWorkers
	}

	return workers
}
