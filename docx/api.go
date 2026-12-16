package docx

import (
	"io"

	"fileforge-desktop/docx/internal/engine"
)

// Document is a mutable WordprocessingML document.
type Document = engine.Document

// New creates an empty document configured by opts.
func New(opts ...Option) (*Document, error) { return engine.New(opts...) }

// NewDocument creates a default A4 portrait document.
func NewDocument() *Document { return engine.NewDocument() }

// Open parses DOCX bytes into a Document.
func Open(data []byte, opts ...Option) (*Document, error) { return engine.Open(data, opts...) }

// OpenFile opens a DOCX file from disk.
func OpenFile(path string, opts ...Option) (*Document, error) {
	return engine.OpenFile(path, opts...)
}

// OpenReader reads and opens a DOCX package from a reader.
func OpenReader(r io.Reader, opts ...Option) (*Document, error) {
	return engine.OpenReader(r, opts...)
}

// NewTable creates a table with rows/cols empty cells.
func NewTable(rows, cols int) *Table { return engine.NewTable(rows, cols) }

// NewImage inspects image bytes and returns an inline image sized at 96 DPI.
func NewImage(data []byte) (*Image, error) { return engine.NewImage(data) }
