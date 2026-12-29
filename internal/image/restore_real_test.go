package image

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"testing"
)

// TestRestoreRealModel runs the real bridge against the managed ONNX models.
// It is skipped unless the interpreter plus both pinned model files are
// provided, because the models are consent-driven downloads and never shipped
// with the tests.
//
//	FILEFORGE_RESTORE_TEST_PYTHON=/path/to/onnx-venv/bin/python \
//	FILEFORGE_RESTORE_TEST_DETECTOR=/path/to/face_detection_yunet_2026may.onnx \
//	FILEFORGE_RESTORE_TEST_MODEL=/path/to/restoreformer_pp_fp16w.onnx \
//	go test ./internal/image -run TestRestoreRealModel -count=1 -v
func TestRestoreRealModel(t *testing.T) {
	python := os.Getenv("FILEFORGE_RESTORE_TEST_PYTHON")
	model := os.Getenv("FILEFORGE_RESTORE_TEST_MODEL")
	detector := os.Getenv("FILEFORGE_RESTORE_TEST_DETECTOR")
	if python == "" || model == "" || detector == "" {
		t.Skip("set FILEFORGE_RESTORE_TEST_PYTHON, FILEFORGE_RESTORE_TEST_DETECTOR and FILEFORGE_RESTORE_TEST_MODEL to run the real inference")
	}

	dir := t.TempDir()
	input := filepath.Join(dir, "input.png")
	output := filepath.Join(dir, "output.png")
	writeRestorePNG(t, input, 48, 32)

	outcomes, err := RestoreImages(context.Background(), nil, python, detector, model, "", []RestoreItem{
		{InputPath: input, OutputPath: output},
	}, RestoreOptions{BlendPercent: 70}, nil)
	if err != nil {
		t.Fatalf("real restoration failed: %v", err)
	}
	if len(outcomes) != 1 {
		t.Fatalf("expected one outcome, got %+v", outcomes)
	}
	if outcomes[0].Width != 48 || outcomes[0].Height != 32 {
		t.Fatalf("output dimensions = %dx%d, want 48x32", outcomes[0].Width, outcomes[0].Height)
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
	t.Logf("real restoration produced %dx%d with %d restored faces at %s", config.Width, config.Height, outcomes[0].Faces, output)
}
