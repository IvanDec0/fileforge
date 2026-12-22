package pdf

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/testutil"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

func writeBlankPDFForTool(t *testing.T, path string, pages int) {
	t.Helper()
	testutil.WriteBlankPDF(t, path, pages)
}

func writeTextPagesPDFForTool(t *testing.T, path string, pages int) {
	t.Helper()
	doc, err := pdfgen.New(pdfgen.WithUnit(pdfgen.UnitPoint))
	if err != nil {
		t.Fatalf("new text PDF: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 18); err != nil {
		t.Fatalf("set font: %v", err)
	}
	for i := 1; i <= pages; i++ {
		if err := doc.AddPage(); err != nil {
			t.Fatalf("add page: %v", err)
		}
		doc.Text(40, 40, fmt.Sprintf("SOURCE-%02d", i))
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save text PDF: %v", err)
	}
}

func writeSizedImagePagesPDFForTool(t *testing.T, path string, sizes [][2]int) {
	t.Helper()
	dir := t.TempDir()
	paths := make([]string, 0, len(sizes))
	for index, size := range sizes {
		img := image.NewRGBA(image.Rect(0, 0, size[0], size[1]))
		for y := 0; y < size[1]; y++ {
			for x := 0; x < size[0]; x++ {
				img.SetRGBA(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 120, A: 255})
			}
		}
		imagePath := filepath.Join(dir, fmt.Sprintf("page-%d.png", index+1))
		f, err := os.Create(imagePath)
		if err != nil {
			t.Fatalf("create fixture image: %v", err)
		}
		if err := png.Encode(f, img); err != nil {
			_ = f.Close()
			t.Fatalf("encode fixture image: %v", err)
		}
		if err := f.Close(); err != nil {
			t.Fatalf("close fixture image: %v", err)
		}
		paths = append(paths, imagePath)
	}
	testutil.WritePDFFromImages(t, path, paths...)
}

func writeFormPDFForTool(t *testing.T, path string, fields int) {
	t.Helper()
	doc, err := pdfgen.New(pdfgen.WithUnit(pdfgen.UnitPoint))
	if err != nil {
		t.Fatalf("new form PDF: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("set font: %v", err)
	}
	if err := doc.AddPage(); err != nil {
		t.Fatalf("add page: %v", err)
	}
	if fields > 0 {
		for index := 0; index < fields; index++ {
			if err := doc.AddFormField(pdfgen.FormField{
				Name: fmt.Sprintf("f%d", index), Type: pdfgen.FormFieldText,
				X: 10, Y: 20 + float64(index%700), Width: 20, Height: 10,
			}); err != nil {
				t.Fatalf("add form field %d: %v", index, err)
			}
		}
	} else {
		doc.Text(40, 40, "FORM")
		if err := doc.AddFormField(pdfgen.FormField{
			Name: "name", Type: pdfgen.FormFieldText, X: 40, Y: 700, Width: 200, Height: 20, Value: "Alice",
		}); err != nil {
			t.Fatalf("text field: %v", err)
		}
		if err := doc.AddFormField(pdfgen.FormField{
			Name: "agree", Type: pdfgen.FormFieldCheckbox, X: 40, Y: 660, Width: 14, Height: 14, Checked: true,
		}); err != nil {
			t.Fatalf("checkbox field: %v", err)
		}
		if err := doc.AddFormField(pdfgen.FormField{
			Name: "color", Type: pdfgen.FormFieldRadio, Option: "red", Checked: true, X: 40, Y: 620, Width: 14, Height: 14,
		}); err != nil {
			t.Fatalf("radio red field: %v", err)
		}
		if err := doc.AddFormField(pdfgen.FormField{
			Name: "color", Type: pdfgen.FormFieldRadio, Option: "blue", X: 60, Y: 620, Width: 14, Height: 14,
		}); err != nil {
			t.Fatalf("radio blue field: %v", err)
		}
		if err := doc.AddFormField(pdfgen.FormField{
			Name: "city", Type: pdfgen.FormFieldDropdown, X: 40, Y: 570, Width: 150, Height: 20,
			Options: []string{"Paris", "Rome"}, Value: "Paris",
		}); err != nil {
			t.Fatalf("combo field: %v", err)
		}
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save form PDF: %v", err)
	}
}

func writeLargeBlankPDFForTool(t *testing.T, path string, pages int) {
	t.Helper()
	doc, err := pdfgen.New()
	if err != nil {
		t.Fatalf("new large PDF: %v", err)
	}
	for i := 0; i < pages; i++ {
		if err := doc.AddPage(); err != nil {
			t.Fatalf("add large page: %v", err)
		}
	}
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save large PDF: %v", err)
	}
}

func encryptPDFForTool(t *testing.T, plainPath, encryptedPath, userPassword, ownerPassword string) {
	t.Helper()
	doc, err := pdfedit.OpenFile(plainPath)
	if err != nil {
		t.Fatalf("open plain PDF: %v", err)
	}
	permissions := pdfedit.DefaultPermissions()
	if err := doc.Encrypt(pdfedit.EncryptionOptions{
		UserPassword:  userPassword,
		OwnerPassword: ownerPassword,
		Algorithm:     "aes-256",
		Permissions:   &permissions,
	}); err != nil {
		t.Fatalf("encrypt PDF: %v", err)
	}
	if err := doc.Save(encryptedPath, pdfedit.SaveOptions{}); err != nil {
		t.Fatalf("save encrypted PDF: %v", err)
	}
}

func mergePDFsForTool(t *testing.T, outputPath string, inputPaths ...string) {
	t.Helper()
	docs := make([]*pdfedit.Document, 0, len(inputPaths))
	for _, inputPath := range inputPaths {
		doc, err := pdfedit.OpenFile(inputPath)
		if err != nil {
			t.Fatalf("open merge input %s: %v", filepath.Base(inputPath), err)
		}
		docs = append(docs, doc)
	}
	merged, err := pdfedit.Merge(docs)
	if err != nil {
		t.Fatalf("merge PDFs: %v", err)
	}
	if err := merged.Save(outputPath, pdfedit.SaveOptions{}); err != nil {
		t.Fatalf("save merged PDF: %v", err)
	}
}

func rotatePDFForTool(t *testing.T, inputPath, outputPath string, angle int) {
	t.Helper()
	doc, err := pdfedit.OpenFile(inputPath)
	if err != nil {
		t.Fatalf("open rotate input: %v", err)
	}
	pages := make([]int, doc.PageCount())
	for i := range pages {
		pages[i] = i + 1
	}
	if err := doc.RotatePages(pages, angle); err != nil {
		t.Fatalf("rotate PDF: %v", err)
	}
	if err := doc.Save(outputPath, pdfedit.SaveOptions{}); err != nil {
		t.Fatalf("save rotated PDF: %v", err)
	}
}

func pageCountForTool(t *testing.T, path string) int {
	t.Helper()
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open PDF %s: %v", filepath.Base(path), err)
	}
	return doc.PageCount()
}

func pageDimsForTool(t *testing.T, path string) []pdfedit.PageInfo {
	t.Helper()
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open PDF %s: %v", filepath.Base(path), err)
	}
	return doc.PageInfos()
}

func validatePDFForTool(t *testing.T, path string) {
	t.Helper()
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open PDF %s: %v", filepath.Base(path), err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("validate PDF %s: %v", filepath.Base(path), err)
	}
}

func writeBookmarkedPDFForTool(t *testing.T, path string, pages int, bookmarks []struct {
	Title string
	Page  int
}) {
	t.Helper()
	writeBlankPDFForTool(t, path, pages)
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open bookmarked PDF: %v", err)
	}
	outline := make([]pdfedit.Bookmark, 0, len(bookmarks))
	for _, bookmark := range bookmarks {
		outline = append(outline, pdfedit.Bookmark{Title: bookmark.Title, Page: bookmark.Page, Open: true})
	}
	if err := doc.SetBookmarks(outline); err != nil {
		t.Fatalf("set bookmarks: %v", err)
	}
	if err := doc.Save(path, pdfedit.SaveOptions{}); err != nil {
		t.Fatalf("save bookmarked PDF: %v", err)
	}
}

func addAttachmentForTool(t *testing.T, pdfPath, name string, data []byte) {
	t.Helper()
	doc, err := pdfedit.OpenFile(pdfPath)
	if err != nil {
		t.Fatalf("open PDF for attachment: %v", err)
	}
	if err := doc.AddAttachment(pdfedit.Attachment{Name: name, MIMEType: "application/xml", Data: data}); err != nil {
		t.Fatalf("add attachment: %v", err)
	}
	if err := doc.Save(pdfPath, pdfedit.SaveOptions{}); err != nil {
		t.Fatalf("save attached PDF: %v", err)
	}
}

func addTextAnnotationForTool(t *testing.T, inputPath, outputPath string) {
	t.Helper()
	doc, err := pdfedit.OpenFile(inputPath)
	if err != nil {
		t.Fatalf("open annotation input: %v", err)
	}
	if err := doc.AddTextAnnotation(1, pdfedit.Rect{X1: 20, Y1: 20, X2: 80, Y2: 60}, "Review note", pdfedit.TextAnnotationOptions{Author: "Reviewer", Subject: "Comment"}); err != nil {
		t.Fatalf("add annotation: %v", err)
	}
	if err := doc.Save(outputPath, pdfedit.SaveOptions{}); err != nil {
		t.Fatalf("save annotated PDF: %v", err)
	}
}

// keep imports used even if a future edit removes one helper
var _ = context.Background
var _ = strings.TrimSpace
