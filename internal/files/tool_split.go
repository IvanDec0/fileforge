package files

import (
	"context"

	"fileforge-desktop/internal/models"
)

const (
	// ToolIDFilesSplit splits files into numbered parts with a manifest.
	ToolIDFilesSplit = "tool.files.split"
)

// SplitTool splits regular files into numbered part files plus a deterministic
// JSON manifest. Any file type can be split; folders and symbolic links are
// refused.
type SplitTool struct{}

func NewSplitTool() *SplitTool {
	return &SplitTool{}
}

func (t *SplitTool) ID() string {
	return ToolIDFilesSplit
}

func (t *SplitTool) Capability() string {
	return ToolIDFilesSplit
}

func (t *SplitTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Split File",
		Description:      "Split files into numbered .partNNN pieces with a SHA-256 manifest",
		Domain:           "files",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    true,
		InputExtensions:  []string{"*"},
		OutputExtensions: []string{"part001"},
		RuntimeDeps:      []string{},
		Tags:             []string{"split", "parts", "chunks", "slice", "files", "manifest"},
		ResourceClass:    "io",
	}
}

func (t *SplitTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *SplitTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

func (t *SplitTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	return splitPlan(req)
}

func (t *SplitTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	return splitExecutePlan(ctx, req, plan, onProgress)
}
