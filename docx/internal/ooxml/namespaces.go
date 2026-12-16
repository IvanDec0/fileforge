// Package ooxml provides namespace-aware generic XML nodes, parsing and
// deterministic serialization for Open Packaging Conventions and
// WordprocessingML parts.
package ooxml

import "strings"

// Standard OOXML namespaces (Transitional). The parser also normalizes the
// corresponding Strict namespaces to these canonical URIs.
const (
	NSWord             = "http://schemas.openxmlformats.org/wordprocessingml/2006/main"
	NSRel              = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	NSWordDrawing      = "http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
	NSDrawing          = "http://schemas.openxmlformats.org/drawingml/2006/main"
	NSPicture          = "http://schemas.openxmlformats.org/drawingml/2006/picture"
	NSMarkupCompat     = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	NSWord14           = "http://schemas.microsoft.com/office/word/2010/wordml"
	NSWord15           = "http://schemas.microsoft.com/office/word/2012/wordml"
	NSWord16           = "http://schemas.microsoft.com/office/word/2018/wordml"
	NSMath             = "http://schemas.openxmlformats.org/officeDocument/2006/math"
	NSChart            = "http://schemas.openxmlformats.org/drawingml/2006/chart"
	NSDiagram          = "http://schemas.openxmlformats.org/drawingml/2006/diagram"
	NSVML              = "urn:schemas-microsoft-com:vml"
	NSOffice           = "urn:schemas-microsoft-com:office:office"
	NSOfficeWord       = "urn:schemas-microsoft-com:office:word"
	NSWord10           = "urn:schemas-microsoft-com:office:word"
	NSXML              = "http://www.w3.org/XML/1998/namespace"
	NSContentTypes     = "http://schemas.openxmlformats.org/package/2006/content-types"
	NSPackageRels      = "http://schemas.openxmlformats.org/package/2006/relationships"
	NSDocPropsVTypes   = "http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"
	NSDocPropsExtended = "http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"
	NSDocPropsCustom   = "http://schemas.openxmlformats.org/officeDocument/2006/custom-properties"
)

var canonicalPrefixes = []struct {
	space, prefix string
}{
	{NSWord, "w"},
	{NSRel, "r"},
	{NSWordDrawing, "wp"},
	{NSDrawing, "a"},
	{NSPicture, "pic"},
	{NSMarkupCompat, "mc"},
	{NSWord14, "w14"},
	{NSWord15, "w15"},
	{NSWord16, "w16"},
	{NSMath, "m"},
	{NSChart, "c"},
	{NSDiagram, "dgm"},
	{NSVML, "v"},
	{NSOffice, "o"},
	{NSContentTypes, ""},
	{NSPackageRels, ""},
	{NSDocPropsVTypes, "vt"},
	{NSDocPropsExtended, "ep"},
	{NSDocPropsCustom, "cp"},
}

var prefixToSpace = func() map[string]string {
	m := make(map[string]string, len(canonicalPrefixes))
	for _, entry := range canonicalPrefixes {
		if entry.prefix != "" {
			m[entry.prefix] = entry.space
		}
	}
	return m
}()

var strictToTransitional = map[string]string{
	"http://purl.oclc.org/ooxml/wordprocessingml/main":             NSWord,
	"http://purl.oclc.org/ooxml/officeDocument/relationships":      NSRel,
	"http://purl.oclc.org/ooxml/drawingml/wordprocessingDrawing":   NSWordDrawing,
	"http://purl.oclc.org/ooxml/drawingml/main":                    NSDrawing,
	"http://purl.oclc.org/ooxml/drawingml/picture":                 NSPicture,
	"http://purl.oclc.org/ooxml/officeDocument/math":               NSMath,
	"http://purl.oclc.org/ooxml/drawingml/chart":                   NSChart,
	"http://purl.oclc.org/ooxml/drawingml/diagram":                 NSDiagram,
	"http://purl.oclc.org/ooxml/officeDocument/docPropsVTypes":     NSDocPropsVTypes,
	"http://purl.oclc.org/ooxml/officeDocument/extendedProperties": NSDocPropsExtended,
	"http://purl.oclc.org/ooxml/officeDocument/customProperties":   NSDocPropsCustom,
}

// NormalizeSpace maps Strict OOXML namespaces to Transitional canonical ones.
func NormalizeSpace(space string) string {
	if mapped, ok := strictToTransitional[space]; ok {
		return mapped
	}
	return space
}

// PrefixFor returns the canonical prefix for a namespace URI.
func PrefixFor(space string) (string, bool) {
	space = NormalizeSpace(space)
	for _, entry := range canonicalPrefixes {
		if entry.space == space {
			return entry.prefix, true
		}
	}
	return "", false
}

// LeadingPrefix returns the namespace URI for a standard prefix such as "w".
func LeadingPrefix(prefix string) (string, bool) {
	space, ok := prefixToSpace[strings.TrimSpace(prefix)]
	return space, ok
}
