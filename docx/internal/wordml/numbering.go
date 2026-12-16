package wordml

import (
	"sort"
	"strconv"

	"fileforge-desktop/docx/internal/core"
	"fileforge-desktop/docx/internal/ooxml"
)

func parseNumbering(root *ooxml.Node) (core.Numbering, error) {
	var numbering core.Numbering
	if root == nil || root.Local != "numbering" {
		return numbering, formatError("word/numbering.xml", "unexpected root element")
	}
	for _, node := range root.WChildren("abstractNum") {
		abstract := &core.AbstractNum{}
		if id, ok := parseIntAttr(node, "abstractNumId"); ok {
			abstract.ID = id
		}
		if child := node.WChild("nsid"); child != nil {
			abstract.NSID = child.Val()
		}
		if child := node.WChild("multiLevelType"); child != nil {
			abstract.MultiLevelType = child.Val()
		}
		if child := node.WChild("styleLink"); child != nil {
			abstract.StyleLink = child.Val()
		}
		if child := node.WChild("numStyleLink"); child != nil {
			abstract.NumStyleLink = child.Val()
		}
		for _, lvl := range node.WChildren("lvl") {
			level := parseNumberingLevel(lvl)
			abstract.Levels = append(abstract.Levels, level)
		}
		numbering.AbstractNums = append(numbering.AbstractNums, abstract)
	}
	for _, node := range root.WChildren("num") {
		num := &core.Num{}
		if id, ok := parseIntAttr(node, "numId"); ok {
			num.ID = id
		}
		if abs := node.WChild("abstractNumId"); abs != nil {
			if id, ok := parseInt(abs.Val()); ok {
				num.AbstractNumID = id
			}
		}
		for _, override := range node.WChildren("lvlOverride") {
			entry := core.LevelOverride{}
			if v, ok := parseIntAttr(override, "ilvl"); ok {
				entry.Level = v
			}
			if start := override.WChild("startOverride"); start != nil {
				if v, ok := parseInt(start.Val()); ok {
					entry.Start = &v
				}
			}
			if lvl := override.WChild("lvl"); lvl != nil {
				level := parseNumberingLevel(lvl)
				entry.LevelData = &level
			}
			num.LevelOverrides = append(num.LevelOverrides, entry)
		}
		numbering.Nums = append(numbering.Nums, num)
	}
	return numbering, nil
}

func parseNumberingLevel(lvl *ooxml.Node) core.NumberingLevel {
	level := core.NumberingLevel{Start: 1, Format: "decimal", Suffix: "tab"}
	if v, ok := parseIntAttr(lvl, "ilvl"); ok {
		level.Level = v
	}
	if child := lvl.WChild("start"); child != nil {
		if v, ok := parseInt(child.Val()); ok {
			level.Start = v
		}
	}
	level.HasStart = true
	if child := lvl.WChild("numFmt"); child != nil {
		level.Format = child.Val()
	}
	if child := lvl.WChild("lvlText"); child != nil {
		level.Text = child.Val()
	}
	if child := lvl.WChild("lvlJc"); child != nil {
		level.Justification = parseAlign(child.Val())
	}
	if child := lvl.WChild("suff"); child != nil {
		level.Suffix = child.Val()
	}
	if child := lvl.WChild("pStyle"); child != nil {
		level.ParagraphStyleID = child.Val()
	}
	if child := lvl.WChild("lvlRestart"); child != nil {
		if v, ok := parseInt(child.Val()); ok {
			level.Restart = v
			level.HasRestart = true
		}
	}
	if child := lvl.WChild("isLgl"); child != nil {
		level.IsLegal = parseOnOff(child)
	}
	if child := lvl.WChild("lvlPicBulletId"); child != nil {
		if v, ok := parseInt(child.Val()); ok {
			level.PictureBulletID = v
			level.HasPictureBullet = true
		}
	}
	if pPr := lvl.WChild("pPr"); pPr != nil {
		level.Paragraph = parseParagraphProperties(pPr)
	}
	if rPr := lvl.WChild("rPr"); rPr != nil {
		props := parseRunProperties(rPr)
		level.Run = &props
	}
	return level
}

func buildNumbering(numbering core.Numbering) *ooxml.Node {
	root := ooxml.W("numbering")
	abstracts := append([]*core.AbstractNum(nil), numbering.AbstractNums...)
	sort.SliceStable(abstracts, func(i, j int) bool { return abstracts[i].ID < abstracts[j].ID })
	for _, abstract := range abstracts {
		if abstract == nil {
			continue
		}
		node := root.Add(ooxml.W("abstractNum", ooxml.WAttr("abstractNumId", strconv.Itoa(abstract.ID))))
		if abstract.NSID != "" {
			node.Add(ooxml.W("nsid", ooxml.WAttr("val", abstract.NSID)))
		}
		multiType := abstract.MultiLevelType
		if multiType == "" {
			multiType = "hybridMultilevel"
		}
		node.Add(ooxml.W("multiLevelType", ooxml.WAttr("val", multiType)))
		if abstract.StyleLink != "" {
			node.Add(ooxml.W("styleLink", ooxml.WAttr("val", abstract.StyleLink)))
		}
		if abstract.NumStyleLink != "" {
			node.Add(ooxml.W("numStyleLink", ooxml.WAttr("val", abstract.NumStyleLink)))
		}
		levels := append([]core.NumberingLevel(nil), abstract.Levels...)
		sort.SliceStable(levels, func(i, j int) bool { return levels[i].Level < levels[j].Level })
		for _, level := range levels {
			lvl := node.Add(ooxml.W("lvl", ooxml.WAttr("ilvl", strconv.Itoa(level.Level))))
			start := level.Start
			if start == 0 && !level.HasStart {
				start = 1
			}
			lvl.Add(ooxml.W("start", ooxml.WAttr("val", strconv.Itoa(start))))
			format := level.Format
			if format == "" {
				format = "decimal"
			}
			lvl.Add(ooxml.W("numFmt", ooxml.WAttr("val", format)))
			if level.HasRestart {
				lvl.Add(ooxml.W("lvlRestart", ooxml.WAttr("val", strconv.Itoa(level.Restart))))
			}
			if level.ParagraphStyleID != "" {
				lvl.Add(ooxml.W("pStyle", ooxml.WAttr("val", level.ParagraphStyleID)))
			}
			if level.IsLegal {
				lvl.Add(ooxml.W("isLgl"))
			}
			suffix := level.Suffix
			if suffix == "" {
				suffix = "tab"
			}
			lvl.Add(ooxml.W("suff", ooxml.WAttr("val", suffix)))
			lvl.Add(ooxml.W("lvlText", ooxml.WAttr("val", level.Text)))
			if level.HasPictureBullet {
				lvl.Add(ooxml.W("lvlPicBulletId", ooxml.WAttr("val", strconv.Itoa(level.PictureBulletID))))
			}
			if level.Justification != "" {
				lvl.Add(ooxml.W("lvlJc", ooxml.WAttr("val", alignValue(level.Justification))))
			}
			if p := paragraphPropsNode(level.Paragraph, ""); p != nil {
				lvl.Add(p)
			}
			if level.Run != nil {
				if r := runPropsNode(*level.Run); r != nil {
					lvl.Add(r)
				}
			}
		}
	}
	nums := append([]*core.Num(nil), numbering.Nums...)
	sort.SliceStable(nums, func(i, j int) bool { return nums[i].ID < nums[j].ID })
	for _, num := range nums {
		if num == nil {
			continue
		}
		node := root.Add(ooxml.W("num", ooxml.WAttr("numId", strconv.Itoa(num.ID))))
		node.Add(ooxml.W("abstractNumId", ooxml.WAttr("val", strconv.Itoa(num.AbstractNumID))))
		for _, override := range num.LevelOverrides {
			ov := node.Add(ooxml.W("lvlOverride", ooxml.WAttr("ilvl", strconv.Itoa(override.Level))))
			if override.Start != nil {
				ov.Add(ooxml.W("startOverride", ooxml.WAttr("val", strconv.Itoa(*override.Start))))
			}
			if override.LevelData != nil {
				// Reuse level serialization through a tiny abstract wrapper.
				temp := buildNumbering(core.Numbering{AbstractNums: []*core.AbstractNum{{ID: 0, Levels: []core.NumberingLevel{*override.LevelData}}}})
				if abs := temp.WChild("abstractNum"); abs != nil {
					if lvl := abs.WChild("lvl"); lvl != nil {
						ov.Add(lvl)
					}
				}
			}
		}
	}
	return root
}
