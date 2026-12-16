package ooxml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Attr is an XML attribute with an optional namespace.
type Attr struct {
	Space string
	Local string
	Value string
}

// Node is a namespace-aware XML element. Text holds character data for leaf
// elements; WordprocessingML stores all text in leaf elements such as w:t.
type Node struct {
	Space    string
	Local    string
	Attrs    []Attr
	Children []*Node
	Text     string
}

// E creates an element. Nil children are ignored.
func E(space, local string, attrs []Attr, children ...*Node) *Node {
	n := &Node{Space: space, Local: local, Attrs: append([]Attr(nil), attrs...)}
	for _, child := range children {
		if child != nil {
			n.Children = append(n.Children, child)
		}
	}
	return n
}

// W creates a WordprocessingML element.
func W(local string, attrs ...Attr) *Node { return E(NSWord, local, attrs) }

// R creates an officeDocument relationships namespace element.
func R(local string, attrs ...Attr) *Node { return E(NSRel, local, attrs) }

// A creates a DrawingML main element.
func A(local string, attrs ...Attr) *Node { return E(NSDrawing, local, attrs) }

// WP creates a WordprocessingDrawing element.
func WP(local string, attrs ...Attr) *Node { return E(NSWordDrawing, local, attrs) }

// PIC creates a DrawingML picture element.
func PIC(local string, attrs ...Attr) *Node { return E(NSPicture, local, attrs) }

// WAttr creates an attribute in the WordprocessingML namespace.
func WAttr(local, value string) Attr { return Attr{Space: NSWord, Local: local, Value: value} }

// RAttr creates an attribute in the officeDocument relationships namespace.
func RAttr(local, value string) Attr { return Attr{Space: NSRel, Local: local, Value: value} }

// AttrNS creates a namespaced attribute.
func AttrNS(space, local, value string) Attr { return Attr{Space: space, Local: local, Value: value} }

// AttrPlain creates an unnamespaced attribute.
func AttrPlain(local, value string) Attr { return Attr{Local: local, Value: value} }

// Ch creates a child element.
func (n *Node) Ch(space, local string, attrs []Attr, children ...*Node) *Node {
	child := E(space, local, attrs, children...)
	n.Children = append(n.Children, child)
	return child
}

// Add appends a child element and returns the child for chaining.
func (n *Node) Add(child *Node) *Node {
	if child != nil {
		n.Children = append(n.Children, child)
	}
	return child
}

// AddText appends a child element with text content and optional xml:space
// preserve when whitespace is significant.
func (n *Node) AddText(space, local, text string) *Node {
	child := E(space, local, nil)
	child.Text = text
	if needsPreserve(text) {
		child.SetAttr(NSXML, "space", "preserve")
	}
	n.Children = append(n.Children, child)
	return child
}

func needsPreserve(text string) bool {
	if text == "" {
		return false
	}
	return strings.TrimSpace(text) != text || strings.ContainsAny(text, "\t\n\r")
}

// Attr returns the first matching attribute value.
func (n *Node) Attr(space, local string) (string, bool) {
	if n == nil {
		return "", false
	}
	space = NormalizeSpace(space)
	for _, attr := range n.Attrs {
		if attr.Local == local && (attr.Space == space || (space == "" && attr.Space == "")) {
			return attr.Value, true
		}
	}
	return "", false
}

// WAttr returns a WordprocessingML attribute value.
func (n *Node) WAttr(local string) (string, bool) { return n.Attr(NSWord, local) }

// RAttr returns an officeDocument relationships attribute value (for example
// r:id or r:embed).
func (n *Node) RAttr(local string) (string, bool) { return n.Attr(NSRel, local) }

// PlainAttr returns an unnamespaced attribute value.
func (n *Node) PlainAttr(local string) (string, bool) { return n.Attr("", local) }

// AttrOrW returns a WordprocessingML attribute or a plain attribute, then
// fallback. Some producers omit the w namespace prefix for attribute values.
func (n *Node) AttrOrW(local, fallback string) string {
	if v, ok := n.WAttr(local); ok {
		return v
	}
	if v, ok := n.PlainAttr(local); ok {
		return v
	}
	return fallback
}

// SetAttr sets or replaces an attribute preserving existing order when
// possible.
func (n *Node) SetAttr(space, local, value string) {
	if n == nil {
		return
	}
	space = NormalizeSpace(space)
	for i := range n.Attrs {
		if n.Attrs[i].Local == local && n.Attrs[i].Space == space {
			n.Attrs[i].Value = value
			return
		}
	}
	n.Attrs = append(n.Attrs, Attr{Space: space, Local: local, Value: value})
}

// SetWAttr sets a WordprocessingML attribute.
func (n *Node) SetWAttr(local, value string) { n.SetAttr(NSWord, local, value) }

// SetRAttr sets a relationships-namespace attribute.
func (n *Node) SetRAttr(local, value string) { n.SetAttr(NSRel, local, value) }

// RemoveAttr removes all matching attributes.
func (n *Node) RemoveAttr(space, local string) {
	if n == nil {
		return
	}
	space = NormalizeSpace(space)
	out := n.Attrs[:0]
	for _, attr := range n.Attrs {
		if attr.Local == local && attr.Space == space {
			continue
		}
		out = append(out, attr)
	}
	n.Attrs = out
}

// RemoveWAttr removes a WordprocessingML attribute.
func (n *Node) RemoveWAttr(local string) { n.RemoveAttr(NSWord, local) }

// Child returns the first direct child with the namespace and local name.
func (n *Node) Child(space, local string) *Node {
	if n == nil {
		return nil
	}
	space = NormalizeSpace(space)
	for _, child := range n.Children {
		if child.Local == local && (child.Space == space || space == "") {
			return child
		}
	}
	return nil
}

// WChild returns the first direct WordprocessingML child.
func (n *Node) WChild(local string) *Node { return n.Child(NSWord, local) }

// ChildrenOf returns all direct children matching the namespace and local
// name.
func (n *Node) ChildrenOf(space, local string) []*Node {
	if n == nil {
		return nil
	}
	space = NormalizeSpace(space)
	var out []*Node
	for _, child := range n.Children {
		if child.Local == local && (child.Space == space || space == "") {
			out = append(out, child)
		}
	}
	return out
}

// WChildren returns all direct WordprocessingML children with local name.
func (n *Node) WChildren(local string) []*Node { return n.ChildrenOf(NSWord, local) }

// HasWChild reports whether a direct WordprocessingML child exists.
func (n *Node) HasWChild(local string) bool { return n.WChild(local) != nil }

// TextContent returns concatenated descendant text.
func (n *Node) TextContent() string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*Node)
	walk = func(node *Node) {
		if node.Text != "" {
			b.WriteString(node.Text)
		}
		for _, child := range node.Children {
			walk(child)
		}
	}
	walk(n)
	return b.String()
}

// Clone returns a deep copy of the node.
func (n *Node) Clone() *Node {
	if n == nil {
		return nil
	}
	clone := &Node{Space: n.Space, Local: n.Local, Text: n.Text}
	clone.Attrs = append([]Attr(nil), n.Attrs...)
	clone.Children = make([]*Node, len(n.Children))
	for i, child := range n.Children {
		clone.Children[i] = child.Clone()
	}
	return clone
}

// Detach removes the first child equal to target and returns it.
func (n *Node) Detach(target *Node) *Node {
	if n == nil || target == nil {
		return nil
	}
	for i, child := range n.Children {
		if child == target {
			copy(n.Children[i:], n.Children[i+1:])
			n.Children[len(n.Children)-1] = nil
			n.Children = n.Children[:len(n.Children)-1]
			return child
		}
	}
	return nil
}

// ValueAttr returns the w:val attribute or empty string.
func (n *Node) Val() string { return n.AttrOrW("val", "") }

// OnOff interprets a WordprocessingML on/off element: absent w:val means true;
// val="0"/"false"/"off" means false.
func (n *Node) OnOff() bool {
	if n == nil {
		return false
	}
	v, ok := n.WAttr("val")
	if !ok {
		if pv, pok := n.PlainAttr("val"); pok {
			v = pv
			ok = true
		}
	}
	if !ok {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "0", "false", "off", "no":
		return false
	default:
		return true
	}
}

// ParseLimits bounds XML parsing for untrusted input.
type ParseLimits struct {
	MaxElements int
	MaxDepth    int
}

// Parse decodes a complete XML document into a namespace-aware Node tree. The
// returned root is the first element; XML declarations, comments and
// processing instructions are ignored.
func Parse(data []byte, limits ParseLimits) (*Node, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("ooxml: empty XML document")
	}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.Strict = true
	var stack []*Node
	var root *Node
	elements := 0
	for {
		token, err := decoder.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("ooxml: parse XML: %w", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			elements++
			if limits.MaxElements > 0 && elements > limits.MaxElements {
				return nil, fmt.Errorf("ooxml: XML element limit %d exceeded", limits.MaxElements)
			}
			if limits.MaxDepth > 0 && len(stack)+1 > limits.MaxDepth {
				return nil, fmt.Errorf("ooxml: XML depth limit %d exceeded", limits.MaxDepth)
			}
			node := &Node{Space: NormalizeSpace(t.Name.Space), Local: t.Name.Local}
			for _, attr := range t.Attr {
				if attr.Name.Local == "xmlns" || attr.Name.Space == "xmlns" {
					continue
				}
				node.Attrs = append(node.Attrs, Attr{
					Space: NormalizeSpace(attr.Name.Space),
					Local: attr.Name.Local,
					Value: attr.Value,
				})
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, fmt.Errorf("ooxml: multiple root elements")
				}
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, node)
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, fmt.Errorf("ooxml: unexpected closing element %s", t.Name.Local)
			}
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) == 0 {
				continue
			}
			text := string(t)
			if strings.TrimSpace(text) == "" {
				continue
			}
			parent := stack[len(stack)-1]
			parent.Text += text
		}
	}
	if root == nil {
		return nil, fmt.Errorf("ooxml: no root element")
	}
	return root, nil
}

// Marshal serializes the node tree with an XML declaration and namespace
// declarations on the root. Output is deterministic.
func Marshal(root *Node) []byte {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	used := collectSpaces(root)
	prefixes := assignPrefixes(used)
	writeNode(&buf, root, prefixes, true)
	buf.WriteByte('\n')
	return buf.Bytes()
}

// MarshalFragment serializes a single node as a self-contained XML fragment
// (no XML declaration) with its namespace declarations on the node itself.
// This is used to preserve unknown body/inline/run XML verbatim.
func MarshalFragment(root *Node) []byte {
	if root == nil {
		return nil
	}
	var buf bytes.Buffer
	used := collectSpaces(root)
	prefixes := assignPrefixes(used)
	writeNode(&buf, root, prefixes, true)
	return buf.Bytes()
}

func collectSpaces(root *Node) map[string]bool {
	used := make(map[string]bool)
	var walk func(*Node)
	walk = func(n *Node) {
		if n == nil {
			return
		}
		if n.Space != "" {
			used[normalizeForOutput(n.Space)] = true
		}
		for _, attr := range n.Attrs {
			if attr.Space != "" && attr.Space != NSXML {
				used[normalizeForOutput(attr.Space)] = true
			}
		}
		for _, child := range n.Children {
			walk(child)
		}
	}
	walk(root)
	return used
}

func normalizeForOutput(space string) string {
	space = NormalizeSpace(space)
	if space == NSXML {
		return NSXML
	}
	return space
}

func assignPrefixes(used map[string]bool) map[string]string {
	prefixes := make(map[string]string)
	for _, entry := range canonicalPrefixes {
		if used[entry.space] {
			prefixes[entry.space] = entry.prefix
		}
	}
	var unknown []string
	for space := range used {
		if _, ok := prefixes[space]; !ok && space != NSXML {
			unknown = append(unknown, space)
		}
	}
	sort.Strings(unknown)
	for i, space := range unknown {
		prefixes[space] = fmt.Sprintf("ns%d", i+1)
	}
	return prefixes
}

func writeNode(buf *bytes.Buffer, n *Node, prefixes map[string]string, root bool) {
	if n == nil {
		return
	}
	space := normalizeForOutput(n.Space)
	buf.WriteByte('<')
	if space != "" && space != NSXML {
		buf.WriteString(prefixes[space])
		buf.WriteByte(':')
	}
	buf.WriteString(n.Local)
	if root {
		// Emit canonical namespace declarations first, then unknown ones in
		// deterministic order.
		for _, entry := range canonicalPrefixes {
			if _, ok := prefixes[entry.space]; !ok {
				continue
			}
			if entry.prefix == "" {
				fmt.Fprintf(buf, ` xmlns="%s"`, escapeAttr(entry.space))
			} else {
				fmt.Fprintf(buf, ` xmlns:%s="%s"`, entry.prefix, escapeAttr(entry.space))
			}
		}
		var extras []string
		for space, prefix := range prefixes {
			if _, ok := PrefixFor(space); !ok {
				extras = append(extras, space)
			}
			_ = prefix
		}
		sort.Strings(extras)
		for _, space := range extras {
			prefix := prefixes[space]
			if prefix == "" {
				fmt.Fprintf(buf, ` xmlns="%s"`, escapeAttr(space))
			} else {
				fmt.Fprintf(buf, ` xmlns:%s="%s"`, prefix, escapeAttr(space))
			}
		}
	}
	for _, attr := range n.Attrs {
		buf.WriteByte(' ')
		attrSpace := normalizeForOutput(attr.Space)
		if attrSpace == NSXML {
			buf.WriteString("xml:")
			buf.WriteString(attr.Local)
		} else if attrSpace != "" {
			if prefix, ok := prefixes[attrSpace]; ok && prefix != "" {
				buf.WriteString(prefix)
				buf.WriteByte(':')
			} else if attrSpace == NSWord {
				buf.WriteString("w:")
			}
			buf.WriteString(attr.Local)
		} else {
			buf.WriteString(attr.Local)
		}
		buf.WriteString(`="`)
		buf.WriteString(escapeAttr(attr.Value))
		buf.WriteByte('"')
	}
	buf.WriteByte('>')
	if n.Text != "" {
		buf.WriteString(escapeText(n.Text))
	}
	for _, child := range n.Children {
		writeNode(buf, child, prefixes, false)
	}
	buf.WriteString("</")
	if space != "" && space != NSXML {
		buf.WriteString(prefixes[space])
		buf.WriteByte(':')
	}
	buf.WriteString(n.Local)
	buf.WriteByte('>')
}

func escapeAttr(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return strings.ReplaceAll(strings.ReplaceAll(buf.String(), "\n", "&#xA;"), "\r", "&#xD;")
}

func escapeText(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}
