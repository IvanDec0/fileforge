package metadata

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"fileforge-desktop/internal/models"

	docx "github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-vips/vips"
)

// RemovedCategory reports one metadata category whose findings disappeared (or
// decreased) after scrubbing.
type RemovedCategory struct {
	ID    string `json:"id"`
	Count int    `json:"count"`
}

// ScrubSummary is the before/after report returned for a successful scrub. It
// is safe to place in a JobResultItem Details map.
type ScrubSummary struct {
	Format       string                    `json:"format"`
	Before       []models.MetadataCategory `json:"before,omitempty"`
	After        []models.MetadataCategory `json:"after,omitempty"`
	Removed      []RemovedCategory         `json:"removed,omitempty"`
	RemovedCount int                       `json:"removedCount"`
	InputBytes   int                       `json:"inputBytes"`
	OutputBytes  int                       `json:"outputBytes"`
	Clean        bool                      `json:"clean"`
	Warnings     []string                  `json:"warnings,omitempty"`
}

// ScrubResult is the scrubbed output bytes plus its verification summary.
type ScrubResult struct {
	Output  []byte
	Summary ScrubSummary
}

// ScrubBytes scrubs data according to opts, re-inspects the produced bytes and
// returns them only when every category selected for removal is gone.
func ScrubBytes(data []byte, pathHint string, opts ScrubOptions) (*ScrubResult, *MetadataError) {
	hint := strings.TrimSpace(pathHint)
	ext := extensionOf(hint)
	kind, formatID, ok := inspectKindForExtension(ext)
	if !ok {
		return nil, metadataError(ErrorCodeUnsupportedFormat, unsupportedFormatMessage(ext), nil)
	}
	if kind == "image" && !imageExtensionScrubbable(ext) {
		return nil, scrubUnsupportedError(formatID)
	}

	before := InspectBytes(data, hint)
	if before.Error != nil {
		switch before.Error.Code {
		case ErrorCodeEncrypted:
			return nil, encryptedError(before.Format)
		case ErrorCodeUnsupportedFormat:
			return nil, metadataError(ErrorCodeUnsupportedFormat, before.Error.Message, nil)
		case ErrorCodeInvalidInput:
			return nil, metadataError(ErrorCodeInvalidInput, before.Error.Message, nil)
		case ErrorCodeReadFailed:
			return nil, metadataError(ErrorCodeReadFailed, before.Error.Message, nil)
		default:
			return nil, metadataError(before.Error.Code, before.Error.Message, nil)
		}
	}
	if !before.ScrubSupported {
		return nil, scrubUnsupportedError(before.Format)
	}

	var (
		out      []byte
		warnings []string
		scrubErr *MetadataError
	)
	switch kind {
	case "image":
		out, warnings, scrubErr = scrubImageBytes(data, opts)
	case "pdf":
		out, warnings, scrubErr = scrubPDFBytes(data, opts)
	case "docx":
		out, warnings, scrubErr = scrubDOCXBytes(data, opts)
	default:
		return nil, metadataError(ErrorCodeUnsupportedFormat, unsupportedFormatMessage(ext), nil)
	}
	if scrubErr != nil {
		return nil, scrubErr
	}

	after := InspectBytes(out, hint)
	if after.Error != nil {
		return nil, metadataErrorWithDetails(
			ErrorCodeVerifyFailed,
			fmt.Sprintf("the scrubbed %s could not be re-inspected: %s", before.Format, after.Error.Message),
			map[string]any{"format": before.Format, "residualCategories": []string{"inspection"}},
			nil,
		)
	}

	summaryWarnings := make([]string, 0, len(before.Warnings)+len(warnings))
	summaryWarnings = appendWarnings(summaryWarnings, before.Warnings...)
	summaryWarnings = appendWarnings(summaryWarnings, warnings...)
	summaryWarnings = appendWarnings(summaryWarnings, after.Warnings...)

	removed := removedCategories(before.Categories, after.Categories)
	removedCount := 0
	for _, entry := range removed {
		removedCount += entry.Count
	}

	return &ScrubResult{
		Output: out,
		Summary: ScrubSummary{
			Format:       after.Format,
			Before:       before.Categories,
			After:        after.Categories,
			Removed:      removed,
			RemovedCount: removedCount,
			InputBytes:   len(data),
			OutputBytes:  len(out),
			Clean:        after.Clean,
			Warnings:     summaryWarnings,
		},
	}, nil
}

func imageExtensionScrubbable(ext string) bool {
	switch ext {
	case "jpg", "jpeg", "png", "webp":
		return true
	default:
		return false
	}
}

func scrubImageBytes(data []byte, opts ScrubOptions) ([]byte, []string, *MetadataError) {
	before, err := vips.ProbeMetadata(data)
	if err != nil {
		return nil, nil, mapImageScrubError(err)
	}

	out, _, err := vips.ScrubMetadata(data, opts.imageScrubOptions())
	if err != nil {
		return nil, nil, mapImageScrubError(err)
	}

	after, err := vips.ProbeMetadata(out)
	if err != nil {
		return nil, nil, metadataErrorWithDetails(
			ErrorCodeVerifyFailed,
			"the scrubbed image could not be read back",
			map[string]any{"format": formatIDFromImageFormat(before.Format)},
			err,
		)
	}

	if residual := imageResidual(before, after, opts); len(residual) > 0 {
		return nil, nil, verifyFailedError(formatIDFromImageFormat(before.Format), residual)
	}

	return out, after.Warnings, nil
}

func mapImageScrubError(err error) *MetadataError {
	switch {
	case errors.Is(err, vips.ErrUnsupportedOperation):
		return metadataErrorWithDetails(
			ErrorCodeScrubUnsupported,
			fmt.Sprintf("metadata scrubbing is not supported for this image format: %v", err),
			nil,
			err,
		)
	case errors.Is(err, vips.ErrUnsupportedFormat):
		return metadataError(ErrorCodeInvalidInput, fmt.Sprintf("the image container could not be parsed: %v", err), err)
	case errors.Is(err, vips.ErrEmptyInput):
		return metadataError(ErrorCodeInvalidInput, "the image file is empty", err)
	default:
		return metadataError(ErrorCodeInvalidInput, fmt.Sprintf("the image container is malformed: %v", err), err)
	}
}

func imageResidual(before, after *vips.MetadataReport, opts ScrubOptions) []string {
	residual := make([]string, 0)
	add := func(id string) {
		for _, existing := range residual {
			if existing == id {
				return
			}
		}
		residual = append(residual, id)
	}

	if before != nil && after.Format != before.Format {
		add("format")
	}
	if !opts.KeepEXIF {
		if after.GPS.Present {
			add("image.gps")
		}
		if after.Thumbnail || hasEXIFDescriptive(after.EXIF) {
			add("image.exif")
		}
		if opts.DropOrientation && imageOrientation(after) != 0 {
			add("image.exif")
		}
	} else if opts.DropOrientation && imageOrientation(after) != 0 {
		add("image.exif")
	}
	if !opts.KeepXMP && after.XMP.Present {
		add("image.xmp")
	}
	if !opts.KeepIPTC && after.IPTC.Present {
		add("image.iptc")
	}
	if !opts.KeepComments {
		if len(after.Comments) > 0 {
			add("image.comments")
		}
		if len(after.Text) > 0 {
			add("image.text")
		}
	}
	if opts.StripICC && after.ICC.Present {
		add("image.icc")
	}
	return residual
}

func imageOrientation(report *vips.MetadataReport) int {
	if report.Orientation != 0 {
		return report.Orientation
	}
	return report.EXIF.Orientation
}

func hasEXIFDescriptive(exif vips.EXIF) bool {
	return strings.TrimSpace(exif.ImageDescription) != "" ||
		strings.TrimSpace(exif.Make) != "" ||
		strings.TrimSpace(exif.Model) != "" ||
		strings.TrimSpace(exif.Artist) != "" ||
		strings.TrimSpace(exif.Copyright) != "" ||
		strings.TrimSpace(exif.Software) != "" ||
		strings.TrimSpace(exif.Datetime) != "" ||
		strings.TrimSpace(exif.DateTimeOriginal) != "" ||
		strings.TrimSpace(exif.DateTimeDigitized) != "" ||
		strings.TrimSpace(exif.ExposureTime) != "" ||
		strings.TrimSpace(exif.FNumber) != "" ||
		exif.ISOSpeedRatings != 0 ||
		strings.TrimSpace(exif.FocalLength) != "" ||
		strings.TrimSpace(exif.ExposureBiasValue) != ""
}

func scrubPDFBytes(data []byte, opts ScrubOptions) ([]byte, []string, *MetadataError) {
	doc, err := pdfedit.Open(data)
	if err != nil {
		return nil, nil, mapPDFOpenError(err)
	}
	if doc.Encrypted() {
		return nil, nil, encryptedError("pdf")
	}
	pageCount := doc.PageCount()

	if _, err := doc.ScrubMetadata(opts.pdfScrubOptions()); err != nil {
		if errors.Is(err, pdfedit.ErrScrubIncomplete) {
			return nil, nil, metadataErrorWithDetails(
				ErrorCodeVerifyFailed,
				"the PDF scrubber reported that metadata removal could not be verified",
				map[string]any{"format": "pdf", "residualCategories": []string{"scrub-incomplete"}},
				err,
			)
		}
		return nil, nil, metadataError(ErrorCodeScrubFailed, fmt.Sprintf("the PDF metadata could not be scrubbed: %v", err), err)
	}

	out, err := doc.Bytes(pdfedit.SaveOptions{})
	if err != nil {
		return nil, nil, metadataError(ErrorCodeScrubFailed, fmt.Sprintf("the scrubbed PDF could not be serialized: %v", err), err)
	}

	verifyDoc, err := pdfedit.Open(out)
	if err != nil {
		return nil, nil, metadataErrorWithDetails(
			ErrorCodeVerifyFailed,
			"the scrubbed PDF could not be reopened",
			map[string]any{"format": "pdf", "residualCategories": []string{"inspection"}},
			err,
		)
	}
	if verifyDoc.PageCount() != pageCount {
		return nil, nil, verifyFailedError("pdf", []string{"page-count"})
	}
	inspection, err := verifyDoc.Inspect()
	if err != nil {
		return nil, nil, metadataErrorWithDetails(
			ErrorCodeVerifyFailed,
			fmt.Sprintf("the scrubbed PDF could not be re-inspected: %v", err),
			map[string]any{"format": "pdf", "residualCategories": []string{"inspection"}},
			err,
		)
	}
	if residual := pdfResidual(inspection, opts); len(residual) > 0 {
		return nil, nil, verifyFailedError("pdf", residual)
	}
	return out, nil, nil
}

func mapPDFOpenError(err error) *MetadataError {
	if errors.Is(err, pdfedit.ErrEncrypted) || errors.Is(err, pdfedit.ErrWrongPassword) {
		return encryptedError("pdf")
	}
	return metadataError(ErrorCodeInvalidInput, fmt.Sprintf("the PDF could not be opened: %v", err), err)
}

func pdfResidual(insp pdfedit.InspectionReport, opts ScrubOptions) []string {
	residual := make([]string, 0)
	add := func(id string) {
		for _, existing := range residual {
			if existing == id {
				return
			}
		}
		residual = append(residual, id)
	}

	if len(insp.Info) > 0 {
		add("pdf.info")
	}
	if insp.HasXMP || len(insp.XMP.Raw) > 0 {
		add("pdf.xmp")
	}
	if insp.HasJavaScript || insp.HasOpenAction || insp.HasAdditionalActions || len(insp.JavaScriptLocations) > 0 {
		add("pdf.javascript")
	}
	if !opts.KeepAnnotations && insp.AnnotationCount > 0 {
		add("pdf.annotations")
	}
	if !opts.KeepAttachments && (insp.AttachmentCount > 0 || len(insp.AttachmentNames) > 0) {
		add("pdf.attachments")
	}
	if insp.FormFieldCount > 0 {
		add("pdf.forms")
	}
	if len(insp.ThumbnailPages) > 0 {
		add("pdf.thumbnails")
	}
	if insp.Encrypted {
		add("pdf.encryption")
	}
	return residual
}

func scrubDOCXBytes(data []byte, opts ScrubOptions) ([]byte, []string, *MetadataError) {
	doc, err := docx.Open(data)
	if err != nil {
		return nil, nil, metadataError(ErrorCodeInvalidInput, fmt.Sprintf("the DOCX package could not be opened: %v", err), err)
	}
	defer func() { _ = doc.Close() }()

	if _, err := doc.Scrub(opts.docxScrubOptions()); err != nil {
		if errors.Is(err, docx.ErrInvalidDocument) && strings.Contains(err.Error(), "scrub could not remove") {
			return nil, nil, metadataErrorWithDetails(
				ErrorCodeVerifyFailed,
				"the DOCX scrubber reported that metadata removal could not be verified",
				map[string]any{"format": "docx", "residualCategories": []string{"scrub-incomplete"}},
				err,
			)
		}
		if errors.Is(err, docx.ErrInvalidPackage) || errors.Is(err, docx.ErrInvalidDocument) ||
			errors.Is(err, docx.ErrUnsupported) || errors.Is(err, docx.ErrResourceLimit) {
			return nil, nil, metadataError(ErrorCodeInvalidInput, fmt.Sprintf("the DOCX package is malformed: %v", err), err)
		}
		return nil, nil, metadataError(ErrorCodeScrubFailed, fmt.Sprintf("the DOCX metadata could not be scrubbed: %v", err), err)
	}

	out, err := doc.Bytes()
	if err != nil {
		return nil, nil, metadataError(ErrorCodeScrubFailed, fmt.Sprintf("the scrubbed DOCX could not be serialized: %v", err), err)
	}

	verifyDoc, err := docx.Open(out)
	if err != nil {
		return nil, nil, metadataErrorWithDetails(
			ErrorCodeVerifyFailed,
			"the scrubbed DOCX could not be reopened",
			map[string]any{"format": "docx", "residualCategories": []string{"inspection"}},
			err,
		)
	}
	defer func() { _ = verifyDoc.Close() }()
	if err := verifyDoc.Validate(); err != nil {
		return nil, nil, metadataErrorWithDetails(
			ErrorCodeVerifyFailed,
			"the scrubbed DOCX failed validation",
			map[string]any{"format": "docx", "residualCategories": []string{"validation"}},
			err,
		)
	}

	post := verifyDoc.Inspect()
	if residual := docxResidual(post, opts); len(residual) > 0 {
		return nil, nil, verifyFailedError("docx", residual)
	}
	if allDOCXKeepOptionsDisabled(opts) && !post.Clean() {
		return nil, nil, verifyFailedError("docx", []string{"docx.inspection"})
	}
	return out, nil, nil
}

func docxResidual(post docx.DocumentInspection, opts ScrubOptions) []string {
	residual := make([]string, 0)
	add := func(id string) {
		for _, existing := range residual {
			if existing == id {
				return
			}
		}
		residual = append(residual, id)
	}

	if !opts.KeepCoreProperties && (len(post.CoreProperties.Present) > 0 || len(post.CoreProperties.Unmodeled) > 0) {
		add("docx.core")
	}
	if !opts.KeepExtendedProperties && len(post.ExtendedProperties.Present) > 0 {
		add("docx.extended")
	}
	if !opts.KeepCustomProperties && (post.CustomProperties.Count > 0 || len(post.CustomProperties.Parts) > 0) {
		add("docx.custom")
	}
	if !opts.KeepComments && (post.Comments.Count > 0 || len(post.Comments.UnmodeledParts) > 0 || post.Comments.Markers > 0) {
		add("docx.comments")
	}
	if !opts.KeepRevisions && (post.Revisions.Count > 0 || post.Revisions.TrackChanges) {
		add("docx.revisions")
	}
	if !opts.KeepHiddenText && post.HiddenText.Runs > 0 {
		add("docx.hidden")
	}
	if post.RSIDs.Elements > 0 || post.RSIDs.Attributes > 0 {
		add("docx.rsid")
	}
	if !opts.KeepCustomXML && (post.CustomXML.PartCount > 0 || post.CustomXML.RelationshipCount > 0) {
		add("docx.customXml")
	}
	if post.Template.Attached || post.Template.SettingsEntry || len(post.Template.Targets) > 0 || len(post.Template.Parts) > 0 {
		add("docx.template")
	}
	if post.Protection.DocumentProtection || post.Protection.WriteProtection {
		add("docx.protection")
	}
	if !opts.KeepThumbnail && (post.Thumbnail || len(post.ThumbnailParts) > 0) {
		add("docx.thumbnail")
	}
	if len(post.OtherMetadataParts) > 0 {
		add("docx.other")
	}
	return residual
}

func allDOCXKeepOptionsDisabled(opts ScrubOptions) bool {
	return !opts.KeepCoreProperties && !opts.KeepExtendedProperties && !opts.KeepCustomProperties &&
		!opts.KeepComments && !opts.KeepRevisions && !opts.KeepHiddenText &&
		!opts.KeepCustomXML && !opts.KeepThumbnail
}

func removedCategories(before, after []models.MetadataCategory) []RemovedCategory {
	remaining := make(map[string]int, len(after))
	for _, category := range after {
		remaining[category.ID] = category.Count
	}

	removed := make([]RemovedCategory, 0)
	for _, category := range before {
		left := remaining[category.ID]
		if category.Count > left {
			removed = append(removed, RemovedCategory{ID: category.ID, Count: category.Count - left})
		}
	}
	sort.Slice(removed, func(i, j int) bool { return removed[i].ID < removed[j].ID })
	return removed
}
