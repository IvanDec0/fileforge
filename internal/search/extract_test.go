package search

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func TestExtractorPlainTextAndCaps(t *testing.T) {
	dir := t.TempDir()
	extractor := NewExtractor()

	t.Run("utf8 text keeps diacritics and line breaks", func(t *testing.T) {
		path := writeTextFixture(t, dir, "notes.txt", "Café résumé\r\nsecond line")
		result := extractor.Extract(context.Background(), path, "txt")
		if result.State != models.SearchFileStateIndexed || result.Kind != models.SearchKindText {
			t.Fatalf("result = %+v", result)
		}
		if result.Text != "Café résumé\nsecond line" {
			t.Fatalf("text = %q", result.Text)
		}
		if result.Truncated {
			t.Fatal("unexpected truncation")
		}
	})

	t.Run("markdown and other text extensions map to text kind", func(t *testing.T) {
		for _, ext := range []string{"md", "markdown", "log", "csv", "tsv", "tex"} {
			kind, ok := KindForExtension(ext)
			if !ok || kind != models.SearchKindText {
				t.Fatalf("%s kind = %q ok=%v", ext, kind, ok)
			}
		}
	})

	t.Run("NUL bytes are binary and skipped", func(t *testing.T) {
		path := writeFixture(t, dir, "binary.txt", []byte("hello\x00world"))
		result := extractor.Extract(context.Background(), path, "txt")
		if result.State != models.SearchFileStateSkipped || result.ErrorCode != FileErrorBinary {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("invalid UTF-8 is skipped", func(t *testing.T) {
		path := writeFixture(t, dir, "latin.txt", []byte{0xff, 0xfe, 0x41})
		result := extractor.Extract(context.Background(), path, "txt")
		if result.State != models.SearchFileStateSkipped || result.ErrorCode != FileErrorEncoding {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("unknown extension is skipped as unsupported", func(t *testing.T) {
		path := writeTextFixture(t, dir, "photo.png", "not really an image")
		result := extractor.Extract(context.Background(), path, "png")
		if result.State != models.SearchFileStateSkipped || result.ErrorCode != FileErrorUnsupported {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("missing file is a typed error", func(t *testing.T) {
		result := extractor.Extract(context.Background(), filepath.Join(dir, "missing.txt"), "txt")
		if result.State != models.SearchFileStateError || result.ErrorCode != FileErrorReadFailed {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("file cap skips instead of reading", func(t *testing.T) {
		path := writeTextFixture(t, dir, "large.txt", strings.Repeat("a", 100))
		limited := &Extractor{MaxFileBytes: 10, MaxTextBytes: 1000}
		result := limited.Extract(context.Background(), path, "txt")
		if result.State != models.SearchFileStateSkipped || result.ErrorCode != FileErrorInputTooLarge {
			t.Fatalf("result = %+v", result)
		}
	})

	t.Run("text cap truncates and flags", func(t *testing.T) {
		path := writeTextFixture(t, dir, "long.txt", "abcdefghijklmnop")
		limited := &Extractor{MaxFileBytes: 1000, MaxTextBytes: 10}
		result := limited.Extract(context.Background(), path, "txt")
		if result.State != models.SearchFileStateIndexed || !result.Truncated {
			t.Fatalf("result = %+v", result)
		}
		if result.Text != "abcdefghij" {
			t.Fatalf("text = %q", result.Text)
		}
	})

	t.Run("empty text file is indexed with empty content", func(t *testing.T) {
		path := writeTextFixture(t, dir, "empty.txt", "")
		result := extractor.Extract(context.Background(), path, "txt")
		if result.State != models.SearchFileStateIndexed || result.Text != "" {
			t.Fatalf("result = %+v", result)
		}
	})
}

func TestExtractorHTML(t *testing.T) {
	dir := t.TempDir()
	path := writeTextFixture(t, dir, "page.html", `<!doctype html>
<html><head><title>Page title</title>
<style>.hidden { display:none }</style>
<script>const secret = "scriptword";</script>
</head><body>
<h1>Hello &amp; welcome</h1>
<p>First paragraph with <strong>bold</strong> text.</p>
<div>Second block</div>
<noscript>noscriptword</noscript>
</body></html>`)
	result := NewExtractor().Extract(context.Background(), path, "html")
	if result.State != models.SearchFileStateIndexed || result.Kind != models.SearchKindHTML {
		t.Fatalf("result = %+v", result)
	}
	for _, want := range []string{"Page title", "Hello & welcome", "First paragraph", "bold", "Second block"} {
		if !strings.Contains(result.Text, want) {
			t.Fatalf("text %q missing %q", result.Text, want)
		}
	}
	for _, unwanted := range []string{"scriptword", "display:none", "noscriptword"} {
		if strings.Contains(result.Text, unwanted) {
			t.Fatalf("text %q contains %q", result.Text, unwanted)
		}
	}
}

func TestExtractorEPUB(t *testing.T) {
	dir := t.TempDir()
	valid := writeFixture(t, dir, "book.epub", makeEPUBBytes(t,
		"First chapter needle text",
		"Second chapter needle text",
		"Third chapter needle text",
		"Fourth chapter needle text",
		"Fifth chapter needle text",
		"Sixth chapter needle text",
	))
	result := NewExtractor().Extract(context.Background(), valid, "epub")
	if result.State != models.SearchFileStateIndexed || result.Kind != models.SearchKindEPUB {
		t.Fatalf("result = %+v", result)
	}
	for _, want := range []string{"Fixture Book", "First chapter needle text", "Second chapter needle text", "Sixth chapter needle text"} {
		if !strings.Contains(result.Text, want) {
			t.Fatalf("text %q missing %q", result.Text, want)
		}
	}
	if strings.Contains(result.Text, "alert(") {
		t.Fatalf("script text leaked: %q", result.Text)
	}

	corrupt := writeTextFixture(t, dir, "broken.epub", "not a zip")
	broken := NewExtractor().Extract(context.Background(), corrupt, "epub")
	if broken.State != models.SearchFileStateError || broken.ErrorCode != FileErrorEPUBInvalid {
		t.Fatalf("broken result = %+v", broken)
	}

	emptySpine := writeFixture(t, dir, "empty.epub", makeEPUBBytes(t))
	empty := NewExtractor().Extract(context.Background(), emptySpine, "epub")
	if empty.State != models.SearchFileStateError || empty.ErrorCode != FileErrorEPUBInvalid {
		t.Fatalf("empty result = %+v", empty)
	}
}

func TestExtractorDOCXAndPDF(t *testing.T) {
	dir := t.TempDir()
	docxPath := writeFixture(t, dir, "doc.docx", makeDOCXBytes(t, "Quarterly report", "Revenue needle grows"))
	docxResult := NewExtractor().Extract(context.Background(), docxPath, "docx")
	if docxResult.State != models.SearchFileStateIndexed || !strings.Contains(docxResult.Text, "Revenue needle grows") {
		t.Fatalf("docx result = %+v", docxResult)
	}

	corruptDocx := writeTextFixture(t, dir, "corrupt.docx", "not a zip")
	corruptResult := NewExtractor().Extract(context.Background(), corruptDocx, "docx")
	if corruptResult.State != models.SearchFileStateError || corruptResult.ErrorCode != FileErrorDOCXInvalid {
		t.Fatalf("corrupt docx result = %+v", corruptResult)
	}

	pdfPath := writeFixture(t, dir, "report.pdf", makePDFBytes(t, "First page needle", "Second page needle"))
	pdfResult := NewExtractor().Extract(context.Background(), pdfPath, "pdf")
	if pdfResult.State != models.SearchFileStateIndexed || pdfResult.Kind != models.SearchKindPDF {
		t.Fatalf("pdf result = %+v", pdfResult)
	}
	if !strings.Contains(pdfResult.Text, "First page needle") || !strings.Contains(pdfResult.Text, "Second page needle") {
		t.Fatalf("pdf text = %q", pdfResult.Text)
	}

	capped := &Extractor{MaxFileBytes: DefaultMaxFileBytes, MaxTextBytes: DefaultMaxTextBytes, MaxPDFPages: 1}
	cappedResult := capped.Extract(context.Background(), pdfPath, "pdf")
	if !cappedResult.Truncated {
		t.Fatalf("page cap did not flag truncation: %+v", cappedResult)
	}
	if strings.Contains(cappedResult.Text, "Second page") {
		t.Fatalf("page cap leaked second page: %q", cappedResult.Text)
	}

	scanned := writeFixture(t, dir, "scan.pdf", makePDFBytes(t, ""))
	scannedResult := NewExtractor().Extract(context.Background(), scanned, "pdf")
	if scannedResult.State != models.SearchFileStateSkipped || scannedResult.ErrorCode != FileErrorPDFNoText {
		t.Fatalf("scanned result = %+v", scannedResult)
	}

	encrypted := writeFixture(t, dir, "locked.pdf", makeEncryptedPDFBytes(t))
	encryptedResult := NewExtractor().Extract(context.Background(), encrypted, "pdf")
	if encryptedResult.State != models.SearchFileStateError || encryptedResult.ErrorCode != FileErrorPDFEncrypted {
		t.Fatalf("encrypted result = %+v", encryptedResult)
	}

	corruptPDF := writeTextFixture(t, dir, "broken.pdf", "%PDF-1.7 broken")
	corruptResult = NewExtractor().Extract(context.Background(), corruptPDF, "pdf")
	if corruptResult.State != models.SearchFileStateError || corruptResult.ErrorCode != FileErrorPDFInvalid {
		t.Fatalf("corrupt pdf result = %+v", corruptResult)
	}
}

func TestExtractorSubtitles(t *testing.T) {
	dir := t.TempDir()
	extractor := NewExtractor()

	fixtures := []struct {
		name string
		ext  string
		body string
		want string
	}{
		{
			name: "captions.srt",
			ext:  "srt",
			body: "1\n00:00:01,000 --> 00:00:03,000\nHello subtitle needle\n",
			want: "Hello subtitle needle",
		},
		{
			name: "captions.vtt",
			ext:  "vtt",
			body: "WEBVTT\n\n00:00:01.000 --> 00:00:03.000\nWebVTT needle text\n",
			want: "WebVTT needle text",
		},
		{
			name: "captions.ass",
			ext:  "ass",
			body: "[Script Info]\nScriptType: v4.00+\n\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,2,2,2,10,10,10,1\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:03.00,Default,,0,0,0,,ASS needle text\n",
			want: "ASS needle text",
		},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.ext, func(t *testing.T) {
			path := writeTextFixture(t, dir, fixture.name, fixture.body)
			result := extractor.Extract(context.Background(), path, fixture.ext)
			if result.State != models.SearchFileStateIndexed || result.Kind != models.SearchKindSubtitle {
				t.Fatalf("result = %+v", result)
			}
			if !strings.Contains(result.Text, fixture.want) {
				t.Fatalf("text = %q, want %q", result.Text, fixture.want)
			}
		})
	}

	invalidPath := writeTextFixture(t, dir, "broken.srt", "this is not a subtitle")
	invalid := extractor.Extract(context.Background(), invalidPath, "srt")
	if invalid.State != models.SearchFileStateError && invalid.State != models.SearchFileStateIndexed {
		t.Fatalf("unexpected invalid subtitle result: %+v", invalid)
	}
}

func TestExtractorCancelledContext(t *testing.T) {
	dir := t.TempDir()
	path := writeTextFixture(t, dir, "notes.txt", strings.Repeat("text ", 1000))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := NewExtractor().Extract(ctx, path, "txt")
	if result.State != models.SearchFileStateError || result.ErrorCode != CodeCancelled {
		t.Fatalf("result = %+v", result)
	}
}
