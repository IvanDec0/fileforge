// Numbering-aware DOCX list import.
//
// Word stores a list item as a plain paragraph plus a numbering reference
// (numId + ilvl); the bullet/number glyph is drawn by Word from numbering.xml.
// The docx library parses the numbering definitions into its model, so this
// file maps numId -> level -> numFmt. A paragraph whose format is "bullet"
// becomes a bullet list, every other format becomes an ordered list, and a
// reference with no readable definition keeps the body-paragraph fallback with
// a warning.
//
// A paragraph inside a list that carries no numbering reference (a wrapped
// continuation line) closes the list: v1 does not infer continuation items.
package document

import (
	"fmt"
	"strings"

	docx "github.com/IvanDec0/go-docx/docx"
)

// docxNumberingDefs maps a numbering instance and level to its Word number
// format ("bullet", "decimal", "lowerLetter", ...).
type docxNumberingDefs map[int]map[int]string

func (d docxNumberingDefs) levelFormat(numID, level int) (string, bool) {
	levels, ok := d[numID]
	if !ok {
		return "", false
	}
	format, ok := levels[level]
	return format, ok
}

// readDOCXNumbering reads the numbering definitions of an open document.
func readDOCXNumbering(source *docx.Document) (docxNumberingDefs, error) {
	if source == nil || source.Numbering() == nil {
		return nil, nil
	}
	numbering := source.Numbering()
	abstract := make(map[int]map[int]string, len(numbering.AbstractNums))
	for _, definition := range numbering.AbstractNums {
		if definition == nil {
			continue
		}
		levels := make(map[int]string, len(definition.Levels))
		for _, level := range definition.Levels {
			format := strings.TrimSpace(level.Format)
			if format == "" {
				continue
			}
			levels[level.Level] = format
		}
		if len(levels) > 0 {
			abstract[definition.ID] = levels
		}
	}
	defs := make(docxNumberingDefs, len(numbering.Nums))
	for _, instance := range numbering.Nums {
		if instance == nil {
			continue
		}
		base, ok := abstract[instance.AbstractNumID]
		if !ok {
			continue
		}
		levels := make(map[int]string, len(base)+len(instance.LevelOverrides))
		for level, format := range base {
			levels[level] = format
		}
		for _, override := range instance.LevelOverrides {
			if override.LevelData != nil && strings.TrimSpace(override.LevelData.Format) != "" {
				levels[override.Level] = strings.TrimSpace(override.LevelData.Format)
			}
		}
		defs[instance.ID] = levels
	}
	return defs, nil
}

// docxListEntry is either a block node or a nested list, kept in document
// order so a nested list can follow the item's paragraphs.
type docxListEntry struct {
	node Node
	list *docxList
}

type docxListItem struct {
	entries []docxListEntry
}

type docxList struct {
	level   int
	ordered bool
	items   []*docxListItem
}

func (l *docxList) node() Node {
	nodeType := "bulletList"
	if l.ordered {
		nodeType = "orderedList"
	}
	list := Node{Type: nodeType}
	for _, item := range l.items {
		itemNode := Node{Type: "listItem"}
		for _, entry := range item.entries {
			if entry.list != nil {
				itemNode.Content = append(itemNode.Content, entry.list.node())
				continue
			}
			itemNode.Content = append(itemNode.Content, entry.node)
		}
		if len(itemNode.Content) == 0 {
			itemNode.Content = []Node{{Type: "paragraph"}}
		}
		list.Content = append(list.Content, itemNode)
	}
	return list
}

// docxListBuilder assembles nested lists from a flat sequence of numbered
// paragraphs. The stack holds the currently open list per level.
type docxListBuilder struct {
	stack []*docxList
	roots []*docxList
}

func (b *docxListBuilder) add(level int, ordered bool, item *docxListItem) {
	for len(b.stack) > 0 && b.stack[len(b.stack)-1].level > level {
		b.stack = b.stack[:len(b.stack)-1]
	}
	if len(b.stack) > 0 {
		top := b.stack[len(b.stack)-1]
		if top.level == level {
			if top.ordered == ordered {
				top.items = append(top.items, item)
				return
			}
			b.stack = b.stack[:len(b.stack)-1]
		}
	}
	list := &docxList{level: level, ordered: ordered, items: []*docxListItem{item}}
	if len(b.stack) == 0 {
		b.roots = append(b.roots, list)
	} else {
		parent := b.stack[len(b.stack)-1]
		if len(parent.items) == 0 {
			parent.items = append(parent.items, &docxListItem{})
		}
		last := parent.items[len(parent.items)-1]
		last.entries = append(last.entries, docxListEntry{list: list})
	}
	b.stack = append(b.stack, list)
}

func (b *docxListBuilder) flush() []Node {
	if len(b.roots) == 0 {
		b.stack = nil
		return nil
	}
	nodes := make([]Node, 0, len(b.roots))
	for _, list := range b.roots {
		nodes = append(nodes, list.node())
	}
	b.roots = nil
	b.stack = nil
	return nodes
}

func (i *docxImporter) appendNumberedParagraph(lists *docxListBuilder, paragraph *docx.Paragraph) bool {
	reference := paragraph.Properties.Numbering
	if reference == nil {
		return false
	}
	level := reference.Level
	if level < 0 {
		level = 0
	}
	if level > 8 {
		i.warn(fmt.Sprintf("A list item at level %d was clamped to level 9.", level+1))
		level = 8
	}
	format, ok := i.numbering.levelFormat(reference.NumID, level)
	if !ok {
		i.warn(fmt.Sprintf(
			"List %d has no readable numbering definition and its items were imported as body paragraphs.",
			reference.NumID,
		))
		return false
	}
	if strings.EqualFold(format, "none") {
		return false
	}

	inlines, images, pageBreak := i.paragraphContent(paragraph)
	paragraphAttrs := map[string]any{}
	if alignment := docxAlignment(paragraph.Properties.Alignment); alignment != "" {
		paragraphAttrs["textAlign"] = alignment
	}
	itemParagraph := Node{Type: "paragraph", Content: inlines}
	if len(paragraphAttrs) > 0 {
		itemParagraph.Attrs = paragraphAttrs
	}
	item := &docxListItem{}
	item.entries = append(item.entries, docxListEntry{node: itemParagraph})
	for _, image := range images {
		item.entries = append(item.entries, docxListEntry{node: image})
	}
	if pageBreak {
		item.entries = append(item.entries, docxListEntry{node: Node{Type: "pageBreak"}})
	}
	lists.add(level, !strings.EqualFold(format, "bullet"), item)
	return true
}
