package metadata

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/utils"
)

const (
	// ToolIDMetadataScrub strips metadata from images, PDFs and DOCX copies.
	ToolIDMetadataScrub = "tool.metadata.scrub"

	scrubOutputSuffix = "_clean"
	scrubOutputKind   = "file"
	scrubMaxInputs    = 100

	scrubOptionKeepEXIF        = "keepEXIF"
	scrubOptionKeepXMP         = "keepXMP"
	scrubOptionKeepIPTC        = "keepIPTC"
	scrubOptionKeepComments    = "keepComments"
	scrubOptionStripICC        = "stripICC"
	scrubOptionDropOrientation = "dropOrientation"

	scrubOptionKeepAnnotations = "keepAnnotations"
	scrubOptionKeepAttachments = "keepAttachments"

	scrubOptionKeepCoreProperties     = "keepCoreProperties"
	scrubOptionKeepExtendedProperties = "keepExtendedProperties"
	scrubOptionKeepCustomProperties   = "keepCustomProperties"
	scrubOptionKeepRevisions          = "keepRevisions"
	scrubOptionKeepHiddenText         = "keepHiddenText"
	scrubOptionKeepCustomXML          = "keepCustomXML"
	scrubOptionKeepThumbnail          = "keepThumbnail"

	scrubOptionOutputDir = "outputDir"

	scrubManifestExtensionsNote = "Metadata scrub writes a new <name>_clean copy and never modifies the input. Encrypted PDFs are refused; TIFF and GIF are inspect-only."
)

// scrubBoolOptionKeys is the complete set of boolean option keys the planner
// reads. It drives both strict validation and the effective options stored on
// the plan.
var scrubBoolOptionKeys = []string{
	scrubOptionKeepEXIF,
	scrubOptionKeepXMP,
	scrubOptionKeepIPTC,
	scrubOptionKeepComments,
	scrubOptionStripICC,
	scrubOptionDropOrientation,
	scrubOptionKeepAnnotations,
	scrubOptionKeepAttachments,
	scrubOptionKeepCoreProperties,
	scrubOptionKeepExtendedProperties,
	scrubOptionKeepCustomProperties,
	scrubOptionKeepRevisions,
	scrubOptionKeepHiddenText,
	scrubOptionKeepCustomXML,
	scrubOptionKeepThumbnail,
}

// ScrubTool removes embedded metadata from JPEG/PNG/WebP images, PDFs and DOCX
// packages. Every output is re-inspected after scrubbing and published
// atomically; unsupported, encrypted or malformed files fail per item so the
// rest of a batch continues.
type ScrubTool struct{}

func NewScrubTool() *ScrubTool {
	return &ScrubTool{}
}

func (t *ScrubTool) ID() string {
	return ToolIDMetadataScrub
}

func (t *ScrubTool) Capability() string {
	return ToolIDMetadataScrub
}

func (t *ScrubTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Metadata Scrub",
		Description:      "Inspect and remove EXIF, GPS, XMP, PDF and DOCX metadata from copies",
		Domain:           "metadata",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"jpg", "jpeg", "png", "webp", "pdf", "docx"},
		OutputExtensions: []string{"jpg", "jpeg", "png", "webp", "pdf", "docx"},
		RuntimeDeps:      []string{},
		Tags:             []string{"metadata", "privacy", "exif", "xmp", "gps", "scrub", "strip", "pdf", "docx", "image"},
		ResourceClass:    "cpu",
	}
}

func (t *ScrubTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ScrubTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

// Plan validates the request and resolves one collision-safe <stem>_clean.<ext>
// destination per input without writing anything. It does not open inputs, so
// an unsupported, encrypted or malformed file fails per item during execution.
func (t *ScrubTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := scrubReqFields(req)
	if parseErr != nil {
		return scrubPlanFailure(plan, parseErr)
	}

	if parsed.OutputDir != "" {
		if dirErr := validateScrubOutputDir(parsed.OutputDir); dirErr != nil {
			return scrubPlanFailure(plan, scrubJobError(dirErr))
		}
	}

	used := make(map[string]struct{}, len(parsed.InputPaths))
	for _, inputPath := range parsed.InputPaths {
		outputplan.MarkUsed(used, inputPath)
	}

	outputs := make([]models.PlannedOutput, 0, len(parsed.InputPaths))
	warnings := make([]string, 0)
	for _, inputPath := range parsed.InputPaths {
		targetDir := parsed.OutputDir
		if targetDir == "" {
			targetDir = filepath.Dir(inputPath)
		}
		planned := planScrubOutput(inputPath, filepath.Clean(targetDir), used)
		if !scrubManifestExtension(extensionOf(inputPath)) {
			planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s uses a format this scrubber cannot process and will fail during execution.", filepath.Base(inputPath)))
		}
		outputs = append(outputs, planned)
		warnings = append(warnings, planned.Warnings...)
	}
	warnings = append(warnings, scrubManifestExtensionsNote)

	plan.Success = true
	plan.Message = scrubPlanMessage(len(outputs))
	plan.Outputs = outputs
	plan.Warnings = warnings
	plan.EffectiveOptions = scrubEffectiveOptions(parsed)

	return plan, nil
}

func scrubManifestExtension(ext string) bool {
	switch ext {
	case "jpg", "jpeg", "png", "webp", "pdf", "docx":
		return true
	default:
		return false
	}
}

func scrubPlanMessage(count int) string {
	noun := "1 file"
	if count != 1 {
		noun = fmt.Sprintf("%d files", count)
	}
	return fmt.Sprintf("Ready to scrub metadata from %s.", noun)
}

func planScrubOutput(inputPath, dir string, used map[string]struct{}) models.PlannedOutput {
	planned := models.PlannedOutput{
		InputPath:   inputPath,
		OutputKind:  scrubOutputKind,
		OutputCount: 1,
	}

	stem := strings.TrimSpace(strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)))
	if stem == "" {
		stem = "file"
	}
	ext := outputplan.NormalizeExtension(filepath.Ext(inputPath))
	base := stem + scrubOutputSuffix
	outputPath, adjusted := outputplan.UniqueFilePath(dir, base, ext, used)
	planned.OutputPath = outputPath
	if adjusted {
		planned.Adjusted = true
		natural := base
		if ext != "" {
			natural += "." + ext
		}
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("%s already exists. Saving as %s.", natural, filepath.Base(outputPath)))
	}

	return planned
}

func (t *ScrubTool) ExecuteSingle(ctx context.Context, req models.JobRequest) (models.JobResultItem, *models.JobError) {
	parsed, parseErr := scrubReqFields(req)
	if parseErr != nil {
		return scrubFailureItem(firstInputPath(req.InputPaths), "", parseErr), parseErr
	}
	if parsed.Mode != "single" {
		jobErr := scrubRequestError(ErrorCodeModeInvalid, "mode must be single")
		return scrubFailureItem(parsed.InputPaths[0], "", jobErr), jobErr
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return scrubFailureItem(parsed.InputPaths[0], scrubPlannedOutputPath(plan), planErr), planErr
	}

	items, execErr := t.ExecutePlan(ctx, req, plan, nil)
	if len(items) > 0 {
		if !items[0].Success && items[0].Error != nil {
			return items[0], items[0].Error
		}
		return items[0], execErr
	}

	jobErr := execErr
	if jobErr == nil {
		jobErr = models.NewCanonicalJobError(ErrorCodeScrubFailed, "metadata scrub execution returned no result", nil)
	}
	return scrubFailureItem(parsed.InputPaths[0], scrubPlannedOutputPath(plan), jobErr), jobErr
}

func (t *ScrubTool) ExecuteBatch(ctx context.Context, req models.JobRequest, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := scrubReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	if parsed.Mode != "batch" {
		return nil, scrubRequestError(ErrorCodeModeInvalid, "mode must be batch")
	}

	plan, planErr := t.Plan(ctx, req)
	if planErr != nil {
		return nil, planErr
	}

	return t.ExecutePlan(ctx, req, plan, onProgress)
}

// ExecutePlan scrubs exactly the planned outputs, keeping plan order and
// partial success per item. The options stored on the plan are preferred so a
// retried subset cannot drift from the plan that produced it.
func (t *ScrubTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	parsed, parseErr := scrubReqFields(req)
	if parseErr != nil {
		return nil, parseErr
	}
	options := plannedScrubOptions(plan, parsed.Options)

	items := make([]models.JobResultItem, len(plan.Outputs))
	itemErrors := make([]*models.JobError, len(plan.Outputs))
	completed := make([]bool, len(plan.Outputs))
	progress := newMetadataBatchProgress(len(plan.Outputs), onProgress)

	runErr := utils.ParallelForIndex(ctx, len(plan.Outputs), metadataBatchWorkerCount(), func(ctx context.Context, i int) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		planned := plan.Outputs[i]
		item := models.JobResultItem{
			InputPath:  planned.InputPath,
			OutputPath: planned.OutputPath,
		}

		result, scrubErr := executeScrubItem(planned, options)
		if scrubErr != nil {
			jobErr := scrubJobError(scrubErr)
			item.Success = false
			item.Message = jobErr.Message
			item.Error = jobErr
			itemErrors[i] = jobErr
		} else {
			item.Success = true
			item.Message = scrubSuccessMessage(result.Summary, planned.InputPath)
			item.Outputs = []string{planned.OutputPath}
			item.OutputCount = 1
			item.Details = scrubDetails(result.Summary, planned.OutputPath)
		}

		items[i] = item
		completed[i] = true
		progress.itemCompleted()

		return nil
	})

	if runErr != nil {
		if ctx.Err() != nil {
			return completedMetadataBatchItems(items, completed), &models.JobError{Code: "CANCELED", Message: ctx.Err().Error()}
		}
		return completedMetadataBatchItems(items, completed), models.NewCanonicalJobError(ErrorCodeScrubFailed, "batch metadata scrub failed", map[string]any{"cause": runErr.Error()})
	}

	fileErrors := make([]map[string]any, 0)
	for i, jobErr := range itemErrors {
		if jobErr == nil {
			continue
		}
		fileErrors = append(fileErrors, map[string]any{
			"path":    plan.Outputs[i].InputPath,
			"code":    jobErr.DetailCode,
			"message": jobErr.Message,
		})
	}
	if len(fileErrors) > 0 {
		return items, models.NewCanonicalJobError(ErrorCodeScrubFailed, "one or more files failed in the metadata scrub batch", map[string]any{
			"fileErrors": fileErrors,
		})
	}

	return items, nil
}

func executeScrubItem(planned models.PlannedOutput, options ScrubOptions) (*ScrubResult, *MetadataError) {
	if filepath.Clean(planned.OutputPath) == filepath.Clean(planned.InputPath) {
		return nil, metadataError(ErrorCodeOutputCollidesInput, "the output path would overwrite the input file", nil)
	}
	data, readErr := ReadInput(planned.InputPath)
	if readErr != nil {
		return nil, readErr
	}
	result, scrubErr := ScrubBytes(data, planned.InputPath, options)
	if scrubErr != nil {
		return nil, scrubErr
	}
	if writeErr := writeScrubbedOutput(planned.InputPath, planned.OutputPath, result.Output); writeErr != nil {
		return nil, writeErr
	}
	return result, nil
}

func writeScrubbedOutput(inputPath, outputPath string, data []byte) *MetadataError {
	if filepath.Clean(outputPath) == filepath.Clean(inputPath) {
		return metadataError(ErrorCodeOutputCollidesInput, "the output path would overwrite the input file", nil)
	}
	dir := filepath.Dir(outputPath)
	staged, err := os.CreateTemp(dir, ".fileforge-metadata-*.tmp")
	if err != nil {
		return metadataError(ErrorCodeOutputDirInvalid, fmt.Sprintf("output directory is not writable: %s", dir), err)
	}
	stagedPath := staged.Name()
	cleanup := func() {
		_ = staged.Close()
		_ = os.Remove(stagedPath)
	}

	if _, err := staged.Write(data); err != nil {
		cleanup()
		return metadataError(ErrorCodeScrubFailed, "failed to write the scrubbed output", err)
	}
	if err := staged.Sync(); err != nil {
		cleanup()
		return metadataError(ErrorCodeScrubFailed, "failed to flush the scrubbed output", err)
	}
	perm := os.FileMode(0o644)
	if info, statErr := os.Stat(inputPath); statErr == nil {
		perm = info.Mode().Perm()
	}
	if err := staged.Chmod(perm); err != nil {
		cleanup()
		return metadataError(ErrorCodeScrubFailed, "failed to set the scrubbed output permissions", err)
	}
	if err := staged.Close(); err != nil {
		_ = os.Remove(stagedPath)
		return metadataError(ErrorCodeScrubFailed, "failed to close the scrubbed output", err)
	}

	if _, statErr := os.Stat(outputPath); statErr == nil {
		_ = os.Remove(stagedPath)
		return metadataError(ErrorCodeOutputExists, fmt.Sprintf("output already exists: %s", outputPath), nil)
	} else if !errors.Is(statErr, os.ErrNotExist) {
		_ = os.Remove(stagedPath)
		return metadataError(ErrorCodeOutputDirInvalid, fmt.Sprintf("output path is not accessible: %s", outputPath), statErr)
	}
	if err := os.Rename(stagedPath, outputPath); err != nil {
		_ = os.Remove(stagedPath)
		return metadataError(ErrorCodeScrubFailed, "failed to publish the scrubbed output", err)
	}

	info, statErr := os.Stat(outputPath)
	if statErr != nil {
		return metadataError(ErrorCodeScrubFailed, "failed to inspect the published output", statErr)
	}
	if info.Size() != int64(len(data)) {
		return metadataError(ErrorCodeScrubFailed, "the published output does not match the scrubbed bytes", nil)
	}
	return nil
}

type scrubRequestFields struct {
	Mode       string
	InputPaths []string
	OutputDir  string
	Options    ScrubOptions
}

func scrubReqFields(req models.JobRequest) (scrubRequestFields, *models.JobError) {
	mode := strings.TrimSpace(req.Mode)
	if mode != "single" && mode != "batch" {
		return scrubRequestFields{}, scrubRequestError(ErrorCodeModeInvalid, "mode must be single or batch")
	}
	if mode == "single" && len(req.InputPaths) != 1 {
		return scrubRequestFields{Mode: mode}, scrubRequestError(ErrorCodeInputRequired, "exactly 1 input file is required")
	}
	if mode == "batch" && len(req.InputPaths) < 1 {
		return scrubRequestFields{Mode: mode}, scrubRequestError(ErrorCodeInputRequired, "at least 1 input file is required")
	}
	if len(req.InputPaths) > scrubMaxInputs {
		jobErr := models.NewCanonicalJobError(ErrorCodeInputLimit, fmt.Sprintf("a metadata scrub job accepts at most %d files", scrubMaxInputs), map[string]any{
			"count": len(req.InputPaths),
			"limit": scrubMaxInputs,
		})
		return scrubRequestFields{Mode: mode}, jobErr
	}

	inputPaths := make([]string, 0, len(req.InputPaths))
	for _, rawInput := range req.InputPaths {
		inputPath := strings.TrimSpace(rawInput)
		if inputPath == "" {
			return scrubRequestFields{Mode: mode}, scrubRequestError(ErrorCodeInputRequired, "inputPath is required")
		}
		inputPaths = append(inputPaths, inputPath)
	}

	options, optionErr := parseScrubOptions(req.Options)
	if optionErr != nil {
		return scrubRequestFields{}, optionErr
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		if req.Options != nil {
			if raw, found := req.Options[scrubOptionOutputDir]; found && raw != nil {
				value, ok := raw.(string)
				if !ok {
					return scrubRequestFields{}, scrubRequestError(ErrorCodeOptionInvalid, "options.outputDir must be a string")
				}
				outputDir = strings.TrimSpace(value)
			}
		}
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	return scrubRequestFields{
		Mode:       mode,
		InputPaths: inputPaths,
		OutputDir:  outputDir,
		Options:    options,
	}, nil
}

func parseScrubOptions(raw map[string]any) (ScrubOptions, *models.JobError) {
	var options ScrubOptions
	if raw == nil {
		return options, nil
	}

	allowed := map[string]struct{}{
		scrubOptionOutputDir: {},
	}
	for _, key := range scrubBoolOptionKeys {
		allowed[key] = struct{}{}
	}

	unknown := make([]string, 0)
	for key := range raw {
		if _, ok := allowed[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return options, scrubRequestError(ErrorCodeOptionInvalid, fmt.Sprintf("unknown option(s): %s", strings.Join(unknown, ", ")))
	}

	for _, key := range scrubBoolOptionKeys {
		value, found, err := readScrubBoolOption(raw, key)
		if err != nil {
			return options, err
		}
		if found {
			applyScrubBoolOption(&options, key, value)
		}
	}

	return options, nil
}

func readScrubBoolOption(options map[string]any, key string) (bool, bool, *models.JobError) {
	if options == nil {
		return false, false, nil
	}
	raw, found := options[key]
	if !found || raw == nil {
		return false, false, nil
	}

	switch value := raw.(type) {
	case bool:
		return value, true, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true":
			return true, true, nil
		case "false":
			return false, true, nil
		}
	}

	return false, false, scrubRequestError(ErrorCodeOptionInvalid, fmt.Sprintf("options.%s must be true or false", key))
}

func applyScrubBoolOption(options *ScrubOptions, key string, value bool) {
	switch key {
	case scrubOptionKeepEXIF:
		options.KeepEXIF = value
	case scrubOptionKeepXMP:
		options.KeepXMP = value
	case scrubOptionKeepIPTC:
		options.KeepIPTC = value
	case scrubOptionKeepComments:
		options.KeepComments = value
	case scrubOptionStripICC:
		options.StripICC = value
	case scrubOptionDropOrientation:
		options.DropOrientation = value
	case scrubOptionKeepAnnotations:
		options.KeepAnnotations = value
	case scrubOptionKeepAttachments:
		options.KeepAttachments = value
	case scrubOptionKeepCoreProperties:
		options.KeepCoreProperties = value
	case scrubOptionKeepExtendedProperties:
		options.KeepExtendedProperties = value
	case scrubOptionKeepCustomProperties:
		options.KeepCustomProperties = value
	case scrubOptionKeepRevisions:
		options.KeepRevisions = value
	case scrubOptionKeepHiddenText:
		options.KeepHiddenText = value
	case scrubOptionKeepCustomXML:
		options.KeepCustomXML = value
	case scrubOptionKeepThumbnail:
		options.KeepThumbnail = value
	}
}

func scrubEffectiveOptions(parsed scrubRequestFields) map[string]any {
	effective := make(map[string]any, len(scrubBoolOptionKeys)+1)
	for _, key := range scrubBoolOptionKeys {
		effective[key] = scrubBoolOptionValue(parsed.Options, key)
	}
	if parsed.OutputDir != "" {
		effective[scrubOptionOutputDir] = parsed.OutputDir
	}
	return effective
}

func scrubBoolOptionValue(options ScrubOptions, key string) bool {
	switch key {
	case scrubOptionKeepEXIF:
		return options.KeepEXIF
	case scrubOptionKeepXMP:
		return options.KeepXMP
	case scrubOptionKeepIPTC:
		return options.KeepIPTC
	case scrubOptionKeepComments:
		return options.KeepComments
	case scrubOptionStripICC:
		return options.StripICC
	case scrubOptionDropOrientation:
		return options.DropOrientation
	case scrubOptionKeepAnnotations:
		return options.KeepAnnotations
	case scrubOptionKeepAttachments:
		return options.KeepAttachments
	case scrubOptionKeepCoreProperties:
		return options.KeepCoreProperties
	case scrubOptionKeepExtendedProperties:
		return options.KeepExtendedProperties
	case scrubOptionKeepCustomProperties:
		return options.KeepCustomProperties
	case scrubOptionKeepRevisions:
		return options.KeepRevisions
	case scrubOptionKeepHiddenText:
		return options.KeepHiddenText
	case scrubOptionKeepCustomXML:
		return options.KeepCustomXML
	case scrubOptionKeepThumbnail:
		return options.KeepThumbnail
	default:
		return false
	}
}

func plannedScrubOptions(plan models.PlanJobResponse, fallback ScrubOptions) ScrubOptions {
	if len(plan.EffectiveOptions) == 0 {
		return fallback
	}
	var options ScrubOptions
	for _, key := range scrubBoolOptionKeys {
		if value, ok := planBoolOption(plan.EffectiveOptions, key); ok {
			applyScrubBoolOption(&options, key, value)
		}
	}
	return options
}

func planBoolOption(options map[string]any, key string) (bool, bool) {
	if options == nil {
		return false, false
	}
	switch value := options[key].(type) {
	case bool:
		return value, true
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true":
			return true, true
		case "false":
			return false, true
		}
	}
	return false, false
}

func validateScrubOutputDir(dir string) *MetadataError {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return metadataError(ErrorCodeOutputDirInvalid, fmt.Sprintf("%s is not a usable output folder", filepath.Base(dir)), err)
	}
	probe, probeErr := os.CreateTemp(dir, ".fileforge-metadata-probe-*")
	if probeErr != nil {
		return metadataError(ErrorCodeOutputDirInvalid, fmt.Sprintf("%s is not writable", filepath.Base(dir)), probeErr)
	}
	probePath := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probePath)
	return nil
}

func scrubRequestError(code, message string) *models.JobError {
	return models.NewCanonicalJobError(code, message, nil)
}

func scrubJobError(err *MetadataError) *models.JobError {
	if err == nil {
		return nil
	}
	return models.NewCanonicalJobError(err.Code, err.Message, err.Details)
}

func scrubPlanFailure(plan models.PlanJobResponse, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr
	return plan, jobErr
}

func scrubFailureItem(inputPath, outputPath string, jobErr *models.JobError) models.JobResultItem {
	return models.JobResultItem{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Success:    false,
		Message:    jobErr.Message,
		Error:      jobErr,
	}
}

func scrubSuccessMessage(summary ScrubSummary, inputPath string) string {
	if summary.RemovedCount > 0 {
		return fmt.Sprintf("Removed %d metadata finding(s) from %s", summary.RemovedCount, filepath.Base(inputPath))
	}
	return fmt.Sprintf("Metadata scrub finished for %s", filepath.Base(inputPath))
}

func scrubDetails(summary ScrubSummary, outputPath string) map[string]any {
	details := map[string]any{
		"format":       summary.Format,
		"outputPath":   outputPath,
		"before":       summary.Before,
		"after":        summary.After,
		"removed":      summary.Removed,
		"removedCount": summary.RemovedCount,
		"clean":        summary.Clean,
		"inputBytes":   summary.InputBytes,
		"outputBytes":  summary.OutputBytes,
		"sizeBytes":    int64(summary.OutputBytes),
	}
	if len(summary.Warnings) > 0 {
		details["warnings"] = summary.Warnings
	}
	return details
}

func firstInputPath(inputs []string) string {
	if len(inputs) == 0 {
		return ""
	}
	return strings.TrimSpace(inputs[0])
}

func scrubPlannedOutputPath(plan models.PlanJobResponse) string {
	if len(plan.Outputs) == 0 {
		return ""
	}
	return plan.Outputs[0].OutputPath
}

const metadataBatchWorkers = 4

func metadataBatchWorkerCount() int {
	workers := utils.ParallelWorkerCount()
	if workers > metadataBatchWorkers {
		workers = metadataBatchWorkers
	}
	if workers < 1 {
		workers = 1
	}
	return workers
}

type metadataBatchProgress struct {
	total      int
	onProgress func(models.JobProgress)
	completed  int
	mu         sync.Mutex
}

func newMetadataBatchProgress(total int, onProgress func(models.JobProgress)) *metadataBatchProgress {
	if onProgress == nil {
		return nil
	}
	return &metadataBatchProgress{total: total, onProgress: onProgress}
}

func (p *metadataBatchProgress) itemCompleted() {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.completed++
	p.onProgress(models.JobProgress{
		Current: p.completed,
		Total:   p.total,
		Stage:   "running",
		Message: fmt.Sprintf("processed %d/%d", p.completed, p.total),
	})
}

func completedMetadataBatchItems(items []models.JobResultItem, completed []bool) []models.JobResultItem {
	collected := make([]models.JobResultItem, 0, len(items))
	for index, item := range items {
		if completed[index] {
			collected = append(collected, item)
		}
	}
	return collected
}
