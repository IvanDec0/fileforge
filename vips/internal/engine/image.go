package engine

import (
	"runtime"
	"sync"

	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/native"
)

// Image is a handle to a libvips image pipeline. It is safe for concurrent
// reads and encodes; Close is idempotent and a finalizer releases leaked
// handles.
type Image struct {
	mu     sync.Mutex
	img    *native.Image
	format core.Format
	loader string
}

func newImage(nativeImg *native.Image, format core.Format, loader string) *Image {
	img := &Image{img: nativeImg, format: format, loader: loader}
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
	nativeImg := i.img
	i.img = nil
	i.mu.Unlock()
	if nativeImg != nil {
		nativeImg.Unref()
	}
	return nil
}

func (i *Image) native(op string) (*native.Image, error) {
	if i == nil {
		return nil, core.NewError(op, "", core.ErrClosed)
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.img == nil {
		return nil, core.NewError(op, "", core.ErrClosed)
	}
	return i.img.Ref(), nil
}

func (i *Image) peek() *native.Image {
	if i == nil {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.img == nil {
		return nil
	}
	return i.img.Ref()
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
func (i *Image) Format() core.Format {
	if i == nil {
		return core.FormatUnknown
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
	img := i.peek()
	if img == nil {
		return 0
	}
	defer img.Unref()
	return img.Width()
}

// Height returns the stored pixel height.
func (i *Image) Height() int {
	img := i.peek()
	if img == nil {
		return 0
	}
	defer img.Unref()
	return img.Height()
}

// Size returns the stored pixel dimensions.
func (i *Image) Size() core.Size {
	return core.Size{Width: i.Width(), Height: i.Height()}
}

// Clone returns a shallow copy of the image pipeline handle (cheap; the
// underlying pixels are shared and evaluated lazily).
func (i *Image) Clone() (*Image, error) {
	img, err := i.native("clone")
	if err != nil {
		return nil, err
	}
	return newImage(img, i.format, i.loader), nil
}
