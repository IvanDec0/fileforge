package engine

import (
	"bytes"
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/IvanDec0/go-pdfgen/pdfgen"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	ghtml "github.com/yuin/goldmark/renderer/html"

	"fileforge-desktop/internal/netguard"
	"fileforge-desktop/internal/platform/fsx"
	"fileforge-desktop/internal/platform/mimetype"
)

var remoteImageHTTPClient = netguard.NewClient(netguard.ClientOptions{
	Purpose: netguard.PurposeRemoteImage,
	Timeout: remoteImageTimeout,
})

const (
	defaultBodyFontSize  = 11
	headerFooterLineMM   = 6.0
	headerFooterFontSize = 9.0

	remoteImageTimeout  = 8 * time.Second
	maxRemoteImageBytes = 20 << 20 // 20 MiB
	// maxLocalImageBytes caps local images embedded from the document folder.
	// It matches the remote image cap.
	maxLocalImageBytes = 20 << 20 // 20 MiB
)

// PageSetup defaults. The document tool validates user-provided values against
// the same allow-list, so direct engine callers and the tool agree.
const (
	DefaultPageSize       = "A4"
	DefaultOrientation    = "P"
	DefaultMarginTopMM    = 20.0
	DefaultMarginRightMM  = 15.0
	DefaultMarginBottomMM = 18.0
	DefaultMarginLeftMM   = 15.0
)

// standardPageSizesMM holds the portrait dimensions of every supported page
// size in millimetres.
var standardPageSizesMM = map[string][2]float64{
	"A4":     {210.0, 297.0},
	"Letter": {215.9, 279.4},
	"Legal":  {215.9, 355.6},
}

type HeaderFooterConfig struct {
	Enabled      bool
	Text         string
	Align        string
	Font         string
	MarginTop    float64
	MarginBottom float64
	Color        string
}

type RenderConfig struct {
	InputPath      string
	OutputPath     string
	PageSize       string
	Orientation    string
	MarginTopMM    float64
	MarginRightMM  float64
	MarginBottomMM float64
	MarginLeftMM   float64
	Header         HeaderFooterConfig
	Footer         HeaderFooterConfig
}

type renderPlan struct {
	PageWidth    float64
	TopMargin    float64
	BottomMargin float64
	LeftMargin   float64
	RightMargin  float64
	Header       headerFooterPlan
	Footer       headerFooterPlan
}

// contentWidth is the horizontal space available to body content.
func (p renderPlan) contentWidth() float64 {
	return p.PageWidth - p.LeftMargin - p.RightMargin
}

type pageSetup struct {
	PageSize       string
	Orientation    string
	PageWidthMM    float64
	PageHeightMM   float64
	MarginTopMM    float64
	MarginRightMM  float64
	MarginBottomMM float64
	MarginLeftMM   float64
}

type headerFooterPlan struct {
	Enabled      bool
	Y            float64
	Align        string
	Font         string
	R            int
	G            int
	B            int
	TextTemplate string
}

var (
	h1Regexp        = regexp.MustCompile(`^\s*<h1[^>]*>(.*?)</h1>\s*$`)
	h2Regexp        = regexp.MustCompile(`^\s*<h2[^>]*>(.*?)</h2>\s*$`)
	h3Regexp        = regexp.MustCompile(`^\s*<h3[^>]*>(.*?)</h3>\s*$`)
	listItemRegexp  = regexp.MustCompile(`^\s*<li[^>]*>(.*?)</li>\s*$`)
	imgTagRegexp    = regexp.MustCompile(`<img[^>]*src=["']([^"']+)["'][^>]*>`)
	pTagRegexp      = regexp.MustCompile(`^\s*<p[^>]*>(.*?)</p>\s*$`)
	lineBreakRegexp = regexp.MustCompile(`(?i)<br\s*/?>`)
	tagStripRegexp  = regexp.MustCompile(`<[^>]+>`)
	tableRowRegexp  = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	tableCellRegexp = regexp.MustCompile(`(?is)<t[hd](?:\s[^>]*)?>(.*?)</t[hd]>`)
)

func RenderMarkdownToPDF(ctx context.Context, cfg RenderConfig) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("render cancelled: %w", ctx.Err())
	default:
	}

	raw, err := os.ReadFile(cfg.InputPath)
	if err != nil {
		return fmt.Errorf("read markdown: %w", err)
	}

	htmlRendered, err := markdownToHTML(raw)
	if err != nil {
		return fmt.Errorf("markdown render: %w", err)
	}

	setup, setupErr := resolvePageSetup(cfg)
	if setupErr != nil {
		return setupErr
	}

	orientation := pdfgen.Portrait
	if setup.Orientation == "L" {
		orientation = pdfgen.Landscape
	}
	pageFormat, formatOK := pdfgen.ParsePageFormat(setup.PageSize)
	if !formatOK {
		return fmt.Errorf("unsupported page size %q", setup.PageSize)
	}
	pdf, newErr := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitMillimeter),
		pdfgen.WithOrientation(orientation),
		pdfgen.WithPageFormat(pageFormat),
	)
	if newErr != nil {
		return fmt.Errorf("create pdf: %w", newErr)
	}
	pdf.SetCreator("FileForge")
	pdf.SetTitle(filepath.Base(cfg.InputPath))
	pdf.SetCustomMetadata("Generator", "FileForge")
	pdf.SetViewerPreferences(pdfgen.ViewerPreferences{
		FitWindow:       true,
		DisplayDocTitle: true,
	})

	plan := buildRenderPlan(cfg, setup)
	pdf.SetMargins(plan.LeftMargin, plan.TopMargin, plan.RightMargin)
	pdf.SetAutoPageBreak(true, plan.BottomMargin)

	installHeaderFooter(pdf, cfg, plan)
	if err := pdf.Err(); err != nil {
		return fmt.Errorf("render pdf: %w", err)
	}

	if err := pdf.AddPage(); err != nil {
		return fmt.Errorf("render pdf: %w", err)
	}
	if err := pdf.SetFont("Helvetica", "", defaultBodyFontSize); err != nil {
		return fmt.Errorf("render pdf: %w", err)
	}
	if err := drawHTMLApprox(ctx, pdf, htmlRendered, filepath.Dir(cfg.InputPath), plan); err != nil {
		return err
	}
	// pdfgen records drawing errors on the document and keeps returning them.
	// Surface them before creating an output file so failed renders fail fast.
	if err := pdf.Err(); err != nil {
		return fmt.Errorf("render pdf: %w", err)
	}

	select {
	case <-ctx.Done():
		return fmt.Errorf("render cancelled: %w", ctx.Err())
	default:
	}

	tempPath, tempErr := createSiblingTemp(cfg.OutputPath, ".pdf")
	if tempErr != nil {
		return fmt.Errorf("prepare pdf output: %w", tempErr)
	}
	published := false
	defer func() {
		if !published {
			_ = os.Remove(tempPath)
		}
	}()

	if err := pdf.OutputFileAndClose(tempPath); err != nil {
		return fmt.Errorf("write pdf: %w", err)
	}

	if err := fsx.ReplaceFile(tempPath, cfg.OutputPath); err != nil {
		return fmt.Errorf("publish pdf: %w", err)
	}
	published = true

	return nil
}

// createSiblingTemp creates a unique empty temporary file next to target with
// the given file suffix. The caller owns the returned path and must remove it
// when publication fails.
func createSiblingTemp(target, suffix string) (string, error) {
	dir := filepath.Dir(target)
	base := strings.TrimSuffix(filepath.Base(target), filepath.Ext(target))
	if strings.TrimSpace(base) == "" {
		base = "output"
	}

	file, err := os.CreateTemp(dir, "."+base+"-*"+suffix)
	if err != nil {
		return "", err
	}
	path := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}

	return path, nil
}

func markdownToHTML(markdown []byte) (string, error) {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM,
		),
		goldmark.WithRendererOptions(
			ghtml.WithUnsafe(),
		),
	)

	var builder strings.Builder
	if err := md.Convert(markdown, &builder); err != nil {
		return "", err
	}

	return builder.String(), nil
}

func installHeaderFooter(pdf *pdfgen.Document, cfg RenderConfig, plan renderPlan) {
	fileName := filepath.Base(cfg.InputPath)
	dateText := time.Now().Format("2006-01-02")

	pdf.SetHeaderFuncMode(func() {
		if !plan.Header.Enabled {
			return
		}

		pdf.SetY(plan.Header.Y)
		if err := pdf.SetFont(plan.Header.Font, "", headerFooterFontSize); err != nil {
			return
		}
		pdf.SetTextColor(pdfgen.RGB(uint8(plan.Header.R), uint8(plan.Header.G), uint8(plan.Header.B)))
		text := expandPlaceholders(plan.Header.TextTemplate, pdf.PageNo(), "{nb}", dateText, fileName)
		pdf.CellFormat(0, headerFooterLineMM, text, pdfgen.CellOptions{Align: pdfgen.Align(plan.Header.Align)})
		pdf.SetTextColor(pdfgen.Black)
	}, true)

	pdf.AliasNbPages("{nb}")
	pdf.SetFooterFunc(func() {
		if !plan.Footer.Enabled {
			return
		}

		pdf.SetY(plan.Footer.Y)
		if err := pdf.SetFont(plan.Footer.Font, "", headerFooterFontSize); err != nil {
			return
		}
		pdf.SetTextColor(pdfgen.RGB(uint8(plan.Footer.R), uint8(plan.Footer.G), uint8(plan.Footer.B)))
		text := expandPlaceholders(plan.Footer.TextTemplate, pdf.PageNo(), "{nb}", dateText, fileName)
		pdf.CellFormat(0, headerFooterLineMM, text, pdfgen.CellOptions{Align: pdfgen.Align(plan.Footer.Align)})
		pdf.SetTextColor(pdfgen.Black)
	})
}

func buildRenderPlan(cfg RenderConfig, setup pageSetup) renderPlan {
	plan := renderPlan{
		PageWidth:    setup.PageWidthMM,
		TopMargin:    setup.MarginTopMM,
		BottomMargin: setup.MarginBottomMM,
		LeftMargin:   setup.MarginLeftMM,
		RightMargin:  setup.MarginRightMM,
		Header:       buildHeaderPlan(cfg.Header),
		Footer:       buildFooterPlan(cfg.Footer),
	}

	if plan.Header.Enabled {
		topCandidate := plan.Header.Y + headerFooterLineMM + nonNegative(cfg.Header.MarginBottom)
		if topCandidate > plan.TopMargin {
			plan.TopMargin = topCandidate
		}
	}

	if plan.Footer.Enabled {
		// Footer.Y is negative (measured from the page bottom). The content
		// area must clear the footer line plus its own bottom offset.
		bottomCandidate := nonNegative(cfg.Footer.MarginBottom) + headerFooterLineMM
		if bottomCandidate > plan.BottomMargin {
			plan.BottomMargin = bottomCandidate
		}
	}

	return plan
}

func buildHeaderPlan(cfg HeaderFooterConfig) headerFooterPlan {
	r, g, b := colorRGB(cfg.Color)
	return headerFooterPlan{
		Enabled:      cfg.Enabled,
		Y:            nonNegative(cfg.MarginTop),
		Align:        toPDFAlign(cfg.Align),
		Font:         normalizeFont(cfg.Font),
		R:            r,
		G:            g,
		B:            b,
		TextTemplate: cfg.Text,
	}
}

func buildFooterPlan(cfg HeaderFooterConfig) headerFooterPlan {
	r, g, b := colorRGB(cfg.Color)
	return headerFooterPlan{
		Enabled:      cfg.Enabled,
		Y:            -(nonNegative(cfg.MarginBottom) + headerFooterLineMM),
		Align:        toPDFAlign(cfg.Align),
		Font:         normalizeFont(cfg.Font),
		R:            r,
		G:            g,
		B:            b,
		TextTemplate: cfg.Text,
	}
}

func nonNegative(v float64) float64 {
	if v < 0 {
		return 0
	}
	return v
}

// resolvePageSetup normalizes the render configuration into a concrete page
// setup. Empty values fall back to the documented defaults; invalid values
// return an error instead of silently producing a differently sized document.
func resolvePageSetup(cfg RenderConfig) (pageSetup, error) {
	pageSize, ok := NormalizePageSize(cfg.PageSize)
	if !ok {
		return pageSetup{}, fmt.Errorf("unsupported page size %q (use A4, Letter or Legal)", cfg.PageSize)
	}

	orientation, ok := NormalizeOrientation(cfg.Orientation)
	if !ok {
		return pageSetup{}, fmt.Errorf("unsupported orientation %q (use P or L)", cfg.Orientation)
	}

	dims := standardPageSizesMM[pageSize]
	width, height := dims[0], dims[1]
	if orientation == "L" {
		width, height = height, width
	}

	margins := [4]float64{cfg.MarginTopMM, cfg.MarginRightMM, cfg.MarginBottomMM, cfg.MarginLeftMM}
	if margins == [4]float64{} {
		margins = [4]float64{DefaultMarginTopMM, DefaultMarginRightMM, DefaultMarginBottomMM, DefaultMarginLeftMM}
	}

	names := [4]string{"top", "right", "bottom", "left"}
	for i, margin := range margins {
		if math.IsNaN(margin) || math.IsInf(margin, 0) || margin < 0 {
			return pageSetup{}, fmt.Errorf("margin %s must be a finite value >= 0", names[i])
		}
	}

	if margins[1]+margins[3] >= width {
		return pageSetup{}, fmt.Errorf("horizontal margins leave no content width on a %s page", pageSize)
	}
	if margins[0]+margins[2] >= height {
		return pageSetup{}, fmt.Errorf("vertical margins leave no content height on a %s page", pageSize)
	}

	return pageSetup{
		PageSize:       pageSize,
		Orientation:    orientation,
		PageWidthMM:    width,
		PageHeightMM:   height,
		MarginTopMM:    margins[0],
		MarginRightMM:  margins[1],
		MarginBottomMM: margins[2],
		MarginLeftMM:   margins[3],
	}, nil
}

// NormalizePageSize maps a user-provided page size to its canonical form.
// Empty input selects the default page size.
func NormalizePageSize(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return DefaultPageSize, true
	}

	for _, size := range []string{"A4", "Letter", "Legal"} {
		if strings.EqualFold(trimmed, size) {
			return size, true
		}
	}

	return "", false
}

// NormalizeOrientation maps a user-provided orientation to "P" (portrait) or
// "L" (landscape). Empty input selects the default orientation.
func NormalizeOrientation(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "":
		return DefaultOrientation, true
	case "p":
		return "P", true
	case "l":
		return "L", true
	default:
		return "", false
	}
}

func drawHTMLApprox(ctx context.Context, pdf *pdfgen.Document, htmlSource, baseDir string, layout renderPlan) error {
	lines := strings.Split(htmlSource, "\n")
	for index := 0; index < len(lines); index++ {
		line := lines[index]
		select {
		case <-ctx.Done():
			return fmt.Errorf("render cancelled: %w", ctx.Err())
		default:
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if strings.HasPrefix(strings.ToLower(trimmed), "<table") {
			var tableHTML strings.Builder
			for ; index < len(lines); index++ {
				tableHTML.WriteString(lines[index])
				tableHTML.WriteByte('\n')
				if strings.Contains(strings.ToLower(lines[index]), "</table>") {
					break
				}
			}
			if err := drawHTMLTable(pdf, tableHTML.String()); err != nil {
				return err
			}
			continue
		}

		if src, ok := extractImageSource(trimmed); ok {
			if err := drawImage(ctx, pdf, src, baseDir, layout); err != nil {
				return fmt.Errorf("image render failed (%s): %w", src, err)
			}
			continue
		}

		switch {
		case h1Regexp.MatchString(trimmed):
			if err := writeHeading(pdf, h1Regexp.ReplaceAllString(trimmed, "$1"), 18); err != nil {
				return err
			}
		case h2Regexp.MatchString(trimmed):
			if err := writeHeading(pdf, h2Regexp.ReplaceAllString(trimmed, "$1"), 15); err != nil {
				return err
			}
		case h3Regexp.MatchString(trimmed):
			if err := writeHeading(pdf, h3Regexp.ReplaceAllString(trimmed, "$1"), 13); err != nil {
				return err
			}
		case listItemRegexp.MatchString(trimmed):
			content := normalizeText(listItemRegexp.ReplaceAllString(trimmed, "$1"))
			if err := pdf.SetFont("Helvetica", "", defaultBodyFontSize); err != nil {
				return fmt.Errorf("render pdf: %w", err)
			}
			pdf.MultiCell(0, 5.5, "• "+content, pdfgen.MultiCellOptions{Align: pdfgen.AlignLeft})
		case pTagRegexp.MatchString(trimmed):
			content := normalizeText(pTagRegexp.ReplaceAllString(trimmed, "$1"))
			if err := pdf.SetFont("Helvetica", "", defaultBodyFontSize); err != nil {
				return fmt.Errorf("render pdf: %w", err)
			}
			pdf.MultiCell(0, 5.5, content, pdfgen.MultiCellOptions{Align: pdfgen.AlignLeft})
		case strings.HasPrefix(trimmed, "<"):
			content := normalizeText(trimmed)
			if content != "" {
				if err := pdf.SetFont("Helvetica", "", defaultBodyFontSize); err != nil {
					return fmt.Errorf("render pdf: %w", err)
				}
				pdf.MultiCell(0, 5.5, content, pdfgen.MultiCellOptions{Align: pdfgen.AlignLeft})
			}
		default:
			if err := pdf.SetFont("Helvetica", "", defaultBodyFontSize); err != nil {
				return fmt.Errorf("render pdf: %w", err)
			}
			pdf.MultiCell(0, 5.5, html.UnescapeString(trimmed), pdfgen.MultiCellOptions{Align: pdfgen.AlignLeft})
		}
	}

	if err := pdf.Err(); err != nil {
		return fmt.Errorf("render pdf: %w", err)
	}

	return nil
}

// drawHTMLTable renders a goldmark GFM table through pdfgen.Table. Header
// cells become the table header (repeated across pages), body rows become
// wrapped body cells, and nested inline markup is flattened to plain text.
func drawHTMLTable(pdf *pdfgen.Document, htmlSource string) error {
	rowMatches := tableRowRegexp.FindAllStringSubmatch(htmlSource, -1)
	if len(rowMatches) == 0 {
		return nil
	}
	parsedRows := make([][]string, 0, len(rowMatches))
	hasHeader := false
	for index, rowMatch := range rowMatches {
		cellMatches := tableCellRegexp.FindAllStringSubmatch(rowMatch[1], -1)
		values := make([]string, 0, len(cellMatches))
		for _, cellMatch := range cellMatches {
			values = append(values, normalizeText(cellMatch[1]))
		}
		if len(values) == 0 {
			continue
		}
		if index == 0 && strings.Contains(strings.ToLower(rowMatch[1]), "<th") {
			hasHeader = true
		}
		parsedRows = append(parsedRows, values)
	}
	if len(parsedRows) == 0 {
		return nil
	}

	var headers []string
	body := parsedRows
	if hasHeader {
		headers = parsedRows[0]
		body = parsedRows[1:]
	}

	style := pdfgen.DefaultTableStyle()
	style.FontFamily = "Helvetica"
	style.FontSize = 10
	style.HeaderFontSize = 10
	style.Padding = 1.5
	if err := pdf.Table(headers, body, pdfgen.TableOptions{
		Style:        &style,
		RepeatHeader: true,
	}); err != nil {
		return fmt.Errorf("table render: %w", err)
	}
	pdf.Ln(2)
	return nil
}

func writeHeading(pdf *pdfgen.Document, text string, size float64) error {
	if err := pdf.SetFont("Helvetica", "B", size); err != nil {
		return fmt.Errorf("render pdf: %w", err)
	}
	pdf.MultiCell(0, 7, normalizeText(text), pdfgen.MultiCellOptions{Align: pdfgen.AlignLeft})
	pdf.Ln(1)
	return nil
}

func drawImage(ctx context.Context, pdf *pdfgen.Document, src, baseDir string, layout renderPlan) error {
	select {
	case <-ctx.Done():
		return fmt.Errorf("render cancelled: %w", ctx.Err())
	default:
	}

	if isRemoteImageSource(src) {
		return drawRemoteImage(ctx, pdf, src, layout)
	}

	return drawLocalImage(pdf, src, baseDir, layout)
}

// drawLocalImage reads an image confined to baseDir through an os.Root. Paths
// that are empty, carry a URL scheme, or are absolute, traverse upwards or
// resolve through a symlink outside the document folder are rejected before
// any bytes are registered with pdfgen.
func drawLocalImage(pdf *pdfgen.Document, src, baseDir string, layout renderPlan) error {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return fmt.Errorf("image path is empty")
	}
	if hasScheme(trimmed) || strings.HasPrefix(trimmed, "//") {
		return fmt.Errorf("image URL scheme is not supported")
	}
	relative := filepath.FromSlash(trimmed)
	if filepath.IsAbs(relative) || !filepath.IsLocal(relative) {
		return fmt.Errorf("image outside the document folder")
	}

	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return fmt.Errorf("open document folder: %w", err)
	}
	defer func() {
		_ = root.Close()
	}()

	file, err := root.Open(relative)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("image not found")
		}
		if info, lstatErr := root.Lstat(relative); lstatErr == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("image outside the document folder")
		}
		return fmt.Errorf("open image: %w", err)
	}
	defer func() {
		_ = file.Close()
	}()

	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("stat image: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("image is not a regular file")
	}
	if info.Size() > maxLocalImageBytes {
		return fmt.Errorf("image is too large (max %d MiB)", maxLocalImageBytes>>20)
	}

	data, err := io.ReadAll(io.LimitReader(file, int64(maxLocalImageBytes)+1))
	if err != nil {
		return fmt.Errorf("read image: %w", err)
	}
	if int64(len(data)) > maxLocalImageBytes {
		return fmt.Errorf("image is too large (max %d MiB)", maxLocalImageBytes>>20)
	}

	imageType, ok := detectImageType(data)
	if !ok {
		return fmt.Errorf("image format is not supported")
	}

	resourceName := localImageResourceName(relative, data)
	imageOpts := pdfgen.ImageOptions{ImageType: pdfgen.ImageType(imageType), ReadDPI: true}
	if registerErr := pdf.RegisterImageOptionsReader(resourceName, imageOpts, bytes.NewReader(data)); registerErr != nil {
		return fmt.Errorf("register local image: %w", registerErr)
	}

	currentY := pdf.GetY()
	if imageErr := pdf.ImageOptions(resourceName, layout.LeftMargin, currentY+2, layout.contentWidth(), 0, false, imageOpts); imageErr != nil {
		return fmt.Errorf("draw local image: %w", imageErr)
	}
	pdf.Ln(65)
	return nil
}

func isRemoteImageSource(src string) bool {
	source := strings.ToLower(strings.TrimSpace(src))
	return strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://")
}

func drawRemoteImage(ctx context.Context, pdf *pdfgen.Document, src string, layout renderPlan) error {
	// Every FileForge request goes through netguard so it is recorded, and so
	// Offline mode blocks it before the dial.
	body, err := netguard.GetBytesWithClient(ctx, remoteImageHTTPClient, src, maxRemoteImageBytes)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("remote image download cancelled: %w", cancellationCause(ctx, err))
		}
		return fmt.Errorf("remote image download failed: %w", err)
	}

	if len(body) == 0 {
		return fmt.Errorf("remote image download returned empty body")
	}

	imageType, ok := detectImageType(body)
	if !ok {
		return fmt.Errorf("remote image format is not supported")
	}

	resourceName := remoteImageResourceName(src, body)
	imageOpts := pdfgen.ImageOptions{ImageType: pdfgen.ImageType(imageType), ReadDPI: true}
	if registerErr := pdf.RegisterImageOptionsReader(resourceName, imageOpts, bytes.NewReader(body)); registerErr != nil {
		return fmt.Errorf("register remote image: %w", registerErr)
	}

	currentY := pdf.GetY()
	if imageErr := pdf.ImageOptions(resourceName, layout.LeftMargin, currentY+2, layout.contentWidth(), 0, false, imageOpts); imageErr != nil {
		return fmt.Errorf("draw remote image: %w", imageErr)
	}
	pdf.Ln(65)

	return nil
}

func detectImageType(content []byte) (string, bool) {
	contentType := mimetype.Detect(content)
	switch contentType {
	case "image/png":
		return "png", true
	case "image/jpeg":
		return "jpg", true
	case "image/gif":
		return "gif", true
	default:
		return "", false
	}
}

func remoteImageResourceName(src string, content []byte) string {
	sum := sha1.Sum(append([]byte(src), content...))
	return fmt.Sprintf("remote-img-%x", sum)
}

func localImageResourceName(relative string, content []byte) string {
	sum := sha1.Sum(append([]byte(relative), content...))
	return fmt.Sprintf("local-img-%x", sum)
}

func cancellationCause(ctx context.Context, fallback error) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return fallback
}

func extractImageSource(line string) (string, bool) {
	match := imgTagRegexp.FindStringSubmatch(line)
	if len(match) >= 2 {
		return strings.TrimSpace(match[1]), true
	}

	if strings.HasPrefix(line, "![") {
		open := strings.Index(line, "(")
		close := strings.LastIndex(line, ")")
		if open >= 0 && close > open {
			return strings.TrimSpace(line[open+1 : close]), true
		}
	}

	return "", false
}

func normalizeText(content string) string {
	replacedBreaks := lineBreakRegexp.ReplaceAllString(content, "\n")
	noTags := tagStripRegexp.ReplaceAllString(replacedBreaks, "")
	decoded := html.UnescapeString(noTags)
	return strings.TrimSpace(decoded)
}

func expandPlaceholders(template string, page int, totalPages, dateText, fileName string) string {
	replacer := strings.NewReplacer(
		"{page}", strconv.Itoa(page),
		"{totalPages}", totalPages,
		"{date}", dateText,
		"{fileName}", fileName,
	)
	return replacer.Replace(template)
}

func colorRGB(hex string) (int, int, int) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(trimmed) != 6 {
		return 0, 0, 0
	}

	r, errR := strconv.ParseInt(trimmed[0:2], 16, 64)
	g, errG := strconv.ParseInt(trimmed[2:4], 16, 64)
	b, errB := strconv.ParseInt(trimmed[4:6], 16, 64)
	if errR != nil || errG != nil || errB != nil {
		return 0, 0, 0
	}

	return int(r), int(g), int(b)
}

func normalizeFont(font string) string {
	switch strings.ToLower(strings.TrimSpace(font)) {
	case "times":
		return "Times"
	case "courier":
		return "Courier"
	default:
		return "Helvetica"
	}
}

func toPDFAlign(align string) string {
	switch strings.ToLower(strings.TrimSpace(align)) {
	case "center":
		return "C"
	case "right":
		return "R"
	default:
		return "L"
	}
}
