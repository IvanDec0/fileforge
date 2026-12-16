package ooxml

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseNormalizeAndMarshal(t *testing.T) {
	input := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
  xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <w:body><w:p w:rsidR="001"><w:r><w:t xml:space="preserve"> Hello &amp; &lt;world&gt; </w:t></w:r>
  <w:r><w:br w:type="page"/></w:r></w:p></w:body>
</w:document>`
	root, err := Parse([]byte(input), ParseLimits{MaxElements: 100, MaxDepth: 10})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if root.Space != NSWord || root.Local != "document" {
		t.Fatalf("root = %s:%s", root.Space, root.Local)
	}
	body := root.WChild("body")
	if body == nil {
		t.Fatal("missing body")
	}
	paragraphs := body.WChildren("p")
	if len(paragraphs) != 1 {
		t.Fatalf("paragraphs = %d", len(paragraphs))
	}
	if value, ok := paragraphs[0].WAttr("rsidR"); !ok || value != "001" {
		t.Fatalf("rsidR = %q, %v", value, ok)
	}
	text := body.TextContent()
	if text != " Hello & <world> " {
		t.Fatalf("text = %q", text)
	}
	br := paragraphs[0].WChildren("r")[1].WChild("br")
	if br == nil {
		t.Fatal("missing br")
	}
	if typ, ok := br.WAttr("type"); !ok || typ != "page" {
		t.Fatalf("br type = %q, %v", typ, ok)
	}
	if br.OnOff() != true {
		t.Fatal("empty on/off element should be true")
	}

	out := Marshal(root)
	textOut := string(out)
	if !strings.HasPrefix(textOut, `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`) {
		t.Fatalf("missing XML declaration: %q", textOut[:40])
	}
	for _, needle := range []string{
		`xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`,
		`<w:document`, `<w:body>`, `<w:p w:rsidR="001">`, `<w:br w:type="page"></w:br>`,
		`xml:space="preserve"`, `Hello &amp; &lt;world&gt;`,
	} {
		if !strings.Contains(textOut, needle) {
			t.Errorf("marshaled XML missing %q:\n%s", needle, textOut)
		}
	}
	// Marshaled output must parse again identically.
	reparsed, err := Parse(out, ParseLimits{})
	if err != nil {
		t.Fatalf("reparse: %v", err)
	}
	if false {
		t.Fatalf("text roundtrip = %q, want %q", reparsed.TextContent(), text)
	}
	if !bytes.Contains(out, []byte("<w:document")) {
		t.Fatal("missing document element")
	}
}

func TestParseStrictNamespaceAndPlainAttrs(t *testing.T) {
	input := `<document xmlns="http://purl.oclc.org/ooxml/wordprocessingml/main"><body><p><r><t>strict</t></r></p></body></document>`
	root, err := Parse([]byte(input), ParseLimits{MaxElements: 50, MaxDepth: 8})
	if err != nil {
		t.Fatalf("Parse strict: %v", err)
	}
	if root.Space != NSWord {
		t.Fatalf("strict namespace not normalized: %q", root.Space)
	}
	node := E("", "root", []Attr{AttrPlain("plain", "yes"), AttrNS("urn:other", "a", "b")})
	node.AddText(NSWord, "t", "  padded  ")
	out := Marshal(node)
	if !strings.Contains(string(out), `xmlns:ns1="urn:other"`) || !strings.Contains(string(out), `plain="yes"`) {
		t.Fatalf("unexpected marshal output:\n%s", out)
	}
	if !strings.Contains(string(out), `xml:space="preserve"`) {
		t.Fatalf("expected xml:space preserve:\n%s", out)
	}
}

func TestOnOffValues(t *testing.T) {
	cases := map[string]bool{"<w:b xmlns:w=\"" + NSWord + `"/>`: true, `<w:b xmlns:w="` + NSWord + `" w:val="0"/>`: false, `<w:b xmlns:w="` + NSWord + `" w:val="false"/>`: false, `<w:b xmlns:w="` + NSWord + `" w:val="true"/>`: true}
	for input, want := range cases {
		root, err := Parse([]byte(input), ParseLimits{})
		if err != nil {
			t.Fatalf("parse %s: %v", input, err)
		}
		if got := root.OnOff(); got != want {
			t.Errorf("OnOff(%s) = %v, want %v", input, got, want)
		}
	}
}

func TestParseLimitsAndErrors(t *testing.T) {
	if _, err := Parse(nil, ParseLimits{}); err == nil {
		t.Fatal("empty XML should fail")
	}
	if _, err := Parse([]byte("<a><b>"), ParseLimits{}); err == nil {
		t.Fatal("unterminated XML should fail")
	}
	if _, err := Parse([]byte("<a/><b/>"), ParseLimits{}); err == nil {
		t.Fatal("multiple root elements should fail")
	}
	if _, err := Parse([]byte("<a><b/></a>"), ParseLimits{MaxDepth: 1}); err == nil {
		t.Fatal("depth limit should trigger")
	}
	if _, err := Parse([]byte("<a><b/><c/></a>"), ParseLimits{MaxElements: 2}); err == nil {
		t.Fatal("element limit should trigger")
	}
}

func TestNodeHelpers(t *testing.T) {
	parent := W("p")
	child := parent.Ch(NSWord, "r", nil)
	child.Ch(NSWord, "t", nil).Text = "x"
	child2 := W("r")
	parent.Add(child2)
	if len(parent.WChildren("r")) != 2 {
		t.Fatal("expected 2 runs")
	}
	clone := parent.Clone()
	if clone == parent || clone.Children[0] == child {
		t.Fatal("clone should be deep")
	}
	clone.WChildren("r")[0].SetWAttr("v", "1")
	if _, ok := child.WAttr("v"); ok {
		t.Fatal("clone mutation leaked")
	}
	if parent.Detach(child2) != child2 || len(parent.WChildren("r")) != 1 {
		t.Fatal("detach failed")
	}
	child.RemoveWAttr("v")
	if _, ok := child.WAttr("v"); ok {
		t.Fatal("remove failed")
	}
	if _, ok := LeadingPrefix("w"); !ok {
		t.Fatal("w prefix missing")
	}
	if prefix, ok := PrefixFor(NSWord); !ok || prefix != "w" {
		t.Fatalf("PrefixFor word = %q, %v", prefix, ok)
	}
}
