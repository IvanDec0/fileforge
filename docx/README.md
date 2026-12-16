# docx

A standalone, pure-Go WordprocessingML (`.docx`) library with zero
dependencies outside the Go standard library. It creates, reads, edits and
round-trips Office Open XML Word documents and produces valid OPC packages for
Word, LibreOffice and Google Docs.

## Package layout

The implementation mirrors FileForge's other standalone libraries (`vips/` for
images, `pdfgen/` for PDF) with a thin public facade and one-way internal
dependencies (`core <- ooxml/opc/wordml <- engine <- docx`):

- `docx/` — public facade: `api.go`, `types.go`, `errors.go`, `doc.go`. It
  re-exports the document model, options, enums, units, colors and errors.
- `docx/internal/core/` — pure domain model: units (twips, EMU, half-points,
  eighths of a point, percentages), colors/theme colors, margins, page sizes,
  borders, shading, paragraph/run/table/section properties, styles, numbering,
  fields, images, footnotes/endnotes, comments, revisions, metadata, options
  and typed errors.
- `docx/internal/ooxml/` — namespace-aware generic XML node tree, parser with
  element/depth limits, Strict→Transitional namespace normalization and
  deterministic serializer with canonical prefixes and explicit closing tags.
- `docx/internal/opc/` — Open Packaging Conventions layer: ZIP reader/writer
  with resource limits, part registry, content types (`Default`/`Override`),
  package and part relationships, relative target resolution, SHA-256 media
  deduplication and deterministic ZIP timestamps.
- `docx/internal/wordml/` — WordprocessingML part codecs: `document.xml`,
  `styles.xml`, `numbering.xml`, `settings.xml`, `theme1.xml`,
  `fontTable.xml`, headers/footers, footnotes/endnotes, comments, core/app
  properties, footnotes, fields, bookmarks, hyperlinks, drawings and tables.
- `docx/internal/engine/` — document lifecycle: creation, editing helpers,
  opening, validation, style/run/numbering orchestration, media handling and
  serialization.

To copy the directory into another module at `yourmodule/docx`, move `docx/`
there and update the `fileforge-desktop/docx/internal/...` import prefix in the
internal files to `yourmodule/docx/internal/...`; there are no external module
dependencies. If the package later becomes its own module, add a `go.mod`
inside `docx/` and update that same prefix once.

## Features

- Create, open (bytes, reader, file), edit, validate and save `.docx` packages;
  deterministic output by default.
- **OPC package**: content types, package/part relationships, externals,
  deterministic ZIP ordering/timestamps, resource limits for untrusted input
  (parts, per-part bytes, total bytes, XML elements/depth), and unknown part
  preservation on re-save.
- **Document**: metadata (title, subject, creator, last-modified-by, keywords,
  description, category, language, revision, created/modified), language,
  settings (default tab stop, compatibility mode, even/odd headers, track
  changes, update fields, mirror margins), theme colors/fonts, font table.
- **Sections**: page size (A3/A4/A5/Letter/Legal/Tabloid presets or custom),
  orientation, margins/gutter/header/footer distances, columns, page numbering
  start/format (decimal, roman, letters), vertical alignment, `titlePg`,
  bidi, document grid, and break types (`nextPage`, `continuous`, `evenPage`,
  `oddPage`, `nextColumn`).
- **Headers and footers**: default/first/even variants per section with own
  relationships (images/hyperlinks) and section inheritance.
- **Paragraphs and runs**: alignment, indentation (left/right/first-line/
  hanging), spacing before/after/line with rules, tabs (left/center/right/
  decimal/bar/clear with leaders), borders, shading, outline levels, paragraph
  styles, character styles, keep-next/keep-lines, page-break-before, frame
  properties; bold/italic/underline/strike/double-strike/caps/small-caps/
  outline/shadow/emboss/imprint/vanish, font families, font sizes, colors and
  theme colors, highlight palette, arbitrary run shading, spacing, scale,
  kerning, position, superscript/subscript, language, bidi.
- **Text primitives**: text, tabs and positional tabs, line/column/page
  breaks, non-breaking hyphen, soft hyphen, symbols, tracked changes
  (`w:ins`/`w:del`/moves) parsed and written.
- **Real Word numbering**: `abstractNum`/`num` definitions with 9 levels,
  start values, formats (bullet/decimal/letters/roman), `lvlText` `%N`
  templates, suffix, justification, indentation, style links, level overrides
  and start overrides. List paragraphs carry real `numPr` references.
- **Tables**: grid columns, widths (auto/dxa/pct), alignment, indentation,
  borders (outer/inside/diagonals), shading, cell margins/spacing, layout,
  `tblLook`, row heights/rules, repeating header rows, cantSplit,
  `gridSpan` (colspan), `vMerge` (rowspan with continuation cells), `hMerge`,
  nested tables, cell vertical alignment/text direction/noWrap.
- **Images**: embed PNG, JPEG, GIF, WebP, BMP, TIFF and SVG media (kind sniffed
  from magic bytes; intrinsic dimensions read without external decoders);
  inline and floating anchors with wrap modes, relative positioning, offsets,
  alignment, z-order, crop, rotation, flip, alt text/title; deduplication by
  content hash.
- **Fields and links**: complex and simple fields (PAGE, NUMPAGES,
  SECTIONPAGES, SECTION, DATE, TIME, TOC, STYLEREF, REF, PAGEREF, NOTEREF, SEQ,
  HYPERLINK, IF, DOCPROPERTY, SYMBOL, MERGEFIELD, etc.), hyperlinks (external
  relationships, internal anchors, tooltip), bookmarks.
- **Notes and comments**: real `word/footnotes.xml` and `word/endnotes.xml`
  parts with separator notes and references; `word/comments.xml` with author,
  initials and timestamps plus comment ranges/references; note numbering and
  position settings.
- **Reader tolerance and round-trip preservation**: Strict and Transitional
  namespaces, unknown parts and relationships preserved, malformed XML/images
  reported as typed errors, resource limits enforced before allocation.
  Unsupported block, inline and run XML (for example chart/shape/SmartArt
  drawings, OMML equations, OLE objects and unknown extension elements) is
  preserved as `RawBlock`, `RawInline` and `RawRunContent`; OMML exposes a
  plain-text `m:t` fallback. Block and inline `w:sdt` content controls keep
  their properties and content, and `mc:AlternateContent` resolves to its
  fallback branch (or first choice) when parsing for reading/rendering.
- **Typed errors** with contextual operation, message and cause: `Error`,
  `ErrInvalidOption`, `ErrInvalidState`, `ErrNotFound`, `ErrInvalidPackage`,
  `ErrInvalidDocument`, `ErrUnsupported`, `ErrClosed`, `ErrResourceLimit`,
  `ErrIO` (compatible with `errors.Is`/`errors.As`).

## Requirements

- Go 1.22 or newer; standard library only (no CGo, no external modules).

## Usage

### Create and save a document

```go
doc, err := docx.New(
    docx.WithPageSize(docx.PageA4),
    docx.WithMetadata(docx.Metadata{Title: "Quarterly report", Creator: "Example"}),
)
if err != nil {
    return err
}
doc.Styles().Defaults.Run = docx.RunProperties{
    Fonts:    docx.FontSet{ASCII: "Noto Sans", HighAnsi: "Noto Sans"},
    FontSize: docx.FontSize(11),
}
doc.AddStyle(&docx.Style{
    ID: "Heading1", Type: docx.StyleParagraph, Name: "Heading 1",
    Run: &docx.RunProperties{Bold: true, FontSize: docx.FontSize(16)},
})

section := doc.DefaultSection()
section.Margins = docx.Margins{
    Top: docx.Millimeters(20), Bottom: docx.Millimeters(20),
    Left: docx.Millimeters(15), Right: docx.Millimeters(15),
    Header: docx.Millimeters(10), Footer: docx.Millimeters(10),
}
header := &docx.HeaderFooter{IsHeader: true, Type: docx.HeaderFooterDefault}
hp := &docx.Paragraph{StyleID: "Header"}
hp.AddText("Report ")
hp.AddField(&docx.Field{Type: docx.FieldPage, Instruction: "PAGE"})
header.Blocks = []docx.Block{hp}
section.HeaderDefault = header

heading := doc.AddParagraph("Heading1")
heading.AddText("Hello, DOCX — café")

p := doc.AddParagraph("")
p.AddRun(&docx.Run{
    Properties: docx.RunProperties{
        Bold: true, Italic: true,
        Underline: &docx.Underline{Style: docx.UnderlineSingle, Present: true},
        Color:     docx.ColorSpec{Color: docx.MustHex("123456"), Set: true},
        Shading:   docx.SolidShading(docx.MustHex("FFEEDD")),
    },
    Content: []docx.RunContent{docx.Text{Value: "Styled "}, docx.Tab{}, docx.Text{Value: "text"}},
})
p.AddHyperlink("https://example.com", "example")

if err := doc.Save("report.docx"); err != nil {
    return err
}
```

`Bytes()` returns the package bytes, `WriteTo(io.Writer)` implements
`io.WriterTo`, and `Save`/`SaveFile` write a file. Reusing the same document or
identical builds produces deterministic ZIP output (fixed timestamps/order).

### Lists with real Word numbering

```go
abs := doc.CreateAbstractNumbering()
abs.NSID = "bullet-list"
abs.Levels = []docx.NumberingLevel{
    {Level: 0, Start: 1, HasStart: true, Format: "bullet", Text: "•", Suffix: "tab"},
}
num := doc.CreateNumberingInstance(abs.ID)
item := doc.AddParagraph("ListBullet")
item.Properties.Numbering = &docx.NumberingRef{NumID: num.ID, Level: 0}
item.AddText("First bullet")
```

For ordered lists set `Format: "decimal"` and `Text: "%1."`; use
`Num.LevelOverrides` with `Start` to restart a list at a custom number.
Nested items reference the same `NumID` with a higher `Level`.

### Tables, images, footnotes and comments

```go
table := doc.AddTable(2, 2)
table.Properties.StyleID = "TableGrid"
table.Properties.Borders = &docx.Borders{
    Top: docx.Border{Style: docx.BorderSingle, Size: 8},
    Bottom: docx.Border{Style: docx.BorderSingle, Size: 8},
}
table.Rows[0].Properties.Header = true
table.Rows[0].Cells[0].Properties.GridSpan = 2
table.Rows[0].Cells[0].Blocks = []docx.Block{
    &docx.Paragraph{Content: []docx.Inline{&docx.Run{Content: []docx.RunContent{docx.Text{Value: "Header"}}}}},
}
table.Rows[0].Cells = table.Rows[0].Cells[:1]

img, err := docx.NewImage(pngBytes)
if err != nil {
    return err
}
img.AltText = "Chart"
doc.AddParagraph("").AddRun(&docx.Run{Content: []docx.RunContent{img}})

noteID := doc.AddFootnote(&docx.Paragraph{
    Content: []docx.Inline{&docx.Run{Content: []docx.RunContent{docx.Text{Value: "Footnote text"}}}},
})
p.AddRun(&docx.Run{Content: []docx.RunContent{docx.FootnoteReference{ID: noteID}}})

commentID := doc.AddComment("Reviewer", "RV", time.Now(),
    &docx.Paragraph{Content: []docx.Inline{&docx.Run{Content: []docx.RunContent{docx.Text{Value: "Comment"}}}}},
)
p.Content = append([]docx.Inline{&docx.CommentRangeStart{ID: commentID}}, p.Content...)
p.Content = append(p.Content, &docx.CommentRangeEnd{ID: commentID})
```

`AddEndnote` and endnote references work analogously. Footnote/endnote/
comment parts and content types are written automatically.

Unsupported XML parsed from an existing package is available through the raw
model types and is written back on save:

```go
for _, block := range section.Blocks {
    switch raw := block.(type) {
    case *docx.RawBlock:
        fmt.Println(raw.XML) // preserved chart/shape/OMML/control block XML
    case *docx.ContentControlBlock:
        fmt.Println(len(raw.Properties), len(raw.Blocks))
    }
}
```

### Open, edit and round-trip

```go
doc, err := docx.OpenFile("input.docx")
if err != nil {
    return err
}
paragraphs := doc.Paragraphs()
tables := doc.Tables()
blocks := doc.Blocks() // flattened across sections
sections := doc.SectionCount()
for i := 0; i < sections; i++ {
    section := doc.Section(i)
    _ = section.Blocks
}
if err := doc.Validate(); err != nil {
    return err
}
return doc.Save("output.docx")
```

`Open` applies resource limits (`WithOpenOptions`): default limits are 10,000
parts, 64 MiB per part, 512 MiB total uncompressed bytes, 1,000,000 XML
elements and 512 XML depth. Unknown package parts are preserved when a loaded
document is saved again.

### Images

`docx.NewImage(data)` sniffs the media format and intrinsic pixel dimensions
(PNG, JPEG, GIF, WebP, BMP, TIFF, SVG) and creates an inline image sized at 96
DPI. Set `Width`/`Height` (EMU) for explicit dimensions, `AltText`/`Title`,
`Crop*`, `Rotation`, `FlipH/V`, and `Position *ImagePosition` for a floating
anchor (`HorizontalRelative`, `VerticalRelative`, offsets or alignment, wrap
mode, behind-doc/z-order). The library embeds media bytes unchanged and writes
the correct content types and relationships for the owning part (body or
header/footer).

### Options

`New` accepts functional options over `DefaultConfig()` (A4 portrait with
1 inch margins and 0.5 inch header/footer distances, deterministic output):

- `WithPageSize(PageA4)` — standard or custom portrait dimensions; landscape
  orientation swaps the dimensions on creation.
- `WithOrientation(Portrait|Landscape)`.
- `WithMargins(Margins)` — page margins in twips.
- `WithMetadata(Metadata)`, `WithLanguage("es-AR")`.
- `WithDeterministicOutput(bool)`.
- `WithOpenOptions(OpenOptions)` — read limits.

Units and helpers: `Points`, `Millimeters`, `Centimeters`, `Inches`,
`EMUFromTwips`, `EMUFromPoints`, `EMUFromPixels`, `FontSize(points)`,
`Percentage`, `RGB`, `Hex`, `MustHex`, `SolidShading`.

### Known limits

- The library models the production WordprocessingML subset above; complex
  DrawingML/VML shapes, charts, SmartArt, OMML equation composition and
  embedded OLE objects are not authored through typed APIs or rendered by the
  standalone library. Parsed unsupported block, inline and run XML is preserved
  as raw XML (`RawBlock`, `RawInline`, `RawRunContent`; OMML also exposes its
  `m:t` text), and `w:sdt` properties/content are modeled, but unmodeled
  property children inside `pPr`/`rPr`/`tblPr` and unchosen
  `mc:AlternateContent` branches are not retained. Raw XML is re-emitted with
  normalized namespace prefixes rather than byte-for-byte original formatting.
- Word does not populate a TOC field on open; readers must update fields (Word
  F9 / LibreOffice Update Indexes) to build entries. TOC field instructions and
  cached result runs are preserved.
- The standalone package reads SVG dimensions but does not rasterize SVG; a
  renderer consuming the model decides how to draw it. FileForge's DOCX → PDF
  renderer rasterizes SVG through libvips, lays out basic multi-column sections,
  keeps footnotes at the bottom of their page, and uses a discovered or
  `FILEFORGE_DOCX_FALLBACK_FONT`/`DOCX2PDF_FALLBACK_FONT`/`DOCX2PDF_FONT`
  font for scripts not covered by the bundled Noto Latin fonts (for example CJK).

## Tests and benchmarks

```sh
go test ./docx/...
go test -race ./docx/...
go test ./docx -bench . -run '^$'
```

Tests cover OPC package round-trip/limits/path traversal, OOXML parser and
serializer, rich creation/read/modify/save round-trips (styles, real
numbering, tables/merges/nested tables, images/floating anchors/WebP dedupe,
fields, links, bookmarks, footnotes/endnotes, comments, tracked changes,
headers/footers, sections), typed errors, tolerant minimal packages and
benchmarks.
