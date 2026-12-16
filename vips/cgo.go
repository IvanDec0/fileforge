package vips

/*
#cgo pkg-config: vips
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

var (
	initOnce sync.Once
	initErr  error

	configMu      sync.RWMutex
	currentConfig Config
	maxDimension  atomic.Int64

	supportCache sync.Map // map[Format]formatSupportState
)

type formatSupportState struct {
	load bool
	save bool
}

func ensureInit() error {
	initOnce.Do(func() {
		argv0 := C.CString("go-vips")
		defer C.free(unsafe.Pointer(argv0))
		if code := C.vipsx_init(argv0); code != 0 {
			initErr = lastError("initialize")
			return
		}
		configMu.RLock()
		cfg := currentConfig
		configMu.RUnlock()
		applyConfig(cfg)
	})
	return initErr
}

func lastError(op string) error {
	raw := C.GoString(C.vipsx_error_buffer())
	C.vipsx_error_clear()
	msg := strings.TrimSpace(raw)
	if msg == "" {
		msg = "libvips operation failed"
	}
	return &Error{Op: op, Message: msg}
}

func applyConfig(cfg Config) {
	if cfg.Concurrency > 0 {
		C.vipsx_set_concurrency(C.int(cfg.Concurrency))
	}
	if cfg.CacheMaxMem > 0 {
		C.vipsx_set_cache_max_mem(C.size_t(cfg.CacheMaxMem))
	}
	if cfg.CacheMaxOps > 0 {
		C.vipsx_set_cache_max_ops(C.int(cfg.CacheMaxOps))
	}
	C.vipsx_set_cache_trace(C.int(boolToInt(cfg.CacheTrace)))
	if cfg.DisableVector {
		C.vipsx_set_vector_enabled(0)
	} else {
		C.vipsx_set_vector_enabled(1)
	}
	maxDimension.Store(int64(cfg.MaxDimension))
}

// Configure applies process-global libvips tuning. libvips is process-global,
// so the last call wins; call it at startup before concurrent work begins.
func Configure(cfg Config) error {
	if cfg.Concurrency < 0 || cfg.CacheMaxMem < 0 || cfg.CacheMaxOps < 0 || cfg.MaxDimension < 0 {
		return &Error{Op: "configure", Cause: ErrInvalidOption}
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
func Configuration() Config {
	configMu.RLock()
	defer configMu.RUnlock()
	return currentConfig
}

// DefaultConfig returns the zero configuration (libvips defaults, no output
// dimension cap).
func DefaultConfig() Config { return Config{} }

// EffectiveConcurrency reports libvips' current worker concurrency.
func EffectiveConcurrency() int {
	if err := ensureInit(); err != nil {
		return 0
	}
	return int(C.vipsx_concurrency_get())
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
	return C.GoString(C.vipsx_version_string())
}

// MajorVersion returns the linked libvips major version.
func MajorVersion() int {
	if err := ensureInit(); err != nil {
		return 0
	}
	return int(C.vipsx_version_major())
}

// MinorVersion returns the linked libvips minor version.
func MinorVersion() int {
	if err := ensureInit(); err != nil {
		return 0
	}
	return int(C.vipsx_version_minor())
}

// MicroVersion returns the linked libvips micro version.
func MicroVersion() int {
	if err := ensureInit(); err != nil {
		return 0
	}
	return int(C.vipsx_version_micro())
}

// MemoryStats reports libvips tracked allocations.
func MemoryStats() MemoryInfo {
	if err := ensureInit(); err != nil {
		return MemoryInfo{}
	}
	return MemoryInfo{
		Memory:          int64(C.vipsx_tracked_mem()),
		MemoryHighwater: int64(C.vipsx_tracked_mem_highwater()),
		Allocations:     int64(C.vipsx_tracked_allocs()),
	}
}

var loaderOperationNames = map[Format]string{
	FormatJPEG:   "jpegload",
	FormatPNG:    "pngload",
	FormatWebP:   "webpload",
	FormatTIFF:   "tiffload",
	FormatGIF:    "gifload",
	FormatPDF:    "pdfload",
	FormatSVG:    "svgload",
	FormatHEIF:   "heifload",
	FormatAVIF:   "heifload",
	FormatJXL:    "jxlload",
	FormatQOI:    "qoiload",
	FormatBMP:    "magickload",
	FormatMagick: "magickload",
}

var saverOperationNames = map[Format]string{
	FormatJPEG:   "jpegsave",
	FormatPNG:    "pngsave",
	FormatWebP:   "webpsave",
	FormatTIFF:   "tiffsave",
	FormatGIF:    "gifsave",
	FormatHEIF:   "heifsave",
	FormatAVIF:   "heifsave",
	FormatJXL:    "jxlsave",
	FormatQOI:    "qoisave",
	FormatMagick: "magicksave",
}

func probeOperation(nickname string) bool {
	if nickname == "" {
		return false
	}
	basename := C.CString("VipsOperation")
	defer C.free(unsafe.Pointer(basename))
	name := C.CString(nickname)
	defer C.free(unsafe.Pointer(name))
	return C.vipsx_type_find(basename, name) != 0
}

// FormatCapabilities reports whether the linked libvips build can load and
// save the format. Results are cached for the process lifetime.
func FormatCapabilities(f Format) (load bool, save bool) {
	if err := ensureInit(); err != nil {
		return false, false
	}
	if cached, ok := supportCache.Load(f); ok {
		state := cached.(formatSupportState)
		return state.load, state.save
	}
	state := formatSupportState{
		load: probeOperation(loaderOperationNames[f]),
		save: probeOperation(saverOperationNames[f]),
	}
	supportCache.Store(f, state)
	return state.load, state.save
}

// IsLoadSupported reports whether the format has a loader operation.
func IsLoadSupported(f Format) bool {
	load, _ := FormatCapabilities(f)
	return load
}

// IsSaveSupported reports whether the format has a saver operation. Format
// constraints (for example an AVIF encoder inside libheif) may still fail at
// encode time; use TrySaveSupport for a real encode probe if needed.
func IsSaveSupported(f Format) bool {
	_, save := FormatCapabilities(f)
	return save
}

// SupportedFormats returns formats loadable by this build.
func SupportedFormats() []Format {
	out := make([]Format, 0, len(formatNames))
	for _, f := range AllFormats() {
		if IsLoadSupported(f) {
			out = append(out, f)
		}
	}
	return out
}

// TrySaveSupport performs a tiny real encode to confirm the format works end to
// end (useful for AVIF encoders that may be missing inside libheif).
func TrySaveSupport(f Format) bool {
	if !IsSaveSupported(f) {
		return false
	}
	img, err := OpenBuffer(tinyPNGBytes(), WithFailOn(FailOnError))
	if err != nil {
		return false
	}
	defer img.Close()
	data, err := img.Encode(Options{Type: f, Quality: 50, Speed: 8, StripMetadata: true})
	return err == nil && len(data) > 0
}

func formatError(op string, cause error, format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	return &Error{Op: op, Message: msg, Cause: cause}
}
