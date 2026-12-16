// Package docx is a standalone, pure-Go library for creating, reading, editing
// and round-tripping Microsoft Word Open XML (.docx / WordprocessingML)
// documents. It has no dependencies outside the Go standard library.
//
// The implementation mirrors FileForge's other standalone libraries (vips and
// pdfgen) with a thin public facade over internal packages:
//
//   - internal/core: domain model, units, colors, styles, numbering, errors
//   - internal/ooxml: namespace-aware XML node tree, parser and serializer
//   - internal/opc: OPC/ZIP package, content types, relationships, media
//   - internal/wordml: WordprocessingML part parsers and serializers
//   - internal/engine: document lifecycle, validation and orchestration
//
// A document can be built from scratch or opened from existing bytes. Reading
// parses styles, numbering, sections, headers/footers, tables, images, fields,
// hyperlinks, bookmarks, footnotes/endnotes, comments and basic tracked
// changes. Writing produces a spec-oriented package with real Word numbering,
// footnotes/endnotes, comments, tabs, arbitrary shading and borders, nested
// tables, image media (PNG/JPEG/GIF/WebP/BMP/TIFF/SVG sniffing), inline and
// floating image anchors, headers/footers, page numbering and fields.
//
// Example:
//
//	doc, err := docx.New(docx.WithPageSize(docx.PageA4))
//	if err != nil { return err }
//	defer doc.Close()
//	doc.SetTitle("Report")
//	p := doc.AddParagraph("Heading1")
//	p.AddText("Hello, DOCX")
//	return doc.Save("report.docx")
package docx
