package vips

import (
	"fileforge-desktop/vips/internal/core"
	"fileforge-desktop/vips/internal/engine"
)

// Image is a handle to a libvips image pipeline. It is safe for concurrent
// reads and encodes; Close is idempotent and a finalizer releases leaked
// handles.
type Image struct {
	inner *engine.Image
}

func wrapImage(inner *engine.Image) *Image {
	if inner == nil {
		return nil
	}
	return &Image{inner: inner}
}

// OpenBuffer loads an image from encoded bytes. The bytes are copied into
// native memory so the caller may reuse or mutate the slice immediately.
func OpenBuffer(data []byte, options ...LoadOption) (*Image, error) {
	img, err := engine.OpenBuffer(data, options...)
	if err != nil {
		return nil, err
	}
	return wrapImage(img), nil
}

// OpenFile loads the metadata and pixel pipeline from an image file. Loading
// is lazy, matching libvips: the file is read when pixels are evaluated.
func OpenFile(path string, options ...LoadOption) (*Image, error) {
	img, err := engine.OpenFile(path, options...)
	if err != nil {
		return nil, err
	}
	return wrapImage(img), nil
}

// Close releases the native image handle. It is safe to call multiple times.
func (i *Image) Close() error {
	if i == nil || i.inner == nil {
		return nil
	}
	return i.inner.Close()
}

// Closed reports whether the handle has been released.
func (i *Image) Closed() bool {
	if i == nil || i.inner == nil {
		return true
	}
	return i.inner.Closed()
}

// Format returns the container format detected when the image was opened.
func (i *Image) Format() Format {
	if i == nil || i.inner == nil {
		return FormatUnknown
	}
	return i.inner.Format()
}

// Loader returns the libvips loader operation that accepted the input.
func (i *Image) Loader() string {
	if i == nil || i.inner == nil {
		return ""
	}
	return i.inner.Loader()
}

// Width returns the stored pixel width.
func (i *Image) Width() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.Width()
}

// Height returns the stored pixel height.
func (i *Image) Height() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.Height()
}

// Size returns the stored pixel dimensions.
func (i *Image) Size() Size {
	if i == nil || i.inner == nil {
		return Size{}
	}
	return i.inner.Size()
}

func (i *Image) closedError(op string) error {
	return core.NewError(op, "", core.ErrClosed)
}

// Clone returns a shallow copy of the image pipeline handle (cheap; the
// underlying pixels are shared and evaluated lazily).
func (i *Image) Clone() (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("clone")
	}
	inner, err := i.inner.Clone()
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// Encode applies the full decode-transform-encode pipeline to an opened image
// using opts and returns encoded bytes. The Image remains usable.
func (i *Image) Encode(opts Options) ([]byte, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("encode")
	}
	return i.inner.Encode(opts)
}

// Process is an alias for Encode kept for callers migrating from bimg.
func (i *Image) Process(opts Options) ([]byte, error) {
	return i.Encode(opts)
}

// Transform runs the decode/orientation/geometry/effects pipeline and returns
// a new lazily evaluated Image handle without encoding it.
func (i *Image) Transform(opts Options) (*Image, error) {
	if i == nil || i.inner == nil {
		return nil, i.closedError("transform")
	}
	inner, err := i.inner.Transform(opts)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// AutoOrient returns a new image handle with the EXIF orientation physically
// applied and the orientation metadata cleared.
func (i *Image) AutoOrient() (*Image, error) {
	return i.Transform(Options{})
}

// ExtractArea extracts a rectangle from an open image handle.
func (i *Image) ExtractArea(left, top, width, height int) (*Image, error) {
	if width <= 0 || height <= 0 {
		return nil, core.NewError("extract area", "width and height must be positive", core.ErrInvalidOption)
	}
	if i == nil || i.inner == nil {
		return nil, i.closedError("transform")
	}
	inner, err := i.inner.ExtractArea(left, top, width, height)
	if err != nil {
		return nil, err
	}
	return wrapImage(inner), nil
}

// Metadata returns the header metadata of the opened image.
func (i *Image) Metadata() (ImageMetadata, error) {
	if i == nil || i.inner == nil {
		return ImageMetadata{}, i.closedError("metadata")
	}
	return i.inner.Metadata()
}

// Orientation returns the EXIF orientation tag (0 when absent).
func (i *Image) Orientation() int {
	if i == nil || i.inner == nil {
		return 0
	}
	return i.inner.Orientation()
}

// Interpretation returns the libvips interpretation of the image.
func (i *Image) Interpretation() (Interpretation, error) {
	if i == nil || i.inner == nil {
		return InterpretationError, i.closedError("interpretation")
	}
	return i.inner.Interpretation()
}

// ColourspaceSupported reports whether libvips can convert the image's colour
// space to another interpretation.
func (i *Image) ColourspaceSupported() (bool, error) {
	if i == nil || i.inner == nil {
		return false, i.closedError("colourspace support")
	}
	return i.inner.ColourspaceSupported()
}

// HasAlpha reports whether the image carries an alpha channel.
func (i *Image) HasAlpha() bool {
	if i == nil || i.inner == nil {
		return false
	}
	return i.inner.HasAlpha()
}

// HasProfile reports whether the image carries an ICC profile.
func (i *Image) HasProfile() bool {
	if i == nil || i.inner == nil {
		return false
	}
	return i.inner.HasProfile()
}
