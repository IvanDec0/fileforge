package metadata

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"strings"
	"testing"
	"time"

	docx "github.com/IvanDec0/go-docx/docx"
	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-vips/vips"
)

const testXMPPacket = `<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>` +
	`<x:xmpmeta xmlns:x="adobe:ns:meta/">` +
	`<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">` +
	`<rdf:Description rdf:about="" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:xmp="http://ns.adobe.com/xap/1.0/">` +
	`<dc:title><rdf:Alt><rdf:li xml:lang="x-default">XMP_TITLE_SENTINEL</rdf:li></rdf:Alt></dc:title>` +
	`<dc:creator><rdf:Seq><rdf:li>XMP_CREATOR_SENTINEL</rdf:li></rdf:Seq></dc:creator>` +
	`<dc:description><rdf:Alt><rdf:li xml:lang="x-default">XMP_DESCRIPTION_SENTINEL</rdf:li></rdf:Alt></dc:description>` +
	`<dc:subject><rdf:Bag><rdf:li>xmp-keyword-sentinel</rdf:li></rdf:Bag></dc:subject>` +
	`<dc:rights><rdf:Alt><rdf:li xml:lang="x-default">XMP_COPYRIGHT_SENTINEL</rdf:li></rdf:Alt></dc:rights>` +
	`<xmp:CreateDate>2026-12-28</xmp:CreateDate>` +
	`<xmp:ModifyDate>2026-12-28T10:00:00Z</xmp:ModifyDate>` +
	`</rdf:Description></rdf:RDF></x:xmpmeta><?xpacket end="w"?>`

var testImageSentinels = []string{
	"XMP_TITLE_SENTINEL",
	"XMP_CREATOR_SENTINEL",
	"XMP_DESCRIPTION_SENTINEL",
	"xmp-keyword-sentinel",
	"FixtureCam Sentinel",
	"Model Sentinel",
	"JPEG comment sentinel",
	"PNG text sentinel",
	"Creator Sentinel",
	"Copyright Sentinel",
	"Description Sentinel",
	"Title Sentinel",
	"keyword-sentinel",
}

func testCanvas(width, height int) image.Image {
	canvas := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			canvas.SetNRGBA(x, y, color.NRGBA{R: uint8((x * 7) % 256), G: uint8((y * 11) % 256), B: 120, A: 255})
		}
	}
	return canvas
}

func encodeImageFixture(t *testing.T, format vips.Format) []byte {
	t.Helper()
	data, err := vips.EncodeGoImage(testCanvas(32, 24), vips.Options{Type: format})
	if err != nil {
		t.Fatalf("encode fixture image format %v: %v", format, err)
	}
	return data
}

func testMetadataEdit() vips.MetadataEdit {
	creator := "Creator Sentinel"
	title := "Title Sentinel"
	description := "Description Sentinel"
	copyright := "Copyright Sentinel"
	keywords := []string{"keyword-sentinel"}
	created := "2026-12-28"
	modified := "2026-12-28T10:00:00Z"
	return vips.MetadataEdit{
		Creator:      &creator,
		Title:        &title,
		Description:  &description,
		Copyright:    &copyright,
		Keywords:     &keywords,
		DateCreated:  &created,
		DateModified: &modified,
	}
}

func testExifTIFF() []byte {
	type entry struct {
		tag   uint16
		kind  uint16
		count uint32
		data  []byte
		gps   bool
	}

	strEntry := func(tag uint16, value string) entry {
		data := append([]byte(value), 0)
		return entry{tag: tag, kind: 2, count: uint32(len(data)), data: data}
	}
	shortEntry := func(tag uint16, value uint16) entry {
		data := make([]byte, 2)
		binary.LittleEndian.PutUint16(data, value)
		return entry{tag: tag, kind: 3, count: 1, data: data}
	}
	rationalEntry := func(tag uint16, pairs ...[2]uint32) entry {
		data := make([]byte, len(pairs)*8)
		for i, pair := range pairs {
			binary.LittleEndian.PutUint32(data[i*8:], pair[0])
			binary.LittleEndian.PutUint32(data[i*8+4:], pair[1])
		}
		return entry{tag: tag, kind: 5, count: uint32(len(pairs)), data: data}
	}

	ifd0 := []entry{
		strEntry(0x010E, "Description Sentinel"),
		strEntry(0x010F, "FixtureCam Sentinel"),
		strEntry(0x0110, "Model Sentinel"),
		shortEntry(0x0112, 6),
		strEntry(0x0131, "Software Sentinel"),
		strEntry(0x0132, "2026:12:28 10:00:00"),
		strEntry(0x013B, "Artist Sentinel"),
		strEntry(0x8298, "Copyright Sentinel"),
		{tag: 0x8825, kind: 4, count: 1, gps: true},
	}
	gps := []entry{
		strEntry(0x0001, "N"),
		rationalEntry(0x0002, [2]uint32{37, 1}, [2]uint32{46, 1}, [2]uint32{30, 1}),
		strEntry(0x0003, "W"),
		rationalEntry(0x0004, [2]uint32{122, 1}, [2]uint32{25, 1}, [2]uint32{10, 1}),
		{tag: 0x0005, kind: 1, count: 1, data: []byte{0}},
		rationalEntry(0x0006, [2]uint32{1234, 10}),
	}

	ifd0Offset := 8
	gpsOffset := ifd0Offset + 2 + len(ifd0)*12 + 4
	extraStart := gpsOffset + 2 + len(gps)*12 + 4
	if extraStart%2 != 0 {
		extraStart++
	}

	extra := make([]byte, 0, 128)
	nextExtra := extraStart
	inlineOrExtra := func(data []byte) (uint32, []byte) {
		if len(data) <= 4 {
			return 0, data
		}
		offset := nextExtra
		extra = append(extra, data...)
		nextExtra += len(data)
		return uint32(offset), nil
	}

	buf := make([]byte, extraStart, extraStart+256)
	copy(buf[0:2], "II")
	binary.LittleEndian.PutUint16(buf[2:4], 42)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(ifd0Offset))

	writeIFD := func(offset int, entries []entry) {
		pos := offset
		binary.LittleEndian.PutUint16(buf[pos:pos+2], uint16(len(entries)))
		pos += 2
		for _, ent := range entries {
			binary.LittleEndian.PutUint16(buf[pos:pos+2], ent.tag)
			binary.LittleEndian.PutUint16(buf[pos+2:pos+4], ent.kind)
			binary.LittleEndian.PutUint32(buf[pos+4:pos+8], ent.count)
			field := buf[pos+8 : pos+12]
			if ent.gps {
				binary.LittleEndian.PutUint32(field, uint32(gpsOffset))
			} else {
				offsetValue, inline := inlineOrExtra(ent.data)
				if inline != nil {
					copy(field, inline)
				} else {
					binary.LittleEndian.PutUint32(field, offsetValue)
				}
			}
			pos += 12
		}
		binary.LittleEndian.PutUint32(buf[pos:pos+4], 0)
	}
	writeIFD(ifd0Offset, ifd0)
	writeIFD(gpsOffset, gps)
	return append(buf, extra...)
}

func testICCProfile(description string) []byte {
	desc := make([]byte, 12+len(description)+1)
	copy(desc[0:4], "desc")
	binary.BigEndian.PutUint32(desc[8:12], uint32(len(description)+1))
	copy(desc[12:], description)
	profile := make([]byte, 144+len(desc))
	binary.BigEndian.PutUint32(profile[0:4], uint32(len(profile)))
	copy(profile[36:40], "acsp")
	binary.BigEndian.PutUint32(profile[128:132], 1)
	copy(profile[132:136], "desc")
	binary.BigEndian.PutUint32(profile[136:140], 144)
	binary.BigEndian.PutUint32(profile[140:144], uint32(len(desc)))
	copy(profile[144:], desc)
	return profile
}

func jpegSegment(marker byte, payload []byte) []byte {
	length := len(payload) + 2
	out := []byte{0xFF, marker, byte(length >> 8), byte(length)}
	return append(out, payload...)
}

func injectJPEGSegments(base []byte, segments ...[]byte) []byte {
	out := make([]byte, 0, len(base)+256)
	out = append(out, base[:2]...)
	for _, segment := range segments {
		out = append(out, segment...)
	}
	out = append(out, base[2:]...)
	return out
}

func pngChunk(kind string, data []byte) []byte {
	out := make([]byte, 0, 12+len(data))
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(data)))
	out = append(out, size[:]...)
	out = append(out, []byte(kind)...)
	out = append(out, data...)
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte(kind))
	_, _ = crc.Write(data)
	binary.BigEndian.PutUint32(size[:], crc.Sum32())
	out = append(out, size[:]...)
	return out
}

func injectPNGChunks(base []byte, chunks ...[]byte) []byte {
	ihdrEnd := 8 + 12 + int(binary.BigEndian.Uint32(base[8:12]))
	out := make([]byte, 0, len(base)+256)
	out = append(out, base[:ihdrEnd]...)
	for _, chunk := range chunks {
		out = append(out, chunk...)
	}
	out = append(out, base[ihdrEnd:]...)
	return out
}

func zlibBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zlib.NewWriter(&buffer)
	if _, err := writer.Write(data); err != nil {
		t.Fatalf("zlib write: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("zlib close: %v", err)
	}
	return buffer.Bytes()
}

func webpChunk(kind string, data []byte) []byte {
	out := make([]byte, 0, 8+len(data)+1)
	out = append(out, []byte(kind)...)
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(data)))
	out = append(out, size[:]...)
	out = append(out, data...)
	if len(data)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

func buildJPEGMetadataFixture(t *testing.T) []byte {
	t.Helper()
	base := encodeImageFixture(t, vips.FormatJPEG)
	withMetadata, _, err := vips.EditMetadata(base, testMetadataEdit())
	if err != nil {
		t.Fatalf("EditMetadata JPEG: %v", err)
	}
	exifPayload := append([]byte("Exif\x00\x00"), testExifTIFF()...)
	icc := testICCProfile("ICC Sentinel")
	iccPayload := append([]byte("ICC_PROFILE\x00"), 1, 1)
	iccPayload = append(iccPayload, icc...)
	return injectJPEGSegments(withMetadata,
		jpegSegment(0xE1, exifPayload),
		jpegSegment(0xE2, iccPayload),
		jpegSegment(0xFE, []byte("JPEG comment sentinel")),
	)
}

func buildPNGMetadataFixture(t *testing.T) []byte {
	t.Helper()
	base := encodeImageFixture(t, vips.FormatPNG)
	withMetadata, _, err := vips.EditMetadata(base, testMetadataEdit())
	if err != nil {
		t.Fatalf("EditMetadata PNG: %v", err)
	}
	icc := testICCProfile("ICC Sentinel")
	iccpPayload := append([]byte("ICC Profile\x00"), 0)
	iccpPayload = append(iccpPayload, zlibBytes(t, icc)...)
	return injectPNGChunks(withMetadata,
		pngChunk("eXIf", testExifTIFF()),
		pngChunk("tEXt", append([]byte("Comment\x00"), []byte("PNG text sentinel")...)),
		pngChunk("iCCP", iccpPayload),
	)
}

func buildWebPMetadataFixture(t *testing.T) []byte {
	t.Helper()
	base := encodeImageFixture(t, vips.FormatWebP)
	if len(base) < 12 || string(base[:4]) != "RIFF" || string(base[8:12]) != "WEBP" {
		t.Fatalf("unexpected WebP fixture header")
	}
	if string(base[12:16]) == "VP8X" {
		t.Fatalf("WebP fixture base unexpectedly already has VP8X")
	}
	report, err := vips.ProbeMetadata(base)
	if err != nil {
		t.Fatalf("probe base WebP: %v", err)
	}
	width, height := report.Width, report.Height
	if width <= 0 || height <= 0 {
		t.Fatalf("base WebP dimensions = %dx%d", width, height)
	}
	vp8x := make([]byte, 10)
	vp8x[0] = 0x2C // ICC + EXIF + XMP
	w := uint32(width - 1)
	h := uint32(height - 1)
	vp8x[4] = byte(w)
	vp8x[5] = byte(w >> 8)
	vp8x[6] = byte(w >> 16)
	vp8x[7] = byte(h)
	vp8x[8] = byte(h >> 8)
	vp8x[9] = byte(h >> 16)

	body := webpChunk("VP8X", vp8x)
	body = append(body, webpChunk("EXIF", append([]byte("Exif\x00\x00"), testExifTIFF()...))...)
	body = append(body, webpChunk("XMP ", []byte(testXMPPacket))...)
	body = append(body, webpChunk("ICCP", testICCProfile("ICC Sentinel"))...)
	body = append(body, base[12:]...)

	out := []byte("RIFF\x00\x00\x00\x00WEBP")
	out = append(out, body...)
	binary.LittleEndian.PutUint32(out[4:8], uint32(len(out)-8))
	return out
}

func buildGIFInspectorFixture(t *testing.T) []byte {
	t.Helper()
	palette := color.Palette{color.Black, color.White}
	img := image.NewPaletted(image.Rect(0, 0, 8, 8), palette)
	var buffer bytes.Buffer
	if err := gif.Encode(&buffer, img, nil); err != nil {
		t.Fatalf("encode GIF fixture: %v", err)
	}
	return buffer.Bytes()
}

func buildTIFFInspectorFixture(t *testing.T) []byte {
	t.Helper()
	return encodeImageFixture(t, vips.FormatTIFF)
}

func buildRichPDFFixture(t *testing.T) []byte {
	t.Helper()
	var builder strings.Builder
	builder.WriteString("%PDF-1.7\n")
	offsets := make([]int, 18)
	addObject := func(index int, body string) {
		offsets[index] = builder.Len()
		fmt.Fprintf(&builder, "%d 0 obj\n%s\nendobj\n", index, body)
	}
	addStream := func(index int, dict, data string) {
		addObject(index, fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(data), data))
	}

	addObject(1, "<< /Type /Catalog /Pages 2 0 R /Metadata 5 0 R /OpenAction 7 0 R /AA << /WC 8 0 R >> /Names << /JavaScript 9 0 R /EmbeddedFiles 14 0 R >> /AcroForm 10 0 R /OutputIntents [17 0 R] /PageLabels << /Nums [0 << /S /D /P (LABEL-) >>] >> >>")
	addObject(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	addObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << >> /Contents 4 0 R /Annots [12 0 R 11 0 R] /Thumb 13 0 R /AA << /O 8 0 R >> >>")
	addStream(4, "", "")
	addStream(5, "/Type /Metadata /Subtype /XML", testXMPPacket)
	addObject(6, "<< /Title (INFO_TITLE_SENTINEL) /Author (INFO_AUTHOR_SENTINEL) /Creator (INFO_CREATOR_SENTINEL) >>")
	addObject(7, "<< /S /JavaScript /JS (JS_ACTION_SENTINEL) >>")
	addObject(8, "<< /S /JavaScript /JS (AA_SENTINEL) >>")
	addObject(9, "<< /Names [(script) 7 0 R] >>")
	addObject(10, "<< /Fields [11 0 R] /DA (/Helv 0 Tf 0 g) >>")
	addObject(11, "<< /Type /Annot /Subtype /Widget /FT /Tx /T (FORM_FIELD_SENTINEL) /V (FORM_VALUE_SENTINEL) /Rect [40 40 100 60] /P 3 0 R /DA (/Helv 0 Tf 0 g) >>")
	addObject(12, "<< /Type /Annot /Subtype /Text /Rect [10 10 30 30] /Contents (ANNOT_SENTINEL) /T (Reviewer Sentinel) /A 7 0 R >>")
	addStream(13, "/Type /XObject /Subtype /Image /Width 1 /Height 1 /ColorSpace /DeviceGray /BitsPerComponent 8", "T")
	addObject(14, "<< /Names [(attach.txt) 15 0 R] >>")
	addObject(15, "<< /Type /Filespec /F (attach.txt) /UF (attach.txt) /EF << /F 16 0 R >> >>")
	addStream(16, "/Type /EmbeddedFile", "ATTACHMENT_SENTINEL")
	addObject(17, "<< /Type /OutputIntent /S /GTS_PDFA1 /OutputConditionIdentifier (sRGB) /Info (OUTPUT_INTENT_SENTINEL) >>")

	xref := builder.Len()
	builder.WriteString("xref\n0 18\n0000000000 65535 f \n")
	for i := 1; i <= 17; i++ {
		fmt.Fprintf(&builder, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&builder, "trailer\n<< /Size 18 /Root 1 0 R /Info 6 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return []byte(builder.String())
}

func buildSimplePDFFixture(t *testing.T) []byte {
	t.Helper()
	var builder strings.Builder
	builder.WriteString("%PDF-1.7\n")
	offsets := []int{0, 0, 0, 0, 0}
	addObject := func(index int, body string) {
		offsets[index] = builder.Len()
		fmt.Fprintf(&builder, "%d 0 obj\n%s\nendobj\n", index, body)
	}
	addObject(1, "<< /Type /Catalog /Pages 2 0 R >>")
	addObject(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	addObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << >> /Contents 4 0 R >>")
	addObject(4, "<< /Length 0 >>\nstream\n\nendstream")
	xref := builder.Len()
	builder.WriteString("xref\n0 5\n0000000000 65535 f \n")
	for i := 1; i <= 4; i++ {
		fmt.Fprintf(&builder, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&builder, "trailer\n<< /Size 5 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return []byte(builder.String())
}

func buildEncryptedPDFFixture(t *testing.T) []byte {
	t.Helper()
	doc, err := pdfedit.Open(buildSimplePDFFixture(t))
	if err != nil {
		t.Fatalf("open simple PDF for encryption: %v", err)
	}
	permissions := pdfedit.DefaultPermissions()
	if err := doc.Encrypt(pdfedit.EncryptionOptions{
		UserPassword:  "secret-user",
		OwnerPassword: "secret-owner",
		Algorithm:     "aes-256",
		Permissions:   &permissions,
	}); err != nil {
		t.Fatalf("encrypt PDF fixture: %v", err)
	}
	data, err := doc.Bytes(pdfedit.SaveOptions{})
	if err != nil {
		t.Fatalf("serialize encrypted PDF fixture: %v", err)
	}
	return data
}

func buildRichDOCXFixture(t *testing.T) []byte {
	t.Helper()
	doc, err := docx.New(docx.WithDeterministicOutput(true))
	if err != nil {
		t.Fatalf("new DOCX fixture: %v", err)
	}
	defer func() { _ = doc.Close() }()

	created := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	modified := time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)
	doc.SetMetadata(docx.Metadata{
		Title:          "DOCX_TITLE_SENTINEL",
		Subject:        "DOCX_SUBJECT_SENTINEL",
		Creator:        "DOCX_CREATOR_SENTINEL",
		LastModifiedBy: "DOCX_MODIFIER_SENTINEL",
		Keywords:       "docx-keywords-sentinel",
		Description:    "DOCX_DESCRIPTION_SENTINEL",
		Category:       "DOCX_CATEGORY_SENTINEL",
		Language:       "en-US",
		Revision:       "7",
		Created:        created,
		Modified:       modified,
	})
	doc.SetExtendedProperties(docx.ExtendedProperties{
		Application: "Fixture Producer Sentinel",
		AppVersion:  "99.0001",
		Company:     "Company Sentinel",
		Manager:     "Manager Sentinel",
		Pages:       2,
		HasPages:    true,
		Words:       123,
		HasWords:    true,
	})
	doc.SetCustomProperty("SecretProp", "Custom Value Sentinel")
	doc.SetCustomProperty("SecretNumber", "42", docx.CustomPropertyInt)
	doc.Model().Settings.TrackChanges = true

	paragraph := doc.AddText("Visible body sentinel")
	paragraph.AddRun(&docx.Run{
		Properties: docx.RunProperties{Vanish: true},
		Content:    []docx.RunContent{docx.Text{Value: "HIDDEN_VANISH_SENTINEL"}},
	})
	paragraph.AddRun(&docx.Run{
		Deleted:  true,
		Revision: &docx.Revision{ID: "1", Author: "DELETE_AUTHOR_SENTINEL"},
		Content:  []docx.RunContent{docx.Text{Value: "DELETED_SENTINEL"}},
	})
	paragraph.AddRun(&docx.Run{
		Revision: &docx.Revision{ID: "2", Author: "INSERT_AUTHOR_SENTINEL", Date: created},
		Content:  []docx.RunContent{docx.Text{Value: "INSERTED_VISIBLE_SENTINEL"}},
	})
	commentID := doc.AddComment("Comment Author Sentinel", "CS", created,
		docx.NewParagraph("", docx.TextRun("COMMENT_SENTINEL")))
	paragraph.AddCommentRange(commentID)

	data, err := doc.Bytes()
	if err != nil {
		t.Fatalf("encode DOCX fixture: %v", err)
	}
	return data
}
