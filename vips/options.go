package vips

import "fileforge-desktop/vips/internal/core"

// WithAccess sets the libvips loader access mode.
func WithAccess(mode AccessMode) LoadOption { return core.WithAccess(mode) }

// WithFailOn sets how strictly libvips reports truncated or corrupt input.
func WithFailOn(mode FailOn) LoadOption { return core.WithFailOn(mode) }

// WithShrinkOnLoad asks the loader to decode JPEG/WebP at 1/shrink scale.
func WithShrinkOnLoad(shrink int) LoadOption { return core.WithShrinkOnLoad(shrink) }

// WithPage loads a specific 1-based page of a multi-page document.
func WithPage(page int) LoadOption { return core.WithPage(page) }

// WithLoaderOptions passes a raw libvips loader option string, e.g.
// "shrink=2,access=sequential". It overrides the generic helpers.
func WithLoaderOptions(optionString string) LoadOption {
	return core.WithLoaderOptions(optionString)
}
