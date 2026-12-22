package testutil

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

// NewPDFDocument creates a pdfgen document for tests, failing the test on
// invalid options.
func NewPDFDocument(t *testing.T, opts ...pdfgen.Option) *pdfgen.Document {
	t.Helper()
	document, err := pdfgen.New(opts...)
	if err != nil {
		t.Fatalf("create test PDF document: %v", err)
	}
	return document
}

// WriteBlankPDF creates a PDF with the requested number of blank A4 pages.
func WriteBlankPDF(t *testing.T, path string, pages int) {
	t.Helper()
	doc := NewPDFDocument(t)
	for i := 0; i < pages; i++ {
		if err := doc.AddPage(); err != nil {
			t.Fatalf("add blank page: %v", err)
		}
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save blank PDF: %v", err)
	}
}

// WritePDFFromImages creates a PDF with one page per image. Each page has the
// exact pixel dimensions of its image in points, matching the fixture shape
// the PDF tests rely on.
func WritePDFFromImages(t *testing.T, path string, imagePaths ...string) {
	t.Helper()
	doc := NewPDFDocument(t, pdfgen.WithUnit(pdfgen.UnitPoint))
	for index, imagePath := range imagePaths {
		data, err := os.ReadFile(imagePath)
		if err != nil {
			t.Fatalf("read image %s: %v", filepath.Base(imagePath), err)
		}
		config, _, err := image.DecodeConfig(strings.NewReader(string(data)))
		if err != nil {
			t.Fatalf("decode image config %s: %v", filepath.Base(imagePath), err)
		}
		name := fmt.Sprintf("image-%d", index+1)
		imageType := imageTypeForPath(imagePath)
		if err := doc.RegisterImageBytes(name, data, pdfgen.ImageOptions{ImageType: imageType}); err != nil {
			t.Fatalf("register image %s: %v", filepath.Base(imagePath), err)
		}
		if err := doc.AddPageFormat(pdfgen.Portrait, pdfgen.Size{Width: float64(config.Width), Height: float64(config.Height)}); err != nil {
			t.Fatalf("add page for %s: %v", filepath.Base(imagePath), err)
		}
		if err := doc.Image(name, 0, 0, float64(config.Width), float64(config.Height), false); err != nil {
			t.Fatalf("draw image %s: %v", filepath.Base(imagePath), err)
		}
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save image PDF: %v", err)
	}
}

func imageTypeForPath(path string) pdfgen.ImageType {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return pdfgen.ImageTypeJPEG
	case ".gif":
		return pdfgen.ImageTypeGIF
	default:
		return pdfgen.ImageTypePNG
	}
}

// OpenPDF opens a PDF with pdfedit, failing the test on error.
func OpenPDF(t *testing.T, path string, opts ...pdfedit.Option) *pdfedit.Document {
	t.Helper()
	doc, err := pdfedit.OpenFile(path, opts...)
	if err != nil {
		t.Fatalf("open PDF %s: %v", filepath.Base(path), err)
	}
	return doc
}
