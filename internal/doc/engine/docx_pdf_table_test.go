package engine

import (
	"context"
	"math"
	"testing"

	docx "github.com/IvanDec0/go-docx/docx"
)

func newTableTestRenderer(t *testing.T) *docxPDFRenderer {
	t.Helper()
	document := docx.NewDocument()
	renderer, err := newDOCXPDFRenderer(context.Background(), document)
	if err != nil {
		t.Fatalf("new renderer: %v", err)
	}
	renderer.contentWidth = 500
	return renderer
}

func TestTableColumnWidthsHonorPercentWidth(t *testing.T) {
	renderer := newTableTestRenderer(t)
	table := &docx.Table{
		Properties: docx.TableProperties{
			HasWidth: true,
			Width:    docx.Width{Type: docx.WidthPct, Percent: docx.Percentage(100)},
		},
		Grid: []docx.Twips{docx.Points(72)},
		Rows: []docx.TableRow{{Cells: []docx.TableCell{{}}}},
	}

	widths := renderer.tableColumnWidths(table)
	if len(widths) != 1 {
		t.Fatalf("widths = %v, want one column", widths)
	}
	if math.Abs(widths[0]-500) > 0.01 {
		t.Fatalf("table width = %v, want 500 (100%% of content width, not the 72pt grid column)", widths[0])
	}
}

func TestMeasureCellUsesCellWidthForWrapping(t *testing.T) {
	renderer := newTableTestRenderer(t)
	cell := &docx.TableCell{
		Blocks: []docx.Block{
			docx.NewParagraph("", docx.TextRun("AT A GLANCE Revenue $48.2M Gross margin 63.4% Net revenue retention 118% 42 new enterprise logos")),
		},
	}

	narrow, err := renderer.measureCell(cell, 100)
	if err != nil {
		t.Fatalf("measure narrow: %v", err)
	}
	wide, err := renderer.measureCell(cell, 500)
	if err != nil {
		t.Fatalf("measure wide: %v", err)
	}
	if narrow <= wide {
		t.Fatalf("narrow height %v must exceed wide height %v; measureCell ignored the cell width", narrow, wide)
	}
}
