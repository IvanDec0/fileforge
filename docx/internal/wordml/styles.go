package wordml

import (
	"strconv"

	"fileforge-desktop/docx/internal/core"
	"fileforge-desktop/docx/internal/ooxml"
)

func parseStyles(root *ooxml.Node, limits ooxml.ParseLimits) (core.StyleSheet, error) {
	var sheet core.StyleSheet
	if root == nil || root.Local != "styles" {
		return sheet, formatError("word/styles.xml", "unexpected root element")
	}
	if defaults := root.WChild("docDefaults"); defaults != nil {
		if rPrDefault := defaults.WChild("rPrDefault"); rPrDefault != nil {
			sheet.Defaults.Run = parseRunProperties(rPrDefault.WChild("rPr"))
		}
		if pPrDefault := defaults.WChild("pPrDefault"); pPrDefault != nil {
			sheet.Defaults.Paragraph = parseParagraphProperties(pPrDefault.WChild("pPr"))
		}
	}
	for _, node := range root.WChildren("style") {
		style := &core.Style{}
		if v, ok := node.WAttr("type"); ok {
			style.Type = core.StyleType(v)
		}
		if v, ok := node.WAttr("styleId"); ok {
			style.ID = v
		}
		style.Default = parseOnOffAttr(node, "default")
		style.Custom = parseOnOffAttr(node, "customStyle")
		if style.ID == "" {
			continue
		}
		if name := node.WChild("name"); name != nil {
			style.Name = name.Val()
		}
		if based := node.WChild("basedOn"); based != nil {
			style.BasedOn = based.Val()
		}
		if next := node.WChild("next"); next != nil {
			style.Next = next.Val()
		}
		if link := node.WChild("link"); link != nil {
			style.Link = link.Val()
		}
		if ui := node.WChild("uiPriority"); ui != nil {
			if n, ok := parseInt(ui.Val()); ok {
				style.UiPriority = n
			}
		}
		style.QuickFormat = parseOnOffChild(node, "qFormat")
		if pPr := node.WChild("pPr"); pPr != nil {
			props := parseParagraphProperties(pPr)
			style.Paragraph = &props
		}
		if rPr := node.WChild("rPr"); rPr != nil {
			props := parseRunProperties(rPr)
			style.Run = &props
		}
		if tbl := node.WChild("tblPr"); tbl != nil {
			props := parseTableProperties(tbl)
			style.Table = &props
		}
		if tc := node.WChild("tcPr"); tc != nil {
			props := parseCellProperties(tc)
			style.TableCell = &props
		}
		if tr := node.WChild("trPr"); tr != nil {
			props := parseRowProperties(tr)
			style.TableRow = &props
		}
		for _, cond := range node.WChildren("tblStylePr") {
			entry := core.TableStyleConditional{}
			if v, ok := cond.WAttr("type"); ok {
				entry.Type = v
			}
			if pPr := cond.WChild("pPr"); pPr != nil {
				props := parseParagraphProperties(pPr)
				entry.Paragraph = &props
			}
			if rPr := cond.WChild("rPr"); rPr != nil {
				props := parseRunProperties(rPr)
				entry.Run = &props
			}
			if tbl := cond.WChild("tblPr"); tbl != nil {
				props := parseTableProperties(tbl)
				entry.Table = &props
			}
			if tc := cond.WChild("tcPr"); tc != nil {
				props := parseCellProperties(tc)
				entry.TableCell = &props
			}
			if tr := cond.WChild("trPr"); tr != nil {
				props := parseRowProperties(tr)
				entry.TableRow = &props
			}
			style.Conditional = append(style.Conditional, entry)
		}
		sheet.Styles = append(sheet.Styles, style)
	}
	return sheet, nil
}

func parseOnOffAttr(n *ooxml.Node, local string) bool {
	if n == nil {
		return false
	}
	v, ok := n.WAttr(local)
	if !ok {
		v, ok = n.PlainAttr(local)
	}
	if !ok {
		return false
	}
	switch v {
	case "1", "true", "on":
		return true
	default:
		return false
	}
}

func buildStyles(sheet core.StyleSheet) *ooxml.Node {
	root := ooxml.W("styles")
	defaults := root.Add(ooxml.W("docDefaults"))
	if r := runPropsNode(sheet.Defaults.Run); r != nil {
		rPrDefault := defaults.Add(ooxml.W("rPrDefault"))
		rPrDefault.Add(r)
	}
	if p := paragraphPropsNode(sheet.Defaults.Paragraph, ""); p != nil {
		pPrDefault := defaults.Add(ooxml.W("pPrDefault"))
		pPrDefault.Add(p)
	}
	if len(defaults.Children) == 0 {
		root.Detach(defaults)
	}
	for _, style := range sheet.Styles {
		if style == nil || style.ID == "" {
			continue
		}
		attrs := []ooxml.Attr{ooxml.WAttr("styleId", style.ID)}
		if style.Type != "" {
			attrs = append(attrs, ooxml.WAttr("type", string(style.Type)))
		}
		if style.Default {
			attrs = append(attrs, ooxml.WAttr("default", "1"))
		}
		if style.Custom {
			attrs = append(attrs, ooxml.WAttr("customStyle", "1"))
		}
		node := root.Add(ooxml.W("style", attrs...))
		if style.Name != "" {
			node.Add(ooxml.W("name", ooxml.WAttr("val", style.Name)))
		}
		if style.BasedOn != "" {
			node.Add(ooxml.W("basedOn", ooxml.WAttr("val", style.BasedOn)))
		}
		if style.Next != "" {
			node.Add(ooxml.W("next", ooxml.WAttr("val", style.Next)))
		}
		if style.Link != "" {
			node.Add(ooxml.W("link", ooxml.WAttr("val", style.Link)))
		}
		if style.UiPriority != 0 {
			node.Add(ooxml.W("uiPriority", ooxml.WAttr("val", strconv.Itoa(style.UiPriority))))
		}
		if style.QuickFormat {
			node.Add(ooxml.W("qFormat"))
		}
		if style.Paragraph != nil {
			if p := paragraphPropsNode(*style.Paragraph, ""); p != nil {
				node.Add(p)
			}
		}
		if style.Run != nil {
			if r := runPropsNode(*style.Run); r != nil {
				node.Add(r)
			}
		}
		if style.Table != nil {
			node.Add(buildTableProperties(*style.Table))
		}
		if style.TableCell != nil {
			if tc := buildCellProperties(*style.TableCell); tc != nil {
				node.Add(tc)
			}
		}
		if style.TableRow != nil {
			if tr := buildRowProperties(*style.TableRow); tr != nil {
				node.Add(tr)
			}
		}
		for _, cond := range style.Conditional {
			c := node.Add(ooxml.W("tblStylePr", ooxml.WAttr("type", cond.Type)))
			if cond.Paragraph != nil {
				if p := paragraphPropsNode(*cond.Paragraph, ""); p != nil {
					c.Add(p)
				}
			}
			if cond.Run != nil {
				if r := runPropsNode(*cond.Run); r != nil {
					c.Add(r)
				}
			}
			if cond.Table != nil {
				c.Add(buildTableProperties(*cond.Table))
			}
			if cond.TableCell != nil {
				if tc := buildCellProperties(*cond.TableCell); tc != nil {
					c.Add(tc)
				}
			}
			if cond.TableRow != nil {
				if tr := buildRowProperties(*cond.TableRow); tr != nil {
					c.Add(tr)
				}
			}
		}
	}
	return root
}
