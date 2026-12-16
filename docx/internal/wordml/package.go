// Package wordml reads and writes the WordprocessingML and OPC parts of a
// DOCX package using the pure-Go domain model in internal/core.
package wordml

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"fileforge-desktop/docx/internal/core"
	"fileforge-desktop/docx/internal/ooxml"
	"fileforge-desktop/docx/internal/opc"
)

const (
	MainDocumentPart = "word/document.xml"
	StylesPart       = "word/styles.xml"
	NumberingPart    = "word/numbering.xml"
	SettingsPart     = "word/settings.xml"
	ThemePart        = "word/theme/theme1.xml"
	FontTablePart    = "word/fontTable.xml"
	WebSettingsPart  = "word/webSettings.xml"
	FootnotesPart    = "word/footnotes.xml"
	EndnotesPart     = "word/endnotes.xml"
	CommentsPart     = "word/comments.xml"
	CorePropsPart    = "docProps/core.xml"
	AppPropsPart     = "docProps/app.xml"

	contentTypeMain        = "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"
	contentTypeStyles      = "application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"
	contentTypeNumbering   = "application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"
	contentTypeSettings    = "application/vnd.openxmlformats-officedocument.wordprocessingml.settings+xml"
	contentTypeTheme       = "application/vnd.openxmlformats-officedocument.theme+xml"
	contentTypeFontTable   = "application/vnd.openxmlformats-officedocument.wordprocessingml.fontTable+xml"
	contentTypeWebSettings = "application/vnd.openxmlformats-officedocument.wordprocessingml.webSettings+xml"
	contentTypeHeader      = "application/vnd.openxmlformats-officedocument.wordprocessingml.header+xml"
	contentTypeFooter      = "application/vnd.openxmlformats-officedocument.wordprocessingml.footer+xml"
	contentTypeFootnotes   = "application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml"
	contentTypeEndnotes    = "application/vnd.openxmlformats-officedocument.wordprocessingml.endnotes+xml"
	contentTypeComments    = "application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"
	contentTypeCoreProps   = "application/vnd.openxmlformats-package.core-properties+xml"
	contentTypeAppProps    = "application/vnd.openxmlformats-officedocument.extended-properties+xml"

	relOfficeDocument = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"
	relCoreProperties = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties"
	relExtendedProps  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/extended-properties"
)

// Read parses a DOCX OPC package into the domain model.
func Read(pkg *opc.Package, opts core.OpenOptions) (*core.Document, error) {
	if pkg == nil {
		return nil, fmt.Errorf("%w: nil package", core.ErrInvalidPackage)
	}
	defaults := core.DefaultOpenOptions()
	if opts.MaxXMLElements <= 0 {
		opts.MaxXMLElements = defaults.MaxXMLElements
	}
	if opts.MaxXMLDepth <= 0 {
		opts.MaxXMLDepth = defaults.MaxXMLDepth
	}
	mainPart := findRelatedPart(pkg, "", relOfficeDocument, MainDocumentPart)
	if mainPart == "" {
		return nil, fmt.Errorf("%w: missing main document part", core.ErrInvalidPackage)
	}
	limits := ooxml.ParseLimits{MaxElements: opts.MaxXMLElements, MaxDepth: opts.MaxXMLDepth}
	ctx := &parseContext{pkg: pkg, limits: limits, mainPart: mainPart, headerCache: make(map[string]*core.HeaderFooter)}

	doc := &core.Document{}
	mainData, ok := pkg.Part(mainPart)
	if !ok {
		return nil, fmt.Errorf("%w: missing main document part %q", core.ErrInvalidPackage, mainPart)
	}
	mainRoot, err := ooxml.Parse(mainData, limits)
	if err != nil {
		return nil, fmt.Errorf("%w: parse %s: %v", core.ErrInvalidPackage, mainPart, err)
	}
	sections, err := ctx.parseDocumentBody(mainRoot, mainPart)
	if err != nil {
		return nil, err
	}
	doc.Sections = sections

	if stylesPart := findRelatedPart(pkg, mainPart, relTypeStyles, StylesPart); stylesPart != "" {
		if data, ok := pkg.Part(stylesPart); ok {
			root, err := ooxml.Parse(data, limits)
			if err != nil {
				return nil, fmt.Errorf("%w: parse %s: %v", core.ErrInvalidPackage, stylesPart, err)
			}
			styles, err := parseStyles(root, limits)
			if err != nil {
				return nil, err
			}
			doc.Styles = styles
		}
	}
	if numberingPart := findRelatedPart(pkg, mainPart, relTypeNumbering, NumberingPart); numberingPart != "" {
		if data, ok := pkg.Part(numberingPart); ok {
			root, err := ooxml.Parse(data, limits)
			if err != nil {
				return nil, fmt.Errorf("%w: parse %s: %v", core.ErrInvalidPackage, numberingPart, err)
			}
			numbering, err := parseNumbering(root)
			if err != nil {
				return nil, err
			}
			doc.Numbering = numbering
		}
	}
	if settingsPart := findRelatedPart(pkg, mainPart, relTypeSettings, SettingsPart); settingsPart != "" {
		if data, ok := pkg.Part(settingsPart); ok {
			root, err := ooxml.Parse(data, limits)
			if err != nil {
				return nil, fmt.Errorf("%w: parse %s: %v", core.ErrInvalidPackage, settingsPart, err)
			}
			doc.Settings = parseDocumentSettings(root)
			parseNoteSettings(root, &doc.Notes)
		}
	}
	if themePart := findRelatedPart(pkg, mainPart, relTypeTheme, ThemePart); themePart != "" {
		if data, ok := pkg.Part(themePart); ok {
			if root, err := ooxml.Parse(data, limits); err == nil {
				doc.Theme = parseTheme(root)
			}
		}
	}
	if fontsPart := findRelatedPart(pkg, mainPart, relTypeFontTable, FontTablePart); fontsPart != "" {
		if data, ok := pkg.Part(fontsPart); ok {
			if root, err := ooxml.Parse(data, limits); err == nil {
				doc.Fonts = parseFontTable(root)
			}
		}
	}
	if corePart := findRelatedPart(pkg, "", relCoreProperties, CorePropsPart); corePart != "" {
		if data, ok := pkg.Part(corePart); ok {
			if root, err := ooxml.Parse(data, limits); err == nil {
				doc.Metadata = parseCoreProperties(root)
			}
		}
	}
	if doc.Metadata.Title == "" {
		// Some generators only store the title in the body? Nothing else to do.
	}
	if notesPart := findRelatedPart(pkg, mainPart, relTypeFootnotes, FootnotesPart); notesPart != "" {
		if data, ok := pkg.Part(notesPart); ok {
			root, err := ooxml.Parse(data, limits)
			if err != nil {
				return nil, fmt.Errorf("%w: parse %s: %v", core.ErrInvalidPackage, notesPart, err)
			}
			notes, err := parseFootnotes(root, ctx, notesPart)
			if err != nil {
				return nil, err
			}
			doc.Footnotes = notes
		}
	}
	if notesPart := findRelatedPart(pkg, mainPart, relTypeEndnotes, EndnotesPart); notesPart != "" {
		if data, ok := pkg.Part(notesPart); ok {
			root, err := ooxml.Parse(data, limits)
			if err != nil {
				return nil, fmt.Errorf("%w: parse %s: %v", core.ErrInvalidPackage, notesPart, err)
			}
			notes, err := parseEndnotes(root, ctx, notesPart)
			if err != nil {
				return nil, err
			}
			doc.Endnotes = notes
		}
	}
	if commentsPart := findRelatedPart(pkg, mainPart, relTypeComments, CommentsPart); commentsPart != "" {
		if data, ok := pkg.Part(commentsPart); ok {
			root, err := ooxml.Parse(data, limits)
			if err != nil {
				return nil, fmt.Errorf("%w: parse %s: %v", core.ErrInvalidPackage, commentsPart, err)
			}
			comments, err := parseComments(root, ctx, commentsPart)
			if err != nil {
				return nil, err
			}
			doc.Comments = comments
		}
	}
	if doc.Language == "" {
		doc.Language = doc.Metadata.Language
	}
	return doc, nil
}

func relTypeSuffix(relType string) string {
	if idx := strings.LastIndex(relType, "/"); idx >= 0 {
		return relType[idx+1:]
	}
	return relType
}

func findRelatedPart(pkg *opc.Package, source, relType, fallback string) string {
	suffix := relTypeSuffix(relType)
	for _, rel := range pkg.RelationshipsFrom(source) {
		if rel.External {
			continue
		}
		if rel.Type != relType && relTypeSuffix(rel.Type) != suffix {
			continue
		}
		target, external, err := opc.ResolveTarget(source, rel.Target, false)
		if err != nil || external {
			continue
		}
		if _, ok := pkg.Part(target); ok {
			return target
		}
	}
	if fallback != "" {
		if _, ok := pkg.Part(fallback); ok {
			return fallback
		}
	}
	return ""
}

func normalizeOpenLimits(opts core.OpenOptions) core.OpenOptions {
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
	if opts.MaxXMLElements <= 0 {
		opts.MaxXMLElements = defaults.MaxXMLElements
	}
	if opts.MaxXMLDepth <= 0 {
		opts.MaxXMLDepth = defaults.MaxXMLDepth
	}
	return opts
}

// WriteParts populates pkg with the DOCX parts for doc. Call pkg.Write to
// serialize the final ZIP bytes.
func WriteParts(pkg *opc.Package, doc *core.Document) error {
	if pkg == nil {
		return fmt.Errorf("%w: nil package", core.ErrInvalidState)
	}
	if doc == nil {
		return fmt.Errorf("%w: nil document", core.ErrInvalidDocument)
	}
	resetManagedParts(pkg)
	pkg.SetDefaultType("rels", "application/vnd.openxmlformats-package.relationships+xml")
	pkg.SetDefaultType("xml", "application/xml")
	pkg.SetDefaultType("png", core.ImagePNG.ContentType())
	pkg.SetDefaultType("jpeg", core.ImageJPEG.ContentType())
	pkg.SetDefaultType("jpg", core.ImageJPEG.ContentType())
	pkg.SetDefaultType("gif", core.ImageGIF.ContentType())
	pkg.SetDefaultType("webp", core.ImageWebP.ContentType())
	pkg.SetDefaultType("bmp", core.ImageBMP.ContentType())
	pkg.SetDefaultType("tiff", core.ImageTIFF.ContentType())
	pkg.SetDefaultType("tif", core.ImageTIFF.ContentType())
	pkg.SetDefaultType("svg", core.ImageSVG.ContentType())

	writer := newWriter(pkg)

	// Core relationships from the package root.
	pkg.EnsureRelationship("", relOfficeDocument, opc.RelativeTarget("", MainDocumentPart), false)
	pkg.EnsureRelationship("", relCoreProperties, opc.RelativeTarget("", CorePropsPart), false)
	pkg.EnsureRelationship("", relExtendedProps, opc.RelativeTarget("", AppPropsPart), false)

	// Styles, settings, web settings, theme, font table.
	if err := writeXMLPart(pkg, StylesPart, contentTypeStyles, buildStyles(doc.Styles)); err != nil {
		return err
	}
	addPartRelationship(pkg, MainDocumentPart, relTypeStyles, StylesPart)

	if err := writeXMLPart(pkg, SettingsPart, contentTypeSettings, buildDocumentSettings(doc.Settings, doc.Notes)); err != nil {
		return err
	}
	addPartRelationship(pkg, MainDocumentPart, relTypeSettings, SettingsPart)

	webRoot := ooxml.W("webSettings")
	webRoot.Add(ooxml.W("optimizeForBrowser"))
	if err := writeXMLPart(pkg, WebSettingsPart, contentTypeWebSettings, webRoot); err != nil {
		return err
	}
	addPartRelationship(pkg, MainDocumentPart, relTypeWebSettings, WebSettingsPart)

	if err := writeXMLPart(pkg, ThemePart, contentTypeTheme, buildTheme(doc.Theme)); err != nil {
		return err
	}
	addPartRelationship(pkg, MainDocumentPart, relTypeTheme, ThemePart)

	if err := writeXMLPart(pkg, FontTablePart, contentTypeFontTable, buildFontTable(doc.Fonts)); err != nil {
		return err
	}
	addPartRelationship(pkg, MainDocumentPart, relTypeFontTable, FontTablePart)

	if len(doc.Numbering.AbstractNums) > 0 || len(doc.Numbering.Nums) > 0 {
		if err := writeXMLPart(pkg, NumberingPart, contentTypeNumbering, buildNumbering(doc.Numbering)); err != nil {
			return err
		}
		addPartRelationship(pkg, MainDocumentPart, relTypeNumbering, NumberingPart)
	}

	// Notes and comments parts.
	if len(doc.Footnotes) > 0 {
		root, err := buildFootnotes(doc.Footnotes, func(blocks []core.Block) ([]*ooxml.Node, error) {
			return writer.writeBlocks(blocks, FootnotesPart)
		})
		if err != nil {
			return err
		}
		if err := writeXMLPart(pkg, FootnotesPart, contentTypeFootnotes, root); err != nil {
			return err
		}
		addPartRelationship(pkg, MainDocumentPart, relTypeFootnotes, FootnotesPart)
	}
	if len(doc.Endnotes) > 0 {
		root, err := buildEndnotes(doc.Endnotes, func(blocks []core.Block) ([]*ooxml.Node, error) {
			return writer.writeBlocks(blocks, EndnotesPart)
		})
		if err != nil {
			return err
		}
		if err := writeXMLPart(pkg, EndnotesPart, contentTypeEndnotes, root); err != nil {
			return err
		}
		addPartRelationship(pkg, MainDocumentPart, relTypeEndnotes, EndnotesPart)
	}
	if len(doc.Comments) > 0 {
		root, err := buildComments(doc.Comments, func(blocks []core.Block) ([]*ooxml.Node, error) {
			return writer.writeBlocks(blocks, CommentsPart)
		})
		if err != nil {
			return err
		}
		if err := writeXMLPart(pkg, CommentsPart, contentTypeComments, root); err != nil {
			return err
		}
		addPartRelationship(pkg, MainDocumentPart, relTypeComments, CommentsPart)
	}

	// Normalize sections and write headers/footers first so the main body
	// section properties can reference their relationship IDs.
	sections := normalizedSections(doc.Sections)
	headerIndex, footerIndex := 0, 0
	bind := func(hf *core.HeaderFooter, isHeader bool) headerFooterBinding {
		if hf == nil {
			return headerFooterBinding{}
		}
		if existing, ok := writer.headerBindings[hf]; ok {
			return existing
		}
		var partName string
		var relType, contentType string
		if isHeader {
			headerIndex++
			partName = fmt.Sprintf("word/header%d.xml", headerIndex)
			relType = relTypeHeader
			contentType = contentTypeHeader
		} else {
			footerIndex++
			partName = fmt.Sprintf("word/footer%d.xml", footerIndex)
			relType = relTypeFooter
			contentType = contentTypeFooter
		}
		data, err := writer.writeHeaderFooterPart(partName, hf)
		if err != nil {
			return headerFooterBinding{}
		}
		if err := pkg.SetPart(partName, data); err != nil {
			return headerFooterBinding{}
		}
		pkg.SetOverrideType(partName, contentType)
		relID := addPartRelationship(pkg, MainDocumentPart, relType, partName)
		binding := headerFooterBinding{part: partName, relID: relID, isHeader: isHeader}
		writer.headerBindings[hf] = binding
		return binding
	}
	refs := make([]sectionRefs, len(sections))
	for i := range sections {
		section := &sections[i]
		if section.HeaderDefault != nil {
			refs[i].headerDefault = bind(section.HeaderDefault, true)
		}
		if section.HeaderFirst != nil {
			refs[i].headerFirst = bind(section.HeaderFirst, true)
		}
		if section.HeaderEven != nil {
			refs[i].headerEven = bind(section.HeaderEven, true)
		}
		if section.FooterDefault != nil {
			refs[i].footerDefault = bind(section.FooterDefault, false)
		}
		if section.FooterFirst != nil {
			refs[i].footerFirst = bind(section.FooterFirst, false)
		}
		if section.FooterEven != nil {
			refs[i].footerEven = bind(section.FooterEven, false)
		}
	}
	// Any bind error left a zero binding; detect by retrying errors isn't
	// available, so writeHeaderFooterPart errors propagate through pre-check.
	if err := validateBindings(writer, sections); err != nil {
		return err
	}
	normalized := *doc
	normalized.Sections = sections
	mainXML, err := writer.writeMainDocument(&normalized, refs)
	if err != nil {
		return err
	}
	if err := pkg.SetPart(MainDocumentPart, mainXML); err != nil {
		return err
	}
	pkg.SetOverrideType(MainDocumentPart, contentTypeMain)

	if err := pkg.SetPart(CorePropsPart, buildCoreProperties(doc.Metadata, doc.Language)); err != nil {
		return err
	}
	pkg.SetOverrideType(CorePropsPart, contentTypeCoreProps)
	if err := pkg.SetPart(AppPropsPart, buildAppProperties()); err != nil {
		return err
	}
	pkg.SetOverrideType(AppPropsPart, contentTypeAppProps)
	return nil
}

func validateBindings(w *writer, sections []core.Section) error {
	for i := range sections {
		section := &sections[i]
		for _, hf := range []*core.HeaderFooter{section.HeaderDefault, section.HeaderFirst, section.HeaderEven, section.FooterDefault, section.FooterFirst, section.FooterEven} {
			if hf == nil {
				continue
			}
			if _, ok := w.headerBindings[hf]; !ok {
				return fmt.Errorf("%w: failed to write header/footer part", core.ErrIO)
			}
		}
	}
	return nil
}

func normalizedSections(sections []core.Section) []core.Section {
	if len(sections) == 0 {
		return []core.Section{defaultSection()}
	}
	out := make([]core.Section, len(sections))
	for i := range sections {
		out[i] = sections[i]
		if out[i].PageSize.Width == 0 || out[i].PageSize.Height == 0 {
			out[i].PageSize = core.PageA4
		}
		if out[i].Columns.Count == 0 {
			out[i].Columns.Count = 1
			out[i].Columns.Equal = true
		}
	}
	return out
}

func resetManagedParts(pkg *opc.Package) {
	managed := []string{
		MainDocumentPart, StylesPart, NumberingPart, SettingsPart, ThemePart, FontTablePart,
		WebSettingsPart, FootnotesPart, EndnotesPart, CommentsPart, CorePropsPart, AppPropsPart,
	}
	for _, name := range managed {
		delete(pkg.Parts, name)
		delete(pkg.Relationships, name)
		pkg.DeleteOverrideType(name)
	}
	var toDelete []string
	for name := range pkg.Parts {
		if strings.HasPrefix(name, "word/header") && strings.HasSuffix(name, ".xml") ||
			strings.HasPrefix(name, "word/footer") && strings.HasSuffix(name, ".xml") {
			toDelete = append(toDelete, name)
		}
	}
	for _, name := range toDelete {
		delete(pkg.Parts, name)
		delete(pkg.Relationships, name)
		pkg.DeleteOverrideType(name)
	}
	for source := range pkg.Relationships {
		if source == "" || source == MainDocumentPart || strings.HasPrefix(source, "word/header") || strings.HasPrefix(source, "word/footer") {
			delete(pkg.Relationships, source)
		}
	}
	delete(pkg.Relationships, "")
}

func addPartRelationship(pkg *opc.Package, source, relType, target string) string {
	return pkg.EnsureRelationship(source, relType, opc.RelativeTarget(source, target), false)
}

func writeXMLPart(pkg *opc.Package, partName, contentType string, root *ooxml.Node) error {
	if err := pkg.SetPart(partName, ooxml.Marshal(root)); err != nil {
		return err
	}
	pkg.SetOverrideType(partName, contentType)
	return nil
}

func parseDocumentSettings(root *ooxml.Node) core.DocumentSettings {
	settings := core.DocumentSettings{}
	if root == nil {
		return settings
	}
	if node := root.WChild("defaultTabStop"); node != nil {
		if v, ok := parseTwips(node, "val"); ok {
			settings.DefaultTabStop = v
			settings.HasDefaultTabStop = true
		}
	}
	settings.EvenAndOddHeaders = parseOnOffChild(root, "evenAndOddHeaders")
	settings.TrackChanges = parseOnOffChild(root, "trackChanges")
	settings.UpdateFields = parseOnOffChild(root, "updateFields")
	settings.MirrorMargins = parseOnOffChild(root, "mirrorMargins")
	settings.DoNotAutoCompressPictures = parseOnOffChild(root, "doNotAutoCompressPictures")
	if node := root.WChild("characterSpacingControl"); node != nil {
		settings.CharacterSpacingControl = node.Val()
	}
	if node := root.WChild("zoom"); node != nil {
		settings.Zoom = parseIntAttrDefault(node, "percent", 0)
	}
	if node := root.WChild("themeFontLang"); node != nil {
		settings.ThemeFontLanguage = node.Val()
	}
	if compat := root.WChild("compat"); compat != nil {
		for _, setting := range compat.WChildren("compatSetting") {
			if name, _ := setting.WAttr("name"); name == "compatibilityMode" {
				if value, ok := parseIntAttr(setting, "val"); ok {
					settings.CompatibilityMode = value
				}
			}
		}
	}
	return settings
}

func buildDocumentSettings(settings core.DocumentSettings, notes core.NoteSettings) *ooxml.Node {
	root := ooxml.W("settings")
	zoom := settings.Zoom
	if zoom <= 0 {
		zoom = 100
	}
	root.Add(ooxml.W("zoom", ooxml.WAttr("percent", strconv.Itoa(zoom))))
	defaultTab := settings.DefaultTabStop
	if !settings.HasDefaultTabStop && defaultTab == 0 {
		defaultTab = core.Inches(0.5)
	}
	root.Add(ooxml.W("defaultTabStop", ooxml.WAttr("val", strconv.Itoa(int(defaultTab)))))
	spacing := settings.CharacterSpacingControl
	if spacing == "" {
		spacing = "doNotCompress"
	}
	root.Add(ooxml.W("characterSpacingControl", ooxml.WAttr("val", spacing)))
	if fn := buildNotePr("footnotePr", notes.Footnote); fn != nil {
		root.Add(fn)
	}
	if en := buildNotePr("endnotePr", notes.Endnote); en != nil {
		root.Add(en)
	}
	mode := settings.CompatibilityMode
	if mode == 0 {
		mode = 15
	}
	compat := root.Add(ooxml.W("compat"))
	compat.Add(ooxml.W("compatSetting",
		ooxml.WAttr("name", "compatibilityMode"),
		ooxml.WAttr("uri", "http://schemas.microsoft.com/office/word"),
		ooxml.WAttr("val", strconv.Itoa(mode)),
	))
	if settings.EvenAndOddHeaders {
		root.Add(ooxml.W("evenAndOddHeaders"))
	}
	if settings.TrackChanges {
		root.Add(ooxml.W("trackChanges"))
	}
	if settings.UpdateFields {
		root.Add(ooxml.W("updateFields"))
	}
	if settings.MirrorMargins {
		root.Add(ooxml.W("mirrorMargins"))
	}
	if settings.DoNotAutoCompressPictures {
		root.Add(ooxml.W("doNotAutoCompressPictures"))
	}
	if settings.ThemeFontLanguage != "" {
		root.Add(ooxml.W("themeFontLang", ooxml.WAttr("val", settings.ThemeFontLanguage)))
	}
	return root
}

func parseCoreProperties(root *ooxml.Node) core.Metadata {
	meta := core.Metadata{}
	if root == nil {
		return meta
	}
	text := func(local string) string {
		for _, child := range root.Children {
			if child.Local == local {
				return strings.TrimSpace(child.TextContent())
			}
		}
		return ""
	}
	meta.Title = text("title")
	meta.Subject = text("subject")
	meta.Creator = text("creator")
	meta.LastModifiedBy = text("lastModifiedBy")
	meta.Keywords = text("keywords")
	meta.Description = text("description")
	meta.Category = text("category")
	meta.Language = text("language")
	meta.Revision = text("revision")
	if v := text("created"); v != "" {
		if t, err := parseW3CDate(v); err == nil {
			meta.Created = t
		}
	}
	if v := text("modified"); v != "" {
		if t, err := parseW3CDate(v); err == nil {
			meta.Modified = t
		}
	}
	return meta
}

func buildCoreProperties(meta core.Metadata, language string) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n")
	b.WriteString(`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`)
	writeElem := func(tag, value string) {
		if value != "" {
			b.WriteString("<" + tag + ">" + escapeXMLText(value) + "</" + tag + ">")
		}
	}
	writeElem("dc:title", meta.Title)
	writeElem("dc:subject", meta.Subject)
	writeElem("dc:creator", meta.Creator)
	writeElem("cp:keywords", meta.Keywords)
	writeElem("dc:description", meta.Description)
	writeElem("cp:lastModifiedBy", meta.LastModifiedBy)
	writeElem("cp:revision", meta.Revision)
	writeElem("cp:category", meta.Category)
	lang := meta.Language
	if lang == "" {
		lang = language
	}
	writeElem("dc:language", lang)
	date := func(tag string, t time.Time) {
		if !t.IsZero() {
			b.WriteString(`<` + tag + ` xsi:type="dcterms:W3CDTF">` + t.UTC().Format(time.RFC3339) + `</` + tag + `>`)
		}
	}
	date("dcterms:created", meta.Created)
	date("dcterms:modified", meta.Modified)
	b.WriteString(`</cp:coreProperties>`)
	return []byte(b.String())
}

func buildAppProperties() []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties" xmlns:vt="http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes"><Application>FileForge</Application></Properties>`)
}

func parseFontTable(root *ooxml.Node) []core.Font {
	var fonts []core.Font
	if root == nil {
		return fonts
	}
	for _, node := range root.WChildren("font") {
		font := core.Font{}
		if name, ok := node.WAttr("name"); ok {
			font.Name = name
		}
		if child := node.WChild("family"); child != nil {
			font.Family = child.Val()
		}
		if child := node.WChild("pitch"); child != nil {
			font.Pitch = child.Val()
		}
		if child := node.WChild("charset"); child != nil {
			font.Charset = child.Val()
		}
		if child := node.WChild("altName"); child != nil {
			font.Alternate = child.Val()
		}
		if child := node.WChild("panose1"); child != nil {
			font.Panose1 = child.Val()
		}
		fonts = append(fonts, font)
	}
	return fonts
}

func buildFontTable(fonts []core.Font) *ooxml.Node {
	root := ooxml.W("fonts")
	list := append([]core.Font(nil), fonts...)
	if len(list) == 0 {
		list = append(list, core.Font{Name: "Calibri", Pitch: "variable", Charset: "00"})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	for _, font := range list {
		if font.Name == "" {
			continue
		}
		node := root.Add(ooxml.W("font", ooxml.WAttr("name", font.Name)))
		if font.Alternate != "" {
			node.Add(ooxml.W("altName", ooxml.WAttr("val", font.Alternate)))
		}
		if font.Panose1 != "" {
			node.Add(ooxml.W("panose1", ooxml.WAttr("val", font.Panose1)))
		}
		if font.Charset != "" {
			node.Add(ooxml.W("charset", ooxml.WAttr("val", font.Charset)))
		}
		if font.Family != "" {
			node.Add(ooxml.W("family", ooxml.WAttr("val", font.Family)))
		}
		if font.Pitch != "" {
			node.Add(ooxml.W("pitch", ooxml.WAttr("val", font.Pitch)))
		}
	}
	return root
}

func parseTheme(root *ooxml.Node) *core.Theme {
	if root == nil {
		return nil
	}
	theme := &core.Theme{Colors: make(map[string]core.ColorSpec)}
	themeElements := root.Child(ooxml.NSDrawing, "themeElements")
	if themeElements == nil {
		return theme
	}
	if clr := themeElements.Child(ooxml.NSDrawing, "clrScheme"); clr != nil {
		for _, child := range clr.Children {
			if child.Local == "extLst" {
				continue
			}
			var color core.Color
			if srgb := child.Child(ooxml.NSDrawing, "srgbClr"); srgb != nil {
				if v, ok := srgb.WAttr("val"); ok {
					if c, err := core.Hex(v); err == nil {
						color = c
					}
				}
			} else if sys := child.Child(ooxml.NSDrawing, "sysClr"); sys != nil {
				if v, ok := sys.WAttr("lastClr"); ok {
					if c, err := core.Hex(v); err == nil {
						color = c
					}
				}
			}
			theme.Colors[child.Local] = core.ColorSpec{Color: color, Set: true}
		}
	}
	if fonts := themeElements.Child(ooxml.NSDrawing, "fontScheme"); fonts != nil {
		parseFonts := func(node *ooxml.Node) core.ThemeFonts {
			out := core.ThemeFonts{}
			if node == nil {
				return out
			}
			if latin := node.Child(ooxml.NSDrawing, "latin"); latin != nil {
				out.Latin, _ = latin.WAttr("typeface")
			}
			if ea := node.Child(ooxml.NSDrawing, "ea"); ea != nil {
				out.EastAsia, _ = ea.WAttr("typeface")
			}
			if cs := node.Child(ooxml.NSDrawing, "cs"); cs != nil {
				out.ComplexScript, _ = cs.WAttr("typeface")
			}
			return out
		}
		theme.MajorFont = parseFonts(fonts.Child(ooxml.NSDrawing, "majorFont"))
		theme.MinorFont = parseFonts(fonts.Child(ooxml.NSDrawing, "minorFont"))
	}
	return theme
}

func buildTheme(theme *core.Theme) *ooxml.Node {
	root := ooxml.A("theme", ooxml.AttrPlain("name", "Office Theme"))
	elements := root.Ch(ooxml.NSDrawing, "themeElements", nil)
	colorScheme := elements.Ch(ooxml.NSDrawing, "clrScheme", []ooxml.Attr{ooxml.AttrPlain("name", "Office")})
	slot := func(local, fallback string) {
		node := colorScheme.Ch(ooxml.NSDrawing, local, nil)
		value := fallback
		if theme != nil {
			if spec, ok := theme.Colors[local]; ok && spec.Set {
				value = spec.Color.HexString()
			}
		}
		node.Ch(ooxml.NSDrawing, "srgbClr", []ooxml.Attr{ooxml.AttrPlain("val", value)})
	}
	slot("dk1", "000000")
	slot("lt1", "FFFFFF")
	slot("dk2", "44546A")
	slot("lt2", "E7E6E6")
	slot("accent1", "4472C4")
	slot("accent2", "ED7D31")
	slot("accent3", "A5A5A5")
	slot("accent4", "FFC000")
	slot("accent5", "5B9BD5")
	slot("accent6", "70AD47")
	slot("hlink", "0563C1")
	slot("folHlink", "954F72")
	_ = elements
	// The remainder of the theme is static and valid for Word/LibreOffice.
	rest := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
		`<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Office Theme"><a:themeElements><a:clrScheme name="Office">` +
		`<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>` +
		`<a:dk2><a:srgbClr val="44546A"/></a:dk2><a:lt2><a:srgbClr val="E7E6E6"/></a:lt2>` +
		`<a:accent1><a:srgbClr val="4472C4"/></a:accent1><a:accent2><a:srgbClr val="ED7D31"/></a:accent2>` +
		`<a:accent3><a:srgbClr val="A5A5A5"/></a:accent3><a:accent4><a:srgbClr val="FFC000"/></a:accent4>` +
		`<a:accent5><a:srgbClr val="5B9BD5"/></a:accent5><a:accent6><a:srgbClr val="70AD47"/></a:accent6>` +
		`<a:hlink><a:srgbClr val="0563C1"/></a:hlink><a:folHlink><a:srgbClr val="954F72"/></a:folHlink></a:clrScheme>` +
		`<a:fontScheme name="Office"><a:majorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont>` +
		`<a:minorFont><a:latin typeface="Calibri"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont></a:fontScheme>` +
		`<a:fmtScheme name="Office"><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`<a:gradFill rotWithShape="1"><a:gsLst><a:gs pos="0"><a:schemeClr val="phClr"><a:tint val="50000"/><a:satMod val="300000"/></a:schemeClr></a:gs>` +
		`<a:gs pos="100000"><a:schemeClr val="phClr"><a:shade val="100000"/><a:satMod val="200000"/></a:schemeClr></a:gs></a:gsLst><a:lin ang="16200000" scaled="1"/></a:gradFill>` +
		`<a:gradFill rotWithShape="1"><a:gsLst><a:gs pos="0"><a:schemeClr val="phClr"><a:shade val="51000"/><a:satMod val="130000"/></a:schemeClr></a:gs>` +
		`<a:gs pos="100000"><a:schemeClr val="phClr"><a:tint val="60000"/><a:satMod val="120000"/></a:schemeClr></a:gs></a:gsLst><a:lin ang="16200000" scaled="0"/></a:gradFill></a:fillStyleLst>` +
		`<a:lnStyleLst><a:ln w="6350" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/><a:miter lim="800000"/></a:ln>` +
		`<a:ln w="12700" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/><a:miter lim="800000"/></a:ln>` +
		`<a:ln w="19050" cap="flat" cmpd="sng" algn="ctr"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:prstDash val="solid"/><a:miter lim="800000"/></a:ln></a:lnStyleLst>` +
		`<a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst>` +
		`<a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`<a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
	_ = root
	// Build theme by parsing the static template and patching colors from the
	// model so custom themes are reflected.
	parsed, err := ooxml.Parse([]byte(rest), ooxml.ParseLimits{})
	if err == nil && theme != nil && len(theme.Colors) > 0 {
		patchThemeColors(parsed, theme)
		patchThemeFonts(parsed, theme)
	}
	if err == nil {
		return parsed
	}
	return root
}

func patchThemeColors(root *ooxml.Node, theme *core.Theme) {
	elements := root.Child(ooxml.NSDrawing, "themeElements")
	if elements == nil {
		return
	}
	scheme := elements.Child(ooxml.NSDrawing, "clrScheme")
	if scheme == nil {
		return
	}
	for _, child := range scheme.Children {
		spec, ok := theme.Colors[child.Local]
		if !ok || !spec.Set {
			continue
		}
		child.Children = nil
		child.Ch(ooxml.NSDrawing, "srgbClr", []ooxml.Attr{ooxml.AttrPlain("val", spec.Color.HexString())})
	}
}

func patchThemeFonts(root *ooxml.Node, theme *core.Theme) {
	elements := root.Child(ooxml.NSDrawing, "themeElements")
	if elements == nil {
		return
	}
	scheme := elements.Child(ooxml.NSDrawing, "fontScheme")
	if scheme == nil {
		return
	}
	apply := func(local string, fonts core.ThemeFonts) {
		node := scheme.Child(ooxml.NSDrawing, local)
		if node == nil || fonts.Latin == "" {
			return
		}
		latin := node.Child(ooxml.NSDrawing, "latin")
		if latin != nil {
			latin.SetAttr("", "typeface", fonts.Latin)
		}
	}
	apply("majorFont", theme.MajorFont)
	apply("minorFont", theme.MinorFont)
}

// ParseDocumentPart parses a single document.xml payload; useful for tests and
// tooling that already extracted the part.
func ParseDocumentPart(data []byte) (*core.Document, error) {
	limits := ooxml.ParseLimits{MaxElements: 1_000_000, MaxDepth: 512}
	root, err := ooxml.Parse(data, limits)
	if err != nil {
		return nil, err
	}
	pkg := opc.New()
	ctx := &parseContext{pkg: pkg, limits: limits, mainPart: MainDocumentPart, headerCache: make(map[string]*core.HeaderFooter)}
	sections, err := ctx.parseDocumentBody(root, MainDocumentPart)
	if err != nil {
		return nil, err
	}
	return &core.Document{Sections: sections}, nil
}

var _ = bytes.NewReader
var _ = xml.Header
var _ = path.Base
