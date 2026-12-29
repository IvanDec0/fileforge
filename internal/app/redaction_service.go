package app

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/utils"
)

const (
	redactionPreviewMaxPaths        = 100
	redactionPreviewMaxTextRunes    = 120
	redactionPreviewMaxWarnings     = 20
	redactionPreviewMaxWarningRunes = 260
	redactionPreviewWorkers         = 4
)

// RedactionService exposes read-only redaction previews for queued PDFs. It
// never writes, and every file is reported individually so an encrypted,
// unsupported or malformed file does not hide the rest of the batch.
type RedactionService struct{}

// NewRedactionService builds the read-only redaction preview service.
func NewRedactionService() *RedactionService {
	return &RedactionService{}
}

// PreviewRedaction matches term, regex and region targets against each PDF
// with pdfedit.FindMatches without modifying any file. Invalid options fail the
// whole response with a typed Error; per-file failures carry a typed per-file
// Error. Matches and warnings are bounded.
func (s *RedactionService) PreviewRedaction(paths []string, options models.RedactPreviewOptions) models.RedactPreviewResponse {
	response := models.RedactPreviewResponse{
		Success: true,
		Message: "redaction previewed",
		Results: []models.RedactPreviewFile{},
	}

	if len(paths) > redactionPreviewMaxPaths {
		issue := &models.RedactPreviewIssue{
			Code:    engine.ErrorCodeRedactLimit,
			Message: fmt.Sprintf("preview accepts at most %d PDFs at once", redactionPreviewMaxPaths),
		}
		response.Success = false
		response.Message = issue.Message
		response.Error = issue
		return response
	}

	opts := engine.RedactOptions{
		Terms:                         options.Terms,
		UseRegex:                      options.UseRegex,
		Regions:                       options.Regions,
		Pages:                         options.Pages,
		StripHiddenLayers:             options.StripHiddenLayers,
		RemoveUnsupportedImages:       options.RemoveUnsupportedImages,
		RemoveUnsupportedInlineImages: options.RemoveUnsupportedInlineImages,
	}
	if validationErr := engine.ValidateRedactOptions(opts); validationErr != nil {
		issue := &models.RedactPreviewIssue{Code: validationErr.Code, Message: validationErr.Message}
		response.Success = false
		response.Message = validationErr.Message
		response.Error = issue
		return response
	}
	if len(paths) == 0 {
		response.Results = []models.RedactPreviewFile{}
		return response
	}

	cleanPaths := make([]string, len(paths))
	for index, raw := range paths {
		cleanPaths[index] = strings.TrimSpace(raw)
	}
	results := make([]models.RedactPreviewFile, len(cleanPaths))

	workers := utils.ParallelWorkerCount()
	if workers > redactionPreviewWorkers {
		workers = redactionPreviewWorkers
	}
	if workers < 1 {
		workers = 1
	}
	_ = utils.ParallelForIndex(context.Background(), len(cleanPaths), workers, func(_ context.Context, index int) error {
		results[index] = previewRedactionFile(cleanPaths[index], opts)
		return nil
	})

	response.Results = results
	return response
}

func previewRedactionFile(path string, opts engine.RedactOptions) models.RedactPreviewFile {
	file := models.RedactPreviewFile{
		Path:     path,
		Name:     filepath.Base(path),
		Matches:  []models.RedactPreviewMatch{},
		Pages:    []int{},
		Warnings: []string{},
	}
	if path == "" {
		file.Error = &models.RedactPreviewIssue{
			Code:    "PDF_INVALID_INPUT",
			Message: "input path is required",
		}
		return file
	}

	outcome, previewErr := engine.PreviewRedactFile(path, opts)
	file.PageCount = outcome.PageCount
	file.TargetCount = outcome.TargetCount
	if previewErr != nil {
		file.Error = &models.RedactPreviewIssue{Code: previewErr.Code, Message: previewErr.Message}
		return file
	}

	file.MatchCount = outcome.MatchCount
	file.Truncated = outcome.Truncated
	pageSet := make(map[int]struct{})
	for _, match := range outcome.Matches {
		text := strings.TrimSpace(strings.ReplaceAll(match.Text, "\x00", ""))
		file.Matches = append(file.Matches, models.RedactPreviewMatch{
			Page:       match.Page,
			Target:     match.Target,
			StartGlyph: match.StartGlyph,
			EndGlyph:   match.EndGlyph,
			Text:       redactionTruncate(text, redactionPreviewMaxTextRunes),
			X1:         match.Bounds.X1,
			Y1:         match.Bounds.Y1,
			X2:         match.Bounds.X2,
			Y2:         match.Bounds.Y2,
		})
		pageSet[match.Page] = struct{}{}
	}
	pages := make([]int, 0, len(pageSet))
	for page := range pageSet {
		pages = append(pages, page)
	}
	sort.Ints(pages)
	file.Pages = pages
	for _, warning := range outcome.Warnings {
		file.Warnings = redactionAppendWarning(file.Warnings, warning)
	}
	return file
}

func redactionTruncate(value string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes]) + "..."
}

func redactionAppendWarning(warnings []string, warning string) []string {
	if len(warnings) >= redactionPreviewMaxWarnings {
		return warnings
	}
	trimmed := redactionTruncate(strings.TrimSpace(warning), redactionPreviewMaxWarningRunes)
	if trimmed == "" {
		return warnings
	}
	for _, existing := range warnings {
		if existing == trimmed {
			return warnings
		}
	}
	return append(warnings, trimmed)
}
