package testutil

import (
	"testing"

	"fileforge-desktop/pdfgen"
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
