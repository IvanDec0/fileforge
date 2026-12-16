package wordml

import (
	"strconv"

	"fileforge-desktop/docx/internal/core"
	"fileforge-desktop/docx/internal/ooxml"
)

func parseWidth(n *ooxml.Node) core.Width {
	if n == nil {
		return core.Width{}
	}
	w := core.Width{}
	if v, ok := n.WAttr("type"); ok {
		w.Type = core.TableWidthType(v)
	}
	if v, ok := parseIntAttr(n, "w"); ok {
		switch w.Type {
		case core.WidthPct:
			w.Value50th = v
			w.Percent = core.Percent(v)
		default:
			w.Twips = core.Twips(v)
			if w.Type == "" {
				w.Type = core.WidthDxa
			}
		}
	}
	return w
}

func widthNode(local string, w core.Width) *ooxml.Node {
	typ := w.Type
	if typ == "" {
		if w.Value50th != 0 || w.Percent != 0 {
			typ = core.WidthPct
		} else if w.Twips != 0 {
			typ = core.WidthDxa
		} else {
			typ = core.WidthAuto
		}
	}
	node := ooxml.W(local, ooxml.WAttr("w", strconv.Itoa(widthValue(w, typ))), ooxml.WAttr("type", string(typ)))
	return node
}

func widthValue(w core.Width, typ core.TableWidthType) int {
	if typ == core.WidthPct {
		if w.Value50th != 0 {
			return w.Value50th
		}
		return int(w.Percent)
	}
	return int(w.Twips)
}

func parseCellMargins(parent *ooxml.Node) *core.CellMargins {
	if parent == nil {
		return nil
	}
	node := parent.WChild("tcMar")
	if node == nil {
		return nil
	}
	margins := &core.CellMargins{}
	found := false
	set := func(local string, target *core.Width) {
		if child := node.WChild(local); child != nil {
			*target = parseWidth(child)
			found = true
		}
	}
	set("top", &margins.Top)
	set("left", &margins.Left)
	set("start", &margins.Left)
	set("bottom", &margins.Bottom)
	set("right", &margins.Right)
	set("end", &margins.Right)
	if !found {
		return nil
	}
	return margins
}

func parseCellMarginsNode(node *ooxml.Node) *core.CellMargins {
	if node == nil {
		return nil
	}
	margins := &core.CellMargins{}
	found := false
	set := func(local string, target *core.Width) {
		if child := node.WChild(local); child != nil {
			*target = parseWidth(child)
			found = true
		}
	}
	set("top", &margins.Top)
	set("left", &margins.Left)
	set("start", &margins.Left)
	set("bottom", &margins.Bottom)
	set("right", &margins.Right)
	set("end", &margins.Right)
	if !found {
		return nil
	}
	return margins
}

func buildCellMargins(parent *ooxml.Node, local string, margins *core.CellMargins) {
	if margins == nil {
		return
	}
	node := parent.Ch(ooxml.NSWord, local, nil)
	append := func(name string, w core.Width) {
		if w.Twips != 0 || w.Value50th != 0 || w.Percent != 0 || w.Type != "" {
			node.Add(widthNode(name, w))
		}
	}
	append("top", margins.Top)
	append("left", margins.Left)
	append("bottom", margins.Bottom)
	append("right", margins.Right)
	if len(node.Children) == 0 {
		parent.Detach(node)
	}
}

func parseTableProperties(n *ooxml.Node) core.TableProperties {
	var props core.TableProperties
	if n == nil {
		return props
	}
	if style := n.WChild("tblStyle"); style != nil {
		props.StyleID = style.Val()
	}
	if w := n.WChild("tblW"); w != nil {
		props.Width = parseWidth(w)
		props.HasWidth = true
	}
	if jc := n.WChild("jc"); jc != nil {
		props.Alignment = parseAlign(jc.Val())
		props.HasAlignment = true
	}
	if ind := n.WChild("tblInd"); ind != nil {
		if v, ok := parseTwips(ind, "w"); ok {
			props.Indent = v
		}
	}
	props.Borders = parseBorders(n.WChild("tblBorders"))
	if shd := n.WChild("shd"); shd != nil {
		props.Shading = parseShading(shd)
	}
	props.CellMargins = parseCellMarginsNode(n.WChild("tblCellMar"))
	if layout := n.WChild("tblLayout"); layout != nil {
		value, _ := layout.WAttr("type")
		if value == "" {
			value = layout.Val()
		}
		if value == "fixed" {
			props.Layout = core.TableLayoutFixed
		} else {
			props.Layout = core.TableLayoutAuto
		}
	}
	if look := n.WChild("tblLook"); look != nil {
		props.Look = parseTableLook(look)
	}
	if spacing := n.WChild("tblCellSpacing"); spacing != nil {
		if v, ok := parseTwips(spacing, "w"); ok {
			props.CellSpacing = v
		}
	}
	props.BidiVisual = parseOnOffChild(n, "bidiVisual")
	return props
}

func parseTableLook(n *ooxml.Node) core.TableLook {
	look := core.TableLook{}
	if v, ok := n.WAttr("val"); ok {
		look.Val = v
	}
	// Attributes may be "1"/"true"/"0" or val bitmask; preserve both.
	flag := func(attr string, target *bool) {
		if v, ok := n.WAttr(attr); ok {
			*target = v == "1" || v == "true" || v == "on"
		}
	}
	flag("firstRow", &look.FirstRow)
	flag("lastRow", &look.LastRow)
	flag("firstColumn", &look.FirstColumn)
	flag("lastColumn", &look.LastColumn)
	flag("noHBand", &look.NoHBand)
	flag("noVBand", &look.NoVBand)
	return look
}

func buildTableProperties(props core.TableProperties) *ooxml.Node {
	node := ooxml.W("tblPr")
	if props.StyleID != "" {
		node.Add(ooxml.W("tblStyle", ooxml.WAttr("val", props.StyleID)))
	}
	if props.HasWidth || props.Width != (core.Width{}) {
		node.Add(widthNode("tblW", props.Width))
	}
	if props.HasAlignment || props.Alignment != "" {
		node.Add(ooxml.W("jc", ooxml.WAttr("val", alignValue(props.Alignment))))
	}
	if props.Indent != 0 {
		node.Add(ooxml.W("tblInd", ooxml.WAttr("w", strconv.Itoa(int(props.Indent))), ooxml.WAttr("type", "dxa")))
	}
	if props.Borders != nil {
		appendBorders(node, "tblBorders", props.Borders)
	}
	if props.Shading != nil {
		appendShading(node, props.Shading)
	}
	if props.Layout != "" {
		val := "autofit"
		if props.Layout == core.TableLayoutFixed {
			val = "fixed"
		}
		node.Add(ooxml.W("tblLayout", ooxml.WAttr("type", val)))
	}
	buildCellMargins(node, "tblCellMar", props.CellMargins)
	if props.CellSpacing != 0 {
		node.Add(ooxml.W("tblCellSpacing", ooxml.WAttr("w", strconv.Itoa(int(props.CellSpacing))), ooxml.WAttr("type", "dxa")))
	}
	if props.BidiVisual {
		node.Add(ooxml.W("bidiVisual"))
	}
	look := props.Look
	if look.FirstRow || look.LastRow || look.FirstColumn || look.LastColumn || look.NoHBand || look.NoVBand || look.Val != "" {
		attrs := []ooxml.Attr{}
		if look.Val != "" {
			attrs = append(attrs, ooxml.WAttr("val", look.Val))
		}
		boolAttr := func(name string, value bool) {
			if value {
				attrs = append(attrs, ooxml.WAttr(name, "1"))
			}
		}
		boolAttr("firstRow", look.FirstRow)
		boolAttr("lastRow", look.LastRow)
		boolAttr("firstColumn", look.FirstColumn)
		boolAttr("lastColumn", look.LastColumn)
		boolAttr("noHBand", look.NoHBand)
		boolAttr("noVBand", look.NoVBand)
		node.Add(ooxml.W("tblLook", attrs...))
	}
	return node
}

func parseRowProperties(n *ooxml.Node) core.TableRowProperties {
	var props core.TableRowProperties
	if n == nil {
		return props
	}
	if height := n.WChild("trHeight"); height != nil {
		if v, ok := parseTwips(height, "val"); ok {
			props.Height = v
			props.HasHeight = true
		}
		if v, ok := height.WAttr("hRule"); ok {
			props.HeightRule = v
		}
	}
	props.Header = parseOnOffChild(n, "tblHeader")
	props.CantSplit = parseOnOffChild(n, "cantSplit")
	props.Hidden = parseOnOffChild(n, "hidden")
	if v, ok := parseIntAttr(n.WChild("gridBefore"), "val"); ok {
		props.GridBefore = v
	}
	if v, ok := parseIntAttr(n.WChild("gridAfter"), "val"); ok {
		props.GridAfter = v
	}
	return props
}

func buildRowProperties(props core.TableRowProperties) *ooxml.Node {
	node := ooxml.W("trPr")
	if props.CantSplit {
		node.Add(ooxml.W("cantSplit"))
	}
	if props.HasHeight || props.Height != 0 {
		attrs := []ooxml.Attr{ooxml.WAttr("val", strconv.Itoa(int(props.Height)))}
		if props.HeightRule != "" {
			attrs = append(attrs, ooxml.WAttr("hRule", props.HeightRule))
		}
		node.Add(ooxml.W("trHeight", attrs...))
	}
	if props.Header {
		node.Add(ooxml.W("tblHeader"))
	}
	if props.Hidden {
		node.Add(ooxml.W("hidden"))
	}
	if props.GridBefore != 0 {
		node.Add(ooxml.W("gridBefore", ooxml.WAttr("val", strconv.Itoa(props.GridBefore))))
	}
	if props.GridAfter != 0 {
		node.Add(ooxml.W("gridAfter", ooxml.WAttr("val", strconv.Itoa(props.GridAfter))))
	}
	if len(node.Children) == 0 {
		return nil
	}
	return node
}

func parseCellProperties(n *ooxml.Node) core.TableCellProperties {
	var props core.TableCellProperties
	if n == nil {
		return props
	}
	if w := n.WChild("tcW"); w != nil {
		props.Width = parseWidth(w)
		props.HasWidth = true
	}
	if span := n.WChild("gridSpan"); span != nil {
		if v, ok := parseInt(span.Val()); ok {
			props.GridSpan = v
		}
	}
	if vm := n.WChild("vMerge"); vm != nil {
		if v, ok := vm.WAttr("val"); ok && v != "" {
			if v == "restart" {
				props.VerticalMerge = core.VMergeRestart
			} else {
				props.VerticalMerge = core.VMergeContinue
			}
		} else {
			props.VerticalMerge = core.VMergeContinue
		}
	}
	props.Borders = parseBorders(n.WChild("tcBorders"))
	if shd := n.WChild("shd"); shd != nil {
		props.Shading = parseShading(shd)
	}
	props.Margins = parseCellMargins(n)
	if va := n.WChild("vAlign"); va != nil {
		props.VerticalAlign = parseValign(va.Val())
	}
	props.NoWrap = parseOnOffChild(n, "noWrap")
	if td := n.WChild("textDirection"); td != nil {
		props.TextDirection = td.Val()
	}
	return props
}

func buildCellProperties(props core.TableCellProperties) *ooxml.Node {
	node := ooxml.W("tcPr")
	if props.HasWidth || props.Width != (core.Width{}) {
		node.Add(widthNode("tcW", props.Width))
	}
	if props.GridSpan > 1 {
		node.Add(ooxml.W("gridSpan", ooxml.WAttr("val", strconv.Itoa(props.GridSpan))))
	}
	switch props.VerticalMerge {
	case core.VMergeRestart:
		node.Add(ooxml.W("vMerge", ooxml.WAttr("val", "restart")))
	case core.VMergeContinue:
		node.Add(ooxml.W("vMerge"))
	}
	if props.Borders != nil {
		appendBorders(node, "tcBorders", props.Borders)
	}
	if props.Shading != nil {
		appendShading(node, props.Shading)
	}
	buildCellMargins(node, "tcMar", props.Margins)
	if props.TextDirection != "" {
		node.Add(ooxml.W("textDirection", ooxml.WAttr("val", props.TextDirection)))
	}
	if props.VerticalAlign != "" {
		node.Add(ooxml.W("vAlign", ooxml.WAttr("val", string(props.VerticalAlign))))
	}
	if props.NoWrap {
		node.Add(ooxml.W("noWrap"))
	}
	if len(node.Children) == 0 {
		return nil
	}
	return node
}
