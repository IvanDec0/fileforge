// Package vips is a standalone Go wrapper around modern libvips (8.18+).
//
// It exposes a small, typed API for loading images from buffers or files,
// reading metadata, running a resize/orientation/crop/effect pipeline and
// encoding JPEG, PNG, WebP, TIFF, GIF, AVIF, HEIF, JXL and QOI images. All CGo
// usage is isolated in internal/native (bridge.h/bridge.c); the Go API has no
// dependency on any application package. The package is layered as
// core (domain model) <- native (CGo bridge) <- engine (pipeline orchestration)
// <- vips (public facade), with internal packages kept inside the vips
// directory for clean extraction.
//
// Input buffers passed to OpenBuffer are copied into native memory, so the
// caller may reuse or mutate its slice immediately. Handles are safe to close
// multiple times and release native resources through Close or a finalizer.
// libvips itself is process-global; call Configure once at startup before
// launching concurrent work.
//
// Typical one-shot usage:
//
//	out, err := vips.Transform(input, vips.Options{
//		Width: 1280,
//		Crop:  true,
//		Type:  vips.FormatWebP,
//		Quality: 82,
//	})
//
// For metadata-only inspection:
//
//	meta, err := vips.ReadMetadata(input)
//	size := meta.Size
//
// For repeated outputs from the same decoded source, keep a handle:
//
//	img, err := vips.OpenBuffer(input)
//	if err != nil { return err }
//	defer img.Close()
//	small, err := img.Encode(vips.Options{Width: 320, Type: vips.FormatJPEG})
package vips
