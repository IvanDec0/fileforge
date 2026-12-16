package docx

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func testPNGBench(b *testing.B) []byte {
	b.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	for y := 0; y < 24; y++ {
		for x := 0; x < 32; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 7), G: uint8(y * 9), B: 100, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		b.Fatal(err)
	}
	return buf.Bytes()
}

func BenchmarkBuildDocument(b *testing.B) {
	data := testPNGBench(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doc, err := New(WithPageSize(PageA4), WithDeterministicOutput(true))
		if err != nil {
			b.Fatal(err)
		}
		doc.SetTitle("Benchmark")
		doc.AddStyle(&Style{ID: "Heading1", Type: StyleParagraph, Name: "Heading 1", Run: &RunProperties{Bold: true, FontSize: FontSize(16)}})
		for row := 0; row < 20; row++ {
			p := doc.AddParagraph("")
			p.AddText("The quick brown fox jumps over the lazy dog.")
		}
		img, err := NewImage(data)
		if err != nil {
			b.Fatal(err)
		}
		doc.AddParagraph("").AddRun(&Run{Content: []RunContent{img}})
		table := doc.AddTable(2, 2)
		table.Rows[0].Cells[0].Blocks = []Block{&Paragraph{Content: []Inline{&Run{Content: []RunContent{Text{Value: "A"}}}}}}
		if _, err := doc.Bytes(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOpenAndResave(b *testing.B) {
	doc, err := New(WithDeterministicOutput(true))
	if err != nil {
		b.Fatal(err)
	}
	for row := 0; row < 20; row++ {
		doc.AddParagraph("").AddText("Benchmark paragraph text for parsing.")
	}
	data, err := doc.Bytes()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		opened, err := Open(data)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := opened.Bytes(); err != nil {
			b.Fatal(err)
		}
	}
}
