package engine

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/testutil"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

func writeTestPNG(t *testing.T, path string) {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 4), G: uint8(y * 4), B: 160, A: 255})
		}
	}

	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create png: %v", err)
	}
	if err := png.Encode(file, img); err != nil {
		_ = file.Close()
		t.Fatalf("encode png: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close png: %v", err)
	}
}

func writeTestPDF(t *testing.T, path string) {
	t.Helper()

	pngPath := filepath.Join(t.TempDir(), "page.png")
	writeTestPNG(t, pngPath)

	testutil.WritePDFFromImages(t, path, pngPath)
}

func pageCountForTest(t *testing.T, path string) int {
	t.Helper()
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open PDF %s: %v", filepath.Base(path), err)
	}
	return doc.PageCount()
}

func validatePDFForTest(path string) error {
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		return err
	}
	return doc.Validate()
}

func encryptPDFForTest(t *testing.T, plainPath, encryptedPath, userPassword, ownerPassword string) {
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

func pageDimsForTest(t *testing.T, path string) []pdfedit.PageInfo {
	t.Helper()
	doc, err := pdfedit.OpenFile(path)
	if err != nil {
		t.Fatalf("open PDF %s: %v", filepath.Base(path), err)
	}
	return doc.PageInfos()
}
