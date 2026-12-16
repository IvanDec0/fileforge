package wordml

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/docx/internal/core"
	"fileforge-desktop/docx/internal/ooxml"
)

func parseFootnotes(root *ooxml.Node, ctx *parseContext, source string) ([]core.Footnote, error) {
	var notes []core.Footnote
	if root == nil {
		return notes, nil
	}
	for _, node := range root.WChildren("footnote") {
		if typ, ok := node.WAttr("type"); ok && typ != "" {
			continue
		}
		id, ok := parseIntAttr(node, "id")
		if !ok || id < 0 {
			continue
		}
		blocks, err := ctx.parseBlocks(node, source)
		if err != nil {
			return nil, err
		}
		notes = append(notes, core.Footnote{ID: id, Content: blocks})
	}
	return notes, nil
}

func parseEndnotes(root *ooxml.Node, ctx *parseContext, source string) ([]core.Endnote, error) {
	var notes []core.Endnote
	if root == nil {
		return notes, nil
	}
	for _, node := range root.WChildren("endnote") {
		if typ, ok := node.WAttr("type"); ok && typ != "" {
			continue
		}
		id, ok := parseIntAttr(node, "id")
		if !ok || id < 0 {
			continue
		}
		blocks, err := ctx.parseBlocks(node, source)
		if err != nil {
			return nil, err
		}
		notes = append(notes, core.Endnote{ID: id, Content: blocks})
	}
	return notes, nil
}

func parseComments(root *ooxml.Node, ctx *parseContext, source string) ([]core.Comment, error) {
	var comments []core.Comment
	if root == nil {
		return comments, nil
	}
	for _, node := range root.WChildren("comment") {
		id, _ := parseIntAttr(node, "id")
		comment := core.Comment{ID: id}
		if v, ok := node.WAttr("author"); ok {
			comment.Author = v
		}
		if v, ok := node.WAttr("initials"); ok {
			comment.Initials = v
		}
		if v, ok := node.WAttr("date"); ok {
			if t, err := parseW3CDate(v); err == nil {
				comment.Date = t
			}
		}
		blocks, err := ctx.parseBlocks(node, source)
		if err != nil {
			return nil, err
		}
		comment.Content = blocks
		comments = append(comments, comment)
	}
	return comments, nil
}

func separatorNote(local string) *ooxml.Node {
	note := ooxml.W(local)
	return note
}

func buildFootnotes(notes []core.Footnote, writeBlocks func([]core.Block) ([]*ooxml.Node, error)) (*ooxml.Node, error) {
	root := ooxml.W("footnotes")
	sep := root.Add(ooxml.W("footnote", ooxml.WAttr("type", "separator"), ooxml.WAttr("id", "-1")))
	sepP := sep.Add(ooxml.W("p"))
	sepRun := sepP.Add(ooxml.W("r"))
	sepRun.Add(ooxml.W("separator"))
	cont := root.Add(ooxml.W("footnote", ooxml.WAttr("type", "continuationSeparator"), ooxml.WAttr("id", "0")))
	contP := cont.Add(ooxml.W("p"))
	contRun := contP.Add(ooxml.W("r"))
	contRun.Add(ooxml.W("continuationSeparator"))
	sorted := append([]core.Footnote(nil), notes...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for _, note := range sorted {
		node := root.Add(ooxml.W("footnote", ooxml.WAttr("id", strconv.Itoa(note.ID))))
		blocks := note.Content
		if len(blocks) == 0 {
			blocks = []core.Block{&core.Paragraph{}}
		}
		children, err := writeBlocks(blocks)
		if err != nil {
			return nil, err
		}
		node.Children = append(node.Children, children...)
	}
	return root, nil
}

func buildEndnotes(notes []core.Endnote, writeBlocks func([]core.Block) ([]*ooxml.Node, error)) (*ooxml.Node, error) {
	root := ooxml.W("endnotes")
	sep := root.Add(ooxml.W("endnote", ooxml.WAttr("type", "separator"), ooxml.WAttr("id", "-1")))
	sepP := sep.Add(ooxml.W("p"))
	sepRun := sepP.Add(ooxml.W("r"))
	sepRun.Add(ooxml.W("separator"))
	cont := root.Add(ooxml.W("endnote", ooxml.WAttr("type", "continuationSeparator"), ooxml.WAttr("id", "0")))
	contP := cont.Add(ooxml.W("p"))
	contRun := contP.Add(ooxml.W("r"))
	contRun.Add(ooxml.W("continuationSeparator"))
	sorted := append([]core.Endnote(nil), notes...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for _, note := range sorted {
		node := root.Add(ooxml.W("endnote", ooxml.WAttr("id", strconv.Itoa(note.ID))))
		blocks := note.Content
		if len(blocks) == 0 {
			blocks = []core.Block{&core.Paragraph{}}
		}
		children, err := writeBlocks(blocks)
		if err != nil {
			return nil, err
		}
		node.Children = append(node.Children, children...)
	}
	return root, nil
}

func buildComments(comments []core.Comment, writeBlocks func([]core.Block) ([]*ooxml.Node, error)) (*ooxml.Node, error) {
	root := ooxml.W("comments")
	sorted := append([]core.Comment(nil), comments...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for _, comment := range sorted {
		attrs := []ooxml.Attr{ooxml.WAttr("id", strconv.Itoa(comment.ID))}
		if comment.Author != "" {
			attrs = append(attrs, ooxml.WAttr("author", comment.Author))
		}
		if !comment.Date.IsZero() {
			attrs = append(attrs, ooxml.WAttr("date", comment.Date.UTC().Format(time.RFC3339)))
		}
		if comment.Initials != "" {
			attrs = append(attrs, ooxml.WAttr("initials", comment.Initials))
		}
		node := root.Add(ooxml.W("comment", attrs...))
		blocks := comment.Content
		if len(blocks) == 0 {
			blocks = []core.Block{&core.Paragraph{}}
		}
		children, err := writeBlocks(blocks)
		if err != nil {
			return nil, err
		}
		node.Children = append(node.Children, children...)
	}
	return root, nil
}

// ParseNoteSettings extracts footnote/endnote numbering and placement from a
// settings or section properties node.
func parseNoteSettings(node *ooxml.Node, settings *core.NoteSettings) {
	if node == nil {
		return
	}
	if fn := node.WChild("footnotePr"); fn != nil {
		parseNotePr(fn, &settings.Footnote)
	}
	if en := node.WChild("endnotePr"); en != nil {
		parseNotePr(en, &settings.Endnote)
	}
}

func parseNotePr(node *ooxml.Node, target *core.NoteNumbering) {
	if v := node.WChild("pos"); v != nil {
		target.Position = core.NotePosition(v.Val())
	}
	if v := node.WChild("numFmt"); v != nil {
		target.Format = core.PageNumberFormat(v.Val())
	}
	if v := node.WChild("numStart"); v != nil {
		if n, ok := parseInt(v.Val()); ok {
			target.Start = n
		}
	}
}

func buildNotePr(local string, cfg core.NoteNumbering) *ooxml.Node {
	node := ooxml.W(local)
	if cfg.Position != "" {
		node.Add(ooxml.W("pos", ooxml.WAttr("val", string(cfg.Position))))
	}
	if cfg.Format != "" {
		node.Add(ooxml.W("numFmt", ooxml.WAttr("val", string(cfg.Format))))
	}
	if cfg.Start > 0 {
		node.Add(ooxml.W("numStart", ooxml.WAttr("val", strconv.Itoa(cfg.Start))))
	}
	if len(node.Children) == 0 {
		return nil
	}
	return node
}

func escapeXMLText(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		case '\'':
			b.WriteString("&apos;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
