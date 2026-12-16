// Package wordml parses and serializes the WordprocessingML parts of a DOCX
// package into the library's domain model.
package wordml

import (
	"fmt"
	"strconv"
	"strings"

	"fileforge-desktop/docx/internal/core"
	"fileforge-desktop/docx/internal/ooxml"
)

func parseInt(value string) (int, bool) {
	v := strings.TrimSpace(value)
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		f, ferr := strconv.ParseFloat(v, 64)
		if ferr != nil {
			return 0, false
		}
		return int(f), true
	}
	return n, true
}

func parseTwips(n *ooxml.Node, attr string) (core.Twips, bool) {
	if n == nil {
		return 0, false
	}
	v, ok := n.WAttr(attr)
	if !ok {
		v, ok = n.PlainAttr(attr)
	}
	if !ok {
		return 0, false
	}
	parsed, ok := parseInt(v)
	return core.Twips(parsed), ok
}

func parseHalfPoints(n *ooxml.Node, attr string) (core.HalfPoints, bool) {
	v, ok := parseTwips(n, attr)
	return core.HalfPoints(v), ok
}

func parseOnOff(n *ooxml.Node) bool {
	if n == nil {
		return false
	}
	return n.OnOff()
}

func parseOnOffChild(parent *ooxml.Node, local string) bool {
	if parent == nil {
		return false
	}
	child := parent.WChild(local)
	if child == nil {
		return false
	}
	return parseOnOff(child)
}

func parseAlign(value string) core.Alignment {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "left", "start":
		return core.AlignLeft
	case "center":
		return core.AlignCenter
	case "right", "end":
		return core.AlignRight
	case "both", "justify":
		return core.AlignJustify
	case "distribute":
		return core.AlignDistribute
	default:
		return core.Alignment(strings.ToLower(strings.TrimSpace(value)))
	}
}

func alignValue(a core.Alignment) string {
	switch a {
	case core.AlignJustify:
		return "both"
	default:
		return string(a)
	}
}

func parseValign(value string) core.Valign {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "top":
		return core.ValignTop
	case "center":
		return core.ValignCenter
	case "bottom":
		return core.ValignBottom
	case "baseline":
		return core.ValignBaseline
	case "superscript":
		return core.ValignSuperscript
	case "subscript":
		return core.ValignSubscript
	default:
		return core.Valign(strings.ToLower(strings.TrimSpace(value)))
	}
}

func parseColorSpec(n *ooxml.Node) core.ColorSpec {
	if n == nil {
		return core.ColorSpec{}
	}
	spec := core.ColorSpec{}
	if v, ok := n.WAttr("val"); ok {
		if strings.EqualFold(v, "auto") {
			spec.Color = core.Color{Auto: true}
			spec.Set = true
		} else if color, err := core.Hex(v); err == nil {
			spec.Color = color
			spec.Set = true
		}
	}
	if v, ok := n.WAttr("themeColor"); ok {
		spec.Theme = core.ThemeColor(strings.ToLower(v))
	}
	if v, ok := n.WAttr("themeTint"); ok {
		spec.ThemeTint = strings.ToUpper(v)
	}
	if v, ok := n.WAttr("themeShade"); ok {
		spec.ThemeShade = strings.ToUpper(v)
	}
	return spec
}

func parseColorSpecAttr(n *ooxml.Node, attr string, themeAttr string) core.ColorSpec {
	if n == nil {
		return core.ColorSpec{}
	}
	spec := core.ColorSpec{}
	if v, ok := n.WAttr(attr); ok && v != "" {
		if strings.EqualFold(v, "auto") {
			spec.Color = core.Color{Auto: true}
			spec.Set = true
		} else if color, err := core.Hex(v); err == nil {
			spec.Color = color
			spec.Set = true
		}
	}
	if themeAttr != "" {
		if v, ok := n.WAttr(themeAttr); ok && v != "" {
			spec.Theme = core.ThemeColor(strings.ToLower(v))
		}
	}
	if v, ok := n.WAttr("themeTint"); ok {
		spec.ThemeTint = strings.ToUpper(v)
	}
	if v, ok := n.WAttr("themeShade"); ok {
		spec.ThemeShade = strings.ToUpper(v)
	}
	return spec
}

func buildColorAttrs(node *ooxml.Node, attr, themeAttr string, spec core.ColorSpec) {
	if node == nil {
		return
	}
	if spec.Theme != "" {
		node.SetWAttr("themeColor", string(spec.Theme))
		if spec.ThemeTint != "" {
			node.SetWAttr("themeTint", spec.ThemeTint)
		}
		if spec.ThemeShade != "" {
			node.SetWAttr("themeShade", spec.ThemeShade)
		}
	} else if spec.Set || spec.Color.Auto || spec.Color != (core.Color{}) {
		if spec.Color.Auto {
			node.SetWAttr(attr, "auto")
		} else {
			node.SetWAttr(attr, spec.Color.HexString())
		}
	}
}

func parseBorder(n *ooxml.Node) core.Border {
	if n == nil {
		return core.Border{}
	}
	b := core.Border{Style: core.BorderSingle}
	if v, ok := n.WAttr("val"); ok {
		b.Style = core.BorderStyle(v)
	}
	if v, ok := parseTwips(n, "sz"); ok {
		b.Size = core.EighthsPoint(v)
	}
	if v, ok := parseTwips(n, "space"); ok {
		b.Space = v
	}
	b.Color = parseColorSpecAttr(n, "color", "themeColor")
	return b
}

func parseBorders(parent *ooxml.Node) *core.Borders {
	if parent == nil {
		return nil
	}
	var borders core.Borders
	found := false
	set := func(local string, target *core.Border) {
		if child := parent.WChild(local); child != nil {
			*target = parseBorder(child)
			found = true
		}
	}
	set("top", &borders.Top)
	set("left", &borders.Left)
	set("bottom", &borders.Bottom)
	set("right", &borders.Right)
	set("start", &borders.Left)
	set("end", &borders.Right)
	if child := parent.WChild("insideH"); child != nil {
		borders.InsideH = parseBorder(child)
		borders.HasInside = true
		found = true
	}
	if child := parent.WChild("insideV"); child != nil {
		borders.InsideV = parseBorder(child)
		borders.HasInside = true
		found = true
	}
	if child := parent.WChild("tl2br"); child != nil {
		borders.DiagonalDown = parseBorder(child)
		found = true
	}
	if child := parent.WChild("tr2bl"); child != nil {
		borders.DiagonalUp = parseBorder(child)
		found = true
	}
	if !found {
		return nil
	}
	return &borders
}

func appendBorder(parent *ooxml.Node, local string, b core.Border) {
	if b.Style == "" && b.Size == 0 && !b.Color.Set && b.Color.Theme == "" {
		return
	}
	style := b.Style
	if style == "" {
		style = core.BorderSingle
	}
	attrs := []ooxml.Attr{ooxml.WAttr("val", string(style))}
	if b.Size != 0 {
		attrs = append(attrs, ooxml.WAttr("sz", strconv.Itoa(int(b.Size))))
	}
	if b.Space != 0 {
		attrs = append(attrs, ooxml.WAttr("space", strconv.Itoa(int(b.Space))))
	}
	child := parent.Ch(ooxml.NSWord, local, attrs)
	if b.Color.Set || b.Color.Theme != "" || b.Color.Color != (core.Color{}) || b.Color.Color.Auto {
		buildColorAttrs(child, "color", "themeColor", b.Color)
	}
}

func appendBorders(parent *ooxml.Node, local string, borders *core.Borders) {
	if borders == nil {
		return
	}
	group := parent.Ch(ooxml.NSWord, local, nil)
	appendBorder(group, "top", borders.Top)
	appendBorder(group, "left", borders.Left)
	appendBorder(group, "bottom", borders.Bottom)
	appendBorder(group, "right", borders.Right)
	if borders.HasInside {
		appendBorder(group, "insideH", borders.InsideH)
		appendBorder(group, "insideV", borders.InsideV)
	}
	appendBorder(group, "tl2br", borders.DiagonalDown)
	appendBorder(group, "tr2bl", borders.DiagonalUp)
	if len(group.Children) == 0 {
		parent.Detach(group)
	}
}

func parseShading(n *ooxml.Node) *core.Shading {
	if n == nil {
		return nil
	}
	shading := &core.Shading{Present: true, Pattern: core.ShadingClear}
	if v, ok := n.WAttr("val"); ok && v != "" {
		shading.Pattern = core.ShadingPattern(v)
	}
	shading.Color = parseColorSpecAttr(n, "color", "themeColor")
	shading.Fill = parseColorSpecAttr(n, "fill", "themeFill")
	return shading
}

func appendShading(parent *ooxml.Node, shading *core.Shading) {
	if shading == nil || !shading.Present {
		return
	}
	pattern := shading.Pattern
	if pattern == "" {
		pattern = core.ShadingClear
	}
	attrs := []ooxml.Attr{ooxml.WAttr("val", string(pattern))}
	node := parent.Ch(ooxml.NSWord, "shd", attrs)
	if shading.Color.Set || shading.Color.Theme != "" || shading.Color.Color != (core.Color{}) {
		buildColorAttrs(node, "color", "themeColor", shading.Color)
	}
	if shading.Fill.Set || shading.Fill.Theme != "" || shading.Fill.Color != (core.Color{}) {
		buildColorAttrs(node, "fill", "themeFill", shading.Fill)
	}
}

func parseRunProperties(n *ooxml.Node) core.RunProperties {
	var props core.RunProperties
	if n == nil {
		return props
	}
	if child := n.WChild("rStyle"); child != nil {
		props.StyleID = child.Val()
	}
	if child := n.WChild("rFonts"); child != nil {
		fonts := core.FontSet{}
		if v, ok := child.WAttr("ascii"); ok {
			fonts.ASCII = v
		}
		if v, ok := child.WAttr("hAnsi"); ok {
			fonts.HighAnsi = v
		}
		if v, ok := child.WAttr("eastAsia"); ok {
			fonts.EastAsia = v
		}
		if v, ok := child.WAttr("cs"); ok {
			fonts.ComplexScript = v
		}
		if v, ok := child.WAttr("asciiTheme"); ok {
			fonts.ASCIITheme = v
		}
		if v, ok := child.WAttr("hAnsiTheme"); ok {
			fonts.HighAnsiTheme = v
		}
		if v, ok := child.WAttr("eastAsiaTheme"); ok {
			fonts.EastAsiaTheme = v
		}
		if v, ok := child.WAttr("cstheme"); ok {
			fonts.ComplexScriptTheme = v
		}
		props.Fonts = fonts
	}
	props.Bold = parseOnOffChild(n, "b")
	props.Italic = parseOnOffChild(n, "i")
	props.Caps = parseOnOffChild(n, "caps")
	props.SmallCaps = parseOnOffChild(n, "smallCaps")
	props.Strike = parseOnOffChild(n, "strike")
	props.DoubleStrike = parseOnOffChild(n, "dstrike")
	props.Outline = parseOnOffChild(n, "outline")
	props.Shadow = parseOnOffChild(n, "shadow")
	props.Emboss = parseOnOffChild(n, "emboss")
	props.Imprint = parseOnOffChild(n, "imprint")
	props.Vanish = parseOnOffChild(n, "vanish")
	props.Hidden = parseOnOffChild(n, "webHidden")
	if child := n.WChild("color"); child != nil {
		props.Color = parseColorSpec(child)
	}
	if v, ok := parseTwips(n.WChild("spacing"), "val"); ok {
		props.Spacing = v
	}
	if v, ok := parseTwips(n.WChild("w"), "val"); ok {
		props.Scale = int(v)
	}
	if v, ok := parseHalfPoints(n.WChild("position"), "val"); ok {
		props.Position = v
	}
	if v, ok := parseHalfPoints(n.WChild("kern"), "val"); ok {
		props.Kern = v
	}
	if v, ok := parseHalfPoints(n.WChild("sz"), "val"); ok {
		props.FontSize = v
	}
	if v, ok := parseHalfPoints(n.WChild("szCs"), "val"); ok {
		props.FontSizeCS = v
	}
	if child := n.WChild("highlight"); child != nil {
		props.Highlight = core.Highlight(child.Val())
	}
	if child := n.WChild("u"); child != nil {
		u := &core.Underline{Present: true, Style: core.UnderlineSingle}
		if v, ok := child.WAttr("val"); ok && v != "" {
			u.Style = core.UnderlineStyle(v)
		}
		u.Color = parseColorSpecAttr(child, "color", "themeColor")
		props.Underline = u
	}
	if child := n.WChild("shd"); child != nil {
		props.Shading = parseShading(child)
	}
	if child := n.WChild("bdr"); child != nil {
		props.Borders = parseBorders(child)
	}
	if child := n.WChild("vertAlign"); child != nil {
		props.VerticalAlign = parseValign(child.Val())
	}
	if child := n.WChild("lang"); child != nil {
		if v, ok := child.WAttr("val"); ok {
			props.Language.Value = v
		}
		if v, ok := child.WAttr("eastAsia"); ok {
			props.Language.EastAsia = v
		}
		if v, ok := child.WAttr("bidi"); ok {
			props.Language.Bidi = v
		}
	}
	props.RightToLeft = parseOnOffChild(n, "rtl")
	props.ComplexScript = parseOnOffChild(n, "cs")
	props.NoProof = parseOnOffChild(n, "noProof")
	return props
}

func runPropsNode(props core.RunProperties) *ooxml.Node {
	node := ooxml.W("rPr")
	if props.StyleID != "" {
		node.Add(ooxml.W("rStyle", ooxml.WAttr("val", props.StyleID)))
	}
	fonts := props.Fonts
	if fonts.ASCII != "" || fonts.HighAnsi != "" || fonts.EastAsia != "" || fonts.ComplexScript != "" ||
		fonts.ASCIITheme != "" || fonts.HighAnsiTheme != "" || fonts.EastAsiaTheme != "" || fonts.ComplexScriptTheme != "" {
		f := node.Add(ooxml.W("rFonts"))
		if fonts.ASCII != "" {
			f.SetWAttr("ascii", fonts.ASCII)
		}
		if fonts.HighAnsi != "" {
			f.SetWAttr("hAnsi", fonts.HighAnsi)
		}
		if fonts.EastAsia != "" {
			f.SetWAttr("eastAsia", fonts.EastAsia)
		}
		if fonts.ComplexScript != "" {
			f.SetWAttr("cs", fonts.ComplexScript)
		}
		if fonts.ASCIITheme != "" {
			f.SetWAttr("asciiTheme", fonts.ASCIITheme)
		}
		if fonts.HighAnsiTheme != "" {
			f.SetWAttr("hAnsiTheme", fonts.HighAnsiTheme)
		}
		if fonts.EastAsiaTheme != "" {
			f.SetWAttr("eastAsiaTheme", fonts.EastAsiaTheme)
		}
		if fonts.ComplexScriptTheme != "" {
			f.SetWAttr("cstheme", fonts.ComplexScriptTheme)
		}
	}
	boolTag := func(local string, on bool) {
		if on {
			node.Add(ooxml.W(local, ooxml.WAttr("val", "true")))
		}
	}
	boolTag("b", props.Bold)
	boolTag("i", props.Italic)
	boolTag("caps", props.Caps)
	boolTag("smallCaps", props.SmallCaps)
	boolTag("strike", props.Strike)
	boolTag("dstrike", props.DoubleStrike)
	boolTag("outline", props.Outline)
	boolTag("shadow", props.Shadow)
	boolTag("emboss", props.Emboss)
	boolTag("imprint", props.Imprint)
	boolTag("vanish", props.Vanish)
	boolTag("webHidden", props.Hidden)
	if props.Color.Set || props.Color.Theme != "" || props.Color.Color != (core.Color{}) || props.Color.Color.Auto {
		c := node.Add(ooxml.W("color"))
		buildColorAttrs(c, "val", "themeColor", props.Color)
	}
	if props.Spacing != 0 {
		node.Add(ooxml.W("spacing", ooxml.WAttr("val", strconv.Itoa(int(props.Spacing)))))
	}
	if props.Scale != 0 {
		node.Add(ooxml.W("w", ooxml.WAttr("val", strconv.Itoa(props.Scale))))
	}
	if props.Position != 0 {
		node.Add(ooxml.W("position", ooxml.WAttr("val", strconv.Itoa(int(props.Position)))))
	}
	if props.Kern != 0 {
		node.Add(ooxml.W("kern", ooxml.WAttr("val", strconv.Itoa(int(props.Kern)))))
	}
	if props.FontSize != 0 {
		node.Add(ooxml.W("sz", ooxml.WAttr("val", strconv.Itoa(int(props.FontSize)))))
	}
	if props.FontSizeCS != 0 {
		node.Add(ooxml.W("szCs", ooxml.WAttr("val", strconv.Itoa(int(props.FontSizeCS)))))
	}
	if props.Highlight != "" && props.Highlight != core.HighlightNone {
		node.Add(ooxml.W("highlight", ooxml.WAttr("val", string(props.Highlight))))
	}
	if props.Underline != nil && props.Underline.Present {
		style := props.Underline.Style
		if style == "" {
			style = core.UnderlineSingle
		}
		u := node.Add(ooxml.W("u", ooxml.WAttr("val", string(style))))
		if props.Underline.Color.Set || props.Underline.Color.Theme != "" || props.Underline.Color.Color != (core.Color{}) {
			buildColorAttrs(u, "color", "themeColor", props.Underline.Color)
		}
	}
	if props.Shading != nil {
		appendShading(node, props.Shading)
	}
	if props.Borders != nil {
		appendBorders(node, "bdr", props.Borders)
	}
	if props.VerticalAlign != "" {
		node.Add(ooxml.W("vertAlign", ooxml.WAttr("val", string(props.VerticalAlign))))
	}
	if props.Language != (core.Language{}) {
		lang := node.Add(ooxml.W("lang"))
		if props.Language.Value != "" {
			lang.SetWAttr("val", props.Language.Value)
		}
		if props.Language.EastAsia != "" {
			lang.SetWAttr("eastAsia", props.Language.EastAsia)
		}
		if props.Language.Bidi != "" {
			lang.SetWAttr("bidi", props.Language.Bidi)
		}
	}
	boolTag("rtl", props.RightToLeft)
	boolTag("cs", props.ComplexScript)
	boolTag("noProof", props.NoProof)
	if len(node.Children) == 0 {
		return nil
	}
	return node
}

func parseParagraphProperties(n *ooxml.Node) core.ParagraphProperties {
	var props core.ParagraphProperties
	if n == nil {
		return props
	}
	props.KeepNext = parseOnOffChild(n, "keepNext")
	props.KeepLines = parseOnOffChild(n, "keepLines")
	props.PageBreakBefore = parseOnOffChild(n, "pageBreakBefore")
	props.WidowControl = parseOnOffChild(n, "widowControl")
	props.Bidi = parseOnOffChild(n, "bidi")
	props.ContextualSpacing = parseOnOffChild(n, "contextualSpacing")
	if child := n.WChild("numPr"); child != nil {
		ref := &core.NumberingRef{}
		if num := child.WChild("numId"); num != nil {
			if id, ok := parseInt(num.Val()); ok {
				ref.NumID = id
			}
		}
		if ilvl := child.WChild("ilvl"); ilvl != nil {
			if level, ok := parseInt(ilvl.Val()); ok {
				ref.Level = level
			}
		}
		props.Numbering = ref
	}
	if child := n.WChild("pBdr"); child != nil {
		props.Borders = parseBorders(child)
	}
	if child := n.WChild("shd"); child != nil {
		props.Shading = parseShading(child)
	}
	if tabs := n.WChild("tabs"); tabs != nil {
		for _, tab := range tabs.WChildren("tab") {
			stop := core.TabStop{}
			if v, ok := tab.WAttr("val"); ok {
				stop.Alignment = core.TabAlignment(v)
			}
			if pos, ok := parseTwips(tab, "pos"); ok {
				stop.Position = pos
			}
			if v, ok := tab.WAttr("leader"); ok {
				stop.Leader = core.TabLeader(v)
			}
			props.Tabs = append(props.Tabs, stop)
		}
	}
	if spacing := n.WChild("spacing"); spacing != nil {
		if v, ok := parseTwips(spacing, "before"); ok {
			props.Spacing.Before = v
			props.Spacing.HasBefore = true
		}
		if v, ok := parseTwips(spacing, "after"); ok {
			props.Spacing.After = v
			props.Spacing.HasAfter = true
		}
		if v, ok := parseIntAttr(spacing, "line"); ok {
			props.Spacing.Line = v
			props.Spacing.HasLine = true
		}
		if v, ok := spacing.WAttr("lineRule"); ok {
			props.Spacing.LineRule = core.LineRule(v)
		}
		if v, ok := parseIntAttr(spacing, "beforeLines"); ok {
			props.Spacing.BeforeLines = v
		}
		if v, ok := parseIntAttr(spacing, "afterLines"); ok {
			props.Spacing.AfterLines = v
		}
	}
	if ind := n.WChild("ind"); ind != nil {
		if v, ok := parseTwips(ind, "left"); ok {
			props.Indent.Left = v
			props.Indent.HasLeft = true
		}
		if v, ok := parseTwips(ind, "start"); ok {
			props.Indent.Left = v
			props.Indent.HasLeft = true
		}
		if v, ok := parseTwips(ind, "right"); ok {
			props.Indent.Right = v
			props.Indent.HasRight = true
		}
		if v, ok := parseTwips(ind, "end"); ok {
			props.Indent.Right = v
			props.Indent.HasRight = true
		}
		if v, ok := parseTwips(ind, "firstLine"); ok {
			props.Indent.FirstLine = v
			props.Indent.HasFirstLine = true
		}
		if v, ok := parseTwips(ind, "hanging"); ok {
			props.Indent.Hanging = v
			props.Indent.HasHanging = true
		}
		if v, ok := parseIntAttr(ind, "leftChars"); ok {
			props.Indent.LeftChars = v
		}
		if v, ok := parseIntAttr(ind, "rightChars"); ok {
			props.Indent.RightChars = v
		}
		if v, ok := parseIntAttr(ind, "firstLineChars"); ok {
			props.Indent.FirstLineChars = v
		}
	}
	if jc := n.WChild("jc"); jc != nil {
		props.Alignment = parseAlign(jc.Val())
	}
	if outline := n.WChild("outlineLvl"); outline != nil {
		if level, ok := parseInt(outline.Val()); ok {
			props.OutlineLevel = level
			props.HasOutlineLevel = true
		}
	}
	if rPr := n.WChild("rPr"); rPr != nil {
		p := parseRunProperties(rPr)
		props.RunProperties = &p
	}
	if frame := n.WChild("framePr"); frame != nil {
		f := &core.FrameProperties{}
		if v, ok := frame.WAttr("dropCap"); ok {
			f.DropCap = v
		}
		if v, ok := parseIntAttr(frame, "lines"); ok {
			f.Lines = v
		}
		if v, ok := frame.WAttr("wrap"); ok {
			f.Wrap = v
		}
		if v, ok := frame.WAttr("hAnchor"); ok {
			f.HorizontalAnchor = v
		}
		if v, ok := frame.WAttr("vAnchor"); ok {
			f.VerticalAnchor = v
		}
		if v, ok := frame.WAttr("xAlign"); ok {
			f.XAlign = v
		}
		if v, ok := frame.WAttr("yAlign"); ok {
			f.YAlign = v
		}
		if v, ok := parseTwips(frame, "x"); ok {
			f.X = v
		}
		if v, ok := parseTwips(frame, "y"); ok {
			f.Y = v
		}
		if v, ok := parseTwips(frame, "w"); ok {
			f.Width = v
		}
		if v, ok := parseTwips(frame, "h"); ok {
			f.Height = v
		}
		props.Frame = f
	}
	return props
}

func parseIntAttr(n *ooxml.Node, attr string) (int, bool) {
	if n == nil {
		return 0, false
	}
	v, ok := n.WAttr(attr)
	if !ok {
		v, ok = n.PlainAttr(attr)
	}
	if !ok {
		return 0, false
	}
	return parseInt(v)
}

func paragraphPropsNode(props core.ParagraphProperties, styleID string) *ooxml.Node {
	node := ooxml.W("pPr")
	if styleID != "" {
		node.Add(ooxml.W("pStyle", ooxml.WAttr("val", styleID)))
	}
	boolTag := func(local string, on bool) {
		if on {
			node.Add(ooxml.W(local, ooxml.WAttr("val", "true")))
		}
	}
	boolTag("keepNext", props.KeepNext)
	boolTag("keepLines", props.KeepLines)
	boolTag("pageBreakBefore", props.PageBreakBefore)
	if props.Frame != nil {
		f := node.Add(ooxml.W("framePr"))
		if props.Frame.DropCap != "" {
			f.SetWAttr("dropCap", props.Frame.DropCap)
		}
		if props.Frame.Lines != 0 {
			f.SetWAttr("lines", strconv.Itoa(props.Frame.Lines))
		}
		if props.Frame.Wrap != "" {
			f.SetWAttr("wrap", props.Frame.Wrap)
		}
		if props.Frame.HorizontalAnchor != "" {
			f.SetWAttr("hAnchor", props.Frame.HorizontalAnchor)
		}
		if props.Frame.VerticalAnchor != "" {
			f.SetWAttr("vAnchor", props.Frame.VerticalAnchor)
		}
		if props.Frame.XAlign != "" {
			f.SetWAttr("xAlign", props.Frame.XAlign)
		}
		if props.Frame.YAlign != "" {
			f.SetWAttr("yAlign", props.Frame.YAlign)
		}
		if props.Frame.X != 0 {
			f.SetWAttr("x", strconv.Itoa(int(props.Frame.X)))
		}
		if props.Frame.Y != 0 {
			f.SetWAttr("y", strconv.Itoa(int(props.Frame.Y)))
		}
		if props.Frame.Width != 0 {
			f.SetWAttr("w", strconv.Itoa(int(props.Frame.Width)))
		}
		if props.Frame.Height != 0 {
			f.SetWAttr("h", strconv.Itoa(int(props.Frame.Height)))
		}
	}
	boolTag("widowControl", props.WidowControl)
	if props.Numbering != nil {
		num := node.Add(ooxml.W("numPr"))
		num.Add(ooxml.W("ilvl", ooxml.WAttr("val", strconv.Itoa(props.Numbering.Level))))
		num.Add(ooxml.W("numId", ooxml.WAttr("val", strconv.Itoa(props.Numbering.NumID))))
	}
	if props.Borders != nil {
		appendBorders(node, "pBdr", props.Borders)
	}
	if props.Shading != nil {
		appendShading(node, props.Shading)
	}
	if len(props.Tabs) > 0 {
		tabs := node.Add(ooxml.W("tabs"))
		for _, stop := range props.Tabs {
			attrs := []ooxml.Attr{}
			if stop.Alignment != "" {
				attrs = append(attrs, ooxml.WAttr("val", string(stop.Alignment)))
			}
			if stop.Leader != "" && stop.Leader != core.LeaderNone {
				attrs = append(attrs, ooxml.WAttr("leader", string(stop.Leader)))
			}
			attrs = append(attrs, ooxml.WAttr("pos", strconv.Itoa(int(stop.Position))))
			tabs.Add(ooxml.W("tab", attrs...))
		}
	}
	spacing := core.ParagraphSpacing{}
	spacing = props.Spacing
	if spacing.HasBefore || spacing.HasAfter || spacing.HasLine || spacing.BeforeLines != 0 || spacing.AfterLines != 0 {
		attrs := []ooxml.Attr{}
		if spacing.HasBefore {
			attrs = append(attrs, ooxml.WAttr("before", strconv.Itoa(int(spacing.Before))))
		}
		if spacing.HasAfter {
			attrs = append(attrs, ooxml.WAttr("after", strconv.Itoa(int(spacing.After))))
		}
		if spacing.HasLine {
			attrs = append(attrs, ooxml.WAttr("line", strconv.Itoa(spacing.Line)))
			rule := spacing.LineRule
			if rule == "" {
				rule = core.LineAuto
			}
			attrs = append(attrs, ooxml.WAttr("lineRule", string(rule)))
		}
		if spacing.BeforeLines != 0 {
			attrs = append(attrs, ooxml.WAttr("beforeLines", strconv.Itoa(spacing.BeforeLines)))
		}
		if spacing.AfterLines != 0 {
			attrs = append(attrs, ooxml.WAttr("afterLines", strconv.Itoa(spacing.AfterLines)))
		}
		node.Add(ooxml.W("spacing", attrs...))
	}
	ind := props.Indent
	if ind.HasLeft || ind.HasRight || ind.HasFirstLine || ind.HasHanging || ind.LeftChars != 0 || ind.RightChars != 0 || ind.FirstLineChars != 0 {
		attrs := []ooxml.Attr{}
		if ind.HasLeft || ind.Left != 0 {
			attrs = append(attrs, ooxml.WAttr("left", strconv.Itoa(int(ind.Left))))
		}
		if ind.HasRight || ind.Right != 0 {
			attrs = append(attrs, ooxml.WAttr("right", strconv.Itoa(int(ind.Right))))
		}
		if ind.HasFirstLine || ind.FirstLine != 0 {
			attrs = append(attrs, ooxml.WAttr("firstLine", strconv.Itoa(int(ind.FirstLine))))
		}
		if ind.HasHanging || ind.Hanging != 0 {
			attrs = append(attrs, ooxml.WAttr("hanging", strconv.Itoa(int(ind.Hanging))))
		}
		if ind.LeftChars != 0 {
			attrs = append(attrs, ooxml.WAttr("leftChars", strconv.Itoa(ind.LeftChars)))
		}
		if ind.RightChars != 0 {
			attrs = append(attrs, ooxml.WAttr("rightChars", strconv.Itoa(ind.RightChars)))
		}
		if ind.FirstLineChars != 0 {
			attrs = append(attrs, ooxml.WAttr("firstLineChars", strconv.Itoa(ind.FirstLineChars)))
		}
		node.Add(ooxml.W("ind", attrs...))
	}
	if props.Alignment != "" {
		node.Add(ooxml.W("jc", ooxml.WAttr("val", alignValue(props.Alignment))))
	}
	if props.HasOutlineLevel {
		node.Add(ooxml.W("outlineLvl", ooxml.WAttr("val", strconv.Itoa(props.OutlineLevel))))
	}
	if props.ContextualSpacing {
		node.Add(ooxml.W("contextualSpacing"))
	}
	if props.Bidi {
		node.Add(ooxml.W("bidi"))
	}
	if props.RunProperties != nil {
		if r := runPropsNode(*props.RunProperties); r != nil {
			node.Add(r)
		}
	}
	if len(node.Children) == 0 {
		return nil
	}
	return node
}

// semantic helpers shared by parser/writer.
func hasColor(c core.ColorSpec) bool {
	return c.Set || c.Theme != "" || c.Color != (core.Color{}) || c.Color.Auto
}

func formatError(part string, format string, args ...any) error {
	return fmt.Errorf("%s: "+format, append([]any{part}, args...)...)
}

func fragmentXML(node *ooxml.Node) string {
	if node == nil {
		return ""
	}
	return string(ooxml.MarshalFragment(node))
}

func selectedAlternateBranch(node *ooxml.Node) *ooxml.Node {
	if node == nil {
		return nil
	}
	var fallback, choice *ooxml.Node
	for _, child := range node.Children {
		if child.Space != ooxml.NSMarkupCompat {
			continue
		}
		switch child.Local {
		case "Fallback":
			if fallback == nil {
				fallback = child
			}
		case "Choice":
			if choice == nil {
				choice = child
			}
		}
	}
	if fallback != nil {
		return fallback
	}
	if choice != nil {
		return choice
	}
	return nil
}

func mathText(node *ooxml.Node) string {
	if node == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*ooxml.Node)
	walk = func(n *ooxml.Node) {
		if n.Space == ooxml.NSMath && n.Local == "t" {
			b.WriteString(n.TextContent())
			return
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(node)
	return b.String()
}

func contentControlProperties(node *ooxml.Node) []string {
	var props []string
	for _, child := range node.Children {
		if child.Space == ooxml.NSWord && child.Local == "sdtContent" {
			continue
		}
		if xml := fragmentXML(child); xml != "" {
			props = append(props, xml)
		}
	}
	return props
}
