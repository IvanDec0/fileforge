package engine

import (
	"sync"
	"sync/atomic"

	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/native"
)

var (
	initOnce sync.Once
	initErr  error

	configMu      sync.RWMutex
	currentConfig core.Config
	maxDimension  atomic.Int64
)

func ensureInit() error {
	initOnce.Do(func() {
		if err := native.Init("go-vips"); err != nil {
			initErr = err
			return
		}
		configMu.RLock()
		cfg := currentConfig
		configMu.RUnlock()
		applyConfig(cfg)
	})
	return initErr
}

func applyConfig(cfg core.Config) {
	if cfg.Concurrency > 0 {
		native.SetConcurrency(cfg.Concurrency)
	}
	if cfg.CacheMaxMem > 0 {
		native.SetCacheMaxMem(cfg.CacheMaxMem)
	}
	if cfg.CacheMaxOps > 0 {
		native.SetCacheMaxOps(cfg.CacheMaxOps)
	}
	native.SetCacheTrace(cfg.CacheTrace)
	native.SetVectorEnabled(!cfg.DisableVector)
	maxDimension.Store(int64(cfg.MaxDimension))
}

// Configure applies process-global libvips tuning. libvips is process-global,
// so the last call wins; call it at startup before concurrent work begins.
func Configure(cfg core.Config) error {
	if cfg.Concurrency < 0 || cfg.CacheMaxMem < 0 || cfg.CacheMaxOps < 0 || cfg.MaxDimension < 0 {
		return core.NewError("configure", "", core.ErrInvalidOption)
	}
	if err := ensureInit(); err != nil {
		return err
	}
	configMu.Lock()
	currentConfig = cfg
	configMu.Unlock()
	applyConfig(cfg)
	return nil
}

// Configuration returns the last configuration passed to Configure.
func Configuration() core.Config {
	configMu.RLock()
	defer configMu.RUnlock()
	return currentConfig
}

// DefaultConfig returns the zero configuration (libvips defaults, no output
// dimension cap).
func DefaultConfig() core.Config { return core.Config{} }

// EffectiveConcurrency reports libvips' current worker concurrency.
func EffectiveConcurrency() int {
	if err := ensureInit(); err != nil {
		return 0
	}
	return native.Concurrency()
}

// SetMaxDimension caps requested output/area dimensions. Zero disables the
// library-side cap. It is equivalent to Configure(Config{MaxDimension: n}) for
// callers that only change this setting.
func SetMaxDimension(limit int) {
	if limit < 0 {
		limit = 0
	}
	maxDimension.Store(int64(limit))
	configMu.Lock()
	currentConfig.MaxDimension = limit
	configMu.Unlock()
}

func maxDimensionLimit() int {
	return int(maxDimension.Load())
}

// Version returns the linked libvips version string.
func Version() string {
	if err := ensureInit(); err != nil {
		return ""
	}
	return native.VersionString()
}

// MajorVersion returns the linked libvips major version.
func MajorVersion() int {
	if err := ensureInit(); err != nil {
		return 0
	}
	return native.VersionMajor()
}

// MinorVersion returns the linked libvips minor version.
func MinorVersion() int {
	if err := ensureInit(); err != nil {
		return 0
	}
	return native.VersionMinor()
}

// MicroVersion returns the linked libvips micro version.
func MicroVersion() int {
	if err := ensureInit(); err != nil {
		return 0
	}
	return native.VersionMicro()
}

// MemoryStats reports libvips tracked allocations.
func MemoryStats() core.MemoryInfo {
	if err := ensureInit(); err != nil {
		return core.MemoryInfo{}
	}
	return core.MemoryInfo{
		Memory:          native.TrackedMem(),
		MemoryHighwater: native.TrackedMemHighwater(),
		Allocations:     native.TrackedAllocs(),
	}
}
