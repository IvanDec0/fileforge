package image

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

// explicitOutputCodes names the tool-specific IMAGE_*_OUTPUT_* codes used when
// validating an explicit output path. extensionMismatch is empty for tools that
// accept any output extension.
type explicitOutputCodes struct {
	collidesInput     string
	dirInvalid        string
	exists            string
	extensionMismatch string
}

// planExplicitOutput validates an explicit output path shared by single-image
// tools: it cleans the path, optionally checks the extension against the
// requested format, rejects an input collision and reports an existing or
// inaccessible destination. It never writes to disk.
func planExplicitOutput(inputPath, explicitOutput, outputFormat string, codes explicitOutputCodes) (models.PlannedOutput, *models.JobError) {
	planned := models.PlannedOutput{
		InputPath:  inputPath,
		OutputPath: filepath.Clean(strings.TrimSpace(explicitOutput)),
		OutputKind: imageOutputKindFile,
	}

	if codes.extensionMismatch != "" && !compressOutputExtensionMatches(planned.OutputPath, outputFormat) {
		return planned, models.NewCanonicalJobError(
			codes.extensionMismatch,
			compressOutputExtensionMessage(planned.OutputPath, outputFormat),
			map[string]any{"outputPath": planned.OutputPath, "format": outputFormat},
		)
	}

	if fsx.SameFile(inputPath, planned.OutputPath) {
		return planned, models.NewCanonicalJobError(codes.collidesInput, "output path cannot match input path", nil)
	}

	info, statErr := os.Stat(planned.OutputPath)
	switch {
	case statErr == nil:
		planned.Exists = true
		if info.IsDir() {
			return planned, models.NewCanonicalJobError(
				codes.dirInvalid,
				fmt.Sprintf("%s is a folder, not a file.", filepath.Base(planned.OutputPath)),
				map[string]any{"outputPath": planned.OutputPath},
			)
		}
		return planned, models.NewCanonicalJobError(
			codes.exists,
			fmt.Sprintf("%s already exists. Choose another name.", filepath.Base(planned.OutputPath)),
			map[string]any{"outputPath": planned.OutputPath},
		)
	case !errors.Is(statErr, os.ErrNotExist):
		return planned, models.NewCanonicalJobError(
			codes.dirInvalid,
			fmt.Sprintf("%s cannot be accessed. Choose another location.", filepath.Base(planned.OutputPath)),
			map[string]any{"outputPath": planned.OutputPath},
		)
	}

	return planned, nil
}

// compressOutputExtensionMatches reports whether the explicit output path
// extension agrees with the encoder format. The jpg alias folds into jpeg.
func compressOutputExtensionMatches(outputPath, outputFormat string) bool {
	extension := normalizeFormatName(strings.TrimPrefix(filepath.Ext(outputPath), "."))
	return extension != "" && extension == outputFormat
}

func compressOutputExtensionMessage(outputPath, outputFormat string) string {
	expected := "." + outputFormat
	if outputFormat == "jpeg" {
		expected = ".jpg or .jpeg"
	}

	return fmt.Sprintf("%s does not match the %s output format. Use a %s file.", filepath.Base(outputPath), outputFormat, expected)
}
