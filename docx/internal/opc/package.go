// Package opc implements the Open Packaging Conventions (OPC) container used
// by DOCX files: a ZIP package with content types, part and package
// relationships, and raw part storage with deterministic serialization.
package opc

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"fileforge-desktop/docx/internal/core"
)

const (
	contentTypesPart = "[Content_Types].xml"
	relsContentType  = "application/vnd.openxmlformats-package.relationships+xml"
)

// Relationship is an OPC relationship from a source part (empty source means
// the package root) to a target part or external resource.
type Relationship struct {
	ID       string
	Type     string
	Target   string
	External bool
}

// Package is an in-memory OPC package. Parts are keyed by normalized part name
// without a leading slash (for example "word/document.xml").
type Package struct {
	Parts         map[string][]byte
	DefaultTypes  map[string]string
	OverrideTypes map[string]string
	Relationships map[string][]Relationship
	nextRelID     map[string]int
}

// New creates an empty package.
func New() *Package {
	return &Package{
		Parts:         make(map[string][]byte),
		DefaultTypes:  map[string]string{"rels": relsContentType},
		OverrideTypes: make(map[string]string),
		Relationships: make(map[string][]Relationship),
		nextRelID:     make(map[string]int),
	}
}

// NormalizePartName cleans a zip entry or relationship target into a package
// part name. It rejects entries escaping the package root.
func NormalizePartName(name string) (string, error) {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	name = strings.TrimPrefix(name, "/")
	if name == "" {
		return "", fmt.Errorf("%w: empty part name", core.ErrInvalidPackage)
	}
	cleaned := path.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("%w: invalid part name %q", core.ErrInvalidPackage, name)
	}
	return cleaned, nil
}

// Open reads a DOCX/OPC zip package with resource limits.
func Open(data []byte, opts core.OpenOptions) (*Package, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: empty package", core.ErrInvalidPackage)
	}
	defaults := core.DefaultOpenOptions()
	if opts.MaxParts <= 0 {
		opts.MaxParts = defaults.MaxParts
	}
	if opts.MaxPartBytes <= 0 {
		opts.MaxPartBytes = defaults.MaxPartBytes
	}
	if opts.MaxTotalBytes <= 0 {
		opts.MaxTotalBytes = defaults.MaxTotalBytes
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("%w: open zip: %v", core.ErrInvalidPackage, err)
	}
	if len(reader.File) > opts.MaxParts {
		return nil, fmt.Errorf("%w: %d entries exceeds %d", core.ErrResourceLimit, len(reader.File), opts.MaxParts)
	}
	pkg := New()
	var total int64
	rawRels := make(map[string][]byte)
	var contentTypes []byte
	for _, file := range reader.File {
		if file.FileInfo().IsDir() {
			continue
		}
		if file.Flags&0x1 != 0 {
			return nil, fmt.Errorf("%w: encrypted zip entry %q", core.ErrUnsupported, file.Name)
		}
		name, err := NormalizePartName(file.Name)
		if err != nil {
			return nil, err
		}
		if _, exists := pkg.Parts[name]; exists {
			return nil, fmt.Errorf("%w: duplicate part %q", core.ErrInvalidPackage, name)
		}
		if file.UncompressedSize64 > uint64(opts.MaxPartBytes) {
			return nil, fmt.Errorf("%w: part %q exceeds %d bytes", core.ErrResourceLimit, name, opts.MaxPartBytes)
		}
		rc, err := file.Open()
		if err != nil {
			return nil, fmt.Errorf("%w: open part %q: %v", core.ErrInvalidPackage, name, err)
		}
		limited := io.LimitReader(rc, opts.MaxPartBytes+1)
		payload, readErr := io.ReadAll(limited)
		_ = rc.Close()
		if readErr != nil {
			return nil, fmt.Errorf("%w: read part %q: %v", core.ErrInvalidPackage, name, readErr)
		}
		if int64(len(payload)) > opts.MaxPartBytes {
			return nil, fmt.Errorf("%w: part %q exceeds %d bytes", core.ErrResourceLimit, name, opts.MaxPartBytes)
		}
		total += int64(len(payload))
		if total > opts.MaxTotalBytes {
			return nil, fmt.Errorf("%w: package exceeds %d bytes", core.ErrResourceLimit, opts.MaxTotalBytes)
		}
		switch {
		case strings.EqualFold(name, contentTypesPart):
			contentTypes = payload
		case isRelsPart(name):
			rawRels[name] = payload
		default:
			pkg.Parts[name] = payload
		}
	}
	if contentTypes == nil {
		return nil, fmt.Errorf("%w: missing %s", core.ErrInvalidPackage, contentTypesPart)
	}
	if err := parseContentTypes(contentTypes, pkg); err != nil {
		return nil, err
	}
	for relsPath, payload := range rawRels {
		source, err := RelsSourcePart(relsPath)
		if err != nil {
			return nil, err
		}
		rels, err := parseRelationships(payload)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %v", core.ErrInvalidPackage, relsPath, err)
		}
		if len(rels) > 0 {
			pkg.Relationships[source] = rels
		}
	}
	return pkg, nil
}

func isRelsPart(name string) bool {
	if name == "_rels/.rels" {
		return true
	}
	return strings.HasSuffix(name, ".rels") && strings.Contains(name, "_rels/")
}

// RelsPathFor returns the relationship part path for a source part. The empty
// source selects the package relationships part.
func RelsPathFor(source string) string {
	if source == "" {
		return "_rels/.rels"
	}
	dir, base := path.Split(source)
	return path.Join(dir, "_rels", base+".rels")
}

// RelsSourcePart reverses RelsPathFor.
func RelsSourcePart(relsPath string) (string, error) {
	relsPath, err := NormalizePartName(relsPath)
	if err != nil {
		return "", err
	}
	if relsPath == "_rels/.rels" {
		return "", nil
	}
	dir, base := path.Split(relsPath)
	dir = strings.TrimSuffix(dir, "/")
	if path.Base(dir) != "_rels" || !strings.HasSuffix(base, ".rels") {
		return "", fmt.Errorf("%w: invalid relationships part %q", core.ErrInvalidPackage, relsPath)
	}
	parent := path.Dir(dir)
	if parent == "." {
		parent = ""
	}
	return path.Join(parent, strings.TrimSuffix(base, ".rels")), nil
}

// ResolveTarget resolves a relationship target relative to source part. It
// returns the normalized package part name. External targets are returned
// unchanged with external=true.
func ResolveTarget(source, target string, external bool) (string, bool, error) {
	if external || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
		return target, true, nil
	}
	target = strings.ReplaceAll(strings.TrimSpace(target), "\\", "/")
	var joined string
	switch {
	case strings.HasPrefix(target, "/"):
		joined = strings.TrimPrefix(target, "/")
	default:
		if source == "" {
			joined = target
		} else {
			joined = path.Join(path.Dir(source), target)
		}
	}
	name, err := NormalizePartName(joined)
	if err != nil {
		return "", false, err
	}
	return name, false, nil
}

// RelativeTarget computes a relationship target from source to target part.
func RelativeTarget(source, target string) string {
	target = strings.TrimPrefix(target, "/")
	if source == "" {
		return target
	}
	base := path.Dir(source)
	if base == "." {
		return target
	}
	from := strings.Split(base, "/")
	to := strings.Split(target, "/")
	common := 0
	for common < len(from) && common < len(to) && from[common] == to[common] {
		common++
	}
	up := len(from) - common
	parts := make([]string, 0, up+len(to)-common)
	for i := 0; i < up; i++ {
		parts = append(parts, "..")
	}
	parts = append(parts, to[common:]...)
	return strings.Join(parts, "/")
}

// Part returns a copy of the part payload.
func (p *Package) Part(name string) ([]byte, bool) {
	if p == nil {
		return nil, false
	}
	normalized, err := NormalizePartName(name)
	if err != nil {
		return nil, false
	}
	data, ok := p.Parts[normalized]
	if !ok {
		return nil, false
	}
	return append([]byte(nil), data...), true
}

// SetPart stores a part payload.
func (p *Package) SetPart(name string, data []byte) error {
	normalized, err := NormalizePartName(name)
	if err != nil {
		return err
	}
	p.Parts[normalized] = append([]byte(nil), data...)
	return nil
}

// DeletePart removes a part and its relationships.
func (p *Package) DeletePart(name string) {
	normalized, err := NormalizePartName(name)
	if err != nil {
		return
	}
	delete(p.Parts, normalized)
	delete(p.Relationships, normalized)
}

// SetDefaultType registers a default content type for an extension.
func (p *Package) SetDefaultType(extension, contentType string) {
	extension = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(extension), "."))
	if extension != "" && contentType != "" {
		p.DefaultTypes[extension] = contentType
	}
}

// SetOverrideType registers an override content type for a specific part.
func (p *Package) SetOverrideType(partName, contentType string) {
	normalized, err := NormalizePartName(partName)
	if err != nil || contentType == "" {
		return
	}
	p.OverrideTypes["/"+normalized] = contentType
}

// DeleteOverrideType removes an override content type.
func (p *Package) DeleteOverrideType(partName string) {
	normalized, err := NormalizePartName(partName)
	if err != nil {
		return
	}
	delete(p.OverrideTypes, "/"+normalized)
}

// ContentType returns the effective content type for a part name.
func (p *Package) ContentType(partName string) string {
	normalized, err := NormalizePartName(partName)
	if err != nil {
		return ""
	}
	if ct, ok := p.OverrideTypes["/"+normalized]; ok {
		return ct
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(normalized)), ".")
	return p.DefaultTypes[ext]
}

// RelationshipsFrom returns relationships originating at source ("" for the
// package root).
func (p *Package) RelationshipsFrom(source string) []Relationship {
	return append([]Relationship(nil), p.Relationships[source]...)
}

// RelationshipByID finds a relationship on source by ID.
func (p *Package) RelationshipByID(source, id string) (Relationship, bool) {
	for _, rel := range p.Relationships[source] {
		if rel.ID == id {
			return rel, true
		}
	}
	return Relationship{}, false
}

// AddRelationship adds a new relationship to source and returns its generated
// ID (for example "rId5").
func (p *Package) AddRelationship(source, relType, target string, external bool) string {
	existing := p.Relationships[source]
	maxID := 0
	for _, rel := range existing {
		if strings.HasPrefix(rel.ID, "rId") {
			var n int
			if _, err := fmt.Sscanf(rel.ID, "rId%d", &n); err == nil && n > maxID {
				maxID = n
			}
		}
	}
	maxID++
	id := fmt.Sprintf("rId%d", maxID)
	p.Relationships[source] = append(existing, Relationship{ID: id, Type: relType, Target: target, External: external})
	return id
}

// EnsureRelationship returns an existing relationship with the same type and
// target, or creates a new one.
func (p *Package) EnsureRelationship(source, relType, target string, external bool) string {
	for _, rel := range p.Relationships[source] {
		if rel.Type == relType && rel.Target == target && rel.External == external {
			return rel.ID
		}
	}
	return p.AddRelationship(source, relType, target, external)
}

// AddMedia stores media bytes, deduplicating identical payloads by SHA-256,
// and returns the media part name and relationship ID for source.
func (p *Package) AddMedia(source string, data []byte, kind core.ImageKind) (partName, relID string, err error) {
	if len(data) == 0 {
		return "", "", fmt.Errorf("%w: empty media payload", core.ErrInvalidOption)
	}
	sum := sha256.Sum256(data)
	sumHex := hex.EncodeToString(sum[:])
	baseDir := "word/media"
	if ext := core.ImageKind(kind).Extension(); ext != "" {
		p.SetDefaultType(ext, kind.ContentType())
	}
	// Look for an existing identical media part.
	names := make([]string, 0, len(p.Parts))
	for name := range p.Parts {
		if strings.HasPrefix(name, baseDir+"/") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		other := p.Parts[name]
		if sha256.Sum256(other) == sum {
			target := RelativeTarget(source, name)
			relID = p.EnsureRelationship(source, "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image", target, false)
			return name, relID, nil
		}
	}
	ext := kind.Extension()
	if ext == "" {
		ext = "bin"
	}
	partName = fmt.Sprintf("%s/%s.%s", baseDir, sumHex[:12], ext)
	if _, exists := p.Parts[partName]; !exists {
		p.Parts[partName] = append([]byte(nil), data...)
	}
	target := RelativeTarget(source, partName)
	relID = p.EnsureRelationship(source, "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image", target, false)
	return partName, relID, nil
}

// Write serializes the package deterministically (sorted parts, fixed ZIP
// timestamps when deterministic is true).
func (p *Package) Write(opts core.SaveOptions) ([]byte, error) {
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	modified := time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	if !opts.Deterministic {
		modified = time.Now().UTC()
	}
	entries := make(map[string][]byte, len(p.Parts)+4)
	for name, data := range p.Parts {
		entries[name] = data
	}
	entries[contentTypesPart] = p.marshalContentTypes()
	for source, rels := range p.Relationships {
		if len(rels) == 0 {
			continue
		}
		entries[RelsPathFor(source)] = p.marshalRelationships(rels)
	}
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified}
		header.SetMode(0o644)
		part, err := writer.CreateHeader(header)
		if err != nil {
			return nil, fmt.Errorf("%w: create zip entry %q: %v", core.ErrIO, name, err)
		}
		if _, err := part.Write(entries[name]); err != nil {
			return nil, fmt.Errorf("%w: write zip entry %q: %v", core.ErrIO, name, err)
		}
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("%w: finalize zip: %v", core.ErrIO, err)
	}
	return buf.Bytes(), nil
}

type contentTypesXML struct {
	XMLName   xml.Name          `xml:"Types"`
	Defaults  []defaultTypeXML  `xml:"Default"`
	Overrides []overrideTypeXML `xml:"Override"`
}

type defaultTypeXML struct {
	Extension   string `xml:"Extension,attr"`
	ContentType string `xml:"ContentType,attr"`
}

type overrideTypeXML struct {
	PartName    string `xml:"PartName,attr"`
	ContentType string `xml:"ContentType,attr"`
}

func parseContentTypes(data []byte, pkg *Package) error {
	var doc contentTypesXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("%w: parse content types: %v", core.ErrInvalidPackage, err)
	}
	for _, d := range doc.Defaults {
		ext := strings.ToLower(strings.TrimSpace(d.Extension))
		if ext != "" && d.ContentType != "" {
			pkg.DefaultTypes[ext] = d.ContentType
		}
	}
	for _, o := range doc.Overrides {
		partName := strings.TrimSpace(o.PartName)
		if partName != "" && o.ContentType != "" {
			if !strings.HasPrefix(partName, "/") {
				partName = "/" + partName
			}
			pkg.OverrideTypes[partName] = o.ContentType
		}
	}
	return nil
}

func (p *Package) marshalContentTypes() []byte {
	var defaults []defaultTypeXML
	for ext, ct := range p.DefaultTypes {
		defaults = append(defaults, defaultTypeXML{Extension: ext, ContentType: ct})
	}
	sort.Slice(defaults, func(i, j int) bool { return defaults[i].Extension < defaults[j].Extension })
	var overrides []overrideTypeXML
	for part, ct := range p.OverrideTypes {
		overrides = append(overrides, overrideTypeXML{PartName: part, ContentType: ct})
	}
	sort.Slice(overrides, func(i, j int) bool { return overrides[i].PartName < overrides[j].PartName })
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	buf.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">`)
	for _, d := range defaults {
		fmt.Fprintf(&buf, `<Default Extension="%s" ContentType="%s"/>`, escapeXMLAttr(d.Extension), escapeXMLAttr(d.ContentType))
	}
	for _, o := range overrides {
		fmt.Fprintf(&buf, `<Override PartName="%s" ContentType="%s"/>`, escapeXMLAttr(o.PartName), escapeXMLAttr(o.ContentType))
	}
	buf.WriteString(`</Types>`)
	return buf.Bytes()
}

func escapeXMLAttr(value string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(value))
	return buf.String()
}

type relsXML struct {
	XMLName xml.Name `xml:"Relationships"`
	Rels    []relXML `xml:"Relationship"`
}

type relXML struct {
	ID         string `xml:"Id,attr"`
	Type       string `xml:"Type,attr"`
	Target     string `xml:"Target,attr"`
	TargetMode string `xml:"TargetMode,attr,omitempty"`
}

func parseRelationships(data []byte) ([]Relationship, error) {
	var doc relsXML
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	rels := make([]Relationship, 0, len(doc.Rels))
	seen := make(map[string]bool)
	for _, r := range doc.Rels {
		if r.ID == "" || strings.TrimSpace(r.Type) == "" || strings.TrimSpace(r.Target) == "" {
			return nil, errors.New("relationship missing Id, Type or Target")
		}
		if seen[r.ID] {
			return nil, fmt.Errorf("duplicate relationship id %q", r.ID)
		}
		seen[r.ID] = true
		rels = append(rels, Relationship{
			ID:       r.ID,
			Type:     r.Type,
			Target:   r.Target,
			External: strings.EqualFold(r.TargetMode, "External"),
		})
	}
	return rels, nil
}

func (p *Package) marshalRelationships(rels []Relationship) []byte {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	buf.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, rel := range rels {
		fmt.Fprintf(&buf, `<Relationship Id="%s" Type="%s" Target="%s"`, escapeXMLAttr(rel.ID), escapeXMLAttr(rel.Type), escapeXMLAttr(rel.Target))
		if rel.External {
			buf.WriteString(` TargetMode="External"`)
		}
		buf.WriteString(`/>`)
	}
	buf.WriteString(`</Relationships>`)
	return buf.Bytes()
}
