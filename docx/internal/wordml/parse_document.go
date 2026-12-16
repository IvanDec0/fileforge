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

type parseContext struct {
	pkg         *opc.Package
	limits      ooxml.ParseLimits
	mainPart    string
	headerCache map[string]*core.HeaderFooter
}

type fieldFrame struct {
	instruction strings.Builder
	phase       string // "instr" or "result"
	dirty       bool
	locked      bool
	result      []core.Inline
}

type paragraphParser struct {
	ctx       *parseContext
	source    string
	revision  *core.Revision
	deleted   bool
	paragraph *core.Paragraph
	frames    []*fieldFrame
}

func (pp *paragraphParser) emit(inline core.Inline) {
	if inline == nil {
		return
	}
	if len(pp.frames) > 0 {
		top := pp.frames[len(pp.frames)-1]
		if top.phase == "result" {
			top.result = append(top.result, inline)
			return
		}
		// Ignore result content while still reading instruction text.
		return
	}
	pp.paragraph.Content = append(pp.paragraph.Content, inline)
}

func (pp *paragraphParser) parseFieldChar(node *ooxml.Node) error {
	typ, _ := node.WAttr("fldCharType")
	switch typ {
	case "begin":
		frame := &fieldFrame{phase: "instr"}
		frame.dirty = parseOnOffAttr(node, "dirty")
		frame.locked = parseOnOffAttr(node, "fldLock")
		pp.frames = append(pp.frames, frame)
	case "separate":
		if len(pp.frames) > 0 {
			pp.frames[len(pp.frames)-1].phase = "result"
		}
	case "end":
		if len(pp.frames) == 0 {
			return nil
		}
		frame := pp.frames[len(pp.frames)-1]
		pp.frames = pp.frames[:len(pp.frames)-1]
		instruction := strings.TrimSpace(frame.instruction.String())
		field := &core.Field{
			Type:        inferFieldType(instruction),
			Instruction: instruction,
			Result:      frame.result,
			Dirty:       frame.dirty,
			Locked:      frame.locked,
		}
		pp.emit(field)
	}
	return nil
}

func inferFieldType(instr string) core.FieldType {
	fields := strings.Fields(strings.TrimSpace(instr))
	if len(fields) == 0 {
		return core.FieldCustom
	}
	name := strings.ToUpper(fields[0])
	return core.FieldType(name)
}

func (pp *paragraphParser) parseRun(node *ooxml.Node) error {
	props := parseRunProperties(node.WChild("rPr"))
	var content []core.RunContent
	flush := func() {
		if len(content) == 0 {
			return
		}
		pp.emit(&core.Run{
			Properties: props,
			Content:    content,
			Revision:   cloneRevision(pp.revision),
			Deleted:    pp.deleted,
		})
		content = nil
	}
	var process func(child *ooxml.Node) error
	process = func(child *ooxml.Node) error {
		if child.Space == ooxml.NSMarkupCompat && child.Local == "AlternateContent" {
			if branch := selectedAlternateBranch(child); branch != nil {
				for _, nested := range branch.Children {
					if err := process(nested); err != nil {
						return err
					}
				}
			} else if xml := fragmentXML(child); xml != "" {
				content = append(content, &core.RawRunContent{XML: xml})
			}
			return nil
		}
		if child.Space != ooxml.NSWord && child.Space != ooxml.NSMath {
			if xml := fragmentXML(child); xml != "" {
				content = append(content, &core.RawRunContent{XML: xml})
			}
			return nil
		}
		if child.Space == ooxml.NSMath {
			text := mathText(child)
			content = append(content, &core.RawRunContent{XML: fragmentXML(child), Text: text})
			return nil
		}
		switch child.Local {
		case "rPr":
			return nil
		case "fldChar":
			flush()
			return pp.parseFieldChar(child)
		case "instrText":
			if len(pp.frames) > 0 {
				pp.frames[len(pp.frames)-1].instruction.WriteString(child.TextContent())
			}
		case "t", "delText":
			if text := child.TextContent(); text != "" {
				content = append(content, core.Text{Value: text})
			}
		case "tab":
			content = append(content, core.Tab{})
		case "ptab":
			tab := core.Tab{}
			if v, ok := child.WAttr("alignment"); ok {
				tab.Alignment = core.TabAlignment(v)
			}
			if v, ok := child.WAttr("relativeTo"); ok {
				tab.RelativeTo = v
			}
			if v, ok := child.WAttr("leader"); ok {
				tab.Leader = core.TabLeader(v)
			}
			content = append(content, tab)
		case "br":
			typ := core.BreakLine
			if v, ok := child.WAttr("type"); ok {
				switch v {
				case "page":
					typ = core.BreakPage
				case "column":
					typ = core.BreakColumn
				default:
					typ = core.BreakLine
				}
			}
			content = append(content, core.Break{Type: typ})
		case "cr":
			content = append(content, core.Break{Type: core.BreakLine})
		case "noBreakHyphen":
			content = append(content, core.NoBreakHyphen{})
		case "softHyphen":
			content = append(content, core.SoftHyphen{})
		case "sym":
			font, _ := child.WAttr("font")
			char, _ := child.WAttr("char")
			content = append(content, core.Symbol{Font: font, Char: char})
		case "drawing":
			item, err := pp.ctx.parseDrawing(child, pp.source)
			if err != nil {
				return err
			}
			if item != nil {
				content = append(content, item)
			} else if xml := fragmentXML(child); xml != "" {
				content = append(content, &core.RawRunContent{XML: xml})
			}
		case "pict":
			item, err := pp.ctx.parseVMLImage(child, pp.source)
			if err == nil && item != nil {
				content = append(content, item)
			} else if xml := fragmentXML(child); xml != "" {
				content = append(content, &core.RawRunContent{XML: xml})
			}
		case "footnoteReference":
			if id, ok := parseIntAttr(child, "id"); ok {
				content = append(content, core.FootnoteReference{ID: id})
			}
		case "endnoteReference":
			if id, ok := parseIntAttr(child, "id"); ok {
				content = append(content, core.EndnoteReference{ID: id})
			}
		case "commentReference":
			if id, ok := parseIntAttr(child, "id"); ok {
				content = append(content, core.CommentReference{ID: id})
			}
		case "lastRenderedPageBreak", "proofErr", "commentRangeStart", "commentRangeEnd", "bookmarkStart", "bookmarkEnd":
			// Ignored inside runs; paragraph-level anchors are parsed
			// separately when present as paragraph children.
		default:
			if xml := fragmentXML(child); xml != "" {
				content = append(content, &core.RawRunContent{XML: xml})
			}
		}
		return nil
	}
	for _, child := range node.Children {
		if err := process(child); err != nil {
			return err
		}
	}
	flush()
	return nil
}

func cloneRevision(rev *core.Revision) *core.Revision {
	if rev == nil {
		return nil
	}
	copy := *rev
	return &copy
}

func (pp *paragraphParser) parseHyperlink(node *ooxml.Node) error {
	link := &core.Hyperlink{}
	link.Tooltip = node.AttrOrW("tooltip", "")
	link.History = parseOnOffAttr(node, "history")
	if anchor, ok := node.WAttr("anchor"); ok {
		link.Anchor = anchor
	}
	if rid, ok := node.RAttr("id"); ok && rid != "" {
		if rel, found := pp.ctx.pkg.RelationshipByID(pp.source, rid); found {
			if rel.External || strings.Contains(rel.Target, "://") || strings.HasPrefix(rel.Target, "mailto:") {
				link.URL = rel.Target
			} else if target, external, err := opc.ResolveTarget(pp.source, rel.Target, false); err == nil {
				if external {
					link.URL = target
				}
			}
		}
	}
	sub := &paragraphParser{ctx: pp.ctx, source: pp.source, revision: pp.revision, deleted: pp.deleted, paragraph: &core.Paragraph{}}
	if err := sub.parseNodes(node.Children); err != nil {
		return err
	}
	link.Content = sub.paragraph.Content
	pp.emit(link)
	return nil
}

func (pp *paragraphParser) parseSimpleField(node *ooxml.Node) error {
	instruction, _ := node.WAttr("instr")
	field := &core.Field{
		Type:        inferFieldType(instruction),
		Instruction: strings.TrimSpace(instruction),
		Simple:      true,
	}
	field.Dirty = parseOnOffAttr(node, "dirty")
	if field.Dirty {
		// fldSimple has no dirty attribute in older schemas; keep false unless
		// an extension producer added it.
	}
	sub := &paragraphParser{ctx: pp.ctx, source: pp.source, revision: pp.revision, deleted: pp.deleted, paragraph: &core.Paragraph{}}
	if err := sub.parseNodes(node.Children); err != nil {
		return err
	}
	field.Result = sub.paragraph.Content
	pp.emit(field)
	return nil
}

func (pp *paragraphParser) parseNodes(nodes []*ooxml.Node) error {
	for _, child := range nodes {
		if child.Space == ooxml.NSMarkupCompat && child.Local == "AlternateContent" {
			if branch := selectedAlternateBranch(child); branch != nil {
				if err := pp.parseNodes(branch.Children); err != nil {
					return err
				}
			} else if xml := fragmentXML(child); xml != "" {
				pp.emit(&core.RawInline{XML: xml})
			}
			continue
		}
		if child.Space == ooxml.NSMath || child.Local == "oMath" || child.Local == "oMathPara" {
			pp.emit(&core.RawInline{XML: fragmentXML(child), Text: mathText(child)})
			continue
		}
		if child.Space != ooxml.NSWord {
			if xml := fragmentXML(child); xml != "" {
				pp.emit(&core.RawInline{XML: xml})
			}
			continue
		}
		switch child.Local {
		case "pPr":
			continue
		case "r":
			if err := pp.parseRun(child); err != nil {
				return err
			}
		case "hyperlink":
			if err := pp.parseHyperlink(child); err != nil {
				return err
			}
		case "fldSimple":
			if err := pp.parseSimpleField(child); err != nil {
				return err
			}
		case "bookmarkStart":
			id, _ := parseIntAttr(child, "id")
			name, _ := child.WAttr("name")
			pp.emit(&core.BookmarkStart{ID: id, Name: name})
		case "bookmarkEnd":
			id, _ := parseIntAttr(child, "id")
			pp.emit(&core.BookmarkEnd{ID: id})
		case "commentRangeStart":
			id, _ := parseIntAttr(child, "id")
			pp.emit(&core.CommentRangeStart{ID: id})
		case "commentRangeEnd":
			id, _ := parseIntAttr(child, "id")
			pp.emit(&core.CommentRangeEnd{ID: id})
		case "ins", "moveTo":
			rev := parseRevision(child)
			oldRev, oldDel := pp.revision, pp.deleted
			pp.revision, pp.deleted = rev, false
			err := pp.parseNodes(child.Children)
			pp.revision, pp.deleted = oldRev, oldDel
			if err != nil {
				return err
			}
		case "del", "moveFrom":
			rev := parseRevision(child)
			oldRev, oldDel := pp.revision, pp.deleted
			pp.revision, pp.deleted = rev, true
			err := pp.parseNodes(child.Children)
			pp.revision, pp.deleted = oldRev, oldDel
			if err != nil {
				return err
			}
		case "sdt":
			cc := &core.ContentControlInline{Properties: contentControlProperties(child)}
			if content := child.WChild("sdtContent"); content != nil {
				sub := &paragraphParser{ctx: pp.ctx, source: pp.source, revision: pp.revision, deleted: pp.deleted, paragraph: &core.Paragraph{}}
				if err := sub.parseNodes(content.Children); err != nil {
					return err
				}
				cc.Content = sub.paragraph.Content
			}
			pp.emit(cc)
		case "smartTag", "customXml":
			if err := pp.parseNodes(child.Children); err != nil {
				return err
			}
		default:
			if xml := fragmentXML(child); xml != "" {
				pp.emit(&core.RawInline{XML: xml})
			}
		}
	}
	return nil
}

func parseRevision(node *ooxml.Node) *core.Revision {
	if node == nil {
		return nil
	}
	rev := &core.Revision{}
	if v, ok := node.WAttr("id"); ok {
		rev.ID = v
	}
	if v, ok := node.WAttr("author"); ok {
		rev.Author = v
	}
	if v, ok := node.WAttr("date"); ok {
		if t, err := parseW3CDate(v); err == nil {
			rev.Date = t
		}
	}
	return rev
}

func parseW3CDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	layouts := []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z", "2006-01-02T15:04:05", "2006-01-02"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q", value)
}

func (pp *paragraphParser) parse() (*core.Paragraph, error) {
	// Parent calls parseNodes after setting up paragraph properties.
	return pp.paragraph, nil
}

func (c *parseContext) parseParagraph(node *ooxml.Node, source string) (*core.Paragraph, *ooxml.Node, error) {
	paragraph := &core.Paragraph{Properties: core.ParagraphProperties{}}
	var sectPr *ooxml.Node
	if pPr := node.WChild("pPr"); pPr != nil {
		paragraph.StyleID = ""
		if style := pPr.WChild("pStyle"); style != nil {
			paragraph.StyleID = style.Val()
		}
		paragraph.Properties = parseParagraphProperties(pPr)
		sectPr = pPr.WChild("sectPr")
	}
	parser := &paragraphParser{ctx: c, source: source, paragraph: paragraph}
	if err := parser.parseNodes(node.Children); err != nil {
		return nil, nil, err
	}
	return paragraph, sectPr, nil
}

func (c *parseContext) parseBlocks(parent *ooxml.Node, source string) ([]core.Block, error) {
	var blocks []core.Block
	if parent == nil {
		return blocks, nil
	}
	for _, child := range parent.Children {
		if child.Space == ooxml.NSMarkupCompat && child.Local == "AlternateContent" {
			if branch := selectedAlternateBranch(child); branch != nil {
				synthetic := &ooxml.Node{Children: branch.Children}
				inner, err := c.parseBlocks(synthetic, source)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, inner...)
			} else if xml := fragmentXML(child); xml != "" {
				blocks = append(blocks, &core.RawBlock{XML: xml})
			}
			continue
		}
		if child.Space != ooxml.NSWord {
			if xml := fragmentXML(child); xml != "" {
				blocks = append(blocks, &core.RawBlock{XML: xml})
			}
			continue
		}
		switch child.Local {
		case "p":
			paragraph, _, err := c.parseParagraph(child, source)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, paragraph)
		case "tbl":
			table, err := c.parseTable(child, source)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, table)
		case "sdt":
			cc := &core.ContentControlBlock{Properties: contentControlProperties(child)}
			if content := child.WChild("sdtContent"); content != nil {
				inner, err := c.parseBlocks(content, source)
				if err != nil {
					return nil, err
				}
				cc.Blocks = inner
			}
			blocks = append(blocks, cc)
		case "customXml":
			inner, err := c.parseBlocks(child, source)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, inner...)
		case "sectPr":
			// Section properties are consumed by the document body parser.
		default:
			if xml := fragmentXML(child); xml != "" {
				blocks = append(blocks, &core.RawBlock{XML: xml})
			}
		}
	}
	return blocks, nil
}

func (c *parseContext) parseTable(node *ooxml.Node, source string) (*core.Table, error) {
	table := &core.Table{Properties: parseTableProperties(node.WChild("tblPr"))}
	if grid := node.WChild("tblGrid"); grid != nil {
		for _, col := range grid.WChildren("gridCol") {
			if w, ok := parseTwips(col, "w"); ok {
				table.Grid = append(table.Grid, w)
			} else {
				table.Grid = append(table.Grid, 0)
			}
		}
	}
	for _, rowNode := range node.WChildren("tr") {
		row := core.TableRow{Properties: parseRowProperties(rowNode.WChild("trPr"))}
		for _, cellNode := range rowNode.WChildren("tc") {
			cell := core.TableCell{Properties: parseCellProperties(cellNode.WChild("tcPr"))}
			blocks, err := c.parseBlocks(cellNode, source)
			if err != nil {
				return nil, err
			}
			if len(blocks) == 0 {
				blocks = append(blocks, &core.Paragraph{})
			}
			cell.Blocks = blocks
			row.Cells = append(row.Cells, cell)
		}
		table.Rows = append(table.Rows, row)
	}
	return table, nil
}

func (c *parseContext) parseDrawing(node *ooxml.Node, source string) (core.RunContent, error) {
	var container *ooxml.Node
	for _, child := range node.Children {
		if child.Local == "inline" || child.Local == "anchor" {
			container = child
			break
		}
	}
	if container == nil {
		return nil, nil
	}
	blip := findDescendant(container, ooxml.NSDrawing, "blip")
	if blip == nil {
		return nil, nil
	}
	relID, _ := blip.RAttr("embed")
	if relID == "" {
		relID, _ = blip.RAttr("link")
	}
	if relID == "" {
		return nil, nil
	}
	rel, ok := c.pkg.RelationshipByID(source, relID)
	if !ok || rel.External {
		return nil, nil
	}
	target, external, err := opc.ResolveTarget(source, rel.Target, false)
	if err != nil || external {
		return nil, nil
	}
	data, ok := c.pkg.Part(target)
	if !ok {
		return nil, nil
	}
	kind := SniffImageKind(data, c.pkg.ContentType(target))
	img := &core.Image{
		Kind:     kind,
		Data:     data,
		Filename: path.Base(target),
	}
	if pw, ph, ok := ImageDimensions(kind, data); ok {
		img.PixelWidth, img.PixelHeight = pw, ph
	}
	if extent := firstChildNS(container, ooxml.NSWordDrawing, "extent"); extent != nil {
		if cx, ok := parseIntAttr(extent, "cx"); ok {
			img.Width = core.EMU(int64(cx))
		}
		if cy, ok := parseIntAttr(extent, "cy"); ok {
			img.Height = core.EMU(int64(cy))
		}
	}
	if img.Width == 0 || img.Height == 0 {
		if img.PixelWidth > 0 && img.PixelHeight > 0 {
			img.Width = core.EMU(int64(img.PixelWidth) * core.EMUPerPixel96)
			img.Height = core.EMU(int64(img.PixelHeight) * core.EMUPerPixel96)
		}
	}
	if docPr := firstChildNS(container, ooxml.NSWordDrawing, "docPr"); docPr != nil {
		if v, ok := docPr.PlainAttr("descr"); ok {
			img.AltText = v
		} else if v, ok := docPr.WAttr("descr"); ok {
			img.AltText = v
		}
		if v, ok := docPr.PlainAttr("title"); ok {
			img.Title = v
		} else if v, ok := docPr.WAttr("title"); ok {
			img.Title = v
		}
	}
	if srcRect := findDescendant(container, ooxml.NSDrawing, "srcRect"); srcRect != nil {
		readCrop := func(attr string) float64 {
			if v, ok := srcRect.WAttr(attr); ok {
				if n, ok := parseInt(v); ok {
					return float64(n) / 100000.0
				}
			}
			return 0
		}
		img.CropLeft, img.CropTop, img.CropRight, img.CropBottom = readCrop("l"), readCrop("t"), readCrop("r"), readCrop("b")
	}
	if xfrm := findDescendant(container, ooxml.NSDrawing, "xfrm"); xfrm != nil {
		if v := attrPlainOrW(xfrm, "rot"); v != "" {
			if n, ok := parseInt(v); ok {
				img.Rotation = float64(n) / 60000.0
			}
		}
		img.FlipH = parseOnOffAttr(xfrm, "flipH")
		img.FlipV = parseOnOffAttr(xfrm, "flipV")
	}
	if container.Local == "anchor" {
		pos := &core.ImagePosition{
			BehindDoc:    parseOnOffAttr(container, "behindDoc"),
			Locked:       parseOnOffAttr(container, "locked"),
			AllowOverlap: true,
			ZOrder:       uint32(parseIntAttrDefault(container, "relativeHeight", 0)),
		}
		if posH := firstChildNS(container, ooxml.NSWordDrawing, "positionH"); posH != nil {
			rel := attrPlainOrW(posH, "relativeFrom")
			pos.HorizontalRelative = core.HorizontalRelative(rel)
			if offset := firstChildNS(posH, ooxml.NSWordDrawing, "posOffset"); offset != nil {
				if v, ok := parseInt(offset.TextContent()); ok {
					pos.HorizontalOffset = core.EMU(int64(v))
				}
			}
			if align := firstChildNS(posH, ooxml.NSWordDrawing, "align"); align != nil {
				pos.HorizontalAlign = strings.TrimSpace(align.TextContent())
			}
		}
		if posV := firstChildNS(container, ooxml.NSWordDrawing, "positionV"); posV != nil {
			rel := attrPlainOrW(posV, "relativeFrom")
			pos.VerticalRelative = core.VerticalRelative(rel)
			if offset := firstChildNS(posV, ooxml.NSWordDrawing, "posOffset"); offset != nil {
				if v, ok := parseInt(offset.TextContent()); ok {
					pos.VerticalOffset = core.EMU(int64(v))
				}
			}
			if align := firstChildNS(posV, ooxml.NSWordDrawing, "align"); align != nil {
				pos.VerticalAlign = strings.TrimSpace(align.TextContent())
			}
		}
		for _, child := range container.Children {
			if child.Space != ooxml.NSWordDrawing {
				continue
			}
			switch child.Local {
			case "wrapSquare":
				pos.Wrap = core.WrapSquare
			case "wrapTight":
				pos.Wrap = core.WrapTight
			case "wrapThrough":
				pos.Wrap = core.WrapThrough
			case "wrapTopAndBottom":
				pos.Wrap = core.WrapTopAndBottom
			case "wrapNone":
				pos.Wrap = core.WrapNone
			}
		}
		if pos.Wrap == "" {
			pos.Wrap = core.WrapSquare
		}
		img.Position = pos
	}
	return img, nil
}

func (c *parseContext) parseVMLImage(node *ooxml.Node, source string) (core.RunContent, error) {
	imageData := findDescendantAny(node, "imagedata")
	if imageData == nil {
		return nil, nil
	}
	relID, _ := imageData.RAttr("id")
	if relID == "" {
		if v, ok := imageData.Attr(ooxml.NSOffice, "relid"); ok {
			relID = v
		}
	}
	if relID == "" {
		return nil, nil
	}
	rel, ok := c.pkg.RelationshipByID(source, relID)
	if !ok || rel.External {
		return nil, nil
	}
	target, external, err := opc.ResolveTarget(source, rel.Target, false)
	if err != nil || external {
		return nil, nil
	}
	data, ok := c.pkg.Part(target)
	if !ok {
		return nil, nil
	}
	img := &core.Image{Kind: SniffImageKind(data, c.pkg.ContentType(target)), Data: data, Filename: path.Base(target)}
	if pw, ph, ok := ImageDimensions(img.Kind, data); ok {
		img.PixelWidth, img.PixelHeight = pw, ph
		img.Width = core.EMU(int64(pw) * core.EMUPerPixel96)
		img.Height = core.EMU(int64(ph) * core.EMUPerPixel96)
	}
	return img, nil
}

func findDescendant(node *ooxml.Node, space, local string) *ooxml.Node {
	if node == nil {
		return nil
	}
	for _, child := range node.Children {
		if child.Local == local && (space == "" || child.Space == space) {
			return child
		}
		if found := findDescendant(child, space, local); found != nil {
			return found
		}
	}
	return nil
}

func findDescendantAny(node *ooxml.Node, local string) *ooxml.Node {
	if node == nil {
		return nil
	}
	for _, child := range node.Children {
		if child.Local == local {
			return child
		}
		if found := findDescendantAny(child, local); found != nil {
			return found
		}
	}
	return nil
}

func firstChildNS(node *ooxml.Node, space, local string) *ooxml.Node {
	if node == nil {
		return nil
	}
	return node.Child(space, local)
}

func attrPlainOrW(n *ooxml.Node, local string) string {
	if n == nil {
		return ""
	}
	if v, ok := n.WAttr(local); ok && v != "" {
		return v
	}
	if v, ok := n.PlainAttr(local); ok {
		return v
	}
	return ""
}

func parseIntAttrDefault(n *ooxml.Node, attr string, fallback int) int {
	if v, ok := parseIntAttr(n, attr); ok {
		return v
	}
	return fallback
}

func defaultSection() core.Section {
	cfg := core.DefaultConfig()
	return core.Section{
		BreakType:   core.SectionNextPage,
		PageSize:    cfg.PageSize,
		Orientation: cfg.Orientation,
		Margins:     cfg.Margins,
		Columns:     core.SectionColumns{Count: 1, Equal: true},
	}
}

func (c *parseContext) parseSectPr(node *ooxml.Node, source string) (core.Section, error) {
	section := defaultSection()
	if node == nil {
		return section, nil
	}
	if typ := node.WChild("type"); typ != nil {
		if v := typ.Val(); v != "" {
			section.BreakType = core.SectionBreakType(v)
		}
	}
	if pgSz := node.WChild("pgSz"); pgSz != nil {
		w, wok := parseTwips(pgSz, "w")
		h, hok := parseTwips(pgSz, "h")
		if wok {
			section.PageSize.Width = w
		}
		if hok {
			section.PageSize.Height = h
		}
		if v, ok := pgSz.WAttr("orient"); ok {
			if v == "landscape" {
				section.Orientation = core.Landscape
			} else {
				section.Orientation = core.Portrait
			}
		}
	}
	if pgMar := node.WChild("pgMar"); pgMar != nil {
		if v, ok := parseTwips(pgMar, "top"); ok {
			section.Margins.Top = v
		}
		if v, ok := parseTwips(pgMar, "right"); ok {
			section.Margins.Right = v
		}
		if v, ok := parseTwips(pgMar, "bottom"); ok {
			section.Margins.Bottom = v
		}
		if v, ok := parseTwips(pgMar, "left"); ok {
			section.Margins.Left = v
		}
		if v, ok := parseTwips(pgMar, "header"); ok {
			section.Margins.Header = v
		}
		if v, ok := parseTwips(pgMar, "footer"); ok {
			section.Margins.Footer = v
		}
		if v, ok := parseTwips(pgMar, "gutter"); ok {
			section.Margins.Gutter = v
		}
	}
	if cols := node.WChild("cols"); cols != nil {
		col := core.SectionColumns{Equal: true}
		col.Count = parseIntAttrDefault(cols, "num", 1)
		if v, ok := parseTwips(cols, "space"); ok {
			col.Space = v
		}
		if v, ok := cols.WAttr("equalWidth"); ok {
			col.Equal = v != "0" && v != "false"
		}
		col.Separator = parseOnOffAttr(cols, "sep")
		for _, child := range cols.WChildren("col") {
			cw := core.ColumnWidth{}
			if v, ok := parseTwips(child, "w"); ok {
				cw.Width = v
			}
			if v, ok := parseTwips(child, "space"); ok {
				cw.Space = v
			}
			col.Columns = append(col.Columns, cw)
		}
		section.Columns = col
	}
	if va := node.WChild("vAlign"); va != nil {
		section.VerticalAlign = parseValign(va.Val())
	}
	section.Bidi = parseOnOffChild(node, "bidi")
	section.RTLGutter = parseOnOffChild(node, "rtlGutter")
	section.TitlePage = parseOnOffChild(node, "titlePg")
	section.NoEndnote = parseOnOffChild(node, "noEndnote")
	if pgNum := node.WChild("pgNumType"); pgNum != nil {
		if v, ok := parseIntAttr(pgNum, "start"); ok {
			section.PageNumbers.Start = v
			section.PageNumbers.HasStart = true
		}
		if v, ok := pgNum.WAttr("fmt"); ok {
			section.PageNumbers.Format = core.PageNumberFormat(v)
		}
		if v, ok := pgNum.WAttr("chapStyle"); ok {
			section.PageNumbers.ChapterStyle = v
		}
		if v, ok := pgNum.WAttr("chapSep"); ok {
			section.PageNumbers.ChapterSeparator = v
		}
	}
	if grid := node.WChild("docGrid"); grid != nil {
		g := &core.DocGrid{}
		if v, ok := grid.WAttr("type"); ok {
			g.Type = v
		}
		if v, ok := parseTwips(grid, "linePitch"); ok {
			g.LinePitch = v
		}
		if v, ok := parseTwips(grid, "charSpace"); ok {
			g.CharSpace = v
		}
		section.DocGrid = g
	}
	for _, ref := range node.WChildren("headerReference") {
		hf, err := c.parseHeaderFooterReference(ref, source, true)
		if err != nil {
			return section, err
		}
		if hf == nil {
			continue
		}
		switch hf.Type {
		case core.HeaderFooterFirst:
			section.HeaderFirst = hf
		case core.HeaderFooterEven:
			section.HeaderEven = hf
		default:
			section.HeaderDefault = hf
		}
	}
	for _, ref := range node.WChildren("footerReference") {
		hf, err := c.parseHeaderFooterReference(ref, source, false)
		if err != nil {
			return section, err
		}
		if hf == nil {
			continue
		}
		switch hf.Type {
		case core.HeaderFooterFirst:
			section.FooterFirst = hf
		case core.HeaderFooterEven:
			section.FooterEven = hf
		default:
			section.FooterDefault = hf
		}
	}
	return section, nil
}

func (c *parseContext) parseHeaderFooterReference(ref *ooxml.Node, source string, isHeader bool) (*core.HeaderFooter, error) {
	typ := core.HeaderFooterDefault
	if v, ok := ref.WAttr("type"); ok && v != "" {
		typ = core.HeaderFooterType(v)
	}
	rid, ok := ref.RAttr("id")
	if !ok || rid == "" {
		return nil, nil
	}
	rel, found := c.pkg.RelationshipByID(source, rid)
	if !found || rel.External {
		return nil, nil
	}
	target, external, err := opc.ResolveTarget(source, rel.Target, false)
	if err != nil || external {
		return nil, nil
	}
	if cached, ok := c.headerCache[target]; ok {
		return cached, nil
	}
	data, ok := c.pkg.Part(target)
	if !ok {
		return nil, nil
	}
	root, err := ooxml.Parse(data, c.limits)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", target, err)
	}
	blocks, err := c.parseBlocks(root, target)
	if err != nil {
		return nil, err
	}
	hf := &core.HeaderFooter{IsHeader: isHeader, Type: typ, Blocks: blocks}
	c.headerCache[target] = hf
	return hf, nil
}

func (c *parseContext) parseDocumentBody(root *ooxml.Node, source string) ([]core.Section, error) {
	if root == nil || root.Local != "document" {
		return nil, formatError("word/document.xml", "unexpected root element")
	}
	body := root.WChild("body")
	if body == nil {
		return nil, formatError("word/document.xml", "missing body")
	}
	var sections []core.Section
	var current []core.Block
	var finalSect *ooxml.Node
	for _, child := range body.Children {
		if child.Space == ooxml.NSMarkupCompat && child.Local == "AlternateContent" {
			if branch := selectedAlternateBranch(child); branch != nil {
				synthetic := &ooxml.Node{Children: branch.Children}
				inner, err := c.parseBlocks(synthetic, source)
				if err != nil {
					return nil, err
				}
				current = append(current, inner...)
			} else if xml := fragmentXML(child); xml != "" {
				current = append(current, &core.RawBlock{XML: xml})
			}
			continue
		}
		if child.Space != ooxml.NSWord {
			if xml := fragmentXML(child); xml != "" {
				current = append(current, &core.RawBlock{XML: xml})
			}
			continue
		}
		switch child.Local {
		case "p":
			paragraph, sectPr, err := c.parseParagraph(child, source)
			if err != nil {
				return nil, err
			}
			current = append(current, paragraph)
			if sectPr != nil {
				section, err := c.parseSectPr(sectPr, source)
				if err != nil {
					return nil, err
				}
				section.Blocks = current
				sections = append(sections, section)
				current = nil
			}
		case "tbl":
			table, err := c.parseTable(child, source)
			if err != nil {
				return nil, err
			}
			current = append(current, table)
		case "sdt":
			cc := &core.ContentControlBlock{Properties: contentControlProperties(child)}
			if content := child.WChild("sdtContent"); content != nil {
				inner, err := c.parseBlocks(content, source)
				if err != nil {
					return nil, err
				}
				cc.Blocks = inner
			}
			current = append(current, cc)
		case "sectPr":
			finalSect = child
		case "customXml":
			inner, err := c.parseBlocks(child, source)
			if err != nil {
				return nil, err
			}
			current = append(current, inner...)
		default:
			if xml := fragmentXML(child); xml != "" {
				current = append(current, &core.RawBlock{XML: xml})
			}
		}
	}
	if finalSect != nil || len(current) > 0 || len(sections) == 0 {
		section, err := c.parseSectPr(finalSect, source)
		if err != nil {
			return nil, err
		}
		section.Blocks = current
		sections = append(sections, section)
	}
	// Header/footer inheritance: sections without an explicit reference inherit
	// the nearest previous section's variant (WordprocessingML §17.10.5).
	for i := 1; i < len(sections); i++ {
		prev := &sections[i-1]
		cur := &sections[i]
		if cur.HeaderDefault == nil {
			cur.HeaderDefault = prev.HeaderDefault
		}
		if cur.HeaderFirst == nil {
			cur.HeaderFirst = prev.HeaderFirst
		}
		if cur.HeaderEven == nil {
			cur.HeaderEven = prev.HeaderEven
		}
		if cur.FooterDefault == nil {
			cur.FooterDefault = prev.FooterDefault
		}
		if cur.FooterFirst == nil {
			cur.FooterFirst = prev.FooterFirst
		}
		if cur.FooterEven == nil {
			cur.FooterEven = prev.FooterEven
		}
	}
	return sections, nil
}

func parseIntAttrValue(n *ooxml.Node, attr string) int {
	if v, ok := parseIntAttr(n, attr); ok {
		return v
	}
	return 0
}

func parseEMUString(n *ooxml.Node) core.EMU {
	if n == nil {
		return 0
	}
	v, _ := strconv.ParseInt(strings.TrimSpace(n.TextContent()), 10, 64)
	return core.EMU(v)
}
