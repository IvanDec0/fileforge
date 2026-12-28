package metadata

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/utils"

	docx "github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-vips/vips"
)

const (
	// MaxInputBytes bounds the in-memory read used by inspection and scrubbing.
	// A larger file is reported as an invalid input instead of allocating
	// unbounded memory.
	MaxInputBytes int64 = 512 << 20

	// MaxItemsPerCategory bounds the detail rows returned to the UI; Count
	// still reports the real number of findings.
	MaxItemsPerCategory = 50
	// MaxItemKeyLength and MaxItemValueLength bound one displayed finding.
	MaxItemKeyLength   = 80
	MaxItemValueLength = 240
	// MaxWarnings bounds the warning list returned with one inspection.
	MaxWarnings      = 20
	MaxWarningLength = 260

	inspectWorkers = 4
)

// InspectFiles inspects paths with bounded concurrency and returns one
// normalized result per input in the same order. It never fails the batch:
// unsupported, missing and malformed files carry a typed Error on their item.
func InspectFiles(paths []string) []models.MetadataInspectResult {
	results := make([]models.MetadataInspectResult, len(paths))
	if len(paths) == 0 {
		return results
	}

	workers := utils.ParallelWorkerCount()
	if workers > inspectWorkers {
		workers = inspectWorkers
	}
	if workers < 1 {
		workers = 1
	}

	_ = utils.ParallelForIndex(context.Background(), len(paths), workers, func(_ context.Context, index int) error {
		results[index] = InspectFile(paths[index])
		return nil
	})

	return results
}

// InspectFile reads path with the shared size cap and returns its normalized
// metadata report. A missing or unreadable file is a typed per-file error.
func InspectFile(path string) models.MetadataInspectResult {
	trimmed := strings.TrimSpace(path)
	base := newInspectResult(trimmed)

	ext := extensionOf(trimmed)
	kind, formatID, ok := inspectKindForExtension(ext)
	if !ok {
		base.Format = "unknown"
		base.Error = &models.MetadataIssue{
			Code:    ErrorCodeUnsupportedFormat,
			Message: unsupportedFormatMessage(ext),
		}
		return base
	}
	base.Format = formatID

	data, readErr := ReadInput(trimmed)
	if readErr != nil {
		base.Supported = true
		base.Error = &models.MetadataIssue{Code: readErr.Code, Message: readErr.Message}
		return base
	}

	return inspectData(data, trimmed, ext, kind, base)
}

// InspectBytes inspects encoded bytes. pathHint supplies the file extension
// that selects the adapter and the display name.
func InspectBytes(data []byte, pathHint string) models.MetadataInspectResult {
	hint := strings.TrimSpace(pathHint)
	result := newInspectResult(hint)

	ext := extensionOf(hint)
	kind, formatID, ok := inspectKindForExtension(ext)
	if !ok {
		result.Format = "unknown"
		result.Error = &models.MetadataIssue{
			Code:    ErrorCodeUnsupportedFormat,
			Message: unsupportedFormatMessage(ext),
		}
		return result
	}
	result.Format = formatID

	return inspectData(data, hint, ext, kind, result)
}

func inspectData(data []byte, path, ext, kind string, result models.MetadataInspectResult) models.MetadataInspectResult {
	result.Path = strings.TrimSpace(path)
	result.Name = filepath.Base(result.Path)
	result.Categories = []models.MetadataCategory{}
	result.Warnings = []string{}

	switch kind {
	case "image":
		inspectImage(data, ext, &result)
	case "pdf":
		inspectPDF(data, &result)
	case "docx":
		inspectDOCX(data, &result)
	default:
		result.Error = &models.MetadataIssue{
			Code:    ErrorCodeUnsupportedFormat,
			Message: unsupportedFormatMessage(ext),
		}
	}

	result.Clean = result.Error == nil && activeCategoryCount(result.Categories) == 0
	return result
}

func newInspectResult(path string) models.MetadataInspectResult {
	return models.MetadataInspectResult{
		Path:       strings.TrimSpace(path),
		Name:       filepath.Base(strings.TrimSpace(path)),
		Categories: []models.MetadataCategory{},
		Warnings:   []string{},
	}
}

// ReadInput reads one file under MaxInputBytes and maps filesystem failures to
// typed metadata errors.
func ReadInput(path string) ([]byte, *MetadataError) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, metadataError(ErrorCodeInvalidInput, "input path is required", nil)
	}

	info, err := os.Stat(trimmed)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, metadataError(ErrorCodeReadFailed, fmt.Sprintf("%s was not found", filepath.Base(trimmed)), err)
		}
		return nil, metadataError(ErrorCodeReadFailed, fmt.Sprintf("%s is not accessible", filepath.Base(trimmed)), err)
	}
	if info.IsDir() {
		return nil, metadataError(ErrorCodeInvalidInput, fmt.Sprintf("%s is a directory, not a file", filepath.Base(trimmed)), nil)
	}
	if info.Size() > MaxInputBytes {
		return nil, metadataErrorWithDetails(
			ErrorCodeInvalidInput,
			fmt.Sprintf("%s is too large to inspect or scrub", filepath.Base(trimmed)),
			map[string]any{"sizeBytes": info.Size(), "limitBytes": MaxInputBytes},
			nil,
		)
	}

	data, err := os.ReadFile(trimmed)
	if err != nil {
		return nil, metadataError(ErrorCodeReadFailed, fmt.Sprintf("%s could not be read", filepath.Base(trimmed)), err)
	}

	return data, nil
}

func extensionOf(path string) string {
	return strings.ToLower(strings.TrimPrefix(filepath.Ext(strings.TrimSpace(path)), "."))
}

func inspectKindForExtension(ext string) (kind, formatID string, ok bool) {
	switch ext {
	case "jpg", "jpeg":
		return "image", "image-jpeg", true
	case "png":
		return "image", "image-png", true
	case "webp":
		return "image", "image-webp", true
	case "tif", "tiff":
		return "image", "image-tiff", true
	case "gif":
		return "image", "image-gif", true
	case "pdf":
		return "pdf", "pdf", true
	case "docx":
		return "docx", "docx", true
	default:
		return "", "unknown", false
	}
}

func unsupportedFormatMessage(ext string) string {
	if ext == "" {
		return "the file has no extension this tool recognizes"
	}
	return fmt.Sprintf("unsupported file format .%s", ext)
}

func formatIDFromImageFormat(format vips.Format) string {
	switch format {
	case vips.FormatJPEG:
		return "image-jpeg"
	case vips.FormatPNG:
		return "image-png"
	case vips.FormatWebP:
		return "image-webp"
	case vips.FormatTIFF:
		return "image-tiff"
	case vips.FormatGIF:
		return "image-gif"
	case vips.FormatBMP:
		return "image-bmp"
	default:
		return ""
	}
}

func imageScrubSupported(format vips.Format) bool {
	switch format {
	case vips.FormatJPEG, vips.FormatPNG, vips.FormatWebP:
		return true
	default:
		return false
	}
}

func inspectImage(data []byte, ext string, result *models.MetadataInspectResult) {
	report, err := vips.ProbeMetadata(data)
	if err != nil {
		result.Supported = true
		result.ScrubSupported = false
		switch {
		case errors.Is(err, vips.ErrUnsupportedOperation):
			result.Supported = false
			result.Format = "unknown"
			result.Error = &models.MetadataIssue{
				Code:    ErrorCodeUnsupportedFormat,
				Message: fmt.Sprintf("unsupported image format .%s: %v", ext, err),
			}
		case errors.Is(err, vips.ErrUnsupportedFormat):
			// The extension named a supported image format but the bytes are
			// not a valid image container.
			result.Error = &models.MetadataIssue{
				Code:    ErrorCodeInvalidInput,
				Message: fmt.Sprintf("the image container could not be parsed: %v", err),
			}
		case errors.Is(err, vips.ErrEmptyInput):
			result.Error = &models.MetadataIssue{
				Code:    ErrorCodeInvalidInput,
				Message: "the image file is empty",
			}
		default:
			result.Error = &models.MetadataIssue{
				Code:    ErrorCodeInvalidInput,
				Message: fmt.Sprintf("the image container could not be parsed: %v", err),
			}
		}
		return
	}

	if formatID := formatIDFromImageFormat(report.Format); formatID != "" {
		result.Format = formatID
	}
	result.Supported = true
	result.ScrubSupported = imageScrubSupported(report.Format)
	result.Categories = imageCategories(report)
	result.Warnings = appendWarnings(result.Warnings, report.Warnings...)
}

func inspectPDF(data []byte, result *models.MetadataInspectResult) {
	doc, err := pdfedit.Open(data)
	if err != nil {
		result.Supported = true
		result.ScrubSupported = false
		if errors.Is(err, pdfedit.ErrEncrypted) || errors.Is(err, pdfedit.ErrWrongPassword) {
			result.Error = &models.MetadataIssue{
				Code:    ErrorCodeEncrypted,
				Message: "the PDF is encrypted; decrypt it with PDF Protect before inspecting or scrubbing metadata",
			}
			result.Categories = appendCategory(result.Categories, pdfEncryptionCategory())
			return
		}
		result.Error = &models.MetadataIssue{
			Code:    ErrorCodeInvalidInput,
			Message: fmt.Sprintf("the PDF could not be opened: %v", err),
		}
		return
	}

	report, err := doc.Inspect()
	if err != nil {
		result.Supported = true
		result.ScrubSupported = false
		result.Error = &models.MetadataIssue{
			Code:    ErrorCodeInvalidInput,
			Message: fmt.Sprintf("the PDF could not be inspected: %v", err),
		}
		return
	}

	xmp, xmpErr := doc.XMPMetadata()
	if xmpErr != nil {
		result.Warnings = appendWarnings(result.Warnings, "XMP metadata could not be parsed: "+xmpErr.Error())
		xmp = report.XMP
	}

	result.Supported = true
	result.Categories = pdfCategories(report, xmp)
	result.Warnings = appendWarnings(result.Warnings, pdfInspectionWarnings(report)...)
	result.Warnings = appendWarnings(result.Warnings, pdfXMPWarnings(xmp)...)

	encrypted := report.Encrypted || doc.Encrypted()
	if encrypted {
		result.ScrubSupported = false
		result.Error = &models.MetadataIssue{
			Code:    ErrorCodeEncrypted,
			Message: "the PDF is encrypted; scrubbing metadata is not supported without a password. Decrypt it with PDF Protect first.",
		}
		return
	}
	result.ScrubSupported = true
}

func inspectDOCX(data []byte, result *models.MetadataInspectResult) {
	doc, err := docx.Open(data)
	if err != nil {
		result.Supported = true
		result.ScrubSupported = false
		result.Error = &models.MetadataIssue{
			Code:    ErrorCodeInvalidInput,
			Message: fmt.Sprintf("the DOCX package could not be opened: %v", err),
		}
		return
	}
	defer func() { _ = doc.Close() }()

	inspection := doc.Inspect()
	result.Supported = true
	result.ScrubSupported = true
	result.Categories = docxCategories(doc, inspection)
}

func activeCategoryCount(categories []models.MetadataCategory) int {
	count := 0
	for _, category := range categories {
		if category.Retained {
			continue
		}
		count++
	}
	return count
}

func appendCategory(categories []models.MetadataCategory, category models.MetadataCategory) []models.MetadataCategory {
	sort.SliceStable(categories, func(i, j int) bool { return categories[i].ID < categories[j].ID })
	found := false
	for index := range categories {
		if categories[index].ID == category.ID {
			categories[index] = category
			found = true
			break
		}
	}
	if !found {
		categories = append(categories, category)
	}
	sort.SliceStable(categories, func(i, j int) bool { return categories[i].ID < categories[j].ID })
	return categories
}

func pdfEncryptionCategory() models.MetadataCategory {
	items := newItemList()
	items = addItem(items, "status", "encrypted")
	return models.MetadataCategory{
		ID:       "pdf.encryption",
		Count:    1,
		Items:    items,
		Risk:     true,
		Retained: true,
	}
}

func imageCategories(report *vips.MetadataReport) []models.MetadataCategory {
	categories := make([]models.MetadataCategory, 0, 7)

	exifItems := imageEXIFItems(report)
	if len(exifItems) > 0 {
		categories = append(categories, models.MetadataCategory{ID: "image.exif", Count: len(exifItems), Items: exifItems})
	}

	if report.GPS.Present {
		items := newItemList()
		items = addItem(items, "latitude", fmt.Sprintf("%.6f", report.GPS.Latitude))
		items = addItem(items, "longitude", fmt.Sprintf("%.6f", report.GPS.Longitude))
		if report.GPS.Altitude != 0 || report.GPS.AltitudeRef != "" {
			items = addItem(items, "altitude", fmt.Sprintf("%.2f", report.GPS.Altitude))
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "image.gps",
			Count: len(items),
			Items: items,
			Risk:  true,
		})
	}

	if report.XMP.Present {
		items := newItemList()
		items = addItemIf(items, "title", report.XMP.Title)
		items = addItemIf(items, "creator", report.XMP.Creator)
		items = addItemIf(items, "copyright", report.XMP.Copyright)
		items = addItemIf(items, "description", report.XMP.Description)
		items = addItemIf(items, "keywords", strings.Join(report.XMP.Keywords, ", "))
		items = addItemIf(items, "dateCreated", report.XMP.DateCreated)
		items = addItemIf(items, "dateModified", report.XMP.DateModified)
		if report.XMP.Truncated {
			items = addItem(items, "truncated", "true")
		}
		if len(items) == 0 {
			items = addItem(items, "packet", "present")
		}
		categories = append(categories, models.MetadataCategory{ID: "image.xmp", Count: len(items), Items: items})
	}

	if report.IPTC.Present {
		items := newItemList()
		items = addItemIf(items, "title", report.IPTC.Title)
		items = addItemIf(items, "byline", report.IPTC.Byline)
		items = addItemIf(items, "copyright", report.IPTC.Copyright)
		items = addItemIf(items, "caption", report.IPTC.Caption)
		items = addItemIf(items, "keywords", strings.Join(report.IPTC.Keywords, ", "))
		items = addItemIf(items, "dateCreated", report.IPTC.DateCreated)
		items = addItemIf(items, "city", report.IPTC.City)
		items = addItemIf(items, "country", report.IPTC.Country)
		items = addItemIf(items, "headline", report.IPTC.Headline)
		items = addItemIf(items, "credit", report.IPTC.Credit)
		items = addItemIf(items, "source", report.IPTC.Source)
		if len(items) == 0 {
			items = addItem(items, "packet", "present")
		}
		categories = append(categories, models.MetadataCategory{ID: "image.iptc", Count: len(items), Items: items})
	}

	if report.ICC.Present {
		items := newItemList()
		items = addItemIf(items, "description", report.ICC.Description)
		if report.ICC.Size > 0 {
			items = addItem(items, "sizeBytes", strconv.Itoa(report.ICC.Size))
		}
		if report.ICC.Truncated {
			items = addItem(items, "truncated", "true")
		}
		if len(items) == 0 {
			items = addItem(items, "profile", "present")
		}
		categories = append(categories, models.MetadataCategory{ID: "image.icc", Count: 1, Items: items})
	}

	if len(report.Comments) > 0 {
		items := newItemList()
		for _, comment := range report.Comments {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "comment", comment)
		}
		categories = append(categories, models.MetadataCategory{ID: "image.comments", Count: len(report.Comments), Items: items})
	}

	if len(report.Text) > 0 {
		items := newItemList()
		for _, entry := range report.Text {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			key := strings.TrimSpace(entry.Keyword)
			if key == "" {
				key = "text"
			}
			items = addItem(items, key, entry.Text)
		}
		categories = append(categories, models.MetadataCategory{ID: "image.text", Count: len(report.Text), Items: items})
	}

	sortCategories(categories)
	return categories
}

func imageEXIFItems(report *vips.MetadataReport) []models.MetadataItem {
	items := newItemList()
	orientation := report.Orientation
	if orientation == 0 {
		orientation = report.EXIF.Orientation
	}
	if orientation != 0 {
		items = addItem(items, "orientation", strconv.Itoa(orientation))
	}
	items = addItemIf(items, "description", report.EXIF.ImageDescription)
	items = addItemIf(items, "make", report.EXIF.Make)
	items = addItemIf(items, "model", report.EXIF.Model)
	items = addItemIf(items, "artist", report.EXIF.Artist)
	items = addItemIf(items, "copyright", report.EXIF.Copyright)
	items = addItemIf(items, "software", report.EXIF.Software)
	items = addItemIf(items, "datetime", report.EXIF.Datetime)
	items = addItemIf(items, "dateTimeOriginal", report.EXIF.DateTimeOriginal)
	items = addItemIf(items, "dateTimeDigitized", report.EXIF.DateTimeDigitized)
	items = addItemIf(items, "exposureTime", report.EXIF.ExposureTime)
	items = addItemIf(items, "fNumber", report.EXIF.FNumber)
	if report.EXIF.ISOSpeedRatings != 0 {
		items = addItem(items, "isoSpeedRatings", strconv.Itoa(report.EXIF.ISOSpeedRatings))
	}
	items = addItemIf(items, "focalLength", report.EXIF.FocalLength)
	items = addItemIf(items, "exposureBiasValue", report.EXIF.ExposureBiasValue)
	if report.Thumbnail {
		items = addItem(items, "thumbnail", "present")
	}
	return items
}

func pdfCategories(report pdfedit.InspectionReport, xmp pdfedit.XMPMetadata) []models.MetadataCategory {
	categories := make([]models.MetadataCategory, 0, 10)

	if len(report.Info) > 0 {
		items := newItemList()
		for _, entry := range report.Info {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, entry.Key, entry.Value)
		}
		categories = append(categories, models.MetadataCategory{ID: "pdf.info", Count: len(report.Info), Items: items})
	}

	xmpPresent := report.HasXMP || len(xmp.Raw) > 0 || xmp.Title != "" || len(xmp.Creator) > 0 ||
		xmp.Description != "" || len(xmp.Subject) > 0 || xmp.Producer != "" || xmp.Keywords != "" ||
		xmp.CreatorTool != "" || xmp.CreateDate != "" || xmp.ModifyDate != "" ||
		xmp.PDFAPart != "" || xmp.PDFAConformance != ""
	if xmpPresent {
		items := newItemList()
		items = addItemIf(items, "title", xmp.Title)
		items = addItemIf(items, "creator", strings.Join(xmp.Creator, ", "))
		items = addItemIf(items, "description", xmp.Description)
		items = addItemIf(items, "subject", strings.Join(xmp.Subject, ", "))
		items = addItemIf(items, "producer", xmp.Producer)
		items = addItemIf(items, "keywords", xmp.Keywords)
		items = addItemIf(items, "creatorTool", xmp.CreatorTool)
		items = addItemIf(items, "createDate", xmp.CreateDate)
		items = addItemIf(items, "modifyDate", xmp.ModifyDate)
		if xmp.PDFAPart != "" || xmp.PDFAConformance != "" {
			items = addItem(items, "pdfa", strings.TrimSpace(xmp.PDFAPart+" "+xmp.PDFAConformance))
		}
		if len(xmp.Raw) > 0 {
			items = addItem(items, "rawBytes", strconv.Itoa(len(xmp.Raw)))
		}
		if xmp.Truncated {
			items = addItem(items, "truncated", "true")
		}
		if len(items) == 0 {
			items = addItem(items, "packet", "present")
		}
		categories = append(categories, models.MetadataCategory{ID: "pdf.xmp", Count: len(items), Items: items})
	}

	if report.AnnotationCount > 0 {
		items := newItemList()
		for _, page := range report.PageAnnotations {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			types := make([]string, 0, len(page.Types))
			for _, entry := range page.Types {
				types = append(types, fmt.Sprintf("%s=%d", entry.Type, entry.Count))
			}
			items = addItem(items, fmt.Sprintf("page %d", page.Page), fmt.Sprintf("%d (%s)", page.Count, strings.Join(types, ", ")))
		}
		if len(items) == 0 {
			items = addItem(items, "annotations", strconv.Itoa(report.AnnotationCount))
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "pdf.annotations",
			Count: report.AnnotationCount,
			Items: items,
			Risk:  true,
		})
	}

	if report.AttachmentCount > 0 || len(report.AttachmentNames) > 0 {
		items := newItemList()
		for _, name := range report.AttachmentNames {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "attachment", name)
		}
		if len(items) == 0 {
			items = addItem(items, "attachments", strconv.Itoa(report.AttachmentCount))
		}
		count := report.AttachmentCount
		if count == 0 {
			count = len(report.AttachmentNames)
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "pdf.attachments",
			Count: count,
			Items: items,
			Risk:  true,
		})
	}

	if report.HasJavaScript || report.HasOpenAction || report.HasAdditionalActions {
		items := newItemList()
		for _, location := range report.JavaScriptLocations {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "javascript", location)
		}
		if report.HasOpenAction {
			items = addItem(items, "openAction", "present")
		}
		if report.HasAdditionalActions {
			items = addItem(items, "additionalActions", "present")
		}
		count := report.JavaScriptCount
		if report.HasOpenAction {
			count++
		}
		if report.HasAdditionalActions {
			count++
		}
		if count == 0 {
			count = 1
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "pdf.javascript",
			Count: count,
			Items: items,
			Risk:  true,
		})
	}

	if report.FormFieldCount > 0 {
		items := newItemList()
		items = addItem(items, "fields", strconv.Itoa(report.FormFieldCount))
		categories = append(categories, models.MetadataCategory{
			ID:    "pdf.forms",
			Count: report.FormFieldCount,
			Items: items,
			Risk:  true,
		})
	}

	if len(report.ThumbnailPages) > 0 {
		items := newItemList()
		pages := make([]string, 0, len(report.ThumbnailPages))
		for _, page := range report.ThumbnailPages {
			pages = append(pages, strconv.Itoa(page))
		}
		items = addItem(items, "pages", strings.Join(pages, ", "))
		categories = append(categories, models.MetadataCategory{
			ID:    "pdf.thumbnails",
			Count: len(report.ThumbnailPages),
			Items: items,
			Risk:  true,
		})
	}

	if report.HasOutputIntents || len(report.OutputIntents) > 0 {
		items := newItemList()
		for _, intent := range report.OutputIntents {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			value := strings.TrimSpace(strings.Join([]string{intent.Subtype, intent.OutputConditionIdentifier, intent.Info}, " "))
			if value == "" {
				value = "present"
			}
			items = addItem(items, "intent", value)
		}
		count := len(report.OutputIntents)
		if count == 0 {
			count = 1
		}
		categories = append(categories, models.MetadataCategory{
			ID:       "pdf.output-intents",
			Count:    count,
			Items:    items,
			Retained: true,
		})
	}

	if report.HasPageLabels || len(report.PageLabels) > 0 {
		items := newItemList()
		for _, label := range report.PageLabels {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			value := strings.TrimSpace(fmt.Sprintf("style=%s prefix=%q start=%d", label.Style, label.Prefix, label.StartNumber))
			items = addItem(items, fmt.Sprintf("start %d", label.StartPage+1), value)
		}
		count := len(report.PageLabels)
		if count == 0 {
			count = 1
		}
		categories = append(categories, models.MetadataCategory{
			ID:       "pdf.page-labels",
			Count:    count,
			Items:    items,
			Retained: true,
		})
	}

	if report.Encrypted {
		categories = append(categories, pdfEncryptionCategory())
	}

	sortCategories(categories)
	return categories
}

func pdfInspectionWarnings(report pdfedit.InspectionReport) []string {
	if len(report.Warnings) == 0 {
		return nil
	}
	warnings := make([]string, 0, len(report.Warnings))
	for _, warning := range report.Warnings {
		if len(warnings) >= MaxWarnings {
			break
		}
		warnings = append(warnings, fmt.Sprintf("%s: %s", warning.Code, warning.Message))
	}
	return warnings
}

func pdfXMPWarnings(xmp pdfedit.XMPMetadata) []string {
	if len(xmp.Warnings) == 0 {
		return nil
	}
	warnings := make([]string, 0, len(xmp.Warnings))
	for _, warning := range xmp.Warnings {
		if len(warnings) >= MaxWarnings {
			break
		}
		warnings = append(warnings, fmt.Sprintf("xmp %s: %s", warning.Code, warning.Message))
	}
	return warnings
}

func docxCategories(doc *docx.Document, inspection docx.DocumentInspection) []models.MetadataCategory {
	categories := make([]models.MetadataCategory, 0, 12)
	extended := doc.ExtendedProperties()

	core := inspection.CoreProperties
	if len(core.Present) > 0 || len(core.Unmodeled) > 0 {
		items := newItemList()
		items = addItemIf(items, "title", core.Title)
		items = addItemIf(items, "subject", core.Subject)
		items = addItemIf(items, "creator", core.Creator)
		items = addItemIf(items, "lastModifiedBy", core.LastModifiedBy)
		items = addItemIf(items, "keywords", core.Keywords)
		items = addItemIf(items, "description", core.Description)
		items = addItemIf(items, "category", core.Category)
		items = addItemIf(items, "language", core.Language)
		items = addItemIf(items, "revision", core.Revision)
		if !core.Created.IsZero() {
			items = addItem(items, "created", core.Created.Format(time.RFC3339))
		}
		if !core.Modified.IsZero() {
			items = addItem(items, "modified", core.Modified.Format(time.RFC3339))
		}
		for _, name := range core.Unmodeled {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, name, "present")
		}
		if len(items) == 0 {
			items = addItem(items, "properties", "present")
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.core",
			Count: len(core.Present) + len(core.Unmodeled),
			Items: items,
		})
	}

	if len(inspection.ExtendedProperties.Present) > 0 {
		items := newItemList()
		for _, name := range inspection.ExtendedProperties.Present {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, name, extendedPropertyValue(extended, name))
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.extended",
			Count: len(inspection.ExtendedProperties.Present),
			Items: items,
		})
	}

	custom := inspection.CustomProperties
	if custom.Count > 0 || len(custom.Parts) > 0 {
		items := newItemList()
		for _, name := range custom.Names {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			value := "present"
			if stored, ok := doc.CustomPropertyValue(name); ok {
				value = stored
			}
			items = addItem(items, name, value)
		}
		for _, part := range custom.Parts {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "part", part)
		}
		count := custom.Count
		if count == 0 {
			count = len(custom.Names)
		}
		if count == 0 {
			count = len(custom.Parts)
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.custom",
			Count: count,
			Items: items,
		})
	}

	comments := inspection.Comments
	if comments.Count > 0 || comments.Markers > 0 || len(comments.UnmodeledParts) > 0 {
		items := newItemList()
		items = addItemIf(items, "authors", strings.Join(comments.Authors, ", "))
		items = addItemIf(items, "initials", strings.Join(comments.Initials, ", "))
		if comments.DatedCount > 0 {
			items = addItem(items, "dated", strconv.Itoa(comments.DatedCount))
		}
		if comments.Markers > 0 {
			items = addItem(items, "markers", strconv.Itoa(comments.Markers))
		}
		for _, part := range comments.UnmodeledParts {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "part", part)
		}
		count := comments.Count
		if count == 0 {
			count = comments.Markers
		}
		if count == 0 {
			count = len(comments.UnmodeledParts)
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.comments",
			Count: count,
			Items: items,
			Risk:  true,
		})
	}

	revisions := inspection.Revisions
	if revisions.Count > 0 || revisions.TrackChanges {
		items := newItemList()
		items = addItemIf(items, "authors", strings.Join(revisions.Authors, ", "))
		if len(revisions.Types) > 0 {
			types := make([]string, 0, len(revisions.Types))
			for _, entry := range revisions.Types {
				types = append(types, fmt.Sprintf("%s=%d", entry.Type, entry.Count))
			}
			items = addItem(items, "types", strings.Join(types, ", "))
		}
		if revisions.ModeledCount > 0 {
			items = addItem(items, "modeled", strconv.Itoa(revisions.ModeledCount))
		}
		if revisions.RawCount > 0 {
			items = addItem(items, "raw", strconv.Itoa(revisions.RawCount))
		}
		if revisions.TrackChanges {
			items = addItem(items, "trackChanges", "true")
		}
		count := revisions.Count
		if count == 0 {
			count = 1
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.revisions",
			Count: count,
			Items: items,
			Risk:  true,
		})
	}

	if inspection.HiddenText.Runs > 0 {
		items := newItemList()
		if inspection.HiddenText.Modeled > 0 {
			items = addItem(items, "modeled", strconv.Itoa(inspection.HiddenText.Modeled))
		}
		if inspection.HiddenText.Raw > 0 {
			items = addItem(items, "raw", strconv.Itoa(inspection.HiddenText.Raw))
		}
		if len(items) == 0 {
			items = addItem(items, "runs", strconv.Itoa(inspection.HiddenText.Runs))
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.hidden",
			Count: inspection.HiddenText.Runs,
			Items: items,
			Risk:  true,
		})
	}

	if inspection.RSIDs.Present || inspection.RSIDs.Elements > 0 || inspection.RSIDs.Attributes > 0 {
		items := newItemList()
		items = addItem(items, "elements", strconv.Itoa(inspection.RSIDs.Elements))
		items = addItem(items, "attributes", strconv.Itoa(inspection.RSIDs.Attributes))
		count := inspection.RSIDs.Elements + inspection.RSIDs.Attributes
		if count == 0 {
			count = 1
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.rsid",
			Count: count,
			Items: items,
		})
	}

	customXML := inspection.CustomXML
	if customXML.PartCount > 0 || customXML.RelationshipCount > 0 || len(customXML.Parts) > 0 {
		items := newItemList()
		if customXML.RelationshipCount > 0 {
			items = addItem(items, "relationships", strconv.Itoa(customXML.RelationshipCount))
		}
		for _, part := range customXML.Parts {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "part", part)
		}
		count := customXML.PartCount
		if count == 0 {
			count = customXML.RelationshipCount
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.customXml",
			Count: count,
			Items: items,
		})
	}

	template := inspection.Template
	if template.Attached || template.SettingsEntry || len(template.Targets) > 0 || len(template.Parts) > 0 {
		items := newItemList()
		for _, target := range template.Targets {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "target", target)
		}
		for _, part := range template.Parts {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "part", part)
		}
		if template.SettingsEntry {
			items = addItem(items, "settingsEntry", "true")
		}
		count := len(template.Targets)
		if count == 0 {
			count = 1
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.template",
			Count: count,
			Items: items,
		})
	}

	if inspection.Protection.DocumentProtection || inspection.Protection.WriteProtection {
		items := newItemList()
		count := 0
		if inspection.Protection.DocumentProtection {
			items = addItem(items, "documentProtection", "true")
			count++
		}
		if inspection.Protection.WriteProtection {
			items = addItem(items, "writeProtection", "true")
			count++
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.protection",
			Count: count,
			Items: items,
		})
	}

	if inspection.Thumbnail || len(inspection.ThumbnailParts) > 0 {
		items := newItemList()
		for _, part := range inspection.ThumbnailParts {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "part", part)
		}
		if len(items) == 0 {
			items = addItem(items, "thumbnail", "present")
		}
		count := len(inspection.ThumbnailParts)
		if count == 0 {
			count = 1
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.thumbnail",
			Count: count,
			Items: items,
		})
	}

	if len(inspection.OtherMetadataParts) > 0 {
		items := newItemList()
		for _, part := range inspection.OtherMetadataParts {
			if len(items) >= MaxItemsPerCategory {
				break
			}
			items = addItem(items, "part", part)
		}
		categories = append(categories, models.MetadataCategory{
			ID:    "docx.other",
			Count: len(inspection.OtherMetadataParts),
			Items: items,
		})
	}

	sortCategories(categories)
	return categories
}

func extendedPropertyValue(props docx.ExtendedProperties, name string) string {
	switch name {
	case "Application":
		return props.Application
	case "AppVersion":
		return props.AppVersion
	case "Company":
		return props.Company
	case "Manager":
		return props.Manager
	case "Template":
		return props.Template
	case "HyperlinkBase":
		return props.HyperlinkBase
	case "Pages":
		return strconv.Itoa(props.Pages)
	case "Words":
		return strconv.Itoa(props.Words)
	case "Characters":
		return strconv.Itoa(props.Characters)
	case "CharactersWithSpaces":
		return strconv.Itoa(props.CharactersWithSpaces)
	case "Lines":
		return strconv.Itoa(props.Lines)
	case "Paragraphs":
		return strconv.Itoa(props.Paragraphs)
	case "DocSecurity":
		return strconv.Itoa(props.DocSecurity)
	case "Hyperlinks":
		return strconv.Itoa(props.Hyperlinks)
	case "ScaleCrop":
		return strconv.FormatBool(props.ScaleCrop)
	case "LinksUpToDate":
		return strconv.FormatBool(props.LinksUpToDate)
	case "SharedDoc":
		return strconv.FormatBool(props.SharedDoc)
	case "HyperlinksChanged":
		return strconv.FormatBool(props.HyperlinksChanged)
	case "HeadingPairs":
		parts := make([]string, 0, len(props.HeadingPairs))
		for _, pair := range props.HeadingPairs {
			parts = append(parts, fmt.Sprintf("%s=%d", pair.Name, pair.Count))
		}
		return strings.Join(parts, ", ")
	case "TitlesOfParts":
		return strings.Join(props.TitlesOfParts, ", ")
	case "ExtraXML":
		return strconv.Itoa(len(props.ExtraXML))
	default:
		return "present"
	}
}

func newItemList() []models.MetadataItem {
	return make([]models.MetadataItem, 0, 4)
}

func addItem(items []models.MetadataItem, key, value string) []models.MetadataItem {
	if len(items) >= MaxItemsPerCategory {
		return items
	}
	return append(items, models.MetadataItem{
		Key:   truncateText(strings.TrimSpace(key), MaxItemKeyLength),
		Value: truncateText(strings.TrimSpace(strings.ReplaceAll(value, "\x00", "")), MaxItemValueLength),
	})
}

func addItemIf(items []models.MetadataItem, key, value string) []models.MetadataItem {
	if strings.TrimSpace(value) == "" {
		return items
	}
	return addItem(items, key, value)
}

func appendWarnings(warnings []string, incoming ...string) []string {
	for _, warning := range incoming {
		if len(warnings) >= MaxWarnings {
			break
		}
		trimmed := truncateText(strings.TrimSpace(warning), MaxWarningLength)
		if trimmed == "" {
			continue
		}
		duplicate := false
		for _, existing := range warnings {
			if existing == trimmed {
				duplicate = true
				break
			}
		}
		if !duplicate {
			warnings = append(warnings, trimmed)
		}
	}
	return warnings
}

func truncateText(value string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes]) + "..."
}

func sortCategories(categories []models.MetadataCategory) {
	sort.SliceStable(categories, func(i, j int) bool {
		return categories[i].ID < categories[j].ID
	})
}

// InspectReportForPath is a small convenience used by tests and callers that
// only need categories; it returns the full normalized result.
func InspectReportForPath(path string) models.MetadataInspectResult {
	return InspectFile(path)
}
