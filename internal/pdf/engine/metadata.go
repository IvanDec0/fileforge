package engine

import (
	"context"
	"io"
	"strings"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

// ReadDocumentTitle returns the document information Title without rendering,
// rasterizing or running OCR. PDFInfo uses relaxed validation because the goal
// is metadata, not a full integrity check. An empty title is not an error: the
// caller falls back to another naming source.
func ReadDocumentTitle(ctx context.Context, reader io.ReadSeeker, fileName string) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	doc, err := pdfedit.OpenReader(reader)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(doc.Title()), nil
}
