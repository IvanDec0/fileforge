package metadata

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	docx "github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-vips/vips"
)

func removedIDs(summary ScrubSummary) []string {
	ids := make([]string, 0, len(summary.Removed))
	for _, entry := range summary.Removed {
		ids = append(ids, entry.ID)
	}
	return ids
}

func assertNoSentinels(t *testing.T, label string, data []byte, sentinels []string) {
	t.Helper()
	for _, sentinel := range sentinels {
		if bytes.Contains(data, []byte(sentinel)) {
			t.Errorf("%s still contains sentinel %q", label, sentinel)
		}
	}
}

func zipPartText(t *testing.T, data []byte) string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open output DOCX zip: %v", err)
	}
	var builder strings.Builder
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open zip part %s: %v", file.Name, err)
		}
		payload, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			t.Fatalf("read zip part %s: %v", file.Name, readErr)
		}
		builder.Write(payload)
		builder.WriteByte('\n')
	}
	return builder.String()
}

func TestScrubImageDefaultRemovesIdentifyingMetadata(t *testing.T) {
	tests := []struct {
		name    string
		ext     string
		build   func(*testing.T) []byte
		removed []string
	}{
		{
			name:    "jpeg",
			ext:     "jpg",
			build:   buildJPEGMetadataFixture,
			removed: []string{"image.comments", "image.exif", "image.gps", "image.iptc", "image.xmp"},
		},
		{
			name:    "png",
			ext:     "png",
			build:   buildPNGMetadataFixture,
			removed: []string{"image.exif", "image.gps", "image.text", "image.xmp"},
		},
		{
			name:    "webp",
			ext:     "webp",
			build:   buildWebPMetadataFixture,
			removed: []string{"image.exif", "image.gps", "image.xmp"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := tc.build(t)
			original := append([]byte(nil), input...)

			result, scrubErr := ScrubBytes(input, "photo."+tc.ext, ScrubOptions{})
			if scrubErr != nil {
				t.Fatalf("scrub: %+v", scrubErr)
			}
			if !bytes.Equal(input, original) {
				t.Fatal("scrub mutated the input slice")
			}
			if len(result.Output) == 0 {
				t.Fatal("scrub returned no output")
			}
			if _, decodeErr := vips.Decode(result.Output, vips.Options{}); decodeErr != nil {
				t.Fatalf("output no longer decodes: %v", decodeErr)
			}

			report, err := vips.ProbeMetadata(result.Output)
			if err != nil {
				t.Fatalf("probe output: %v", err)
			}
			if report.XMP.Present {
				t.Error("XMP remains")
			}
			if report.IPTC.Present {
				t.Error("IPTC remains")
			}
			if report.GPS.Present {
				t.Error("GPS remains")
			}
			if hasEXIFDescriptive(report.EXIF) || report.Thumbnail {
				t.Errorf("EXIF descriptive data remains: %+v", report.EXIF)
			}
			if len(report.Comments) != 0 || len(report.Text) != 0 {
				t.Errorf("comments/text remain: %v %v", report.Comments, report.Text)
			}
			if report.Orientation != 6 {
				t.Errorf("orientation = %d, want preserved 6", report.Orientation)
			}
			if !report.ICC.Present {
				t.Error("ICC profile should be preserved by default")
			}
			assertNoSentinels(t, "output image", result.Output, testImageSentinels)

			for _, id := range tc.removed {
				found := false
				for _, removed := range result.Summary.Removed {
					if removed.ID == id && removed.Count > 0 {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("removed categories = %v, want %s", removedIDs(result.Summary), id)
				}
			}
			if after := categoryMap(result.Summary.After); hasCategory(result.Summary.After, "image.gps") {
				t.Errorf("after categories still have GPS: %v", after)
			}

			second, secondErr := ScrubBytes(input, "photo."+tc.ext, ScrubOptions{})
			if secondErr != nil {
				t.Fatalf("second scrub: %+v", secondErr)
			}
			if !bytes.Equal(result.Output, second.Output) {
				t.Fatal("scrub output is not deterministic")
			}
		})
	}
}

func TestScrubImageStripICCAndDropOrientationReachesClean(t *testing.T) {
	input := buildJPEGMetadataFixture(t)
	result, scrubErr := ScrubBytes(input, "photo.jpg", ScrubOptions{StripICC: true, DropOrientation: true})
	if scrubErr != nil {
		t.Fatalf("scrub: %+v", scrubErr)
	}
	report, err := vips.ProbeMetadata(result.Output)
	if err != nil {
		t.Fatalf("probe output: %v", err)
	}
	if report.ICC.Present {
		t.Error("ICC profile remains with stripICC=true")
	}
	if imageOrientation(report) != 0 {
		t.Errorf("orientation = %d, want dropped", imageOrientation(report))
	}
	if bytes.Contains(result.Output, []byte("ICC Sentinel")) {
		t.Error("stripped ICC description remains in output bytes")
	}
	if !result.Summary.Clean {
		t.Errorf("summary clean = false, after = %v", result.Summary.After)
	}
	if after := InspectBytes(result.Output, "photo.jpg"); !after.Clean {
		t.Errorf("re-inspection clean = false: %v", categoryIDs(after.Categories))
	}
	foundICC := false
	for _, removed := range result.Summary.Removed {
		if removed.ID == "image.icc" {
			foundICC = true
		}
	}
	if !foundICC {
		t.Errorf("removed categories = %v, want image.icc", removedIDs(result.Summary))
	}
}

func TestScrubImageSelectiveKeepOptions(t *testing.T) {
	t.Run("keep XMP and IPTC", func(t *testing.T) {
		input := buildJPEGMetadataFixture(t)
		result, scrubErr := ScrubBytes(input, "photo.jpg", ScrubOptions{KeepXMP: true, KeepIPTC: true})
		if scrubErr != nil {
			t.Fatalf("scrub: %+v", scrubErr)
		}
		report, err := vips.ProbeMetadata(result.Output)
		if err != nil {
			t.Fatalf("probe output: %v", err)
		}
		if !report.XMP.Present || !report.IPTC.Present {
			t.Errorf("XMP=%v IPTC=%v, want kept", report.XMP.Present, report.IPTC.Present)
		}
		if report.GPS.Present || hasEXIFDescriptive(report.EXIF) {
			t.Errorf("EXIF/GPS should still be removed: %+v", report.EXIF)
		}
		if len(report.Comments) != 0 {
			t.Errorf("comments remain: %v", report.Comments)
		}
	})

	t.Run("keep PNG text chunk", func(t *testing.T) {
		input := buildPNGMetadataFixture(t)
		result, scrubErr := ScrubBytes(input, "photo.png", ScrubOptions{KeepComments: true})
		if scrubErr != nil {
			t.Fatalf("scrub: %+v", scrubErr)
		}
		report, err := vips.ProbeMetadata(result.Output)
		if err != nil {
			t.Fatalf("probe output: %v", err)
		}
		if len(report.Text) == 0 {
			t.Error("PNG text chunks should be kept")
		}
		if report.XMP.Present || report.GPS.Present {
			t.Errorf("XMP=%v GPS=%v, want removed", report.XMP.Present, report.GPS.Present)
		}
	})

	t.Run("keep EXIF keeps GPS but drops orientation", func(t *testing.T) {
		input := buildJPEGMetadataFixture(t)
		result, scrubErr := ScrubBytes(input, "photo.jpg", ScrubOptions{
			KeepEXIF:        true,
			DropOrientation: true,
			KeepComments:    true,
		})
		if scrubErr != nil {
			t.Fatalf("scrub: %+v", scrubErr)
		}
		report, err := vips.ProbeMetadata(result.Output)
		if err != nil {
			t.Fatalf("probe output: %v", err)
		}
		if !report.GPS.Present || report.EXIF.Make == "" {
			t.Errorf("EXIF/GPS should be kept: %+v", report.EXIF)
		}
		if imageOrientation(report) != 0 {
			t.Errorf("orientation = %d, want dropped", imageOrientation(report))
		}
		if len(report.Comments) == 0 {
			t.Error("JPEG comment should be kept")
		}
		if report.XMP.Present {
			t.Error("XMP should still be removed")
		}
	})
}

func TestScrubPDFDefaultRemovesEverythingButRetainedCategories(t *testing.T) {
	input := buildRichPDFFixture(t)
	original := append([]byte(nil), input...)

	result, scrubErr := ScrubBytes(input, "document.pdf", ScrubOptions{})
	if scrubErr != nil {
		t.Fatalf("scrub: %+v", scrubErr)
	}
	if !bytes.Equal(input, original) {
		t.Fatal("scrub mutated the input slice")
	}
	if !result.Summary.Clean {
		t.Errorf("summary clean = false, after = %v", categoryIDs(result.Summary.After))
	}
	after := InspectBytes(result.Output, "document.pdf")
	if after.Error != nil {
		t.Fatalf("output inspection error = %+v", after.Error)
	}
	if !after.Clean {
		t.Errorf("output clean = false: %v", categoryIDs(after.Categories))
	}
	categories := categoryMap(after.Categories)
	for _, id := range []string{
		"pdf.info", "pdf.xmp", "pdf.annotations", "pdf.attachments",
		"pdf.javascript", "pdf.forms", "pdf.thumbnails",
	} {
		if _, ok := categories[id]; ok {
			t.Errorf("category %q survived default scrub", id)
		}
	}
	if _, ok := categories["pdf.output-intents"]; !ok {
		t.Error("pdf.output-intents should be retained")
	}
	if _, ok := categories["pdf.page-labels"]; !ok {
		t.Error("pdf.page-labels should be retained")
	}

	assertNoSentinels(t, "output PDF", result.Output, []string{
		"INFO_TITLE_SENTINEL",
		"INFO_AUTHOR_SENTINEL",
		"INFO_CREATOR_SENTINEL",
		"XMP_TITLE_SENTINEL",
		"JS_ACTION_SENTINEL",
		"AA_SENTINEL",
		"FORM_FIELD_SENTINEL",
		"FORM_VALUE_SENTINEL",
		"ANNOT_SENTINEL",
		"ATTACHMENT_SENTINEL",
		"Reviewer Sentinel",
	})

	removed := categoryMapRemoved(result.Summary.Removed)
	for _, id := range []string{
		"pdf.info", "pdf.xmp", "pdf.annotations", "pdf.attachments",
		"pdf.javascript", "pdf.forms", "pdf.thumbnails",
	} {
		if removed[id] == 0 {
			t.Errorf("removed = %v, want %s removed", removedIDs(result.Summary), id)
		}
	}
	if removed["pdf.output-intents"] != 0 || removed["pdf.page-labels"] != 0 {
		t.Errorf("retained categories must not be reported removed: %v", removedIDs(result.Summary))
	}

	second, secondErr := ScrubBytes(input, "document.pdf", ScrubOptions{})
	if secondErr != nil {
		t.Fatalf("second scrub: %+v", secondErr)
	}
	if !bytes.Equal(result.Output, second.Output) {
		t.Fatal("PDF scrub output is not deterministic")
	}
}

func categoryMapRemoved(removed []RemovedCategory) map[string]int {
	result := make(map[string]int, len(removed))
	for _, entry := range removed {
		result[entry.ID] = entry.Count
	}
	return result
}

func TestScrubPDFSelectiveKeepOptions(t *testing.T) {
	input := buildRichPDFFixture(t)
	result, scrubErr := ScrubBytes(input, "document.pdf", ScrubOptions{KeepAnnotations: true, KeepAttachments: true})
	if scrubErr != nil {
		t.Fatalf("scrub: %+v", scrubErr)
	}
	after := InspectBytes(result.Output, "document.pdf")
	if after.Error != nil {
		t.Fatalf("output inspection error = %+v", after.Error)
	}
	if after.Clean {
		t.Error("clean = true while annotations and attachments are kept")
	}
	categories := categoryMap(after.Categories)
	if categories["pdf.annotations"].Count != 1 {
		t.Errorf("annotations = %+v, want the non-widget annotation kept", categories["pdf.annotations"])
	}
	if categories["pdf.attachments"].Count != 1 {
		t.Errorf("attachments = %+v, want attachment kept", categories["pdf.attachments"])
	}
	for _, id := range []string{"pdf.info", "pdf.xmp", "pdf.javascript", "pdf.forms", "pdf.thumbnails"} {
		if _, ok := categories[id]; ok {
			t.Errorf("category %q survived with keep options", id)
		}
	}
	assertNoSentinels(t, "output PDF", result.Output, []string{
		"INFO_TITLE_SENTINEL",
		"XMP_TITLE_SENTINEL",
		"JS_ACTION_SENTINEL",
		"AA_SENTINEL",
		"FORM_FIELD_SENTINEL",
		"FORM_VALUE_SENTINEL",
	})
	if !bytes.Contains(result.Output, []byte("ANNOT_SENTINEL")) && !bytes.Contains(result.Output, []byte("attach.txt")) {
		t.Log("kept annotation/attachment may be stored in compressed streams; counts above prove retention")
	}
}

func TestScrubPDFCleanInput(t *testing.T) {
	input := buildSimplePDFFixture(t)
	result, scrubErr := ScrubBytes(input, "clean.pdf", ScrubOptions{})
	if scrubErr != nil {
		t.Fatalf("scrub: %+v", scrubErr)
	}
	if !result.Summary.Clean || len(result.Summary.Removed) != 0 {
		t.Fatalf("summary = %+v, want clean with nothing removed", result.Summary)
	}
	after := InspectBytes(result.Output, "clean.pdf")
	if after.Error != nil || !after.Clean {
		t.Fatalf("after = %+v", after)
	}
}

func TestScrubDOCXDefaultRemovesEveryCategory(t *testing.T) {
	input := buildRichDOCXFixture(t)
	original := append([]byte(nil), input...)

	result, scrubErr := ScrubBytes(input, "document.docx", ScrubOptions{})
	if scrubErr != nil {
		t.Fatalf("scrub: %+v", scrubErr)
	}
	if !bytes.Equal(input, original) {
		t.Fatal("scrub mutated the input slice")
	}
	if !result.Summary.Clean {
		t.Errorf("summary clean = false, after = %v", categoryIDs(result.Summary.After))
	}
	doc, err := docx.Open(result.Output)
	if err != nil {
		t.Fatalf("open scrubbed DOCX: %v", err)
	}
	defer func() { _ = doc.Close() }()
	post := doc.Inspect()
	if !post.Clean() {
		t.Errorf("scrubbed DOCX inspection is not clean: %+v", post)
	}
	text := doc.Text()
	if !strings.Contains(text, "Visible body sentinel") || !strings.Contains(text, "INSERTED_VISIBLE_SENTINEL") {
		t.Errorf("visible text was lost: %q", text)
	}

	parts := zipPartText(t, result.Output)
	for _, sentinel := range []string{
		"DOCX_TITLE_SENTINEL",
		"DOCX_SUBJECT_SENTINEL",
		"DOCX_CREATOR_SENTINEL",
		"DOCX_MODIFIER_SENTINEL",
		"DOCX_DESCRIPTION_SENTINEL",
		"DOCX_CATEGORY_SENTINEL",
		"Fixture Producer Sentinel",
		"Company Sentinel",
		"Manager Sentinel",
		"Custom Value Sentinel",
		"SecretProp",
		"SecretNumber",
		"COMMENT_SENTINEL",
		"Comment Author Sentinel",
		"HIDDEN_VANISH_SENTINEL",
		"DELETED_SENTINEL",
		"DELETE_AUTHOR_SENTINEL",
		"INSERT_AUTHOR_SENTINEL",
	} {
		if strings.Contains(parts, sentinel) {
			t.Errorf("scrubbed DOCX still contains sentinel %q", sentinel)
		}
	}
	if strings.Contains(parts, "HIDDEN_VANISH_SENTINEL") || strings.Contains(parts, "DELETED_SENTINEL") {
		t.Error("hidden or deleted content remains in package parts")
	}

	removed := categoryMapRemoved(result.Summary.Removed)
	for _, id := range []string{
		"docx.core", "docx.extended", "docx.custom", "docx.comments", "docx.revisions", "docx.hidden",
	} {
		if removed[id] == 0 {
			t.Errorf("removed = %v, want %s removed", removedIDs(result.Summary), id)
		}
	}

	second, secondErr := ScrubBytes(input, "document.docx", ScrubOptions{})
	if secondErr != nil {
		t.Fatalf("second scrub: %+v", secondErr)
	}
	if !bytes.Equal(result.Output, second.Output) {
		t.Fatal("DOCX scrub output is not deterministic")
	}
}

func TestScrubDOCXSelectiveKeepOptions(t *testing.T) {
	tests := []struct {
		name  string
		opts  ScrubOptions
		check func(*testing.T, docx.DocumentInspection)
	}{
		{
			name: "core properties",
			opts: ScrubOptions{KeepCoreProperties: true},
			check: func(t *testing.T, post docx.DocumentInspection) {
				if post.CoreProperties.Title != "DOCX_TITLE_SENTINEL" {
					t.Errorf("core title = %q", post.CoreProperties.Title)
				}
			},
		},
		{
			name: "extended properties",
			opts: ScrubOptions{KeepExtendedProperties: true},
			check: func(t *testing.T, post docx.DocumentInspection) {
				if len(post.ExtendedProperties.Present) == 0 {
					t.Error("extended properties were not kept")
				}
			},
		},
		{
			name: "custom properties",
			opts: ScrubOptions{KeepCustomProperties: true},
			check: func(t *testing.T, post docx.DocumentInspection) {
				if post.CustomProperties.Count == 0 {
					t.Error("custom properties were not kept")
				}
			},
		},
		{
			name: "comments",
			opts: ScrubOptions{KeepComments: true},
			check: func(t *testing.T, post docx.DocumentInspection) {
				if post.Comments.Count == 0 {
					t.Error("comments were not kept")
				}
			},
		},
		{
			name: "revisions",
			opts: ScrubOptions{KeepRevisions: true},
			check: func(t *testing.T, post docx.DocumentInspection) {
				if post.Revisions.Count == 0 || !post.Revisions.TrackChanges {
					t.Errorf("revisions were not kept: %+v", post.Revisions)
				}
			},
		},
		{
			name: "hidden text",
			opts: ScrubOptions{KeepHiddenText: true},
			check: func(t *testing.T, post docx.DocumentInspection) {
				if post.HiddenText.Runs == 0 {
					t.Error("hidden text was not kept")
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := buildRichDOCXFixture(t)
			result, scrubErr := ScrubBytes(input, "document.docx", tc.opts)
			if scrubErr != nil {
				t.Fatalf("scrub: %+v", scrubErr)
			}
			doc, err := docx.Open(result.Output)
			if err != nil {
				t.Fatalf("open scrubbed DOCX: %v", err)
			}
			defer func() { _ = doc.Close() }()
			post := doc.Inspect()
			tc.check(t, post)

			if !tc.opts.KeepCoreProperties && (len(post.CoreProperties.Present) > 0 || len(post.CoreProperties.Unmodeled) > 0) {
				t.Error("core properties should have been removed")
			}
			if !tc.opts.KeepExtendedProperties && len(post.ExtendedProperties.Present) > 0 {
				t.Error("extended properties should have been removed")
			}
			if !tc.opts.KeepCustomProperties && post.CustomProperties.Count > 0 {
				t.Error("custom properties should have been removed")
			}
			if !tc.opts.KeepComments && post.Comments.Count > 0 {
				t.Error("comments should have been removed")
			}
			if !tc.opts.KeepRevisions && (post.Revisions.Count > 0 || post.Revisions.TrackChanges) {
				t.Error("revisions should have been removed")
			}
			if !tc.opts.KeepHiddenText && post.HiddenText.Runs > 0 {
				t.Error("hidden text should have been removed")
			}
			if result.Summary.Clean {
				t.Error("summary clean = true despite a kept category")
			}
		})
	}
}

func TestScrubTypedErrors(t *testing.T) {
	tests := []struct {
		name string
		hint string
		data []byte
		want string
	}{
		{name: "unsupported extension", hint: "notes.txt", data: []byte("hello"), want: ErrorCodeUnsupportedFormat},
		{name: "tiff scrub unsupported", hint: "scan.tiff", data: buildTIFFInspectorFixture(t), want: ErrorCodeScrubUnsupported},
		{name: "gif scrub unsupported", hint: "anim.gif", data: buildGIFInspectorFixture(t), want: ErrorCodeScrubUnsupported},
		{name: "malformed image", hint: "broken.jpg", data: []byte("not an image"), want: ErrorCodeInvalidInput},
		{name: "empty image", hint: "empty.png", data: nil, want: ErrorCodeInvalidInput},
		{name: "malformed pdf", hint: "broken.pdf", data: []byte("not a pdf"), want: ErrorCodeInvalidInput},
		{name: "encrypted pdf", hint: "secret.pdf", data: buildEncryptedPDFFixture(t), want: ErrorCodeEncrypted},
		{name: "malformed docx", hint: "broken.docx", data: []byte("not a zip"), want: ErrorCodeInvalidInput},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, scrubErr := ScrubBytes(tc.data, tc.hint, ScrubOptions{})
			if scrubErr == nil {
				t.Fatalf("scrub succeeded, want %s", tc.want)
			}
			if result != nil {
				t.Fatal("scrub returned output bytes on failure")
			}
			if scrubErr.Code != tc.want {
				t.Fatalf("error code = %q, want %q (message: %s)", scrubErr.Code, tc.want, scrubErr.Message)
			}
		})
	}
}
