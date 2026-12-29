package search

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"golang.org/x/net/html"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/subtitles"
)

const (
	// DefaultMaxFileBytes bounds one source file read for extraction. It keeps
	// a large PDF or text file from turning into unbounded memory pressure.
	DefaultMaxFileBytes int64 = 50 << 20
	// DefaultMaxTextBytes caps the searchable text stored per document. Larger
	// documents are truncated and flagged, never dropped.
	DefaultMaxTextBytes = 2 << 20
	// DefaultMaxPDFPages bounds PDF text extraction per document.
	DefaultMaxPDFPages = 500

	epubContainerMaxBytes = 1 << 20
	epubOPFMaxBytes       = 4 << 20
	epubEntryMaxBytes     = 16 << 20
	epubReadBudgetBytes   = 64 << 20
	epubMaxSpineItems     = 2000

	maxErrorMessageBytes = 400
)

// KindForExtension maps a lowercase extension (without the dot) to its search
// document kind. Unknown extensions return false and are ignored by the walker.
func KindForExtension(ext string) (string, bool) {
	switch normalizeExtension(ext) {
	case "txt", "md", "markdown", "log", "csv", "tsv", "tex":
		return models.SearchKindText, true
	case "html", "htm":
		return models.SearchKindHTML, true
	case "epub":
		return models.SearchKindEPUB, true
	case "docx":
		return models.SearchKindDOCX, true
	case "pdf":
		return models.SearchKindPDF, true
	case "srt", "vtt", "ass":
		return models.SearchKindSubtitle, true
	default:
		return "", false
	}
}

// SupportedExtensions lists every extension the extractor understands, in
// stable order.
func SupportedExtensions() []string {
	return []string{
		"txt", "md", "markdown", "log", "csv", "tsv", "tex",
		"html", "htm",
		"epub",
		"docx",
		"pdf",
		"srt", "vtt", "ass",
	}
}

// IsSupportedExtension reports whether ext (with or without dot, any case) is
// one of the indexed text-layer extensions.
func IsSupportedExtension(ext string) bool {
	_, ok := KindForExtension(ext)
	return ok
}

// Extraction is the bounded outcome of extracting one file.
type Extraction struct {
	Kind         string
	Text         string
	Truncated    bool
	State        string
	ErrorCode    string
	ErrorMessage string
}

// FileExtractor extracts searchable text from one already-classified file.
type FileExtractor interface {
	Extract(ctx context.Context, path, ext string) Extraction
}

// Extractor is the default pure-Go text-layer extractor. PDF OCR is deferred:
// scanned PDFs are skipped with an explicit reason and notice instead of
// invoking external binaries during indexing.
type Extractor struct {
	MaxFileBytes int64
	MaxTextBytes int
	MaxPDFPages  int
}

// NewExtractor builds an extractor with the documented defaults.
func NewExtractor() *Extractor {
	return &Extractor{
		MaxFileBytes: DefaultMaxFileBytes,
		MaxTextBytes: DefaultMaxTextBytes,
		MaxPDFPages:  DefaultMaxPDFPages,
	}
}

func (e *Extractor) maxFileBytes() int64 {
	if e == nil || e.MaxFileBytes <= 0 {
		return DefaultMaxFileBytes
	}

	return e.MaxFileBytes
}

func (e *Extractor) maxTextBytes() int {
	if e == nil || e.MaxTextBytes <= 0 {
		return DefaultMaxTextBytes
	}

	return e.MaxTextBytes
}

func (e *Extractor) maxPDFPages() int {
	if e == nil || e.MaxPDFPages <= 0 {
		return DefaultMaxPDFPages
	}

	return e.MaxPDFPages
}

// Extract reads one file and returns its bounded text or a typed skip/error.
// A missing or unreadable file never panics and never aborts a run.
func (e *Extractor) Extract(ctx context.Context, filePath, ext string) Extraction {
	if ctx == nil {
		ctx = context.Background()
	}
	ext = normalizeExtension(ext)
	kind, supported := KindForExtension(ext)
	if !supported {
		return skippedExtraction("", FileErrorUnsupported, "This file type is not indexed.")
	}
	if err := ctx.Err(); err != nil {
		return Extraction{Kind: kind, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
	}

	info, err := os.Stat(filePath)
	if err != nil {
		return failedExtraction(kind, FileErrorReadFailed, "The file could not be read.")
	}
	if !info.Mode().IsRegular() {
		return skippedExtraction(kind, FileErrorUnsupported, "Only regular files are indexed.")
	}
	if info.Size() > e.maxFileBytes() {
		return skippedExtraction(kind, FileErrorInputTooLarge, fmt.Sprintf(
			"The file is larger than the %s indexing limit.",
			humanBytes(e.maxFileBytes()),
		))
	}

	var extraction Extraction
	switch kind {
	case models.SearchKindText:
		extraction = e.extractText(ctx, filePath, info.Size())
	case models.SearchKindHTML:
		extraction = e.extractHTMLFile(ctx, filePath)
	case models.SearchKindEPUB:
		extraction = e.extractEPUB(ctx, filePath)
	case models.SearchKindDOCX:
		extraction = e.extractDOCX(ctx, filePath)
	case models.SearchKindPDF:
		extraction = e.extractPDF(ctx, filePath, info.Size())
	case models.SearchKindSubtitle:
		extraction = e.extractSubtitles(ctx, filePath, info.Size(), ext)
	default:
		return skippedExtraction(kind, FileErrorUnsupported, "This file type is not indexed.")
	}

	if ctx.Err() != nil {
		return Extraction{Kind: kind, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
	}
	if extraction.Kind == "" {
		extraction.Kind = kind
	}
	extraction.ErrorMessage = clipMessage(extraction.ErrorMessage)

	return extraction
}

func (e *Extractor) finalize(kind, text string, truncated bool) Extraction {
	clean := sanitizeText(text)
	limited, cut := truncateText(clean, e.maxTextBytes())
	if cut {
		truncated = true
	}

	return Extraction{
		Kind:      kind,
		Text:      limited,
		Truncated: truncated,
		State:     models.SearchFileStateIndexed,
	}
}

func (e *Extractor) extractText(ctx context.Context, filePath string, size int64) Extraction {
	data, tooLarge, err := readBoundedFile(ctx, filePath, e.maxFileBytes())
	if err != nil {
		return failedExtraction(models.SearchKindText, FileErrorReadFailed, "The file could not be read.")
	}
	if tooLarge {
		return skippedExtraction(models.SearchKindText, FileErrorInputTooLarge, fmt.Sprintf("The file is larger than the %s indexing limit.", humanBytes(e.maxFileBytes())))
	}
	if size > e.maxFileBytes() || int64(len(data)) > e.maxFileBytes() {
		return skippedExtraction(models.SearchKindText, FileErrorInputTooLarge, fmt.Sprintf("The file is larger than the %s indexing limit.", humanBytes(e.maxFileBytes())))
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return skippedExtraction(models.SearchKindText, FileErrorBinary, "Binary files are not indexed as text.")
	}
	if !utf8.Valid(data) {
		return skippedExtraction(models.SearchKindText, FileErrorEncoding, "The text file is not valid UTF-8.")
	}

	return e.finalize(models.SearchKindText, string(data), false)
}

func (e *Extractor) extractHTMLFile(ctx context.Context, filePath string) Extraction {
	file, err := os.Open(filePath)
	if err != nil {
		return failedExtraction(models.SearchKindHTML, FileErrorReadFailed, "The file could not be read.")
	}
	defer func() {
		_ = file.Close()
	}()
	text, truncated, parseErr := extractHTMLStream(ctx, file, e.maxTextBytes())
	if ctx.Err() != nil {
		return Extraction{Kind: models.SearchKindHTML, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
	}
	if parseErr != nil {
		return failedExtraction(models.SearchKindHTML, FileErrorHTMLInvalid, "The HTML file could not be read.")
	}

	return e.finalize(models.SearchKindHTML, text, truncated)
}

func (e *Extractor) extractDOCX(ctx context.Context, filePath string) Extraction {
	data, tooLarge, err := readBoundedFile(ctx, filePath, e.maxFileBytes())
	if err != nil {
		return failedExtraction(models.SearchKindDOCX, FileErrorReadFailed, "The file could not be read.")
	}
	if tooLarge {
		return skippedExtraction(models.SearchKindDOCX, FileErrorInputTooLarge, fmt.Sprintf("The file is larger than the %s indexing limit.", humanBytes(e.maxFileBytes())))
	}
	document, err := docx.Open(data)
	if err != nil {
		return failedExtraction(models.SearchKindDOCX, FileErrorDOCXInvalid, "The DOCX file could not be read.")
	}
	if ctx.Err() != nil {
		return Extraction{Kind: models.SearchKindDOCX, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
	}

	return e.finalize(models.SearchKindDOCX, document.Text(), false)
}

func (e *Extractor) extractPDF(ctx context.Context, filePath string, size int64) Extraction {
	if size > e.maxFileBytes() {
		return skippedExtraction(models.SearchKindPDF, FileErrorInputTooLarge, fmt.Sprintf("The file is larger than the %s indexing limit.", humanBytes(e.maxFileBytes())))
	}
	document, err := pdfedit.OpenFile(filePath)
	if err != nil {
		if errors.Is(err, pdfedit.ErrEncrypted) || errors.Is(err, pdfedit.ErrWrongPassword) || pdfedit.ErrIsEncrypted(err) {
			return failedExtraction(models.SearchKindPDF, FileErrorPDFEncrypted, "The PDF is encrypted and cannot be indexed without a password.")
		}

		return failedExtraction(models.SearchKindPDF, FileErrorPDFInvalid, "The PDF file could not be read.")
	}
	if ctx.Err() != nil {
		return Extraction{Kind: models.SearchKindPDF, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
	}
	pageCount := document.PageCount()
	if pageCount <= 0 {
		return skippedExtraction(models.SearchKindPDF, FileErrorPDFNoText, "The PDF has no pages with extractable text.")
	}
	maxPages := e.maxPDFPages()
	truncated := false
	if pageCount > maxPages {
		pageCount = maxPages
		truncated = true
	}
	pages := make([]int, pageCount)
	for index := range pages {
		pages[index] = index + 1
	}
	maxGlyphs := e.maxTextBytes() * 2
	if maxGlyphs < 1_000_000 {
		maxGlyphs = 1_000_000
	}
	extracted, err := document.ExtractText(pdfedit.TextOptions{
		Pages:     pages,
		MaxGlyphs: maxGlyphs,
	})
	if err != nil {
		if errors.Is(err, pdfedit.ErrTextLimit) {
			return failedExtraction(models.SearchKindPDF, FileErrorPDFTextLimit, "The PDF text exceeds the indexing limits.")
		}
		if ctx.Err() != nil {
			return Extraction{Kind: models.SearchKindPDF, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
		}

		return failedExtraction(models.SearchKindPDF, FileErrorPDFInvalid, "The PDF text could not be extracted.")
	}
	if ctx.Err() != nil {
		return Extraction{Kind: models.SearchKindPDF, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
	}
	var builder strings.Builder
	for index, page := range extracted {
		if index > 0 {
			builder.WriteString("\n\n")
		}
		builder.WriteString(page.Text)
	}
	text := strings.TrimSpace(builder.String())
	if text == "" {
		return skippedExtraction(models.SearchKindPDF, FileErrorPDFNoText, "The PDF has no text layer. Scanned PDFs need OCR, which is not part of local search indexing.")
	}

	return e.finalize(models.SearchKindPDF, text, truncated)
}

func (e *Extractor) extractSubtitles(ctx context.Context, filePath string, size int64, ext string) Extraction {
	limit := e.maxFileBytes()
	if int64(subtitles.MaxInputBytes) < limit {
		limit = int64(subtitles.MaxInputBytes)
	}
	if size > limit {
		return skippedExtraction(models.SearchKindSubtitle, FileErrorInputTooLarge, fmt.Sprintf("The subtitle file is larger than the %s parsing limit.", humanBytes(limit)))
	}
	data, tooLarge, err := readBoundedFile(ctx, filePath, limit)
	if err != nil {
		return failedExtraction(models.SearchKindSubtitle, FileErrorReadFailed, "The file could not be read.")
	}
	if tooLarge {
		return skippedExtraction(models.SearchKindSubtitle, FileErrorInputTooLarge, fmt.Sprintf("The subtitle file is larger than the %s parsing limit.", humanBytes(limit)))
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return skippedExtraction(models.SearchKindSubtitle, FileErrorBinary, "Binary files are not indexed as text.")
	}
	var format subtitles.Format
	switch ext {
	case "srt":
		format = subtitles.SRTFormat
	case "vtt":
		format = subtitles.VTTFormat
	case "ass":
		format = subtitles.ASSFormat
	default:
		return skippedExtraction(models.SearchKindSubtitle, FileErrorUnsupported, "This subtitle format is not indexed.")
	}
	opts := subtitles.DefaultParseOptions()
	if limit < int64(opts.MaxBytes) {
		opts.MaxBytes = int(limit)
	}
	document, _, parseErr := subtitles.Parse(data, format, opts)
	if parseErr != nil {
		return failedExtraction(models.SearchKindSubtitle, FileErrorSubtitlesInvalid, "The subtitle file could not be parsed.")
	}
	if ctx.Err() != nil {
		return Extraction{Kind: models.SearchKindSubtitle, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
	}
	var builder strings.Builder
	for index, cue := range document.Cues {
		if index > 0 {
			builder.WriteByte('\n')
		}
		builder.WriteString(cue.Text)
	}

	return e.finalize(models.SearchKindSubtitle, builder.String(), false)
}

// extractHTMLStream turns HTML tokens into plain text. Script, style and
// template bodies are skipped; block boundaries become line breaks. Parsing
// stops as soon as the text cap is reached.
func extractHTMLStream(ctx context.Context, reader io.Reader, maxTextBytes int) (string, bool, error) {
	tokenizer := html.NewTokenizer(reader)
	var builder strings.Builder
	skipDepth := 0
	truncated := false
	tokens := 0

	for {
		tokens++
		if tokens%256 == 0 {
			if ctx != nil && ctx.Err() != nil {
				return builder.String(), truncated, ctx.Err()
			}
		}
		tokenType := tokenizer.Next()
		if tokenType == html.ErrorToken {
			err := tokenizer.Err()
			if errors.Is(err, io.EOF) {
				return builder.String(), truncated, nil
			}

			return builder.String(), truncated, err
		}
		token := tokenizer.Token()
		if skipDepth > 0 {
			switch tokenType {
			case html.StartTagToken:
				skipDepth++
			case html.EndTagToken:
				skipDepth--
				if skipDepth < 0 {
					skipDepth = 0
				}
			}
			continue
		}
		switch tokenType {
		case html.StartTagToken, html.EndTagToken:
			name := strings.ToLower(token.Data)
			if isHTMLSkipTag(name) {
				if tokenType == html.StartTagToken {
					skipDepth = 1
				}
				continue
			}
			if isHTMLBlockTag(name) {
				if !writeLimited(&builder, "\n", maxTextBytes) {
					truncated = true
					return builder.String(), truncated, nil
				}
			}
		case html.SelfClosingTagToken:
			name := strings.ToLower(token.Data)
			if name == "br" || name == "hr" {
				if !writeLimited(&builder, "\n", maxTextBytes) {
					truncated = true
					return builder.String(), truncated, nil
				}
			}
		case html.TextToken:
			text := token.Data
			if strings.TrimSpace(text) == "" {
				continue
			}
			if !writeLimited(&builder, text, maxTextBytes) {
				truncated = true
				return builder.String(), truncated, nil
			}
		}
	}
}

func writeLimited(builder *strings.Builder, text string, maxBytes int) bool {
	if maxBytes <= 0 {
		return false
	}
	remaining := maxBytes - builder.Len()
	if remaining <= 0 {
		return false
	}
	if len(text) <= remaining {
		builder.WriteString(text)
		return true
	}
	prefix := text[:remaining]
	// Drop a partial UTF-8 rune at the cut.
	for len(prefix) > 0 && !utf8.ValidString(prefix) {
		prefix = prefix[:len(prefix)-1]
	}
	builder.WriteString(prefix)
	return false
}

var htmlSkipTags = map[string]bool{
	"script": true, "style": true, "noscript": true, "template": true, "svg": true,
}

var htmlBlockTags = map[string]bool{
	"address": true, "article": true, "aside": true, "blockquote": true,
	"br": true, "dd": true, "details": true, "dialog": true, "div": true,
	"dl": true, "dt": true, "fieldset": true, "figcaption": true, "figure": true,
	"footer": true, "form": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "header": true, "hgroup": true, "hr": true, "li": true,
	"main": true, "nav": true, "ol": true, "p": true, "pre": true, "section": true,
	"summary": true, "table": true, "td": true, "th": true, "tr": true, "ul": true,
}

func isHTMLSkipTag(name string) bool  { return htmlSkipTags[name] }
func isHTMLBlockTag(name string) bool { return htmlBlockTags[name] }

type epubContainerXML struct {
	Rootfiles []struct {
		FullPath string `xml:"full-path,attr"`
	} `xml:"rootfiles>rootfile"`
}

type epubPackageXML struct {
	Metadata struct {
		Title string `xml:"title"`
	} `xml:"metadata"`
	Manifest struct {
		Items []struct {
			ID        string `xml:"id,attr"`
			Href      string `xml:"href,attr"`
			MediaType string `xml:"media-type,attr"`
		} `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		Items []struct {
			IDRef string `xml:"idref,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

func (e *Extractor) extractEPUB(ctx context.Context, filePath string) Extraction {
	reader, err := zip.OpenReader(filePath)
	if err != nil {
		return failedExtraction(models.SearchKindEPUB, FileErrorEPUBInvalid, "The EPUB is not a readable ZIP package.")
	}
	defer func() {
		_ = reader.Close()
	}()

	files := make(map[string]*zip.File, len(reader.File))
	for _, file := range reader.File {
		files[normalizeArchivePath(file.Name)] = file
	}
	containerFile := files["/META-INF/container.xml"]
	if containerFile == nil {
		return failedExtraction(models.SearchKindEPUB, FileErrorEPUBInvalid, "The EPUB has no META-INF/container.xml.")
	}
	containerData, readErr := readZipEntryLimited(ctx, containerFile, epubContainerMaxBytes, epubContainerMaxBytes)
	if readErr != nil || len(containerData) == 0 {
		return failedExtraction(models.SearchKindEPUB, FileErrorEPUBInvalid, "The EPUB container could not be read.")
	}
	var container epubContainerXML
	if err := xml.Unmarshal(containerData, &container); err != nil || len(container.Rootfiles) == 0 {
		return failedExtraction(models.SearchKindEPUB, FileErrorEPUBInvalid, "The EPUB container is malformed.")
	}
	opfPath := normalizeArchivePath(container.Rootfiles[0].FullPath)
	opfFile := files[opfPath]
	if opfFile == nil {
		return failedExtraction(models.SearchKindEPUB, FileErrorEPUBInvalid, "The EPUB package document is missing.")
	}
	opfData, readErr := readZipEntryLimited(ctx, opfFile, epubOPFMaxBytes, epubOPFMaxBytes)
	if readErr != nil || len(opfData) == 0 {
		return failedExtraction(models.SearchKindEPUB, FileErrorEPUBInvalid, "The EPUB package metadata could not be read.")
	}
	var pkg epubPackageXML
	if err := xml.Unmarshal(opfData, &pkg); err != nil {
		return failedExtraction(models.SearchKindEPUB, FileErrorEPUBInvalid, "The EPUB package metadata is malformed.")
	}

	manifest := make(map[string]struct {
		href      string
		mediaType string
	}, len(pkg.Manifest.Items))
	for _, item := range pkg.Manifest.Items {
		manifest[strings.TrimSpace(item.ID)] = struct {
			href      string
			mediaType string
		}{href: item.Href, mediaType: item.MediaType}
	}

	var builder strings.Builder
	title := strings.TrimSpace(pkg.Metadata.Title)
	if title != "" {
		builder.WriteString(title)
		builder.WriteString("\n\n")
	}
	maxText := e.maxTextBytes()
	truncated := false
	if builder.Len() > maxText {
		truncated = true
	} else {
		readBudget := epubReadBudgetBytes
		processed := 0
		chapters := 0
		for _, reference := range pkg.Spine.Items {
			if ctx.Err() != nil {
				return Extraction{Kind: models.SearchKindEPUB, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
			}
			if processed >= epubMaxSpineItems || readBudget <= 0 || builder.Len() >= maxText {
				truncated = true
				break
			}
			processed++
			item, ok := manifest[strings.TrimSpace(reference.IDRef)]
			if !ok || !isXHTMLMediaType(item.mediaType) {
				continue
			}
			entryPath := resolveArchiveReference(opfPath, item.href)
			entry := files[entryPath]
			if entry == nil {
				continue
			}
			remaining := maxText - builder.Len()
			entryLimit := minInt(epubEntryMaxBytes, readBudget)
			chapter, chapterTruncated, used, err := readHTMLZipEntry(ctx, entry, entryLimit, remaining)
			if err != nil {
				continue
			}
			readBudget -= int(used)
			if readBudget < 0 {
				readBudget = 0
			}
			if ctx.Err() != nil {
				return Extraction{Kind: models.SearchKindEPUB, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
			}
			trimmed := strings.TrimSpace(chapter)
			if trimmed != "" {
				if builder.Len() > 0 {
					writeLimited(&builder, "\n\n", maxText)
				}
				if !writeLimited(&builder, trimmed, maxText) {
					truncated = true
				}
				chapters++
			}
			if chapterTruncated {
				truncated = true
			}
		}
		if chapters == 0 {
			return failedExtraction(models.SearchKindEPUB, FileErrorEPUBInvalid, "The EPUB spine holds no readable documents.")
		}
	}
	if ctx.Err() != nil {
		return Extraction{Kind: models.SearchKindEPUB, State: models.SearchFileStateError, ErrorCode: CodeCancelled, ErrorMessage: "Indexing was cancelled."}
	}

	return e.finalize(models.SearchKindEPUB, builder.String(), truncated)
}

func readZipEntryLimited(ctx context.Context, file *zip.File, maxBytes int, budget int) ([]byte, error) {
	if file == nil {
		return nil, errors.New("missing zip entry")
	}
	if file.UncompressedSize64 > uint64(maxBytes) {
		return nil, nil
	}
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = reader.Close()
	}()
	limit := int64(maxBytes)
	if int64(budget) < limit {
		limit = int64(budget)
	}
	data, tooLarge, err := readBoundedReader(ctx, reader, limit)
	if err != nil {
		return nil, err
	}
	if tooLarge {
		return nil, nil
	}

	return data, nil
}

func readHTMLZipEntry(ctx context.Context, file *zip.File, maxRead int, maxText int) (string, bool, int64, error) {
	reader, err := file.Open()
	if err != nil {
		return "", false, 0, err
	}
	defer func() {
		_ = reader.Close()
	}()
	counted := &countingReader{reader: reader}
	limited := io.LimitReader(counted, int64(maxRead))
	text, truncated, parseErr := extractHTMLStream(ctx, limited, maxText)
	if parseErr != nil {
		return "", truncated, counted.count, parseErr
	}
	cutByLimit := file.UncompressedSize64 > uint64(maxRead)

	return text, truncated || cutByLimit, counted.count, nil
}

type countingReader struct {
	reader io.Reader
	count  int64
}

func (c *countingReader) Read(buffer []byte) (int, error) {
	n, err := c.reader.Read(buffer)
	c.count += int64(n)

	return n, err
}

func normalizeArchivePath(name string) string {
	return path.Clean("/" + strings.TrimPrefix(strings.ReplaceAll(name, "\\", "/"), "/"))
}

func resolveArchiveReference(basePath, href string) string {
	cleanHref := strings.TrimSpace(href)
	if unescaped, err := url.PathUnescape(cleanHref); err == nil {
		cleanHref = unescaped
	}
	if strings.HasPrefix(cleanHref, "/") {
		return normalizeArchivePath(cleanHref)
	}

	return normalizeArchivePath(path.Join(path.Dir(basePath), cleanHref))
}

func isXHTMLMediaType(mediaType string) bool {
	switch strings.ToLower(strings.TrimSpace(mediaType)) {
	case "application/xhtml+xml", "text/html", "application/xml", "text/xml":
		return true
	default:
		return false
	}
}

func readBoundedFile(ctx context.Context, filePath string, limit int64) ([]byte, bool, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, false, err
	}
	defer func() {
		_ = file.Close()
	}()

	return readBoundedReader(ctx, file, limit)
}

// readBoundedReader reads up to limit bytes plus one to detect overflow, while
// checking cancellation between chunks.
func readBoundedReader(ctx context.Context, reader io.Reader, limit int64) ([]byte, bool, error) {
	if limit < 0 {
		limit = 0
	}
	buffer := make([]byte, 0, minInt64(limit+1, 64<<10))
	chunk := make([]byte, 32<<10)
	for {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, false, err
			}
		}
		n, err := reader.Read(chunk)
		if n > 0 {
			remaining := limit + 1 - int64(len(buffer))
			if remaining > 0 {
				take := int64(n)
				if take > remaining {
					take = remaining
				}
				buffer = append(buffer, chunk[:take]...)
			}
			if int64(len(buffer)) > limit {
				return buffer[:limit], true, nil
			}
		}
		if errors.Is(err, io.EOF) {
			return buffer, false, nil
		}
		if err != nil {
			return nil, false, err
		}
	}
}

func sanitizeText(value string) string {
	if value == "" {
		return ""
	}
	valid := strings.ToValidUTF8(value, "")
	valid = strings.ReplaceAll(valid, "\r\n", "\n")
	valid = strings.ReplaceAll(valid, "\r", "\n")
	var builder strings.Builder
	builder.Grow(len(valid))
	for _, r := range valid {
		switch {
		case r == 0:
			continue
		case r == '\n' || r == '\t':
			builder.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			builder.WriteByte(' ')
		case !unicode.IsPrint(r) && r != '\n' && r != '\t':
			continue
		default:
			builder.WriteRune(r)
		}
	}

	return strings.TrimSpace(builder.String())
}

func truncateText(value string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(value) <= maxBytes {
		return value, false
	}
	cut := value[:maxBytes]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}

	return cut, true
}

func clipMessage(message string) string {
	trimmed := strings.TrimSpace(message)
	if len(trimmed) <= maxErrorMessageBytes {
		return trimmed
	}
	cut := trimmed[:maxErrorMessageBytes]
	for len(cut) > 0 && !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}

	return cut
}

func normalizeExtension(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	trimmed = strings.TrimPrefix(trimmed, ".")
	if trimmed == "" || strings.ContainsAny(trimmed, `/\`) || trimmed == "." {
		return ""
	}

	return trimmed
}

func extensionOf(name string) string {
	return normalizeExtension(filepath.Ext(name))
}

func skippedExtraction(kind, code, message string) Extraction {
	return Extraction{Kind: kind, State: models.SearchFileStateSkipped, ErrorCode: code, ErrorMessage: message}
}

func failedExtraction(kind, code, message string) Extraction {
	return Extraction{Kind: kind, State: models.SearchFileStateError, ErrorCode: code, ErrorMessage: message}
}

func humanBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for value := bytes / unit; value >= unit && exp < 4; value /= unit {
		div *= unit
		exp++
	}

	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func minInt(a, b int) int {
	if a < b {
		return a
	}

	return b
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}

	return b
}
