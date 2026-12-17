package image

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlanExplicitOutput(t *testing.T) {
	codes := explicitOutputCodes{
		collidesInput: "IMAGE_ANNOTATE_OUTPUT_COLLIDES_INPUT",
		dirInvalid:    "IMAGE_ANNOTATE_OUTPUT_DIR_INVALID",
		exists:        "IMAGE_ANNOTATE_OUTPUT_EXISTS",
	}

	t.Run("accepts a new output and cleans the path", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "input.png")
		if err := os.WriteFile(input, []byte("input"), 0o600); err != nil {
			t.Fatalf("write input: %v", err)
		}
		output := filepath.Join(dir, "nested", ".", "output.png")

		planned, planErr := planExplicitOutput(input, "  "+output+"  ", "", codes)
		if planErr != nil {
			t.Fatalf("unexpected plan error: %v", planErr)
		}
		if planned.OutputPath != filepath.Clean(output) {
			t.Fatalf("planned output = %q, want %q", planned.OutputPath, filepath.Clean(output))
		}
		if planned.InputPath != input {
			t.Fatalf("planned input = %q, want %q", planned.InputPath, input)
		}
		if planned.OutputKind != imageOutputKindFile {
			t.Fatalf("planned output kind = %q, want %q", planned.OutputKind, imageOutputKindFile)
		}
		if planned.Exists {
			t.Fatal("a new output must not be marked as existing")
		}
	})

	t.Run("maps validation failures to the supplied codes", func(t *testing.T) {
		dir := t.TempDir()
		input := filepath.Join(dir, "input.png")
		if err := os.WriteFile(input, []byte("input"), 0o600); err != nil {
			t.Fatalf("write input: %v", err)
		}
		existingFile := filepath.Join(dir, "existing.png")
		if err := os.WriteFile(existingFile, []byte("existing"), 0o600); err != nil {
			t.Fatalf("write existing output: %v", err)
		}
		existingDir := filepath.Join(dir, "folder.png")
		if err := os.Mkdir(existingDir, 0o755); err != nil {
			t.Fatalf("create folder output: %v", err)
		}

		cases := []struct {
			name            string
			output          string
			outputFormat    string
			partialCodes    explicitOutputCodes
			wantCode        string
			wantMessage     string
			wantDetails     map[string]any
			wantExistsField bool
		}{
			{
				name:         "collision",
				output:       input,
				partialCodes: codes,
				wantCode:     "IMAGE_ANNOTATE_OUTPUT_COLLIDES_INPUT",
				wantMessage:  "output path cannot match input path",
			},
			{
				name:            "existing folder",
				output:          existingDir,
				partialCodes:    codes,
				wantCode:        "IMAGE_ANNOTATE_OUTPUT_DIR_INVALID",
				wantMessage:     "folder.png is a folder, not a file.",
				wantDetails:     map[string]any{"outputPath": existingDir},
				wantExistsField: true,
			},
			{
				name:            "existing file",
				output:          existingFile,
				partialCodes:    codes,
				wantCode:        "IMAGE_ANNOTATE_OUTPUT_EXISTS",
				wantMessage:     "existing.png already exists. Choose another name.",
				wantDetails:     map[string]any{"outputPath": existingFile},
				wantExistsField: true,
			},
			{
				name:         "extension mismatch",
				output:       existingFile,
				outputFormat: "jpeg",
				partialCodes: explicitOutputCodes{
					collidesInput:     codes.collidesInput,
					dirInvalid:        codes.dirInvalid,
					exists:            codes.exists,
					extensionMismatch: "IMAGE_COMPRESS_OUTPUT_EXTENSION_MISMATCH",
				},
				wantCode:    "IMAGE_COMPRESS_OUTPUT_EXTENSION_MISMATCH",
				wantMessage: "existing.png does not match the jpeg output format. Use a .jpg or .jpeg file.",
				wantDetails: map[string]any{"outputPath": existingFile, "format": "jpeg"},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				planned, planErr := planExplicitOutput(input, tc.output, tc.outputFormat, tc.partialCodes)
				if planErr == nil {
					t.Fatal("expected a plan error")
				}
				if planErr.DetailCode != tc.wantCode {
					t.Fatalf("detail code = %q, want %q", planErr.DetailCode, tc.wantCode)
				}
				if planErr.Message != tc.wantMessage {
					t.Fatalf("message = %q, want %q", planErr.Message, tc.wantMessage)
				}
				if len(planErr.Details) != len(tc.wantDetails) {
					t.Fatalf("details = %v, want %v", planErr.Details, tc.wantDetails)
				}
				for key, want := range tc.wantDetails {
					if planErr.Details[key] != want {
						t.Fatalf("details[%q] = %v, want %v", key, planErr.Details[key], want)
					}
				}
				if planned.OutputPath != filepath.Clean(tc.output) {
					t.Fatalf("planned output = %q, want %q", planned.OutputPath, filepath.Clean(tc.output))
				}
				if planned.Exists != tc.wantExistsField {
					t.Fatalf("planned.Exists = %v, want %v", planned.Exists, tc.wantExistsField)
				}
			})
		}
	})
}
