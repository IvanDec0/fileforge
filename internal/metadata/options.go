package metadata

import (
	docx "github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-vips/vips"
)

// ScrubOptions carries every option the scrubber understands. The zero value
// is the privacy-max policy for PDF and DOCX and the library default for
// images: EXIF/GPS, XMP, IPTC, comments/text, PDF Info/XMP/JavaScript/forms/
// annotations/attachments/thumbnails and every DOCX metadata category are
// removed. Embedded ICC profiles and the EXIF orientation tag are kept for
// images unless StripICC or DropOrientation is enabled.
type ScrubOptions struct {
	// Image options.
	KeepEXIF        bool
	KeepXMP         bool
	KeepIPTC        bool
	KeepComments    bool
	StripICC        bool
	DropOrientation bool

	// PDF options.
	KeepAnnotations bool
	KeepAttachments bool

	// DOCX options. KeepComments is shared with the image options.
	KeepCoreProperties     bool
	KeepExtendedProperties bool
	KeepCustomProperties   bool
	KeepRevisions          bool
	KeepHiddenText         bool
	KeepCustomXML          bool
	KeepThumbnail          bool
}

// imageScrubOptions maps the domain options to the go-vips scrub options.
func (o ScrubOptions) imageScrubOptions() vips.ScrubOptions {
	return vips.ScrubOptions{
		KeepEXIF:        o.KeepEXIF,
		KeepXMP:         o.KeepXMP,
		KeepIPTC:        o.KeepIPTC,
		KeepComments:    o.KeepComments,
		StripICC:        o.StripICC,
		DropOrientation: o.DropOrientation,
	}
}

// pdfScrubOptions maps the domain options to the go-pdfgen scrub options.
func (o ScrubOptions) pdfScrubOptions() pdfedit.ScrubOptions {
	return pdfedit.ScrubOptions{
		KeepAnnotations: o.KeepAnnotations,
		KeepAttachments: o.KeepAttachments,
	}
}

// docxScrubOptions maps the domain options to the go-docx scrub options.
func (o ScrubOptions) docxScrubOptions() docx.ScrubOptions {
	return docx.ScrubOptions{
		KeepCoreProperties:     o.KeepCoreProperties,
		KeepExtendedProperties: o.KeepExtendedProperties,
		KeepCustomProperties:   o.KeepCustomProperties,
		KeepComments:           o.KeepComments,
		KeepRevisions:          o.KeepRevisions,
		KeepHiddenText:         o.KeepHiddenText,
		KeepCustomXML:          o.KeepCustomXML,
		KeepThumbnail:          o.KeepThumbnail,
	}
}
