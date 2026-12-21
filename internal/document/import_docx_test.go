package document

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	docx "github.com/IvanDec0/go-docx/docx"
)

func TestImportDOCXReimportsExportedDocument(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "full.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	original, err := Parse(data)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	exported, err := original.DOCX()
	if err != nil {
		t.Fatalf("docx export: %v", err)
	}

	imported, warnings, err := ImportDOCX(exported)
	if err != nil {
		t.Fatalf("import docx: %v", err)
	}

	if imported.Settings.Title != "Quarterly report" {
		t.Errorf("title = %q, want Quarterly report", imported.Settings.Title)
	}
	if imported.Settings.PageSize != "letter" {
		t.Errorf("pageSize = %q, want letter", imported.Settings.PageSize)
	}
	if imported.Settings.Orientation != "landscape" {
		t.Errorf("orientation = %q, want landscape", imported.Settings.Orientation)
	}
	wantMargins := Margins{Top: 18, Right: 14, Bottom: 16, Left: 12}
	if imported.Settings.MarginsMM != wantMargins {
		t.Errorf("margins = %+v, want %+v", imported.Settings.MarginsMM, wantMargins)
	}

	headings := findNodes(imported.Content, "heading")
	if len(headings) < 3 {
		t.Fatalf("headings = %d, want at least 3", len(headings))
	}
	for index, want := range []int{1, 2, 3} {
		if got := headingLevel(headings[index]); got != want {
			t.Errorf("heading %d level = %d, want %d", index, got, want)
		}
	}
	if got := collectText(headings[0]); got != "Quarterly report" {
		t.Errorf("first heading = %q", got)
	}

	// The mark paragraph keeps its bold, italic, underline, strike and colour.
	marks := map[string]string{}
	for _, node := range findNodes(imported.Content, "text") {
		for _, mark := range node.Marks {
			marks[mark.Type] = node.Text
		}
	}
	for _, want := range []string{"bold", "italic", "underline", "strike", "textStyle"} {
		if _, ok := marks[want]; !ok {
			t.Errorf("missing %q mark (marks = %v)", want, marks)
		}
	}

	table := findNode(imported.Content, "table")
	if table == nil {
		t.Fatal("missing table")
	}
	if len(table.Content) != 4 {
		t.Errorf("table rows = %d, want 4", len(table.Content))
	}
	cellTexts := []string{}
	for _, row := range table.Content {
		for _, cell := range row.Content {
			cellTexts = append(cellTexts, strings.TrimSpace(collectText(cell)))
		}
	}
	for _, want := range []string{"Metric", "Value", "Revenue", "12", "18", "Total"} {
		if !containsString(cellTexts, want) {
			t.Errorf("table cells %v are missing %q", cellTexts, want)
		}
	}

	// The rowspan=2 and colspan=2 merges survive the round trip.
	merged := table.Content[1].Content[0]
	if rowspan, _, _ := intAttr(merged.Attrs, "rowspan"); rowspan != 2 {
		t.Errorf("Revenue rowspan = %d, want 2", rowspan)
	}
	total := table.Content[3].Content[0]
	if colspan, _, _ := intAttr(total.Attrs, "colspan"); colspan != 2 {
		t.Errorf("Total colspan = %d, want 2", colspan)
	}

	image := findNode(imported.Content, "image")
	if image == nil {
		t.Fatal("missing image")
	}
	if src, _, _ := stringAttr(image.Attrs, "src"); !strings.HasPrefix(src, "data:image/png;base64,") {
		t.Errorf("image src = %q, want a png data URL", src)
	}
	if width, _, _ := intAttr(image.Attrs, "width"); width != 120 {
		t.Errorf("image width = %d, want 120", width)
	}

	if hasWarning(warnings, "Lists and numbering") {
		t.Errorf("warnings = %v, lists should import with real numbering", warnings)
	}
	if hasWarning(warnings, "Headers") || hasWarning(warnings, "Footers") {
		t.Errorf("warnings = %v, headers and footers should import as templates", warnings)
	}
	if imported.Settings.HeaderText != original.Settings.HeaderText {
		t.Errorf("headerText = %q, want %q", imported.Settings.HeaderText, original.Settings.HeaderText)
	}
	if imported.Settings.FooterText != original.Settings.FooterText {
		t.Errorf("footerText = %q, want %q", imported.Settings.FooterText, original.Settings.FooterText)
	}
	footnoteMarks := 0
	for _, node := range findNodes(imported.Content, "text") {
		for _, mark := range node.Marks {
			if mark.Type == "footnote" {
				footnoteMarks++
			}
		}
	}
	if footnoteMarks == 0 {
		t.Error("footnote mark did not survive the round trip")
	}
}

func TestImportDOCXMinimalDocument(t *testing.T) {
	source, err := docx.New()
	if err != nil {
		t.Fatalf("new document: %v", err)
	}

	title := source.AddParagraph("Title")
	if title == nil {
		t.Fatal("add title")
	}
	title.AddText("My Report")

	for _, text := range []string{"First paragraph.", "Second paragraph."} {
		paragraph := source.AddParagraph("FancyStyle")
		if paragraph == nil {
			t.Fatal("add paragraph")
		}
		paragraph.AddText(text)
	}

	data, err := source.Bytes()
	if err != nil {
		t.Fatalf("write docx: %v", err)
	}

	imported, warnings, err := ImportDOCX(data)
	if err != nil {
		t.Fatalf("import docx: %v", err)
	}

	heading := findNode(imported.Content, "heading")
	if heading == nil {
		t.Fatal("missing heading")
	}
	if level := headingLevel(*heading); level != 1 {
		t.Errorf("title heading level = %d, want 1", level)
	}
	if got := collectText(*heading); got != "My Report" {
		t.Errorf("title heading = %q", got)
	}
	if !hasWarning(warnings, "Title style") {
		t.Errorf("warnings = %v, want a Title style warning", warnings)
	}

	var paragraphs []string
	for _, paragraph := range findNodes(imported.Content, "paragraph") {
		paragraphs = append(paragraphs, collectText(paragraph))
	}
	if !containsString(paragraphs, "First paragraph.") || !containsString(paragraphs, "Second paragraph.") {
		t.Errorf("paragraphs = %v", paragraphs)
	}

	// A repeated custom style is reported once, not once per paragraph.
	styleWarnings := 0
	for _, warning := range warnings {
		if strings.Contains(warning, "FancyStyle") {
			styleWarnings++
		}
	}
	if styleWarnings != 1 {
		t.Errorf("FancyStyle warnings = %d, want 1 (warnings = %v)", styleWarnings, warnings)
	}
}

func collectText(node Node) string {
	var builder strings.Builder
	var walk func(Node)
	walk = func(current Node) {
		if current.Type == "text" {
			builder.WriteString(current.Text)
		}
		if current.Type == "hardBreak" {
			builder.WriteByte(' ')
		}
		for _, child := range current.Content {
			walk(child)
		}
	}
	walk(node)

	return strings.TrimSpace(builder.String())
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}

// buildNumberedDOCX writes a DOCX that uses real Word numbering definitions,
// which is what a document authored in Word looks like.
func buildNumberedDOCX(t *testing.T, items []struct {
	text  string
	numID int
	level int
}) []byte {
	t.Helper()

	source, err := docx.New()
	if err != nil {
		t.Fatalf("new document: %v", err)
	}
	bulletAbs := source.CreateAbstractNumbering()
	bulletAbs.NSID = "test-bullet"
	bulletAbs.Levels = []docx.NumberingLevel{{Level: 0, Start: 1, HasStart: true, Format: "bullet", Text: "•", Suffix: "tab"}}
	decimalAbs := source.CreateAbstractNumbering()
	decimalAbs.NSID = "test-decimal"
	decimalAbs.Levels = []docx.NumberingLevel{
		{Level: 0, Start: 1, HasStart: true, Format: "decimal", Text: "%1.", Suffix: "tab"},
		{Level: 1, Start: 1, HasStart: true, Format: "decimal", Text: "%1.%2.", Suffix: "tab"},
	}
	bulletNum := source.CreateNumberingInstance(bulletAbs.ID)
	decimalNum := source.CreateNumberingInstance(decimalAbs.ID)
	// Zip the test-facing IDs to the instances this builder created; the
	// existing numbered test uses IDs 1 (bullet) and 2 (decimal). Build explicitly
	// using the instances so the test contract does not depend on IDs.
	byID := map[int]*docx.Num{1: bulletNum, 2: decimalNum}
	for _, item := range items {
		paragraph := source.AddParagraph("")
		if paragraph == nil {
			t.Fatal("add paragraph")
		}
		if num := byID[item.numID]; num != nil {
			paragraph.Properties.Numbering = &docx.NumberingRef{NumID: num.ID, Level: item.level}
		} else {
			paragraph.Properties.Numbering = &docx.NumberingRef{NumID: item.numID, Level: item.level}
		}
		paragraph.AddText(item.text)
	}
	data, err := source.Bytes()
	if err != nil {
		t.Fatalf("write docx: %v", err)
	}
	return data
}

func TestImportDOCXPreservesNumberedLists(t *testing.T) {
	data := buildNumberedDOCX(t, []struct {
		text  string
		numID int
		level int
	}{
		{text: "First bullet", numID: 1, level: 0},
		{text: "Second bullet", numID: 1, level: 0},
		{text: "Nested step", numID: 2, level: 1},
		{text: "Third bullet", numID: 1, level: 0},
	})

	imported, warnings, err := ImportDOCX(data)
	if err != nil {
		t.Fatalf("import docx: %v", err)
	}

	lists := findNodes(imported.Content, "bulletList")
	if len(lists) == 0 {
		t.Fatalf("no bullet list was imported (content = %+v, warnings = %v)", imported.Content, warnings)
	}
	first := lists[0]
	if len(first.Content) != 3 {
		t.Fatalf("top-level list items = %d, want 3", len(first.Content))
	}
	if got := collectText(first.Content[0]); got != "First bullet" {
		t.Errorf("first item = %q", got)
	}

	nested := findNodes(first.Content[1], "orderedList")
	if len(nested) != 1 {
		t.Fatalf("nested ordered lists = %d, want 1 (item = %+v)", len(nested), first.Content[1])
	}
	if got := collectText(nested[0]); got != "Nested step" {
		t.Errorf("nested item = %q", got)
	}

	if hasWarning(warnings, "Lists and numbering") {
		t.Errorf("numbering import reported lists as lost: %v", warnings)
	}
}

func TestImportDOCXNumberedParagraphWithoutDefinitionFallsBack(t *testing.T) {
	data := buildNumberedDOCX(t, []struct {
		text  string
		numID int
		level int
	}{
		{text: "Item with no definition", numID: 99, level: 0},
	})

	imported, warnings, err := ImportDOCX(data)
	if err != nil {
		t.Fatalf("import docx: %v", err)
	}
	if lists := findNodes(imported.Content, "bulletList"); len(lists) != 0 {
		t.Errorf("imported a list without a numbering definition: %+v", lists)
	}
	if !hasWarning(warnings, "no readable numbering definition") {
		t.Errorf("warnings = %v, want a numbering definition warning", warnings)
	}
	if got := collectText(imported.Content); !strings.Contains(got, "Item with no definition") {
		t.Errorf("text = %q, want the item text preserved", got)
	}
}
