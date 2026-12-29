package files

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func shredPlanRequest(t *testing.T, paths []string, options map[string]any) models.JobRequest {
	t.Helper()

	mode := "single"
	if len(paths) != 1 {
		mode = "batch"
	}

	return models.JobRequest{
		ToolID:     ToolIDFilesShred,
		Mode:       mode,
		InputPaths: paths,
		Options:    options,
	}
}

func TestShredManifestAndIdentity(t *testing.T) {
	tool := NewShredTool()
	if tool.ID() != ToolIDFilesShred || tool.Capability() != ToolIDFilesShred {
		t.Fatalf("identity = %q/%q", tool.ID(), tool.Capability())
	}
	manifest := tool.Manifest()
	if manifest.Domain != "files" || !manifest.SupportsSingle || !manifest.SupportsBatch {
		t.Fatalf("manifest = %+v", manifest)
	}
	if len(manifest.InputExtensions) != 1 || manifest.InputExtensions[0] != "*" {
		t.Fatalf("input extensions = %v, want *", manifest.InputExtensions)
	}
	if len(manifest.OutputExtensions) != 0 {
		t.Fatalf("output extensions = %v, want none", manifest.OutputExtensions)
	}
	if !tool.RuntimeState(context.Background()).Healthy {
		t.Fatal("shred tool must be healthy")
	}
}

func TestShredPlanShowsEveryFileAndCaveatWithoutWriting(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "alpha.txt")
	second := filepath.Join(dir, "beta.txt")
	writeFixtureFile(t, first, "alpha bytes")
	writeFixtureFile(t, second, "beta")

	plan, planErr := NewShredTool().Plan(context.Background(), shredPlanRequest(t, []string{first, second}, map[string]any{"passes": 2}))
	if planErr != nil {
		t.Fatalf("plan failed: %v", planErr)
	}
	if !plan.Success || len(plan.Outputs) != 2 {
		t.Fatalf("plan = %+v", plan)
	}
	for _, output := range plan.Outputs {
		if output.OutputPath != "" {
			t.Fatalf("shred must plan no artifact, got %q", output.OutputPath)
		}
	}
	hash, _ := plan.EffectiveOptions[shredOptionConfirmPlan].(string)
	if hash == "" {
		t.Fatal("plan must expose a confirmation hash")
	}
	if plan.EffectiveOptions[shredOptionPasses] != 2 {
		t.Fatalf("effective passes = %v", plan.EffectiveOptions[shredOptionPasses])
	}
	if _, leaked := plan.EffectiveOptions[shredOptionConfirm]; leaked {
		t.Fatal("effective options must not carry the confirm flag")
	}
	warnings := strings.Join(plan.Warnings, "\n")
	if !strings.Contains(warnings, "cannot be undone") || !strings.Contains(warnings, "SSDs") {
		t.Fatalf("plan warnings must state the irreversible caveat: %v", plan.Warnings)
	}
	for _, path := range []string{first, second} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("planning must not touch %s: %v", path, err)
		}
	}
}

func TestShredRefusesSymlinksDirectoriesAndMissingFiles(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	writeFixtureFile(t, target, "target stays")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	cases := []struct {
		name string
		path string
		code string
	}{
		{name: "symlink", path: link, code: ErrorCodeShredSymlinkRefused},
		{name: "directory", path: dir, code: ErrorCodeShredDirectoryRefused},
		{name: "missing", path: filepath.Join(dir, "missing.txt"), code: ErrorCodeShredInputNotFound},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			plan, planErr := NewShredTool().Plan(context.Background(), shredPlanRequest(t, []string{tt.path}, map[string]any{"passes": 1}))
			if planErr == nil || planErr.DetailCode != tt.code {
				t.Fatalf("plan error = %+v, want %s", planErr, tt.code)
			}
			if plan.Success || plan.Error == nil {
				t.Fatalf("plan = %+v, want failed", plan)
			}
			rows, _ := plan.EffectiveOptions[shredOptionShreds].([]map[string]any)
			if len(rows) != 1 || rows[0]["problemCode"] != tt.code {
				t.Fatalf("preview rows = %#v, want problem code %s", rows, tt.code)
			}
		})
	}

	content, err := os.ReadFile(target)
	if err != nil || string(content) != "target stays" {
		t.Fatalf("symlink target must be untouched: %q err=%v", content, err)
	}
}

func TestShredRejectsInvalidRequestsAndOptions(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	writeFixtureFile(t, file, "content")

	cases := []struct {
		name    string
		request models.JobRequest
		code    string
	}{
		{
			name:    "no inputs",
			request: models.JobRequest{ToolID: ToolIDFilesShred, Mode: "single"},
			code:    ErrorCodeShredInputRequired,
		},
		{
			name:    "single with two inputs",
			request: models.JobRequest{ToolID: ToolIDFilesShred, Mode: "single", InputPaths: []string{file, file}},
			code:    ErrorCodeShredInputRequired,
		},
		{
			name:    "output dir refused",
			request: models.JobRequest{ToolID: ToolIDFilesShred, Mode: "single", InputPaths: []string{file}, OutputDir: dir},
			code:    ErrorCodeShredOptionInvalid,
		},
		{
			name:    "passes zero",
			request: shredPlanRequest(t, []string{file}, map[string]any{"passes": 0}),
			code:    ErrorCodeShredPassesInvalid,
		},
		{
			name:    "passes four",
			request: shredPlanRequest(t, []string{file}, map[string]any{"passes": 4}),
			code:    ErrorCodeShredPassesInvalid,
		},
		{
			name:    "passes fraction",
			request: shredPlanRequest(t, []string{file}, map[string]any{"passes": 1.5}),
			code:    ErrorCodeShredPassesInvalid,
		},
		{
			name:    "passes string",
			request: shredPlanRequest(t, []string{file}, map[string]any{"passes": "2"}),
			code:    ErrorCodeShredPassesInvalid,
		},
		{
			name:    "confirm string",
			request: shredPlanRequest(t, []string{file}, map[string]any{"confirm": "true"}),
			code:    ErrorCodeShredOptionInvalid,
		},
		{
			name:    "duplicate input",
			request: shredPlanRequest(t, []string{file, file}, nil),
			code:    ErrorCodeShredDuplicateInput,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, planErr := NewShredTool().Plan(context.Background(), tt.request); planErr == nil || planErr.DetailCode != tt.code {
				t.Fatalf("plan error = %+v, want %s", planErr, tt.code)
			}
		})
	}
}

func TestShredExecuteRequiresStrictConfirmationAndHonorsPlan(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "secret.txt")
	writeFixtureFile(t, file, "delete me")
	request := shredPlanRequest(t, []string{file}, map[string]any{"passes": 2})
	plan, planErr := NewShredTool().Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	hash, _ := plan.EffectiveOptions[shredOptionConfirmPlan].(string)

	// Missing confirmation: refused before any byte changes.
	if items, execErr := NewShredTool().ExecutePlan(context.Background(), request, plan, nil); execErr == nil || execErr.DetailCode != ErrorCodeShredConfirmRequired || len(items) != 0 {
		t.Fatalf("missing confirm = items %v err %+v", items, execErr)
	}
	// String "true" is not a strict boolean.
	stringConfirm := shredPlanRequest(t, []string{file}, map[string]any{"passes": 1, "confirm": "true"})
	if _, execErr := NewShredTool().ExecutePlan(context.Background(), stringConfirm, plan, nil); execErr == nil || execErr.DetailCode != ErrorCodeShredOptionInvalid {
		t.Fatalf("string confirm error = %+v", execErr)
	}
	// Stale confirmation hash is refused.
	stale := shredPlanRequest(t, []string{file}, map[string]any{"passes": 1, "confirm": true, "confirmPlan": "not-the-plan"})
	if _, execErr := NewShredTool().ExecutePlan(context.Background(), stale, plan, nil); execErr == nil || execErr.DetailCode != ErrorCodeShredPlanStale {
		t.Fatalf("stale confirm error = %+v", execErr)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("refused runs must leave the file intact: %v", err)
	}

	confirmed := shredPlanRequest(t, []string{file}, map[string]any{"passes": 2, "confirm": true, "confirmPlan": hash})
	items, execErr := NewShredTool().ExecutePlan(context.Background(), confirmed, plan, nil)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if got := items[0].Details["bytesOverwritten"]; got != int64(len("delete me")*2) {
		t.Fatalf("bytesOverwritten = %v, want %d", got, len("delete me")*2)
	}
	if items[0].Details["passes"] != 2 || items[0].Details["path"] != file || items[0].Details["removed"] != true {
		t.Fatalf("details = %#v", items[0].Details)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("file must be removed, got %v", err)
	}
}

func TestShredPlanRejectsStaleConfirmationHash(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "alpha.txt")
	writeFixtureFile(t, file, "alpha")

	_, planErr := NewShredTool().Plan(context.Background(), shredPlanRequest(t, []string{file}, map[string]any{"confirmPlan": "stale"}))
	if planErr == nil || planErr.DetailCode != ErrorCodeShredPlanStale {
		t.Fatalf("plan error = %+v, want %s", planErr, ErrorCodeShredPlanStale)
	}
}

func TestShredExecuteReportsSourceChangesSincePreview(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "changed.txt")
	writeFixtureFile(t, file, "before")
	request := shredPlanRequest(t, []string{file}, map[string]any{"passes": 1})
	plan, planErr := NewShredTool().Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	writeFixtureFile(t, file, "changed content")

	confirmed := shredPlanRequest(t, []string{file}, map[string]any{"passes": 1, "confirm": true})
	items, execErr := NewShredTool().ExecutePlan(context.Background(), confirmed, plan, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeShredSourceChanged {
		t.Fatalf("exec error = %+v, want %s", execErr, ErrorCodeShredSourceChanged)
	}
	if len(items) != 1 || items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	content, err := os.ReadFile(file)
	if err != nil || string(content) != "changed content" {
		t.Fatalf("changed file must not be shredded: %q err=%v", content, err)
	}
}

func TestShredBatchPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.txt")
	second := filepath.Join(dir, "second.txt")
	writeFixtureFile(t, first, "first")
	writeFixtureFile(t, second, "second")
	request := shredPlanRequest(t, []string{first, second}, map[string]any{"passes": 1})
	plan, planErr := NewShredTool().Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if err := os.Remove(second); err != nil {
		t.Fatalf("remove second: %v", err)
	}

	confirmed := shredPlanRequest(t, []string{first, second}, map[string]any{"passes": 1, "confirm": true})
	items, execErr := NewShredTool().ExecutePlan(context.Background(), confirmed, plan, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeShredInputNotFound {
		t.Fatalf("batch error = %+v, want %s", execErr, ErrorCodeShredInputNotFound)
	}
	if len(items) != 2 || !items[0].Success || items[1].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[1].Error == nil || items[1].Error.DetailCode != ErrorCodeShredInputNotFound {
		t.Fatalf("second item error = %+v", items[1].Error)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("first file must be gone, got %v", err)
	}
}

func TestShredHonorsCancellationAndLeavesTheFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "cancel.txt")
	writeFixtureFile(t, file, "keep on cancel")
	request := shredPlanRequest(t, []string{file}, map[string]any{"passes": 1})
	plan, planErr := NewShredTool().Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	confirmed := shredPlanRequest(t, []string{file}, map[string]any{"passes": 1, "confirm": true})
	items, execErr := NewShredTool().ExecutePlan(ctx, confirmed, plan, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeShredCancelled {
		t.Fatalf("cancel error = %+v, want %s", execErr, ErrorCodeShredCancelled)
	}
	if len(items) != 0 {
		t.Fatalf("items = %+v, want none before start", items)
	}
	content, err := os.ReadFile(file)
	if err != nil || string(content) != "keep on cancel" {
		t.Fatalf("cancelled run must leave the file: %q err=%v", content, err)
	}
}
