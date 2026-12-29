package files

import (
	"context"
	"errors"
	"fmt"
	"os"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

// ShredTool overwrites regular files in place, truncates them, renames them to
// a random name and removes them. It never follows symlinks or touches
// directories, and it requires an explicit confirmation before any run.
type ShredTool struct{}

func NewShredTool() *ShredTool {
	return &ShredTool{}
}

func (t *ShredTool) ID() string {
	return ToolIDFilesShred
}

func (t *ShredTool) Capability() string {
	return ToolIDFilesShred
}

func (t *ShredTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:      t.ID(),
		Name:        "Secure Shred",
		Description: "Overwrite, truncate and remove regular files in place with a blocking confirmation; refuses symlinks and folders",
		Domain:      "files",
		Capability:  t.Capability(),
		Version:     "1.0",
		// Any regular file can be shredded, so no extension filter is declared.
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"*"},
		OutputExtensions: []string{},
		RuntimeDeps:      []string{},
		Tags:             []string{"shred", "delete", "wipe", "overwrite", "files", "privacy"},
		ResourceClass:    "io",
	}
}

func (t *ShredTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *ShredTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)
	return planErr
}

func (t *ShredTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	response := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}
	inputPaths, options, parseErr := parseShredRequest(req)
	if parseErr != nil {
		return shredPlanFailure(response, nil, parseErr)
	}

	plan, firstProblem := buildShredPlan(inputPaths, options)
	if firstProblem == nil && options.confirmPlan != "" && options.confirmPlan != plan.Hash {
		firstProblem = shredError(
			ErrorCodeShredPlanStale,
			"The files or settings changed since the preview; review and confirm again.",
			map[string]any{"expected": plan.Hash, "provided": options.confirmPlan},
		)
	}
	effective := shredEffectiveOptions(plan)
	if firstProblem != nil {
		return shredPlanFailure(response, effective, shredJobError(firstProblem))
	}

	outputs := make([]models.PlannedOutput, 0, len(plan.Entries))
	for _, entry := range plan.Entries {
		outputs = append(outputs, models.PlannedOutput{
			InputPath:  entry.Path,
			OutputKind: shredOutputKindFile,
		})
	}

	response.Success = true
	response.Message = shredPlanMessage(len(outputs))
	response.Outputs = outputs
	response.Warnings = []string{shredWarning}
	response.EffectiveOptions = effective

	return response, nil
}

func (t *ShredTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	confirm, confirmErr := shredBoolOption(req.Options, shredOptionConfirm)
	if confirmErr != nil {
		return nil, confirmErr
	}
	if !confirm {
		return nil, models.NewCanonicalJobError(
			ErrorCodeShredConfirmRequired,
			"Shredding is irreversible; set options.confirm to true after reviewing the preview.",
			nil,
		)
	}

	provided := optionString(req.Options, shredOptionConfirmPlan)
	expected := stringField(plan.EffectiveOptions, shredOptionConfirmPlan)
	if provided != "" && expected != "" && provided != expected {
		return nil, models.NewCanonicalJobError(
			ErrorCodeShredPlanStale,
			"The files or settings changed since the preview; review and confirm again.",
			map[string]any{"expected": expected, "provided": provided},
		)
	}

	if len(plan.Outputs) == 0 {
		return nil, models.NewCanonicalJobError(
			ErrorCodeShredInputRequired,
			"Nothing to shred: the plan has no files.",
			nil,
		)
	}

	passes, passesErr := shredPassesFromEffective(plan.EffectiveOptions)
	if passesErr != nil {
		return nil, shredJobError(passesErr)
	}
	entries := shredEntriesFromEffective(plan.EffectiveOptions)

	items := make([]models.JobResultItem, 0, len(plan.Outputs))
	completed := 0
	total := len(plan.Outputs)

	finish := func(item models.JobResultItem) {
		items = append(items, item)
		completed++
		if onProgress != nil {
			message := fmt.Sprintf("Shredding %s", item.InputPath)
			if details, ok := item.Details["name"].(string); ok && details != "" {
				message = fmt.Sprintf("Shredding %s", details)
			}
			onProgress(models.JobProgress{
				Current: completed,
				Total:   total,
				Stage:   "shredding",
				Message: message,
			})
		}
	}

	for _, planned := range plan.Outputs {
		if ctx != nil && ctx.Err() != nil {
			return items, models.NewCanonicalJobError(ErrorCodeShredCancelled, ctx.Err().Error(), nil)
		}

		entry, found := entries[planned.InputPath]
		if !found {
			jobErr := models.NewCanonicalJobError(
				ErrorCodeShredPlanMismatch,
				"the plan has no shred entry for this file; plan the job again",
				map[string]any{"inputPath": planned.InputPath},
			)
			finish(shredFailureItem(planned.InputPath, nil, jobErr))
			continue
		}

		if precheckErr := shredPrecheck(entry); precheckErr != nil {
			finish(shredFailureItem(entry.Path, map[string]any{"path": entry.Path, "name": entry.Name}, shredJobError(precheckErr)))
			continue
		}

		written, shredErr := fsx.ShredRegularFile(ctx, entry.Path, passes)
		if shredErr != nil {
			jobErr := shredMapShredError(entry.Path, entry.Name, written, shredErr)
			finish(shredFailureItem(entry.Path, map[string]any{"path": entry.Path, "name": entry.Name, "passes": passes}, jobErr))
			if errors.Is(shredErr, context.Canceled) || errors.Is(shredErr, context.DeadlineExceeded) || (ctx != nil && ctx.Err() != nil) {
				return items, models.NewCanonicalJobError(ErrorCodeShredCancelled, shredErr.Error(), map[string]any{
					"inputPath":        entry.Path,
					"partial":          true,
					"bytesOverwritten": written,
				})
			}
			continue
		}

		if _, statErr := os.Lstat(entry.Path); statErr == nil {
			jobErr := models.NewCanonicalJobError(
				ErrorCodeShredVerifyFailed,
				fmt.Sprintf("%s still exists after shredding", entry.Name),
				map[string]any{"inputPath": entry.Path},
			)
			finish(shredFailureItem(entry.Path, map[string]any{"path": entry.Path, "name": entry.Name, "passes": passes}, jobErr))
			continue
		} else if !errors.Is(statErr, os.ErrNotExist) {
			jobErr := shredJobError(shredError(
				ErrorCodeShredVerifyFailed,
				fmt.Sprintf("%s could not be verified after shredding", entry.Name),
				map[string]any{"inputPath": entry.Path, "reason": statErr.Error()},
			))
			finish(shredFailureItem(entry.Path, map[string]any{"path": entry.Path, "name": entry.Name, "passes": passes}, jobErr))
			continue
		}

		finish(shredSuccessItem(entry, written, passes))
	}

	if firstErr := firstShredItemError(items); firstErr != nil {
		return items, firstErr
	}

	return items, nil
}

func shredPlanMessage(count int) string {
	if count == 1 {
		return "Ready to shred 1 file."
	}

	return fmt.Sprintf("Ready to shred %d files.", count)
}

func shredPlanFailure(plan models.PlanJobResponse, effective map[string]any, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr
	if effective != nil {
		plan.EffectiveOptions = effective
	}

	return plan, jobErr
}
