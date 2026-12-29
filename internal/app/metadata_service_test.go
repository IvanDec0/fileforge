package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestMetadataServiceInspectReportsPerFileResults(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "photo.png")
	file, err := os.Create(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	img.SetNRGBA(0, 0, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	if err := png.Encode(file, img); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	unsupported := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(unsupported, []byte("text"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.pdf")

	response := NewMetadataService().InspectMetadata([]string{pngPath, unsupported, missing})
	if !response.Success || len(response.Results) != 3 {
		t.Fatalf("response = %+v", response)
	}
	if response.Results[0].Error != nil || response.Results[0].Format != "image-png" || !response.Results[0].Supported {
		t.Fatalf("png result = %+v", response.Results[0])
	}
	if response.Results[1].Error == nil || response.Results[1].Error.Code != "METADATA_UNSUPPORTED_FORMAT" {
		t.Fatalf("unsupported result = %+v", response.Results[1])
	}
	if response.Results[2].Error == nil || response.Results[2].Error.Code != "METADATA_READ_FAILED" {
		t.Fatalf("missing result = %+v", response.Results[2])
	}
}

func TestAppBundleExposesMetadataServiceAndRoute(t *testing.T) {
	a := newTestApp(t)
	if a.Metadata == nil {
		t.Fatal("Metadata service is not wired into the app bundle")
	}
	if toolID, ok := toolWindowRoutes["/metadata-scrub"]; !ok || toolID != "tool.metadata.scrub" {
		t.Fatalf("metadata route = %q (present=%v)", toolID, ok)
	}
}
