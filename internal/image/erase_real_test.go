package image

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
)

// TestEraseRealModel runs the real bridge against the managed LaMa model. It is
// skipped unless the interpreter plus the pinned model file are provided,
// because the model is a consent-driven download and never shipped with the
// tests.
//
//	FILEFORGE_ERASE_TEST_PYTHON=/path/to/onnx-venv/bin/python \
//	FILEFORGE_ERASE_TEST_MODEL=/path/to/lama_fp32.onnx \
//	go test ./internal/image -run TestEraseRealModel -count=1 -v
func TestEraseRealModel(t *testing.T) {
	python := os.Getenv("FILEFORGE_ERASE_TEST_PYTHON")
	model := os.Getenv("FILEFORGE_ERASE_TEST_MODEL")
	if python == "" || model == "" {
		t.Skip("set FILEFORGE_ERASE_TEST_PYTHON and FILEFORGE_ERASE_TEST_MODEL to run the real inference")
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "input.png")
	output := filepath.Join(dir, "output.png")
	writeErasePNG(t, input, 48, 32)

	outcomes, err := EraseImages(context.Background(), nil, python, model, "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.25, Y: 0.25, W: 0.5, H: 0.5}}}, nil)
	if err != nil {
		t.Fatalf("real erase failed: %v", err)
	}
	if len(outcomes) != 1 {
		t.Fatalf("expected one outcome, got %+v", outcomes)
	}
	if outcomes[0].Width != 48 || outcomes[0].Height != 32 || outcomes[0].Regions != 1 {
		t.Fatalf("output outcome = %+v, want 48x32 with 1 region", outcomes[0])
	}

	file, openErr := os.Open(output)
	if openErr != nil {
		t.Fatalf("open the real output: %v", openErr)
	}
	defer file.Close()

	config, _, decodeErr := image.DecodeConfig(file)
	if decodeErr != nil {
		t.Fatalf("decode the real output: %v", decodeErr)
	}
	if config.Width != 48 || config.Height != 32 {
		t.Fatalf("decoded output = %dx%d, want 48x32", config.Width, config.Height)
	}
	t.Logf("real erase produced %dx%d with %d region at %s", config.Width, config.Height, outcomes[0].Regions, output)
}
