package search

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-pdfgen/pdfgen"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "index", "search_index.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open(%q): %v", path, err)
	}
	t.Cleanup(func() {
		_ = store.Close()
	})
	return store
}

func writeFixture(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %q: %v", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %q: %v", path, err)
	}
	return path
}

func writeTextFixture(t *testing.T, dir, name, content string) string {
	t.Helper()
	return writeFixture(t, dir, name, []byte(content))
}

func makePDFBytes(t *testing.T, pages ...string) []byte {
	t.Helper()
	gen, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithPageFormat(pdfgen.PageA4),
		pdfgen.WithDeterministicOutput(true),
	)
	if err != nil {
		t.Fatalf("pdfgen.New: %v", err)
	}
	if err := gen.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("SetFont: %v", err)
	}
	for _, text := range pages {
		if err := gen.AddPage(); err != nil {
			t.Fatalf("AddPage: %v", err)
		}
		if text != "" {
			gen.Text(50, 100, text)
		}
	}
	data, err := gen.Bytes()
	if err != nil {
		t.Fatalf("pdfgen Bytes: %v", err)
	}
	return data
}

func makeEncryptedPDFBytes(t *testing.T) []byte {
	t.Helper()
	gen, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithPageFormat(pdfgen.PageA4),
		pdfgen.WithDeterministicOutput(true),
		pdfgen.WithEncryption(pdfgen.EncryptionOptions{
			UserPassword:  "reader",
			OwnerPassword: "owner",
			Algorithm:     pdfgen.EncryptionAES128,
		}),
	)
	if err != nil {
		t.Fatalf("pdfgen.New encrypted: %v", err)
	}
	if err := gen.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("SetFont: %v", err)
	}
	if err := gen.AddPage(); err != nil {
		t.Fatalf("AddPage: %v", err)
	}
	gen.Text(50, 100, "Secret text")
	data, err := gen.Bytes()
	if err != nil {
		t.Fatalf("pdfgen Bytes: %v", err)
	}
	return data
}

func makeDOCXBytes(t *testing.T, paragraphs ...string) []byte {
	t.Helper()
	doc, err := docx.New(docx.WithDeterministicOutput(true))
	if err != nil {
		t.Fatalf("docx.New: %v", err)
	}
	for _, text := range paragraphs {
		doc.AddParagraph("", docx.TextRun(text))
	}
	path := filepath.Join(t.TempDir(), "fixture.docx")
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("docx SaveFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read docx: %v", err)
	}
	return data
}

func makeEPUBBytes(t *testing.T, chapters ...string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	writeEntry := func(name, content string) {
		t.Helper()
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("zip create %q: %v", name, err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %q: %v", name, err)
		}
	}
	writeEntry("mimetype", "application/epub+zip")
	writeEntry("META-INF/container.xml", `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`)
	var manifest strings.Builder
	var spine strings.Builder
	for index := range chapters {
		id := "ch" + string(rune('1'+index))
		href := id + ".xhtml"
		manifest.WriteString(`<item id="` + id + `" href="` + href + `" media-type="application/xhtml+xml"/>`)
		spine.WriteString(`<itemref idref="` + id + `"/>`)
	}
	writeEntry("OEBPS/content.opf", `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Fixture Book</dc:title></metadata>
  <manifest>`+manifest.String()+`</manifest>
  <spine>`+spine.String()+`</spine>
</package>`)
	for index, chapter := range chapters {
		id := "ch" + string(rune('1'+index))
		writeEntry("OEBPS/"+id+".xhtml", `<?xml version="1.0" encoding="utf-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Chapter</title><style>body{color:red}</style></head>
<body><p>`+chapter+`</p><script>alert('ignored')</script></body></html>`)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buffer.Bytes()
}

func runIndexer(t *testing.T, store *Store, extractor FileExtractor, forceFull bool) IndexResult {
	t.Helper()
	idx := &Indexer{Store: store, Extractor: extractor}
	result, err := idx.Run(context.Background(), forceFull, nil)
	if err != nil {
		t.Fatalf("Indexer.Run: %v", err)
	}
	return result
}

func testRecord(rootID int64, dir, name, kind, text string, size int64) FileRecord {
	path := filepath.Join(dir, name)
	ext := extensionOf(name)
	now := time.Now().UnixNano()
	return FileRecord{
		RootID:    rootID,
		Path:      path,
		PathKey:   fsx.HostPathKey(path),
		Name:      name,
		Ext:       ext,
		Kind:      kind,
		SizeBytes: size,
		MTimeNS:   now,
		TextBytes: int64(len(text)),
		State:     "indexed",
		IndexedAt: time.Now().UnixMilli(),
		Text:      text,
	}
}

func modelsSearchRequest(query string) models.SearchRequest {
	return models.SearchRequest{Query: query}
}
