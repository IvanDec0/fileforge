package wordml

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/docx/internal/core"
	"fileforge-desktop/docx/internal/ooxml"
	"fileforge-desktop/docx/internal/opc"
)

const (
	relTypeHeader      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/header"
	relTypeFooter      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/footer"
	relTypeImage       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"
	relTypeHyperlink   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"
	relTypeStyles      = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles"
	relTypeNumbering   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering"
	relTypeSettings    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/settings"
	relTypeTheme       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme"
	relTypeFontTable   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/fontTable"
	relTypeWebSettings = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/webSettings"
	relTypeFootnotes   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/footnotes"
	relTypeEndnotes    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/endnotes"
	relTypeComments    = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments"
)

type headerFooterBinding struct {
	part     string
	relID    string
	isHeader bool
}

type writer struct {
	pkg            *opc.Package
	nextDocPr      int
	headerBindings map[*core.HeaderFooter]headerFooterBinding
}

func newWriter(pkg *opc.Package) *writer {
	if pkg == nil {
		pkg = opc.New()
	}
	return &writer{pkg: pkg, headerBindings: make(map[*core.HeaderFooter]headerFooterBinding)}
}

func (w *writer) nextDrawingID() int {
	w.nextDocPr++
	if w.nextDocPr <= 0 {
		w.nextDocPr = 1
	}
	return w.nextDocPr
}

func (w *writer) writeBlocks(blocks []core.Block, source string) ([]*ooxml.Node, error) {
	nodes := make([]*ooxml.Node, 0, len(blocks))
	for _, block := range blocks {
		switch b := block.(type) {
		case *core.Paragraph:
			if b == nil {
				continue
			}
			node, err := w.writeParagraph(b, source)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, node)
		case *core.Table:
			if b == nil {
				continue
			}
			node, err := w.writeTable(b, source)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, node)
		case *core.RawBlock:
			if b == nil || strings.TrimSpace(b.XML) == "" {
				continue
			}
			node, err := parseRawNode(b.XML)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, node)
		case *core.ContentControlBlock:
			if b == nil {
				continue
			}
			sdt, err := w.buildContentControl(b.Properties, func() ([]*ooxml.Node, error) {
				return w.writeBlocks(b.Blocks, source)
			})
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, sdt)
		default:
			if block != nil {
				return nil, fmt.Errorf("wordml: unsupported block type %T", block)
			}
		}
	}
	return nodes, nil
}

func (w *writer) writeParagraph(p *core.Paragraph, source string) (*ooxml.Node, error) {
	node := ooxml.W("p")
	if pPr := paragraphPropsNode(p.Properties, p.StyleID); pPr != nil {
		node.Add(pPr)
	}
	children, err := w.writeInlines(p.Content, source)
	if err != nil {
		return nil, err
	}
	node.Children = append(node.Children, children...)
	return node, nil
}

func (w *writer) writeInlines(inlines []core.Inline, source string) ([]*ooxml.Node, error) {
	nodes := make([]*ooxml.Node, 0, len(inlines))
	for _, inline := range inlines {
		switch item := inline.(type) {
		case *core.Run:
			if item == nil {
				continue
			}
			node, err := w.writeRun(item, source)
			if err != nil {
				return nil, err
			}
			if node != nil {
				nodes = append(nodes, node)
			}
		case *core.Field:
			if item == nil {
				continue
			}
			fieldNodes, err := w.writeField(item, source)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, fieldNodes...)
		case *core.Hyperlink:
			if item == nil {
				continue
			}
			link := ooxml.W("hyperlink")
			if item.URL != "" {
				relID := w.pkg.EnsureRelationship(source, relTypeHyperlink, item.URL, true)
				link.SetRAttr("id", relID)
			}
			if item.Anchor != "" {
				link.SetWAttr("anchor", item.Anchor)
			}
			if item.Tooltip != "" {
				link.SetWAttr("tooltip", item.Tooltip)
			}
			if item.History {
				link.SetWAttr("history", "1")
			}
			children, err := w.writeInlines(item.Content, source)
			if err != nil {
				return nil, err
			}
			link.Children = append(link.Children, children...)
			nodes = append(nodes, link)
		case *core.BookmarkStart:
			if item == nil {
				continue
			}
			name := item.Name
			if name == "" {
				name = fmt.Sprintf("bookmark%d", item.ID)
			}
			nodes = append(nodes, ooxml.W("bookmarkStart", ooxml.WAttr("id", strconv.Itoa(item.ID)), ooxml.WAttr("name", name)))
		case *core.BookmarkEnd:
			if item == nil {
				continue
			}
			nodes = append(nodes, ooxml.W("bookmarkEnd", ooxml.WAttr("id", strconv.Itoa(item.ID))))
		case *core.CommentRangeStart:
			if item != nil {
				nodes = append(nodes, ooxml.W("commentRangeStart", ooxml.WAttr("id", strconv.Itoa(item.ID))))
			}
		case *core.CommentRangeEnd:
			if item != nil {
				nodes = append(nodes, ooxml.W("commentRangeEnd", ooxml.WAttr("id", strconv.Itoa(item.ID))))
			}
		case *core.RawInline:
			if item == nil || strings.TrimSpace(item.XML) == "" {
				continue
			}
			node, err := parseRawNode(item.XML)
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, node)
		case *core.ContentControlInline:
			if item == nil {
				continue
			}
			sdt, err := w.buildContentControl(item.Properties, func() ([]*ooxml.Node, error) {
				return w.writeInlines(item.Content, source)
			})
			if err != nil {
				return nil, err
			}
			nodes = append(nodes, sdt)
		default:
			if inline != nil {
				return nil, fmt.Errorf("wordml: unsupported inline type %T", inline)
			}
		}
	}
	return nodes, nil
}

func (w *writer) writeRun(run *core.Run, source string) (*ooxml.Node, error) {
	node := ooxml.W("r")
	if rPr := runPropsNode(run.Properties); rPr != nil {
		node.Add(rPr)
	}
	for _, content := range run.Content {
		switch item := content.(type) {
		case core.Text:
			appendTextRunContent(node, item.Value, run.Deleted)
		case *core.Text:
			if item == nil {
				continue
			}
			appendTextRunContent(node, item.Value, run.Deleted)
		case core.Tab:
			if item.Alignment != "" || item.RelativeTo != "" || item.Leader != "" {
				tab := node.Add(ooxml.W("ptab"))
				if item.Alignment != "" {
					tab.SetWAttr("alignment", string(item.Alignment))
				}
				if item.RelativeTo != "" {
					tab.SetWAttr("relativeTo", item.RelativeTo)
				}
				if item.Leader != "" && item.Leader != core.LeaderNone {
					tab.SetWAttr("leader", string(item.Leader))
				}
			} else {
				node.Add(ooxml.W("tab"))
			}
		case *core.Tab:
			if item == nil {
				continue
			}
			if item.Alignment != "" || item.RelativeTo != "" || item.Leader != "" {
				tab := node.Add(ooxml.W("ptab"))
				if item.Alignment != "" {
					tab.SetWAttr("alignment", string(item.Alignment))
				}
				if item.RelativeTo != "" {
					tab.SetWAttr("relativeTo", item.RelativeTo)
				}
				if item.Leader != "" && item.Leader != core.LeaderNone {
					tab.SetWAttr("leader", string(item.Leader))
				}
			} else {
				node.Add(ooxml.W("tab"))
			}
		case core.Break:
			typ := item.Type
			if typ == "" {
				typ = core.BreakLine
			}
			node.Add(ooxml.W("br", ooxml.WAttr("type", string(typ))))
		case *core.Break:
			if item == nil {
				continue
			}
			typ := item.Type
			if typ == "" {
				typ = core.BreakLine
			}
			node.Add(ooxml.W("br", ooxml.WAttr("type", string(typ))))
		case core.NoBreakHyphen:
			node.Add(ooxml.W("noBreakHyphen"))
		case *core.NoBreakHyphen:
			if item != nil {
				node.Add(ooxml.W("noBreakHyphen"))
			}
		case core.SoftHyphen:
			node.Add(ooxml.W("softHyphen"))
		case *core.SoftHyphen:
			if item != nil {
				node.Add(ooxml.W("softHyphen"))
			}
		case core.Symbol:
			node.Add(ooxml.W("sym", ooxml.WAttr("font", item.Font), ooxml.WAttr("char", item.Char)))
		case *core.Symbol:
			if item != nil {
				node.Add(ooxml.W("sym", ooxml.WAttr("font", item.Font), ooxml.WAttr("char", item.Char)))
			}
		case core.FootnoteReference:
			node.Add(ooxml.W("footnoteReference", ooxml.WAttr("id", strconv.Itoa(item.ID))))
		case *core.FootnoteReference:
			if item != nil {
				node.Add(ooxml.W("footnoteReference", ooxml.WAttr("id", strconv.Itoa(item.ID))))
			}
		case core.EndnoteReference:
			node.Add(ooxml.W("endnoteReference", ooxml.WAttr("id", strconv.Itoa(item.ID))))
		case *core.EndnoteReference:
			if item != nil {
				node.Add(ooxml.W("endnoteReference", ooxml.WAttr("id", strconv.Itoa(item.ID))))
			}
		case core.CommentReference:
			node.Add(ooxml.W("commentReference", ooxml.WAttr("id", strconv.Itoa(item.ID))))
		case *core.CommentReference:
			if item != nil {
				node.Add(ooxml.W("commentReference", ooxml.WAttr("id", strconv.Itoa(item.ID))))
			}
		case *core.Image:
			if item == nil {
				continue
			}
			drawing, err := w.buildDrawing(item, source)
			if err != nil {
				return nil, err
			}
			node.Add(drawing)
		case *core.RawRunContent:
			if item == nil || strings.TrimSpace(item.XML) == "" {
				continue
			}
			rawNode, err := parseRawNode(item.XML)
			if err != nil {
				return nil, err
			}
			node.Add(rawNode)
		default:
			if content != nil {
				return nil, fmt.Errorf("wordml: unsupported run content type %T", content)
			}
		}
	}
	if run.Revision == nil && !run.Deleted {
		return node, nil
	}
	wrapperLocal := "ins"
	if run.Deleted {
		wrapperLocal = "del"
	}
	wrapper := ooxml.W(wrapperLocal)
	if run.Revision != nil {
		id := run.Revision.ID
		if id == "" {
			id = "1"
		}
		wrapper.SetWAttr("id", id)
		if run.Revision.Author != "" {
			wrapper.SetWAttr("author", run.Revision.Author)
		}
		if !run.Revision.Date.IsZero() {
			wrapper.SetWAttr("date", run.Revision.Date.Format(time.RFC3339))
		}
	} else {
		wrapper.SetWAttr("id", "1")
		wrapper.SetWAttr("author", "unknown")
	}
	wrapper.Add(node)
	return wrapper, nil
}

func appendTextRunContent(node *ooxml.Node, value string, deleted bool) {
	if value == "" {
		return
	}
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	parts := strings.Split(value, "\n")
	for i, part := range parts {
		if i > 0 {
			node.Add(ooxml.W("br"))
		}
		if part == "" {
			continue
		}
		local := "t"
		if deleted {
			local = "delText"
		}
		textNode := ooxml.W(local)
		textNode.Text = part
		if needsSpacePreserve(part) {
			textNode.SetAttr(ooxml.NSXML, "space", "preserve")
		}
		node.Add(textNode)
	}
}

func needsSpacePreserve(text string) bool {
	if text == "" {
		return false
	}
	return strings.TrimSpace(text) != text || strings.ContainsAny(text, "\t\n\r")
}

func (w *writer) writeField(field *core.Field, source string) ([]*ooxml.Node, error) {
	instruction := field.Instruction
	if instruction == "" && field.Type != "" {
		instruction = string(field.Type)
	}
	if field.Simple {
		node := ooxml.W("fldSimple", ooxml.WAttr("instr", instruction))
		if field.Dirty {
			node.SetWAttr("dirty", "true")
		}
		result, err := w.writeInlines(field.Result, source)
		if err != nil {
			return nil, err
		}
		node.Children = append(node.Children, result...)
		return []*ooxml.Node{node}, nil
	}
	var nodes []*ooxml.Node
	beginAttrs := []ooxml.Attr{ooxml.WAttr("fldCharType", "begin")}
	if field.Dirty {
		beginAttrs = append(beginAttrs, ooxml.WAttr("dirty", "true"))
	}
	if field.Locked {
		beginAttrs = append(beginAttrs, ooxml.WAttr("fldLock", "true"))
	}
	begin := ooxml.W("r")
	begin.Add(ooxml.W("fldChar", beginAttrs...))
	nodes = append(nodes, begin)
	instrRun := ooxml.W("r")
	instrNode := instrRun.Add(ooxml.W("instrText"))
	instrNode.Text = instruction
	instrNode.SetAttr(ooxml.NSXML, "space", "preserve")
	nodes = append(nodes, instrRun)
	separate := ooxml.W("r")
	separate.Add(ooxml.W("fldChar", ooxml.WAttr("fldCharType", "separate")))
	nodes = append(nodes, separate)
	result, err := w.writeInlines(field.Result, source)
	if err != nil {
		return nil, err
	}
	nodes = append(nodes, result...)
	end := ooxml.W("r")
	end.Add(ooxml.W("fldChar", ooxml.WAttr("fldCharType", "end")))
	nodes = append(nodes, end)
	return nodes, nil
}

func (w *writer) buildDrawing(img *core.Image, source string) (*ooxml.Node, error) {
	if img == nil || len(img.Data) == 0 {
		return nil, fmt.Errorf("%w: image has no data", core.ErrInvalidDocument)
	}
	kind := img.Kind
	if kind == "" {
		kind = SniffImageKind(img.Data, img.Filename)
	}
	w.pkg.SetDefaultType(kind.Extension(), kind.ContentType())
	if kind == core.ImageJPEG {
		w.pkg.SetDefaultType("jpg", kind.ContentType())
	}
	_, relID, err := w.pkg.AddMedia(source, img.Data, kind)
	if err != nil {
		return nil, err
	}
	cx, cy := img.Width, img.Height
	if cx == 0 || cy == 0 {
		pw, ph := img.PixelWidth, img.PixelHeight
		if pw == 0 || ph == 0 {
			pw, ph, _ = ImageDimensions(kind, img.Data)
		}
		if pw == 0 || ph == 0 {
			pw, ph = 1, 1
		}
		if cx == 0 {
			cx = core.EMU(int64(pw) * core.EMUPerPixel96)
		}
		if cy == 0 {
			cy = core.EMU(int64(ph) * core.EMUPerPixel96)
		}
	}
	id := w.nextDrawingID()
	name := fmt.Sprintf("Picture %d", id)
	docPrAttrs := []ooxml.Attr{ooxml.AttrPlain("id", strconv.Itoa(id)), ooxml.AttrPlain("name", name)}
	if img.AltText != "" {
		docPrAttrs = append(docPrAttrs, ooxml.AttrPlain("descr", img.AltText))
	}
	if img.Title != "" {
		docPrAttrs = append(docPrAttrs, ooxml.AttrPlain("title", img.Title))
	}

	var container *ooxml.Node
	if img.Position != nil {
		pos := img.Position
		behind := "0"
		if pos.BehindDoc {
			behind = "1"
		}
		locked := "0"
		if pos.Locked {
			locked = "1"
		}
		overlap := "1"
		if !pos.AllowOverlap {
			overlap = "0"
		}
		z := pos.ZOrder
		if z == 0 {
			z = 1
		}
		container = ooxml.WP("anchor",
			ooxml.AttrPlain("distT", "0"), ooxml.AttrPlain("distB", "0"),
			ooxml.AttrPlain("distL", "0"), ooxml.AttrPlain("distR", "0"),
			ooxml.AttrPlain("simplePos", "0"),
			ooxml.AttrPlain("relativeHeight", strconv.FormatUint(uint64(z), 10)),
			ooxml.AttrPlain("behindDoc", behind),
			ooxml.AttrPlain("locked", locked),
			ooxml.AttrPlain("layoutInCell", "1"),
			ooxml.AttrPlain("allowOverlap", overlap),
		)
		container.Add(ooxml.WP("simplePos", ooxml.AttrPlain("x", "0"), ooxml.AttrPlain("y", "0")))
		posH := container.Add(ooxml.WP("positionH", ooxml.AttrPlain("relativeFrom", string(pos.HorizontalRelative))))
		if pos.HorizontalAlign != "" {
			align := posH.Add(ooxml.WP("align"))
			align.Text = pos.HorizontalAlign
		} else {
			offset := posH.Add(ooxml.WP("posOffset"))
			offset.Text = strconv.FormatInt(int64(pos.HorizontalOffset), 10)
		}
		posV := container.Add(ooxml.WP("positionV", ooxml.AttrPlain("relativeFrom", string(pos.VerticalRelative))))
		if pos.VerticalAlign != "" {
			align := posV.Add(ooxml.WP("align"))
			align.Text = pos.VerticalAlign
		} else {
			offset := posV.Add(ooxml.WP("posOffset"))
			offset.Text = strconv.FormatInt(int64(pos.VerticalOffset), 10)
		}
		container.Add(ooxml.WP("extent", ooxml.AttrPlain("cx", strconv.FormatInt(int64(cx), 10)), ooxml.AttrPlain("cy", strconv.FormatInt(int64(cy), 10))))
		container.Add(ooxml.WP("effectExtent", ooxml.AttrPlain("l", "0"), ooxml.AttrPlain("t", "0"), ooxml.AttrPlain("r", "0"), ooxml.AttrPlain("b", "0")))
		wrapLocal := "wrapSquare"
		switch pos.Wrap {
		case core.WrapTight:
			wrapLocal = "wrapTight"
		case core.WrapThrough:
			wrapLocal = "wrapThrough"
		case core.WrapTopAndBottom:
			wrapLocal = "wrapTopAndBottom"
		case core.WrapNone:
			wrapLocal = "wrapNone"
		}
		if wrapLocal == "wrapNone" || wrapLocal == "wrapTopAndBottom" {
			container.Add(ooxml.WP(wrapLocal))
		} else {
			container.Add(ooxml.WP(wrapLocal, ooxml.AttrPlain("wrapText", "bothSides")))
		}
	} else {
		container = ooxml.WP("inline",
			ooxml.AttrPlain("distT", "0"), ooxml.AttrPlain("distB", "0"),
			ooxml.AttrPlain("distL", "0"), ooxml.AttrPlain("distR", "0"),
		)
		container.Add(ooxml.WP("extent", ooxml.AttrPlain("cx", strconv.FormatInt(int64(cx), 10)), ooxml.AttrPlain("cy", strconv.FormatInt(int64(cy), 10))))
		container.Add(ooxml.WP("effectExtent", ooxml.AttrPlain("l", "0"), ooxml.AttrPlain("t", "0"), ooxml.AttrPlain("r", "0"), ooxml.AttrPlain("b", "0")))
	}
	container.Add(ooxml.WP("docPr", docPrAttrs...))
	graphic := container.Ch(ooxml.NSDrawing, "graphic", nil)
	graphicData := graphic.Ch(ooxml.NSDrawing, "graphicData", []ooxml.Attr{ooxml.AttrPlain("uri", "http://schemas.openxmlformats.org/drawingml/2006/picture")})
	pic := graphicData.Ch(ooxml.NSPicture, "pic", nil)
	nvPicPr := pic.Ch(ooxml.NSPicture, "nvPicPr", nil)
	nvPicPr.Ch(ooxml.NSPicture, "cNvPr", docPrAttrs)
	nvPicPr.Ch(ooxml.NSPicture, "cNvPicPr", nil)
	blipFill := pic.Ch(ooxml.NSPicture, "blipFill", nil)
	blip := blipFill.Ch(ooxml.NSDrawing, "blip", nil)
	blip.SetRAttr("embed", relID)
	blipFill.Ch(ooxml.NSDrawing, "stretch", nil).Ch(ooxml.NSDrawing, "fillRect", nil)
	spPr := pic.Ch(ooxml.NSPicture, "spPr", nil)
	xfrmAttrs := []ooxml.Attr{}
	if img.Rotation != 0 {
		xfrmAttrs = append(xfrmAttrs, ooxml.AttrPlain("rot", strconv.FormatInt(int64(img.Rotation*60000+0.5), 10)))
	}
	if img.FlipH {
		xfrmAttrs = append(xfrmAttrs, ooxml.AttrPlain("flipH", "1"))
	}
	if img.FlipV {
		xfrmAttrs = append(xfrmAttrs, ooxml.AttrPlain("flipV", "1"))
	}
	xfrm := spPr.Ch(ooxml.NSDrawing, "xfrm", xfrmAttrs)
	xfrm.Ch(ooxml.NSDrawing, "off", []ooxml.Attr{ooxml.AttrPlain("x", "0"), ooxml.AttrPlain("y", "0")})
	xfrm.Ch(ooxml.NSDrawing, "ext", []ooxml.Attr{ooxml.AttrPlain("cx", strconv.FormatInt(int64(cx), 10)), ooxml.AttrPlain("cy", strconv.FormatInt(int64(cy), 10))})
	geom := spPr.Ch(ooxml.NSDrawing, "prstGeom", []ooxml.Attr{ooxml.AttrPlain("prst", "rect")})
	geom.Ch(ooxml.NSDrawing, "avLst", nil)
	drawing := ooxml.W("drawing")
	drawing.Add(container)
	return drawing, nil
}

func (w *writer) writeTable(table *core.Table, source string) (*ooxml.Node, error) {
	node := ooxml.W("tbl")
	node.Add(buildTableProperties(table.Properties))
	grid := ooxml.W("tblGrid")
	widths := append([]core.Twips(nil), table.Grid...)
	if len(widths) == 0 {
		cols := 0
		for _, row := range table.Rows {
			count := 0
			for _, cell := range row.Cells {
				span := cell.Properties.GridSpan
				if span < 1 {
					span = 1
				}
				count += span
			}
			if count > cols {
				cols = count
			}
		}
		widths = make([]core.Twips, cols)
		for i := range widths {
			widths[i] = core.Inches(1)
		}
	}
	for _, width := range widths {
		grid.Add(ooxml.W("gridCol", ooxml.WAttr("w", strconv.Itoa(int(width)))))
	}
	node.Add(grid)
	for _, row := range table.Rows {
		tr := node.Add(ooxml.W("tr"))
		if trPr := buildRowProperties(row.Properties); trPr != nil {
			tr.Add(trPr)
		}
		for _, cell := range row.Cells {
			tc := tr.Add(ooxml.W("tc"))
			if tcPr := buildCellProperties(cell.Properties); tcPr != nil {
				tc.Add(tcPr)
			}
			blocks := cell.Blocks
			if len(blocks) == 0 {
				blocks = []core.Block{&core.Paragraph{}}
			} else if _, isParagraph := blocks[len(blocks)-1].(*core.Paragraph); !isParagraph {
				blocks = append(append([]core.Block(nil), blocks...), &core.Paragraph{})
			}
			children, err := w.writeBlocks(blocks, source)
			if err != nil {
				return nil, err
			}
			tc.Children = append(tc.Children, children...)
		}
	}
	return node, nil
}

type sectionRefs struct {
	headerDefault headerFooterBinding
	headerFirst   headerFooterBinding
	headerEven    headerFooterBinding
	footerDefault headerFooterBinding
	footerFirst   headerFooterBinding
	footerEven    headerFooterBinding
}

func (w *writer) buildSectionProperties(section *core.Section, refs sectionRefs) *ooxml.Node {
	sect := ooxml.W("sectPr")
	addRef := func(local, typ string, binding headerFooterBinding) {
		if binding.relID == "" {
			return
		}
		ref := sect.Add(ooxml.W(local))
		ref.SetWAttr("type", typ)
		ref.SetRAttr("id", binding.relID)
	}
	addRef("headerReference", "default", refs.headerDefault)
	addRef("headerReference", "first", refs.headerFirst)
	addRef("headerReference", "even", refs.headerEven)
	addRef("footerReference", "default", refs.footerDefault)
	addRef("footerReference", "first", refs.footerFirst)
	addRef("footerReference", "even", refs.footerEven)
	breakType := section.BreakType
	if breakType == "" {
		breakType = core.SectionNextPage
	}
	sect.Add(ooxml.W("type", ooxml.WAttr("val", string(breakType))))
	pageSize := section.PageSize
	if pageSize.Width == 0 || pageSize.Height == 0 {
		pageSize = core.PageA4
	}
	pgSzAttrs := []ooxml.Attr{
		ooxml.WAttr("w", strconv.Itoa(int(pageSize.Width))),
		ooxml.WAttr("h", strconv.Itoa(int(pageSize.Height))),
	}
	if section.Orientation == core.Landscape {
		pgSzAttrs = append(pgSzAttrs, ooxml.WAttr("orient", "landscape"))
	} else if section.Orientation == core.Portrait {
		pgSzAttrs = append(pgSzAttrs, ooxml.WAttr("orient", "portrait"))
	}
	sect.Add(ooxml.W("pgSz", pgSzAttrs...))
	m := section.Margins
	sect.Add(ooxml.W("pgMar",
		ooxml.WAttr("top", strconv.Itoa(int(m.Top))),
		ooxml.WAttr("right", strconv.Itoa(int(m.Right))),
		ooxml.WAttr("bottom", strconv.Itoa(int(m.Bottom))),
		ooxml.WAttr("left", strconv.Itoa(int(m.Left))),
		ooxml.WAttr("header", strconv.Itoa(int(m.Header))),
		ooxml.WAttr("footer", strconv.Itoa(int(m.Footer))),
		ooxml.WAttr("gutter", strconv.Itoa(int(m.Gutter))),
	))
	if pn := section.PageNumbers; pn.HasStart || pn.Format != "" || pn.ChapterStyle != "" {
		attrs := []ooxml.Attr{}
		if pn.HasStart {
			attrs = append(attrs, ooxml.WAttr("start", strconv.Itoa(pn.Start)))
		}
		if pn.Format != "" {
			attrs = append(attrs, ooxml.WAttr("fmt", string(pn.Format)))
		}
		if pn.ChapterStyle != "" {
			attrs = append(attrs, ooxml.WAttr("chapStyle", pn.ChapterStyle))
		}
		if pn.ChapterSeparator != "" {
			attrs = append(attrs, ooxml.WAttr("chapSep", pn.ChapterSeparator))
		}
		sect.Add(ooxml.W("pgNumType", attrs...))
	}
	cols := section.Columns
	if cols.Count <= 0 {
		cols.Count = 1
		cols.Equal = true
	}
	colsAttrs := []ooxml.Attr{ooxml.WAttr("num", strconv.Itoa(cols.Count))}
	if cols.Space != 0 {
		colsAttrs = append(colsAttrs, ooxml.WAttr("space", strconv.Itoa(int(cols.Space))))
	}
	if !cols.Equal {
		colsAttrs = append(colsAttrs, ooxml.WAttr("equalWidth", "0"))
	}
	if cols.Separator {
		colsAttrs = append(colsAttrs, ooxml.WAttr("sep", "1"))
	}
	colsNode := sect.Add(ooxml.W("cols", colsAttrs...))
	for _, col := range cols.Columns {
		attrs := []ooxml.Attr{}
		if col.Width != 0 {
			attrs = append(attrs, ooxml.WAttr("w", strconv.Itoa(int(col.Width))))
		}
		if col.Space != 0 {
			attrs = append(attrs, ooxml.WAttr("space", strconv.Itoa(int(col.Space))))
		}
		colsNode.Add(ooxml.W("col", attrs...))
	}
	if section.VerticalAlign != "" {
		sect.Add(ooxml.W("vAlign", ooxml.WAttr("val", string(section.VerticalAlign))))
	}
	if section.NoEndnote {
		sect.Add(ooxml.W("noEndnote"))
	}
	if section.TitlePage {
		sect.Add(ooxml.W("titlePg"))
	}
	if section.Bidi {
		sect.Add(ooxml.W("bidi"))
	}
	if section.RTLGutter {
		sect.Add(ooxml.W("rtlGutter"))
	}
	if grid := section.DocGrid; grid != nil {
		attrs := []ooxml.Attr{}
		if grid.Type != "" {
			attrs = append(attrs, ooxml.WAttr("type", grid.Type))
		}
		if grid.LinePitch != 0 {
			attrs = append(attrs, ooxml.WAttr("linePitch", strconv.Itoa(int(grid.LinePitch))))
		}
		if grid.CharSpace != 0 {
			attrs = append(attrs, ooxml.WAttr("charSpace", strconv.Itoa(int(grid.CharSpace))))
		}
		sect.Add(ooxml.W("docGrid", attrs...))
	}
	return sect
}

func (w *writer) writeMainDocument(doc *core.Document, sectionsRefs []sectionRefs) ([]byte, error) {
	root := ooxml.W("document")
	body := root.Add(ooxml.W("body"))
	sections := doc.Sections
	if len(sections) == 0 {
		defaults := defaultSection()
		sections = []core.Section{defaults}
		sectionsRefs = []sectionRefs{{}}
	}
	for i := range sections {
		section := &sections[i]
		blocks, err := w.writeBlocks(section.Blocks, MainDocumentPart)
		if err != nil {
			return nil, err
		}
		sectNode := w.buildSectionProperties(section, sectionsRefs[i])
		if i == len(sections)-1 {
			body.Children = append(body.Children, blocks...)
			body.Add(sectNode)
			continue
		}
		// Attach the section break to the last paragraph's pPr when possible
		// rather than inventing an extra layout paragraph.
		if len(blocks) > 0 && blocks[len(blocks)-1].Local == "p" {
			last := blocks[len(blocks)-1]
			pPr := last.WChild("pPr")
			if pPr == nil {
				pPr = ooxml.W("pPr")
				last.Children = append([]*ooxml.Node{pPr}, last.Children...)
			}
			pPr.Add(sectNode)
			body.Children = append(body.Children, blocks...)
		} else {
			body.Children = append(body.Children, blocks...)
			brk := ooxml.W("p")
			pPr := brk.Add(ooxml.W("pPr"))
			pPr.Add(sectNode)
			body.Add(brk)
		}
	}
	return ooxml.Marshal(root), nil
}

func (w *writer) writeHeaderFooterPart(source string, headerFooter *core.HeaderFooter) ([]byte, error) {
	local := "ftr"
	if headerFooter.Type == "" {
		headerFooter.Type = core.HeaderFooterDefault
	}
	if headerFooter.IsHeader {
		local = "hdr"
	}
	root := ooxml.W(local)
	blocks, err := w.writeBlocks(headerFooter.Blocks, source)
	if err != nil {
		return nil, err
	}
	if len(blocks) == 0 {
		blocks = append(blocks, ooxml.W("p"))
	}
	root.Children = append(root.Children, blocks...)
	return ooxml.Marshal(root), nil
}

func normalizePartPath(value string) string {
	value = strings.TrimPrefix(strings.ReplaceAll(value, "\\", "/"), "/")
	if value == "" {
		return value
	}
	return path.Clean(value)
}

func parseRawNode(raw string) (*ooxml.Node, error) {
	node, err := ooxml.Parse([]byte(raw), ooxml.ParseLimits{MaxElements: 1_000_000, MaxDepth: 512})
	if err != nil {
		return nil, fmt.Errorf("%w: raw XML: %v", core.ErrInvalidDocument, err)
	}
	return node, nil
}

func (w *writer) buildContentControl(properties []string, content func() ([]*ooxml.Node, error)) (*ooxml.Node, error) {
	sdt := ooxml.W("sdt")
	for _, raw := range properties {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		node, err := parseRawNode(raw)
		if err != nil {
			return nil, err
		}
		sdt.Add(node)
	}
	sdtContent := sdt.Add(ooxml.W("sdtContent"))
	children, err := content()
	if err != nil {
		return nil, err
	}
	sdtContent.Children = append(sdtContent.Children, children...)
	return sdt, nil
}
