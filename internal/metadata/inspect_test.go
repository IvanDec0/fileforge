package metadata

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func categoryMap(categories []models.MetadataCategory) map[string]models.MetadataCategory {
	result := make(map[string]models.MetadataCategory, len(categories))
	for _, category := range categories {
		result[category.ID] = category
	}
	return result
}

func categoryIDs(categories []models.MetadataCategory) []string {
	ids := make([]string, 0, len(categories))
	for _, category := range categories {
		ids = append(ids, category.ID)
	}
	sort.Strings(ids)
	return ids
}

func hasCategory(categories []models.MetadataCategory, id string) bool {
	_, found := categoryMap(categories)[id]
	return found
}

func itemValue(category models.MetadataCategory, key string) string {
	for _, item := range category.Items {
		if item.Key == key {
			return item.Value
		}
	}
	return ""
}

func TestInspectImageFixturesReportCategories(t *testing.T) {
	tests := []struct {
		name         string
		ext          string
		fixture      func(*testing.T) []byte
		wantCategory []string
		absent       []string
	}{
		{
			name:         "jpeg",
			ext:          "jpg",
			fixture:      buildJPEGMetadataFixture,
			wantCategory: []string{"image.comments", "image.exif", "image.gps", "image.icc", "image.iptc", "image.xmp"},
			absent:       []string{"image.text"},
		},
		{
			name:         "png",
			ext:          "png",
			fixture:      buildPNGMetadataFixture,
			wantCategory: []string{"image.comments", "image.exif", "image.gps", "image.icc", "image.text", "image.xmp"},
			absent:       []string{"image.iptc"},
		},
		{
			name:         "webp",
			ext:          "webp",
			fixture:      buildWebPMetadataFixture,
			wantCategory: []string{"image.exif", "image.gps", "image.icc", "image.xmp"},
			absent:       []string{"image.comments", "image.iptc", "image.text"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := InspectBytes(tc.fixture(t), "photo."+tc.ext)
			if result.Error != nil {
				t.Fatalf("inspect error = %+v", result.Error)
			}
			if !result.Supported || !result.ScrubSupported {
				t.Fatalf("supported=%v scrubSupported=%v, want both true", result.Supported, result.ScrubSupported)
			}
			if result.Clean {
				t.Fatal("clean = true for a metadata-rich image")
			}
			if result.Format != "image-"+map[string]string{"jpg": "jpeg", "png": "png", "webp": "webp"}[tc.ext] {
				t.Fatalf("format = %q", result.Format)
			}
			for _, id := range tc.wantCategory {
				if !hasCategory(result.Categories, id) {
					t.Errorf("missing category %q in %v", id, categoryIDs(result.Categories))
				}
			}
			for _, id := range tc.absent {
				if hasCategory(result.Categories, id) {
					t.Errorf("unexpected category %q in %v", id, categoryIDs(result.Categories))
				}
			}
			categories := categoryMap(result.Categories)
			if value := itemValue(categories["image.exif"], "orientation"); value != "6" {
				t.Errorf("orientation = %q, want 6", value)
			}
			if value := itemValue(categories["image.exif"], "make"); !strings.Contains(value, "FixtureCam") {
				t.Errorf("make = %q", value)
			}
			if categories["image.gps"].Count == 0 || !categories["image.gps"].Risk {
				t.Errorf("gps category = %+v", categories["image.gps"])
			}
			wantTitle := "Title Sentinel"
			if tc.ext == "webp" {
				wantTitle = "XMP_TITLE_SENTINEL"
			}
			if value := itemValue(categories["image.xmp"], "title"); value != wantTitle {
				t.Errorf("xmp title = %q, want %q", value, wantTitle)
			}
			if value := itemValue(categories["image.icc"], "description"); value != "ICC Sentinel" {
				t.Errorf("icc description = %q", value)
			}
			if tc.ext == "jpg" {
				if value := itemValue(categories["image.iptc"], "byline"); value != "Creator Sentinel" {
					t.Errorf("iptc byline = %q", value)
				}
			}
			if tc.ext == "png" {
				if value := itemValue(categories["image.text"], "Comment"); value != "PNG text sentinel" {
					t.Errorf("png text = %q", value)
				}
			}
		})
	}
}

func TestInspectProbedOnlyImages(main *testing.T) {
	for _, tc := range []struct {
		name   string
		ext    string
		format string
		build  func(*testing.T) []byte
	}{
		{name: "tiff", ext: "tiff", format: "image-tiff", build: buildTIFFInspectorFixture},
		{name: "gif", ext: "gif", format: "image-gif", build: buildGIFInspectorFixture},
	} {
		main.Run(tc.name, func(t *testing.T) {
			result := InspectBytes(tc.build(t), "asset."+tc.ext)
			if result.Error != nil {
				t.Fatalf("inspect error = %+v", result.Error)
			}
			if !result.Supported {
				t.Fatal("supported = false, want true")
			}
			if result.ScrubSupported {
				t.Fatal("scrubSupported = true, want false for probed-only image")
			}
			if result.Format != tc.format {
				t.Fatalf("format = %q, want %q", result.Format, tc.format)
			}
		})
	}
}

func TestInspectPDFRichFixtureReportsCategories(t *testing.T) {
	result := InspectBytes(buildRichPDFFixture(t), "document.pdf")
	if result.Error != nil {
		t.Fatalf("inspect error = %+v", result.Error)
	}
	if !result.Supported || !result.ScrubSupported {
		t.Fatalf("supported=%v scrubSupported=%v", result.Supported, result.ScrubSupported)
	}
	if result.Format != "pdf" || result.Clean {
		t.Fatalf("format=%q clean=%v", result.Format, result.Clean)
	}

	categories := categoryMap(result.Categories)
	for _, id := range []string{
		"pdf.info", "pdf.xmp", "pdf.annotations", "pdf.attachments",
		"pdf.javascript", "pdf.forms", "pdf.thumbnails",
		"pdf.output-intents", "pdf.page-labels",
	} {
		if _, ok := categories[id]; !ok {
			t.Errorf("missing category %q in %v", id, categoryIDs(result.Categories))
		}
	}
	for _, id := range []string{"pdf.javascript", "pdf.attachments", "pdf.annotations", "pdf.forms", "pdf.thumbnails"} {
		if !categories[id].Risk {
			t.Errorf("category %q risk = false, want true", id)
		}
	}
	for _, id := range []string{"pdf.output-intents", "pdf.page-labels"} {
		if !categories[id].Retained {
			t.Errorf("category %q retained = false, want true", id)
		}
	}
	if value := itemValue(categories["pdf.info"], "Title"); value != "INFO_TITLE_SENTINEL" {
		t.Errorf("info Title = %q", value)
	}
	if value := itemValue(categories["pdf.xmp"], "title"); value != "XMP_TITLE_SENTINEL" {
		t.Errorf("xmp title = %q", value)
	}
	if value := itemValue(categories["pdf.attachments"], "attachment"); value != "attach.txt" {
		t.Errorf("attachment item = %q", value)
	}
	if categories["pdf.forms"].Count != 1 || categories["pdf.thumbnails"].Count != 1 {
		t.Errorf("forms=%+v thumbnails=%+v", categories["pdf.forms"], categories["pdf.thumbnails"])
	}
}

func TestInspectCleanPDF(t *testing.T) {
	result := InspectBytes(buildSimplePDFFixture(t), "clean.pdf")
	if result.Error != nil {
		t.Fatalf("inspect error = %+v", result.Error)
	}
	if !result.Clean || len(result.Categories) != 0 {
		t.Fatalf("clean=%v categories=%v", result.Clean, categoryIDs(result.Categories))
	}
}

func TestInspectEncryptedPDFIsRefused(t *testing.T) {
	result := InspectBytes(buildEncryptedPDFFixture(t), "secret.pdf")
	if result.Error == nil || result.Error.Code != ErrorCodeEncrypted {
		t.Fatalf("error = %+v, want %s", result.Error, ErrorCodeEncrypted)
	}
	if !result.Supported || result.ScrubSupported {
		t.Fatalf("supported=%v scrubSupported=%v", result.Supported, result.ScrubSupported)
	}
	if result.Clean {
		t.Fatal("encrypted PDF must not be reported clean")
	}
	categories := categoryMap(result.Categories)
	if category, ok := categories["pdf.encryption"]; !ok || !category.Risk || !category.Retained {
		t.Fatalf("encryption category = %+v", category)
	}
}

func TestInspectDOCXRichFixtureReportsCategories(t *testing.T) {
	result := InspectBytes(buildRichDOCXFixture(t), "document.docx")
	if result.Error != nil {
		t.Fatalf("inspect error = %+v", result.Error)
	}
	if !result.Supported || !result.ScrubSupported || result.Format != "docx" || result.Clean {
		t.Fatalf("result = %+v", result)
	}
	categories := categoryMap(result.Categories)
	for _, id := range []string{"docx.core", "docx.extended", "docx.custom", "docx.comments", "docx.revisions", "docx.hidden"} {
		if _, ok := categories[id]; !ok {
			t.Errorf("missing category %q in %v", id, categoryIDs(result.Categories))
		}
	}
	if value := itemValue(categories["docx.core"], "title"); value != "DOCX_TITLE_SENTINEL" {
		t.Errorf("core title = %q", value)
	}
	if value := itemValue(categories["docx.extended"], "Company"); value != "Company Sentinel" {
		t.Errorf("extended company = %q", value)
	}
	if value := itemValue(categories["docx.custom"], "SecretProp"); value != "Custom Value Sentinel" {
		t.Errorf("custom prop = %q", value)
	}
	if categories["docx.comments"].Count != 1 || categories["docx.hidden"].Count != 1 {
		t.Errorf("comments=%+v hidden=%+v", categories["docx.comments"], categories["docx.hidden"])
	}
}

func TestInspectFilesPerFileErrorsAndOrder(t *testing.T) {
	dir := t.TempDir()
	validPNG := filepath.Join(dir, "valid.png")
	if err := os.WriteFile(validPNG, buildPNGMetadataFixture(t), 0o644); err != nil {
		t.Fatal(err)
	}
	malformedJPG := filepath.Join(dir, "broken.jpg")
	if err := os.WriteFile(malformedJPG, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	encryptedPDF := filepath.Join(dir, "secret.pdf")
	if err := os.WriteFile(encryptedPDF, buildEncryptedPDFFixture(t), 0o644); err != nil {
		t.Fatal(err)
	}
	malformedDOCX := filepath.Join(dir, "broken.docx")
	if err := os.WriteFile(malformedDOCX, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	unsupported := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(unsupported, []byte("text"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.png")

	paths := []string{missing, validPNG, unsupported, malformedJPG, encryptedPDF, malformedDOCX}
	results := InspectFiles(paths)
	if len(results) != len(paths) {
		t.Fatalf("results = %d, want %d", len(results), len(paths))
	}
	if results[1].Error != nil || !results[1].ScrubSupported {
		t.Fatalf("valid PNG result = %+v", results[1])
	}
	if results[1].Path != validPNG || results[1].Name != "valid.png" {
		t.Fatalf("valid PNG identity = %q %q", results[1].Path, results[1].Name)
	}
	wantCodes := map[int]string{
		0: ErrorCodeReadFailed,
		2: ErrorCodeUnsupportedFormat,
		3: ErrorCodeInvalidInput,
		4: ErrorCodeEncrypted,
		5: ErrorCodeInvalidInput,
	}
	for index, want := range wantCodes {
		if results[index].Error == nil || results[index].Error.Code != want {
			t.Errorf("results[%d].Error = %+v, want %s", index, results[index].Error, want)
		}
		if results[index].Clean {
			t.Errorf("results[%d] reported clean despite an error", index)
		}
	}
	if !results[0].Supported {
		t.Errorf("missing file format support = false, want true for a known extension")
	}
	if results[2].Supported {
		t.Errorf("unsupported format supported = true, want false")
	}
}

func TestInspectItemBounds(t *testing.T) {
	items := newItemList()
	for i := 0; i < MaxItemsPerCategory+10; i++ {
		items = addItem(items, "key", strings.Repeat("x", MaxItemValueLength+50))
	}
	if len(items) != MaxItemsPerCategory {
		t.Fatalf("items = %d, want cap %d", len(items), MaxItemsPerCategory)
	}
	for _, item := range items {
		if len([]rune(item.Value)) > MaxItemValueLength+3 {
			t.Fatalf("item value length = %d, want bounded", len([]rune(item.Value)))
		}
	}
	if got := truncateText("short", 10); got != "short" {
		t.Fatalf("truncate short = %q", got)
	}
	long := truncateText(strings.Repeat("é", 10), 4)
	if !strings.HasSuffix(long, "...") || len([]rune(long)) != 7 {
		t.Fatalf("truncate unicode = %q", long)
	}
}
