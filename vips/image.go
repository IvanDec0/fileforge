package vips

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"runtime"
	"strings"
	"sync"
	"unsafe"
)

// Image is a handle to a libvips image pipeline. It is safe for one goroutine
// to use; Close is idempotent and a finalizer releases leaked handles.
type Image struct {
	mu     sync.Mutex
	img    *C.VipsImage
	format Format
	loader string
}

func newImage(native *C.VipsImage, format Format, loader string) *Image {
	img := &Image{img: native, format: format, loader: loader}
	runtime.SetFinalizer(img, (*Image).finalize)
	return img
}

func (i *Image) finalize() {
	_ = i.Close()
}

// Close releases the native image handle. It is safe to call multiple times.
func (i *Image) Close() error {
	if i == nil {
		return nil
	}
	i.mu.Lock()
	native := i.img
	i.img = nil
	i.mu.Unlock()
	if native != nil {
		C.vipsx_unref(native)
	}
	return nil
}

func (i *Image) native(op string) (*C.VipsImage, error) {
	if i == nil {
		return nil, &Error{Op: op, Cause: ErrClosed}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.img == nil {
		return nil, &Error{Op: op, Cause: ErrClosed}
	}
	return C.vipsx_ref(i.img), nil
}

func (i *Image) peek() *C.VipsImage {
	if i == nil {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.img == nil {
		return nil
	}
	return C.vipsx_ref(i.img)
}

// Closed reports whether the handle has been released.
func (i *Image) Closed() bool {
	if i == nil {
		return true
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.img == nil
}

// Format returns the container format detected when the image was opened.
func (i *Image) Format() Format {
	if i == nil {
		return FormatUnknown
	}
	return i.format
}

// Loader returns the libvips loader operation that accepted the input.
func (i *Image) Loader() string {
	if i == nil {
		return ""
	}
	return i.loader
}

// Width returns the stored pixel width.
func (i *Image) Width() int {
	native := i.peek()
	if native == nil {
		return 0
	}
	defer C.vipsx_unref(native)
	return int(C.vips_image_get_width(native))
}

// Height returns the stored pixel height.
func (i *Image) Height() int {
	native := i.peek()
	if native == nil {
		return 0
	}
	defer C.vipsx_unref(native)
	return int(C.vips_image_get_height(native))
}

// Size returns the stored pixel dimensions.
func (i *Image) Size() Size {
	return Size{Width: i.Width(), Height: i.Height()}
}

func nativeError(op string) error {
	raw := C.GoString(C.vipsx_error_buffer())
	C.vipsx_error_clear()
	msg := strings.TrimSpace(raw)
	if msg == "" {
		msg = "libvips operation failed"
	}
	return &Error{Op: op, Message: msg}
}

func clearNativeError() {
	C.vipsx_error_clear()
}

func buildLoaderOptions(opts []LoadOption) LoadOptions {
	var cfg LoadOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

func loaderOptionString(cfg LoadOptions) string {
	var parts []string
	switch cfg.Access {
	case AccessRandom:
		parts = append(parts, "access=random")
	case AccessSequential:
		parts = append(parts, "access=sequential")
	}
	switch cfg.FailOn {
	case FailOnNone:
		parts = append(parts, "fail_on=none")
	case FailOnTruncated:
		parts = append(parts, "fail_on=truncated")
	case FailOnError:
		parts = append(parts, "fail_on=error")
	case FailOnWarning:
		parts = append(parts, "fail_on=warning")
	}
	if cfg.Shrink > 1 {
		parts = append(parts, "shrink="+itoa(cfg.Shrink))
	}
	if cfg.Page > 0 {
		parts = append(parts, "page="+itoa(cfg.Page-1))
	}
	if cfg.OptionString != "" {
		parts = append(parts, cfg.OptionString)
	}
	return strings.Join(parts, ",")
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var buf [20]byte
	pos := len(buf)
	for value > 0 {
		pos--
		buf[pos] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

func detectLoaderName(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	name := C.vipsx_foreign_find_load_buffer_name(unsafe.Pointer(&data[0]), C.size_t(len(data)))
	if name == nil {
		clearNativeError()
		return ""
	}
	result := C.GoString(name)
	// The returned string is owned by libvips; no free needed.
	return result
}

func loaderNameOf(native *C.VipsImage) string {
	if native == nil {
		return ""
	}
	var name *C.char
	if C.vipsx_image_loader_name(native, &name) != 0 || name == nil {
		clearNativeError()
		return ""
	}
	return C.GoString(name)
}

// OpenBuffer loads an image from encoded bytes. The bytes are copied into
// native memory so the caller may reuse or mutate the slice immediately.
func OpenBuffer(data []byte, options ...LoadOption) (*Image, error) {
	if len(data) == 0 {
		return nil, &Error{Op: "open buffer", Cause: ErrEmptyInput}
	}
	if err := ensureInit(); err != nil {
		return nil, err
	}
	cfg := buildLoaderOptions(options)
	optionString := loaderOptionString(cfg)
	var cOptions *C.char
	if optionString != "" {
		cOptions = C.CString(optionString)
		defer C.free(unsafe.Pointer(cOptions))
	}
	detected := DetectFormat(data)
	loader := detectLoaderName(data)
	if loader == "" && detected == FormatUnknown {
		return nil, &Error{Op: "open buffer", Cause: ErrUnsupportedFormat}
	}
	native := C.vipsx_image_from_buffer_copy(unsafe.Pointer(&data[0]), C.size_t(len(data)), cOptions)
	if native == nil {
		err := nativeError("open buffer")
		if detected != FormatUnknown && !IsLoadSupported(detected) {
			return nil, &Error{Op: "open buffer", Message: "no loader available for format " + detected.String(), Cause: ErrUnsupportedLoad}
		}
		return nil, err
	}
	loaderName := loaderNameOf(native)
	if detected == FormatUnknown {
		detected = FormatFromLoaderName(loaderName)
		if detected == FormatUnknown {
			detected = FormatFromLoaderName(loader)
		}
	}
	if loaderName == "" {
		loaderName = loader
	}
	return newImage(native, detected, loaderName), nil
}

// OpenFile loads the metadata and pixel pipeline from an image file. Loading
// is lazy, matching libvips: the file is read when pixels are evaluated.
func OpenFile(path string, options ...LoadOption) (*Image, error) {
	if strings.TrimSpace(path) == "" {
		return nil, &Error{Op: "open file", Message: "path is empty", Cause: ErrInvalidOption}
	}
	if err := ensureInit(); err != nil {
		return nil, err
	}
	cfg := buildLoaderOptions(options)
	optionString := loaderOptionString(cfg)
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	var cOptions *C.char
	if optionString != "" {
		cOptions = C.CString(optionString)
		defer C.free(unsafe.Pointer(cOptions))
	}
	native := C.vipsx_image_from_file(cPath, cOptions)
	if native == nil {
		return nil, nativeError("open file")
	}
	loaderName := loaderNameOf(native)
	format := FormatFromLoaderName(loaderName)
	if format == FormatUnknown {
		if detected, ok := FormatFromExtension(path); ok {
			format = detected
		}
	}
	return newImage(native, format, loaderName), nil
}

// Clone returns a shallow copy of the image pipeline handle (cheap; the
// underlying pixels are shared and evaluated lazily).
func (i *Image) Clone() (*Image, error) {
	native, err := i.native("clone")
	if err != nil {
		return nil, err
	}
	return newImage(native, i.format, i.loader), nil
}
