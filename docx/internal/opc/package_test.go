package opc

import (
	"archive/zip"
	"bytes"
	"errors"
	"strings"
	"testing"

	"fileforge-desktop/docx/internal/core"
)

func TestPackageRoundTripContentTypesAndRelationships(t *testing.T) {
	pkg := New()
	pkg.SetDefaultType("png", "image/png")
	pkg.SetOverrideType("word/document.xml", "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml")
	if err := pkg.SetPart("word/document.xml", []byte("<doc/>")); err != nil {
		t.Fatal(err)
	}
	rootRel := pkg.AddRelationship("", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument", "word/document.xml", false)
	rid := pkg.EnsureRelationship("word/document.xml", "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink", "https://example.com", true)
	if rootRel == "" || rid == "" {
		t.Fatal("expected relationship ids")
	}
	mediaPart, imageRID, err := pkg.AddMedia("word/document.xml", []byte("image-bytes"), core.ImagePNG)
	if err != nil {
		t.Fatal(err)
	}
	if mediaPart != "word/media/"+shaPrefix("image-bytes")+".png" || imageRID == "" {
		t.Fatalf("unexpected media part %q rid %q", mediaPart, imageRID)
	}
	// Adding the same bytes again dedupes the media part and relationship.
	againPart, againRID, err := pkg.AddMedia("word/document.xml", []byte("image-bytes"), core.ImagePNG)
	if err != nil || againPart != mediaPart || againRID != imageRID {
		t.Fatalf("dedupe failed: %q %q %v", againPart, againRID, err)
	}

	data, err := pkg.Write(core.SaveOptions{Deterministic: true})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	// The serialized [Content_Types].xml and .rels must declare their OPC
	// namespaces; Word rejects unqualified package parts.
	if !strings.Contains(readZipEntry(t, data, "[Content_Types].xml"), "http://schemas.openxmlformats.org/package/2006/content-types") {
		t.Fatal("missing content types namespace")
	}
	if !strings.Contains(readZipEntry(t, data, "_rels/.rels"), "http://schemas.openxmlformats.org/package/2006/relationships") {
		t.Fatal("missing relationships namespace")
	}
	opened, err := Open(data, core.DefaultOpenOptions())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got, _ := opened.Part("word/document.xml"); string(got) != "<doc/>" {
		t.Fatalf("document part = %q", got)
	}
	if got, _ := opened.Part(mediaPart); string(got) != "image-bytes" {
		t.Fatalf("media part = %q", got)
	}
	if ct := opened.ContentType("word/document.xml"); !strings.Contains(ct, "wordprocessingml.document.main+xml") {
		t.Fatalf("content type = %q", ct)
	}
	if ct := opened.ContentType(mediaPart); ct != "image/png" {
		t.Fatalf("media content type = %q", ct)
	}
	rels := opened.RelationshipsFrom("")
	if len(rels) != 1 || rels[0].Target != "word/document.xml" {
		t.Fatalf("root rels = %+v", rels)
	}
	docRels := opened.RelationshipsFrom("word/document.xml")
	foundLink, foundImage := false, false
	for _, rel := range docRels {
		if rel.ID == rid && rel.External && rel.Target == "https://example.com" {
			foundLink = true
		}
		if rel.ID == imageRID && rel.Target == "media/"+shaPrefix("image-bytes")+".png" {
			foundImage = true
		}
	}
	if !foundLink || !foundImage {
		t.Fatalf("document relationships = %+v", docRels)
	}
	// Deterministic writes must be byte-identical.
	second, err := pkg.Write(core.SaveOptions{Deterministic: true})
	if err != nil || !bytes.Equal(data, second) {
		t.Fatalf("deterministic write mismatch: %v", err)
	}
}

func shaPrefix(text string) string {
	pkg := New()
	part, _, _ := pkg.AddMedia("", []byte(text), core.ImagePNG)
	base := strings.TrimPrefix(part, "word/media/")
	return strings.TrimSuffix(base, ".png")
}

func TestRelationshipPathHelpers(t *testing.T) {
	cases := map[string]string{
		"":                  "_rels/.rels",
		"word/document.xml": "word/_rels/document.xml.rels",
		"word/header1.xml":  "word/_rels/header1.xml.rels",
	}
	for source, want := range cases {
		if got := RelsPathFor(source); got != want {
			t.Errorf("RelsPathFor(%q) = %q, want %q", source, got, want)
		}
		back, err := RelsSourcePart(want)
		if err != nil || back != source {
			t.Errorf("RelsSourcePart(%q) = %q, %v; want %q", want, back, err, source)
		}
	}
	if _, err := RelsSourcePart("word/bad.xml"); err == nil {
		t.Fatal("invalid relationships path should fail")
	}
	if got, external, err := ResolveTarget("word/document.xml", "media/a.png", false); err != nil || external || got != "word/media/a.png" {
		t.Fatalf("ResolveTarget = %q %v %v", got, external, err)
	}
	if got, external, err := ResolveTarget("word/header1.xml", "media/a.png", false); err != nil || external || got != "word/media/a.png" {
		t.Fatalf("ResolveTarget header = %q %v %v", got, external, err)
	}
	if got, external, err := ResolveTarget("word/header1.xml", "../media/a.png", false); err != nil || external || got != "media/a.png" {
		t.Fatalf("ResolveTarget parent = %q %v %v", got, external, err)
	}
	if got, external, err := ResolveTarget("", "https://example.com", true); err != nil || !external || got != "https://example.com" {
		t.Fatalf("ResolveTarget external = %q %v %v", got, external, err)
	}
	if got := RelativeTarget("word/document.xml", "word/media/a.png"); got != "media/a.png" {
		t.Fatalf("RelativeTarget = %q", got)
	}
	if got := RelativeTarget("word/header1.xml", "word/media/a.png"); got != "media/a.png" {
		t.Fatalf("RelativeTarget header = %q", got)
	}
}

func TestPackageLimitsAndInvalidInput(t *testing.T) {
	if _, err := Open(nil, core.DefaultOpenOptions()); !errors.Is(err, core.ErrInvalidPackage) {
		t.Fatalf("empty package error = %v", err)
	}
	if _, err := Open([]byte("not a zip"), core.DefaultOpenOptions()); !errors.Is(err, core.ErrInvalidPackage) {
		t.Fatalf("bad zip error = %v", err)
	}

	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entries := map[string][]byte{
		"[Content_Types].xml": []byte(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`),
		"word/document.xml":   bytes.Repeat([]byte("a"), 1024),
	}
	for name, data := range entries {
		w, _ := writer.Create(name)
		_, _ = w.Write(data)
	}
	_ = writer.Close()
	if _, err := Open(buf.Bytes(), core.OpenOptions{MaxParts: 1}); !errors.Is(err, core.ErrResourceLimit) {
		t.Fatalf("part limit error = %v", err)
	}
	if _, err := Open(buf.Bytes(), core.OpenOptions{MaxPartBytes: 10}); !errors.Is(err, core.ErrResourceLimit) {
		t.Fatalf("part byte limit error = %v", err)
	}
	if _, err := Open(buf.Bytes(), core.OpenOptions{MaxTotalBytes: 100}); !errors.Is(err, core.ErrResourceLimit) {
		t.Fatalf("total byte limit error = %v", err)
	}

	// Missing content types is an invalid package.
	var noTypes bytes.Buffer
	w2 := zip.NewWriter(&noTypes)
	entry, _ := w2.Create("word/document.xml")
	_, _ = entry.Write([]byte("<doc/>"))
	_ = w2.Close()
	if _, err := Open(noTypes.Bytes(), core.DefaultOpenOptions()); !errors.Is(err, core.ErrInvalidPackage) {
		t.Fatalf("missing content types error = %v", err)
	}

	// Entries escaping the package root are rejected.
	var evil bytes.Buffer
	w3 := zip.NewWriter(&evil)
	entry, _ = w3.Create("../evil.xml")
	_, _ = entry.Write([]byte("x"))
	_ = w3.Close()
	if _, err := Open(evil.Bytes(), core.DefaultOpenOptions()); !errors.Is(err, core.ErrInvalidPackage) {
		t.Fatalf("path traversal error = %v", err)
	}
}

func readZipEntry(t *testing.T, data []byte, name string) string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	for _, file := range reader.File {
		if file.Name != name {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		defer rc.Close()
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(rc); err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return buf.String()
	}
	t.Fatalf("zip missing %s", name)
	return ""
}
