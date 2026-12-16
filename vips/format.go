package vips

import "fileforge-desktop/vips/internal/core"

// IsSVG reports whether data looks like a textual SVG document.
func IsSVG(data []byte) bool { return core.IsSVG(data) }

// DetectFormat sniffs the container format from magic bytes. It works without
// initializing libvips and never inspects pixels.
func DetectFormat(data []byte) Format { return core.DetectFormat(data) }

// DetectFormatName returns the lowercase name of the sniffed format.
func DetectFormatName(data []byte) string { return core.DetectFormatName(data) }

// FormatFromLoaderName maps a libvips loader operation name to a Format.
func FormatFromLoaderName(name string) Format { return core.FormatFromLoaderName(name) }

// FormatFromExtension resolves a filename or extension with or without a dot.
func FormatFromExtension(value string) (Format, bool) { return core.FormatFromExtension(value) }

// ParseFormat resolves common format names and aliases (jpg, tif, heic, ...).
func ParseFormat(name string) (Format, bool) { return core.ParseFormat(name) }

// AllFormats returns every format known to the package in stable order.
func AllFormats() []Format { return core.AllFormats() }
