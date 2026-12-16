# vips

A standalone Go package wrapping modern libvips (8.18+) through a small CGo
bridge. It has no dependencies on FileForge or any other application package.

## Package layout

The implementation is split into internal packages with a strict dependency
direction (`core <- native <- engine <- public vips`):

- `vips/` — public facade only: `api.go`, `image.go`, `types.go`, `errors.go`,
  `format.go`, `options.go`, `doc.go`.
- `vips/internal/core/` — pure Go domain model: enums, options, metadata/EXIF
  structs, sentinel errors and magic-byte format sniffing. No CGo.
- `vips/internal/native/` — the only CGo package. Owns `bridge.h`, `bridge.c`,
  opaque `native.Image` handles and every libvips call. No pipeline policy.
- `vips/internal/engine/` — orchestration: process config, capability probes,
  loader options, metadata extraction, transform pipeline, encoder dispatch and
  the image handle lifecycle.

To copy the directory into another module at `yourmodule/vips`, move `vips/`
there and update the `fileforge-desktop/vips/internal/...` import prefix in the
handful of internal files to `yourmodule/vips/internal/...`; there are no
external module dependencies. If the package later becomes its own module, add
a `go.mod` inside `vips/` and update that same prefix once.

## Features

- Loading from buffers (copied into native memory, caller can reuse its slice)
  and files, with per-call `LoadOptions` (`WithAccess`, `WithFailOn`,
  `WithShrinkOnLoad`, `WithPage`, `WithLoaderOptions`).
- Format sniffing without decoding: `DetectFormat`, `DetectFormatName`,
  `FormatFromExtension`, `ParseFormat`.
- Header metadata and full EXIF extraction: `ReadMetadata`, `ReadSize`,
  `ReadMetadataFile`, `ReadSizeFile`, and `Image.Metadata()`.
- One-shot pipeline: `Transform`, `Convert`, `AutoOrient`, `Extract`,
  `Thumbnail` / `Resize`.
- Handle API for repeated outputs from one source: `OpenBuffer`, `OpenFile`,
  `Image.Transform`, `Image.Encode`/`Process`, `Image.ExtractArea`,
  `Image.AutoOrient`, `Image.Close` (idempotent, finalizer-backed).
- Geometry: width/height (single axis or forced box), aspect-aware
  contain/cover, crop with gravity (center/north/east/south/west/smart),
  embed with extend modes and background color, manual and automatic EXIF
  orientation (including mirrored orientations 2–8), flips, trim, zoom,
  arbitrary rotation.
- Effects and colour: Gaussian blur, sharpen, gamma, brightness, contrast,
  invert, histogram normalization, grayscale/sRGB interpretation conversion,
  ICC input/output transforms, alpha flattening.
- Encoding: JPEG, PNG (including palette quantisation and effort), WebP
  (lossy/lossless), TIFF, GIF, HEIF, AVIF (AV1), JXL, QOI. Formats absent from
  the installed libvips reports an error instead of crashing.
- Capability probes: `FormatCapabilities`, `IsLoadSupported`,
  `IsSaveSupported`, `TrySaveSupport`, `SupportedFormats`.
- Process tuning: `Configure` (worker concurrency, operation cache budgets,
  cache trace, vectorisation toggle, optional maximum dimension),
  `Configuration`, `EffectiveConcurrency`, `MemoryStats`.
- Typed errors (`*Error` with `Op`, `Message`, `Cause`) and sentinel errors
  (`ErrEmptyInput`, `ErrUnsupportedFormat`, `ErrUnsupportedLoad`,
  `ErrUnsupportedSave`, `ErrInvalidOption`, `ErrDimensionTooLarge`,
  `ErrClosed`) compatible with `errors.Is`.

## Requirements

- Go with CGo enabled.
- libvips 8.18 or newer development headers and library, discoverable through
  `pkg-config vips`. Developed and tested against libvips 8.18.7 (Windows
  cross-build) and 8.19.0 (Linux). QOI encoding is guarded at compile time and
  requires 8.19+; JXL/AVIF depend on the codecs compiled into libvips.

## Usage

### One-shot transform

```go
out, err := vips.Transform(input, vips.Options{
    Width:   1280,
    Type:    vips.FormatWebP,
    Quality: 82,
    StripMetadata: true,
})
```

### Convert and thumbnail

```go
png, err := vips.Convert(input, vips.FormatPNG)
thumb, err := vips.Thumbnail(input, 320, 240, vips.Options{
    Type:    vips.FormatJPEG,
    Quality: 80,
    Crop:    true,
})
```

`Thumbnail` uses libvips' thumbnail pipeline (shrink-on-load, shrink cache)
and fits inside the box preserving aspect ratio unless `Crop` is set (or
`Gravity: GravitySmart`), in which case it fills the box.

### Handle API

```go
img, err := vips.OpenBuffer(input)
if err != nil { return err }
defer img.Close()

meta, _ := img.Metadata()
_ = meta.Size

small, err := img.Encode(vips.Options{Width: 480, Type: vips.FormatJPEG})
if err != nil { return err }

cropped, err := img.ExtractArea(10, 20, 300, 200)
if err != nil { return err }
defer cropped.Close()
out, err := cropped.Encode(vips.Options{Type: vips.FormatPNG})
```

`OpenBuffer` copies the bytes once into libvips-owned memory, so the input
slice may be reused or modified immediately. `Transform` applies the full
decode → orientation → resize → effects → encode pipeline; `Image.Encode` is an
alias called `Process` as well for migration convenience.

### Metadata

```go
meta, err := vips.ReadMetadata(input)
fmt.Println(meta.Format, meta.Size.Width, meta.Size.Height, meta.Alpha)
fmt.Println(meta.Orientation, meta.EXIF.Make, meta.EXIF.Model)
```

`Orientation` is `0` when the input has no EXIF orientation tag (or when
metadata has been stripped). Auto-orientation physically rotates/flips the
pixels and removes the stale orientation fields, so the output is never
rotated twice by viewers.

### Metadata/geometry helpers

```go
size, err := vips.ReadSize(input)
img, err := vips.OpenFile("photo.jpg")
defer img.Close()
out, err := img.Encode(vips.Options{Rotate: vips.Angle90})
```

### Configuration

```go
err := vips.Configure(vips.Config{
    Concurrency: 4,
    CacheMaxMem: 128 << 20,
    CacheMaxOps: 200,
})
```

`Configure` is process-global and intended for startup. `SetMaxDimension`
adds an optional library-side cap for requested output/area dimensions.

### Capability probes

```go
if vips.IsSaveSupported(vips.FormatAVIF) && vips.TrySaveSupport(vips.FormatAVIF) {
    // AV1 encoder exists in this libvips build
}
for _, format := range vips.SupportedFormats() {
    fmt.Println(format, format.Extension(), format.MIME())
}
```

## Option reference

- Geometry: `Width`, `Height`, `AreaWidth`, `AreaHeight`, `Top`, `Left`,
  `Zoom`, `Crop`, `Gravity`, `Enlarge`, `Embed`, `Trim`, `Threshold`, `Extend`,
  `Background *Color`, `Interpolator`, `Force`, `Flip` (left-right mirror),
  `Flop` (top-bottom mirror), `Rotate Angle` (multiples of 45°),
  `RotateDegrees float64`.
- Orientation/colour: `NoAutoRotate`, `NoProfile`, `StripMetadata`,
  `Interpretation`, `InputICC`, `OutputICC`.
- Effects: `GaussianBlur`, `Sharpen`, `Invert`, `Normalize`, `Gamma`,
  `Brightness`, `Contrast`.
- Encoding: `Type Format`, `Quality` (0 → default 75), `Compression` (PNG,
  0 → default 6), `Interlace`, `Lossless`, `Palette`, `Speed`.

`Speed` maps to encoder effort where supported. The legacy `bimg` ranges are
preserved: PNG uses `effort = clamp(10 - Speed, 1, 10)`, AVIF uses
`effort = clamp(9 - Speed, 0, 9)` (so default FileForge AVIF speed 4 means
effort 5), WebP uses effort `7 - Speed` when `Speed > 0` (0 leaves libvips'
default), and JXL uses effort `11 - Speed` when `Speed > 0`. Higher `Speed`
means faster/less effort for all formats.

## Tests and benchmarks

```sh
go test ./vips
go test -race ./vips
go test ./vips -bench . -run '^$'
```

Tests cover format sniffing, metadata/EXIF, all encoders available in the
build, orientation (2–8), shrink-on-load, thumbnails, trim/embed, filters,
configuration, option validation, concurrent encoding and lifecycle errors.
