package files

import (
	"context"

	"fileforge-desktop/internal/models"
)

const (
	// ToolIDFilesJoin joins split parts back into their original file.
	ToolIDFilesJoin = "tool.files.join"
)

// JoinTool joins `.partNNN` part sets discovered from one part file. A sibling
// `.parts.json` manifest, when present, supplies the original name and the
// SHA-256 the joined output must reproduce.
type JoinTool struct{}

func NewJoinTool() *JoinTool {
	return &JoinTool{}
}

func (t *JoinTool) ID() string {
	return ToolIDFilesJoin
}

func (t *JoinTool) Capability() string {
	return ToolIDFilesJoin
}

func (t *JoinTool) Manifest() models.ToolManifest {
	return models.ToolManifest{
		ToolID:           t.ID(),
		Name:             "Join Parts",
		Description:      "Join .partNNN pieces back into one file and verify the manifest SHA-256",
		Domain:           "files",
		Capability:       t.Capability(),
		Version:          "1.0",
		SupportsSingle:   true,
		SupportsBatch:    false,
		InputExtensions:  []string{"part001"},
		OutputExtensions: []string{"*"},
		RuntimeDeps:      []string{},
		Tags:             []string{"join", "parts", "merge", "assemble", "files", "manifest"},
		ResourceClass:    "io",
	}
}

func (t *JoinTool) RuntimeState(_ context.Context) models.ToolRuntimeState {
	return models.ToolRuntimeState{Status: "enabled", Healthy: true}
}

func (t *JoinTool) Validate(ctx context.Context, req models.JobRequest) *models.JobError {
	_, planErr := t.Plan(ctx, req)

	return planErr
}

func (t *JoinTool) Plan(_ context.Context, req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	return joinPlan(req)
}

func (t *JoinTool) ExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	return joinExecutePlan(ctx, req, plan, onProgress)
}
