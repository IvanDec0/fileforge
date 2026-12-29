package automation

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/models"
)

func organizeStep(target string) models.AutomationStep {
	return models.AutomationStep{
		Type:            models.AutomationStepTypeOrganize,
		TargetDir:       target,
		CollisionPolicy: models.AutomationCollisionSkip,
	}
}

func savePreviewedRule(t *testing.T, service *Service, rule models.AutomationRule) models.AutomationRule {
	t.Helper()

	rule.Enabled = false
	saved := saveTestRule(t, service, rule)
	preview := service.PreviewRule(saved)
	if !preview.Success {
		t.Fatalf("preview failed: %s (%+v)", preview.Message, preview.Error)
	}
	if !preview.PreviewStored {
		t.Fatalf("preview of the saved rule did not store its hash: %+v", preview)
	}
	enabled := service.SetRuleEnabled(saved.ID, true)
	if !enabled.Success || enabled.Rule == nil || !enabled.Rule.Enabled {
		t.Fatalf("enabling the previewed rule failed: %s (%+v)", enabled.Message, enabled.Error)
	}

	return *enabled.Rule
}

func TestSaveRuleRejectsInvalidStepShapes(t *testing.T) {
	service, _ := newTestService(t, newFakeRecipeRunner(), nil)
	watch := t.TempDir()
	target := t.TempDir()

	base := func() models.AutomationRule {
		return models.AutomationRule{
			Name:       "Steps",
			WatchDir:   watch,
			Steps:      recipeSteps(testRecipeID),
			Extensions: []string{"txt"},
		}
	}

	tooMany := make([]models.AutomationStep, models.MaxAutomationSteps+1)
	for index := range tooMany {
		tooMany[index] = models.AutomationStep{Type: models.AutomationStepTypeRecipe, RecipeID: testRecipeID}
	}

	tests := []struct {
		name     string
		mutate   func(*models.AutomationRule)
		wantCode string
		wantOK   bool
	}{
		{
			name:     "zero steps",
			mutate:   func(rule *models.AutomationRule) { rule.Steps = nil },
			wantCode: "AUTOMATION_RULE_STEPS_REQUIRED",
		},
		{
			name:     "more than ten steps",
			mutate:   func(rule *models.AutomationRule) { rule.Steps = tooMany },
			wantCode: "AUTOMATION_RULE_STEP_LIMIT",
		},
		{
			name: "unknown step type",
			mutate: func(rule *models.AutomationRule) {
				rule.Steps = []models.AutomationStep{{Type: "compress"}}
			},
			wantCode: "AUTOMATION_RULE_STEP_TYPE_INVALID",
		},
		{
			name: "recipe step missing recipe",
			mutate: func(rule *models.AutomationRule) {
				rule.Steps = []models.AutomationStep{{Type: models.AutomationStepTypeRecipe}}
			},
			wantCode: "AUTOMATION_RECIPE_NOT_FOUND",
		},
		{
			name: "recipe step unknown recipe",
			mutate: func(rule *models.AutomationRule) {
				rule.Steps = []models.AutomationStep{{Type: models.AutomationStepTypeRecipe, RecipeID: "recipe.unknown"}}
			},
			wantCode: "AUTOMATION_RECIPE_NOT_FOUND",
		},
		{
			name: "recipe step with organize fields",
			mutate: func(rule *models.AutomationRule) {
				rule.Steps = []models.AutomationStep{{
					Type:      models.AutomationStepTypeRecipe,
					RecipeID:  testRecipeID,
					TargetDir: target,
				}}
			},
			wantCode: "AUTOMATION_RULE_STEP_INVALID",
		},
		{
			name: "organize step with recipe fields",
			mutate: func(rule *models.AutomationRule) {
				rule.Steps = []models.AutomationStep{{
					Type:      models.AutomationStepTypeOrganize,
					TargetDir: target,
					RecipeID:  testRecipeID,
				}}
			},
			wantCode: "AUTOMATION_RULE_STEP_INVALID",
		},
		{
			name: "organize step with options",
			mutate: func(rule *models.AutomationRule) {
				rule.Steps = []models.AutomationStep{{
					Type:      models.AutomationStepTypeOrganize,
					TargetDir: target,
					Options:   map[string]any{"x": true},
				}}
			},
			wantCode: "AUTOMATION_RULE_STEP_INVALID",
		},
		{
			name: "organize step missing target",
			mutate: func(rule *models.AutomationRule) {
				rule.Steps = recipeSteps(testRecipeID)
				rule.Steps = append(rule.Steps, models.AutomationStep{Type: models.AutomationStepTypeOrganize})
			},
			wantCode: "AUTOMATION_RULE_TARGET_FOLDER_REQUIRED",
		},
		{
			name: "organize step invalid collision policy",
			mutate: func(rule *models.AutomationRule) {
				step := organizeStep(target)
				step.CollisionPolicy = "overwrite"
				rule.Steps = []models.AutomationStep{step}
			},
			wantCode: "AUTOMATION_RULE_COLLISION_INVALID",
		},
		{
			name: "organize step invalid template",
			mutate: func(rule *models.AutomationRule) {
				step := organizeStep(target)
				step.NameTemplate = "{bogus}{ext}"
				rule.Steps = []models.AutomationStep{step}
			},
			wantCode: "AUTOMATION_RULE_TEMPLATE_INVALID",
		},
		{
			name: "recipe then organize inside watch is allowed",
			mutate: func(rule *models.AutomationRule) {
				scanned := filepath.Join(watch, "scanned")
				if err := os.MkdirAll(scanned, 0o755); err != nil {
					t.Fatalf("create scanned folder: %v", err)
				}
				rule.Steps = append(recipeSteps(testRecipeID), organizeStep(scanned))
			},
			wantOK: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rule := base()
			test.mutate(&rule)
			response := service.SaveRule(rule)
			if response.Success != test.wantOK {
				t.Fatalf("Success = %t, want %t (message: %s, error: %+v)", response.Success, test.wantOK, response.Message, response.Error)
			}
			if test.wantOK {
				return
			}
			if response.Error == nil || response.Error.DetailCode != test.wantCode {
				t.Fatalf("error code = %+v, want %s", response.Error, test.wantCode)
			}
		})
	}
}

func TestPreviewHashCoversWholeRule(t *testing.T) {
	watch := t.TempDir()
	target := t.TempDir()
	base := models.AutomationRule{
		Name:     "Chain",
		WatchDir: watch,
		Steps: []models.AutomationStep{
			{Type: models.AutomationStepTypeRecipe, RecipeID: testRecipeID, Options: map[string]any{"quality": float64(80)}},
			{Type: models.AutomationStepTypeOrganize, TargetDir: target, FolderTemplate: "{year}", NameTemplate: "{name}{ext}", CollisionPolicy: models.AutomationCollisionSkip},
		},
		Extensions:           []string{"txt"},
		Recursive:            true,
		Patterns:             []string{"note-*"},
		OutputDir:            t.TempDir(),
		DocumentTextContains: []string{"invoice"},
		MaxSizeBytes:         1024,
	}
	baseHash := previewConfigHash(base)
	if baseHash == "" {
		t.Fatal("preview hash must not be empty")
	}

	mutations := map[string]func(*models.AutomationRule){
		"step template": func(rule *models.AutomationRule) { rule.Steps[1].NameTemplate = "{name}-x{ext}" },
		"step order": func(rule *models.AutomationRule) {
			rule.Steps[0], rule.Steps[1] = rule.Steps[1], rule.Steps[0]
		},
		"step options": func(rule *models.AutomationRule) {
			rule.Steps[0].Options = map[string]any{"quality": float64(90)}
		},
		"condition": func(rule *models.AutomationRule) { rule.DocumentTextContains = []string{"receipt"} },
		"size bound": func(rule *models.AutomationRule) {
			rule.MaxSizeBytes = 2048
		},
		"output dir": func(rule *models.AutomationRule) { rule.OutputDir = t.TempDir() },
		"delete source": func(rule *models.AutomationRule) {
			rule.DeleteSource = true
		},
		"patterns": func(rule *models.AutomationRule) { rule.Patterns = []string{"other-*"} },
		"recursive": func(rule *models.AutomationRule) {
			rule.Recursive = false
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			copied := cloneRule(base)
			mutate(&copied)
			if got := previewConfigHash(copied); got == baseHash {
				t.Fatalf("changing %s must change the preview hash", name)
			}
		})
	}

	// Renaming a rule is not a preview-relevant change.
	renamed := cloneRule(base)
	renamed.Name = "Renamed"
	renamed.Enabled = !renamed.Enabled
	if got := previewConfigHash(renamed); got != baseHash {
		t.Fatal("name and enabled flag must not change the preview hash")
	}
}

func TestPreviewHashClearedWhenRelevantStepFieldChanges(t *testing.T) {
	service, store := newTestService(t, newFakeRecipeRunner(), nil)
	watch := t.TempDir()
	target := t.TempDir()
	writeTestFile(t, filepath.Join(watch, "note.txt"), "note")

	rule := models.AutomationRule{
		Name:       "Chain",
		WatchDir:   watch,
		Steps:      append(recipeSteps(testRecipeID), organizeStep(target)),
		Extensions: []string{"txt"},
		Enabled:    false,
	}
	saved := saveTestRule(t, service, rule)
	preview := service.PreviewRule(saved)
	if !preview.Success || !preview.PreviewStored {
		t.Fatalf("preview failed: %+v", preview)
	}
	enabled := service.SetRuleEnabled(saved.ID, true)
	if !enabled.Success {
		t.Fatalf("enable failed: %s", enabled.Message)
	}

	// Renaming keeps the stored preview and enabled state.
	stored, _ := store.Get(saved.ID)
	stored.Name = "Chain renamed"
	renamed := service.SaveRule(stored)
	if !renamed.Success || renamed.Rule == nil {
		t.Fatalf("rename failed: %s", renamed.Message)
	}
	if renamed.Rule.PreviewHash == "" || !renamed.Rule.Enabled {
		t.Fatalf("renaming must keep the preview and enabled state: %+v", renamed.Rule)
	}

	// Editing the organize step template invalidates the preview and disables
	// the rule on save.
	stored, _ = store.Get(saved.ID)
	stored.Steps[1].NameTemplate = "{name}-sorted{ext}"
	edited := service.SaveRule(stored)
	if !edited.Success || edited.Rule == nil {
		t.Fatalf("edit failed: %s", edited.Message)
	}
	if edited.Rule.PreviewHash != "" || edited.Rule.Enabled {
		t.Fatalf("step edit must clear the preview and disable the rule: %+v", edited.Rule)
	}
	if response := service.SetRuleEnabled(saved.ID, true); response.Success ||
		response.Error == nil || response.Error.DetailCode != "AUTOMATION_RULE_PREVIEW_REQUIRED" {
		t.Fatalf("enable after step edit must require preview, got %+v", response)
	}
}

func TestOrganizeContentTokensRendering(t *testing.T) {
	meta := organizeFileMeta{
		name:      "report",
		ext:       ".pdf",
		year:      "2024",
		month:     "03",
		date:      "2024-03-09",
		title:     "Metadata Title",
		docTitle:  "Invoice 42",
		docDate:   "2026-03-09",
		firstLine: "Invoice 42",
	}
	cases := []struct {
		template string
		want     string
	}{
		{template: "{docTitle}", want: "Invoice 42"},
		{template: "{docDate}", want: "2026-03-09"},
		{template: "{firstLine}", want: "Invoice 42"},
		{template: "{docTitle}-{docDate}{ext}", want: "Invoice 42-2026-03-09.pdf"},
		{template: "{docDate}/{firstLine}", want: "2026-03-09/Invoice 42"},
	}
	for _, test := range cases {
		t.Run(test.template, func(t *testing.T) {
			parts, err := parseOrganizeTemplate(test.template)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			rendered, err := renderOrganizeTemplate(parts, meta)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if rendered != test.want {
				t.Fatalf("rendered = %q, want %q", rendered, test.want)
			}
		})
	}

	// Empty extracted values fall back to the file metadata.
	fallback := organizeMetaFor("watch/report.pdf", time.Date(2024, 3, 9, 0, 0, 0, 0, time.UTC), "Metadata Title")
	parts, err := parseOrganizeTemplate("{docTitle}|{docDate}|{firstLine}")
	if err != nil {
		t.Fatalf("parse fallback: %v", err)
	}
	rendered, err := renderOrganizeTemplate(parts, fallback)
	if err != nil {
		t.Fatalf("render fallback: %v", err)
	}
	if rendered != "Metadata Title|2024-03-09|report" {
		t.Fatalf("fallback rendered = %q", rendered)
	}
}

func TestParseContentTokens(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		wantTitle string
		wantDate  string
		wantFirst string
	}{
		{
			name:      "first line and ISO date",
			text:      "Invoice 2026-03-09\nTotal 42",
			wantTitle: "Invoice 2026-03-09",
			wantDate:  "2026-03-09",
			wantFirst: "Invoice 2026-03-09",
		},
		{
			name:      "day first date",
			text:      "Receipt\nDue 13/09/2026",
			wantTitle: "Receipt",
			wantDate:  "2026-09-13",
			wantFirst: "Receipt",
		},
		{
			name:      "month first date when second exceeds twelve",
			text:      "Receipt\nDue 09/25/2026",
			wantTitle: "Receipt",
			wantDate:  "2026-09-25",
			wantFirst: "Receipt",
		},
		{
			name:      "page breaks separate lines",
			text:      "\fSecond page\n2026-01-02",
			wantTitle: "Second page",
			wantDate:  "2026-01-02",
			wantFirst: "Second page",
		},
		{
			name:      "invalid date is ignored",
			text:      "Invoice 2026-13-40",
			wantTitle: "Invoice 2026-13-40",
			wantDate:  "",
			wantFirst: "Invoice 2026-13-40",
		},
		{
			name:      "empty text",
			text:      " \n\t\f",
			wantTitle: "",
			wantDate:  "",
			wantFirst: "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := parseContentTokens(test.text)
			if got.docTitle != test.wantTitle || got.docDate != test.wantDate || got.firstLine != test.wantFirst {
				t.Fatalf("parseContentTokens() = %+v, want title=%q date=%q first=%q", got, test.wantTitle, test.wantDate, test.wantFirst)
			}
		})
	}

	capped := parseContentTokens(strings.Repeat("word ", 200) + "\n2026-03-09")
	if runes := []rune(capped.firstLine); len(runes) > maxContentTokenRunes {
		t.Fatalf("firstLine length = %d, want at most %d", len(runes), maxContentTokenRunes)
	}
	if capped.docDate != "2026-03-09" {
		t.Fatalf("docDate beyond the capped first line should still be found in the scanned prefix, got %q", capped.docDate)
	}
}

func TestWatcherOrganizeContentTokensShareExtractionCache(t *testing.T) {
	runner := newFakeRecipeRunner()
	runner.recipes[0].AcceptExtensions = []string{"pdf", "txt"}
	service, store := newTestService(t, runner, nil)
	content := &fakeContentRunner{readInput: true}
	service.content = newContentEvaluator(content, contentPDFTextBinary, contentOCRBinary, contentPDFRasterBinary)
	service.content.runner = content

	watch := t.TempDir()
	targetOne := t.TempDir()
	targetTwo := t.TempDir()
	source := writeContentFile(t, watch, "invoice.pdf", "Invoice 2026-03-09\nTotal 42\n")

	rule := models.AutomationRule{
		Name:                 "Move invoices",
		Enabled:              false,
		WatchDir:             watch,
		Extensions:           []string{"pdf"},
		DocumentTextContains: []string{"invoice"},
		Steps: []models.AutomationStep{
			{
				Type:            models.AutomationStepTypeOrganize,
				TargetDir:       targetOne,
				FolderTemplate:  "{docDate}",
				NameTemplate:    "{docTitle}{ext}",
				CollisionPolicy: models.AutomationCollisionSkip,
			},
			{
				Type:            models.AutomationStepTypeOrganize,
				TargetDir:       targetTwo,
				NameTemplate:    "{firstLine}{ext}",
				CollisionPolicy: models.AutomationCollisionSkip,
			},
		},
	}
	stored := saveTestRule(t, service, rule)
	content.reset()

	watcher, err := newRuleWatcher(service, stored, context.Background())
	if err != nil {
		t.Fatalf("create watcher: %v", err)
	}
	t.Cleanup(func() { watcher.stop(time.Now().Add(time.Second)) })
	fingerprint, err := fingerprintFile(source)
	if err != nil {
		t.Fatalf("fingerprint: %v", err)
	}
	watcher.process(queuedPath{path: source, fingerprint: fingerprint, hasFingerprint: true})

	if info, err := os.Stat(filepath.Join(targetOne, "2026-03-09")); err != nil || !info.IsDir() {
		t.Fatalf("first organize folder missing: info=%v err=%v", info, err)
	}
	wantSecond := filepath.Join(targetTwo, "Invoice 2026-03-09.pdf")
	movedContent, err := os.ReadFile(wantSecond)
	if err != nil || string(movedContent) != "Invoice 2026-03-09\nTotal 42\n" {
		t.Fatalf("second organize destination = %q (%v)", movedContent, err)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("the organize chain should have moved the source, err=%v", err)
	}
	// The content condition, the first organize tokens and the second organize
	// tokens all share one extraction of the file.
	if calls := len(content.callsNamed(contentPDFTextBinary)); calls != 1 {
		t.Fatalf("pdftotext calls = %d, want 1 (cached per file within the run)", calls)
	}
	if calls := len(content.recognitionCalls()); calls != 0 {
		t.Fatalf("OCR must not run when the PDF text layer has text, got %d calls", calls)
	}
	updated, found := store.Get(stored.ID)
	if !found || updated.LastStatus != models.JobStatusSuccess {
		t.Fatalf("unexpected last run: %+v", updated)
	}
	if !reflect.DeepEqual(updated.LastOutputs, []string{wantSecond}) {
		t.Fatalf("last outputs = %+v, want %q", updated.LastOutputs, wantSecond)
	}
}

func TestPreviewSimulatesRecipeThenOrganize(t *testing.T) {
	runner := newFakeRecipeRunner()
	service, _ := newTestService(t, runner, nil)
	watch := t.TempDir()
	scanned := filepath.Join(watch, "scanned")
	if err := os.MkdirAll(scanned, 0o755); err != nil {
		t.Fatalf("create scanned folder: %v", err)
	}
	source := filepath.Join(watch, "note.txt")
	writeTestFile(t, source, "note")

	rule := models.AutomationRule{
		Name:       "Scan and sort",
		WatchDir:   watch,
		Steps:      append(recipeSteps(testRecipeID), organizeStep(scanned)),
		Extensions: []string{"txt"},
	}
	saved := saveTestRule(t, service, rule)
	preview := service.PreviewRule(saved)
	if !preview.Success {
		t.Fatalf("preview failed: %s (%+v)", preview.Message, preview.Error)
	}
	if len(preview.Steps) != 1 || preview.Steps[0].StepIndex != 2 {
		t.Fatalf("unexpected preview steps: %+v", preview.Steps)
	}
	if len(preview.Moves) != 1 {
		t.Fatalf("expected one planned move, got %+v", preview.Moves)
	}
	move := preview.Moves[0]
	if move.Source != filepath.Join(watch, "note-out.txt") || move.Destination != filepath.Join(scanned, "note-out.txt") {
		t.Fatalf("unexpected planned move: %+v", move)
	}
	if entries, err := os.ReadDir(scanned); err != nil || len(entries) != 0 {
		t.Fatalf("preview must not create files in scanned, entries=%v err=%v", entries, err)
	}
	if !preview.PreviewStored {
		t.Fatal("preview of the saved configuration must store its hash")
	}
}

func TestPreviewUsesContentTokensAndDefersWhenDependenciesAreMissing(t *testing.T) {
	t.Run("available extraction deps resolve tokens", func(t *testing.T) {
		service, _ := newTestService(t, newFakeRecipeRunner(), nil)
		content := &fakeContentRunner{pdfText: "Invoice 2026-03-09\nTotal 42"}
		service.content = newContentEvaluator(content, contentPDFTextBinary, contentOCRBinary, contentPDFRasterBinary)
		service.content.runner = content

		watch := t.TempDir()
		target := t.TempDir()
		source := writeContentFile(t, watch, "invoice.pdf", "%PDF-fake")
		step := organizeStep(target)
		step.FolderTemplate = "{docTitle}"
		step.NameTemplate = "{docDate}-{name}{ext}"
		rule := models.AutomationRule{
			Name:       "Dated invoices",
			WatchDir:   watch,
			Extensions: []string{"pdf"},
			Steps:      []models.AutomationStep{step},
		}
		saved := saveTestRule(t, service, rule)
		preview := service.PreviewRule(saved)
		if !preview.Success {
			t.Fatalf("preview failed: %s (%+v)", preview.Message, preview.Error)
		}
		if preview.ContentTokensDeferred {
			t.Fatal("content tokens must be resolved when extraction dependencies are available")
		}
		want := filepath.Join(target, "Invoice 2026-03-09", "2026-03-09-invoice.pdf")
		if len(preview.Moves) != 1 || preview.Moves[0].Source != source || preview.Moves[0].Destination != want {
			t.Fatalf("unexpected preview moves: %+v, want destination %q", preview.Moves, want)
		}
	})

	t.Run("missing extraction deps defer tokens and block enable", func(t *testing.T) {
		service, _ := newTestService(t, newFakeRecipeRunner(), nil)
		service.content = newContentEvaluator(&fakeContentRunner{})
		service.titleFor = func(string) string { return "Meta Title" }

		watch := t.TempDir()
		target := t.TempDir()
		source := writeContentFile(t, watch, "invoice.pdf", "%PDF-fake")
		info, err := os.Stat(source)
		if err != nil {
			t.Fatalf("stat source: %v", err)
		}
		step := organizeStep(target)
		step.NameTemplate = "{docTitle}-{docDate}{ext}"
		rule := models.AutomationRule{
			Name:       "Dated invoices",
			WatchDir:   watch,
			Extensions: []string{"pdf"},
			Steps:      []models.AutomationStep{step},
		}
		saved := saveTestRule(t, service, rule)
		preview := service.PreviewRule(saved)
		if !preview.Success {
			t.Fatalf("preview should succeed with a deferred-token warning, got %s (%+v)", preview.Message, preview.Error)
		}
		if !preview.ContentTokensDeferred {
			t.Fatal("preview must report deferred content tokens")
		}
		if len(preview.Warnings) == 0 {
			t.Fatal("preview must explain why content tokens were deferred")
		}
		wantFallback := filepath.Join(target, "Meta Title-"+info.ModTime().Format("2006-01-02")+".pdf")
		if len(preview.Moves) != 1 || preview.Moves[0].Destination != wantFallback {
			t.Fatalf("fallback destination = %+v, want %q", preview.Moves, wantFallback)
		}
		if !preview.PreviewStored {
			t.Fatal("preview must still store its hash")
		}

		enabled := service.SetRuleEnabled(saved.ID, true)
		if enabled.Success || enabled.Error == nil {
			t.Fatalf("expected enabling to fail without extraction dependencies, got %+v", enabled)
		}
		if enabled.Error.DetailCode != "AUTOMATION_DEPENDENCY_MISSING" {
			t.Fatalf("unexpected error code: %q", enabled.Error.DetailCode)
		}
		if !strings.Contains(enabled.Message, contentOCRBinary) && !strings.Contains(enabled.Message, contentPDFTextBinary) {
			t.Fatalf("dependency error %q must name the missing binaries", enabled.Message)
		}
	})
}

func TestWatcherRunsStepsSequentiallyAndRecordsPerStepResults(t *testing.T) {
	runner := newFakeRecipeRunner()
	events := make(chan models.AutomationRunEvent, 32)
	service, store := newTestService(t, runner, func(event models.AutomationRunEvent) {
		events <- event
	})
	runs := NewRunStore(filepath.Join(t.TempDir(), runsFileName))
	service.SetRunStore(runs)

	watch := t.TempDir()
	output := t.TempDir()
	target := t.TempDir()
	step := organizeStep(target)
	step.NameTemplate = "{name}-sorted{ext}"
	rule := savePreviewedRule(t, service, models.AutomationRule{
		Name:         "Inbox chain",
		Enabled:      true,
		WatchDir:     watch,
		OutputDir:    output,
		DeleteSource: true,
		Extensions:   []string{"txt"},
		Steps:        append(recipeSteps(testRecipeID), step),
	})

	startService(t, service)
	source := filepath.Join(watch, "note.txt")
	writeTestFile(t, source, "hello chain")

	collected := waitForEvents(t, events, 5*time.Second)
	terminal := collected[len(collected)-1]
	if terminal.Status != models.JobStatusSuccess {
		t.Fatalf("terminal status = %q, want success (events: %+v)", terminal.Status, collected)
	}
	if len(terminal.Steps) != 2 {
		t.Fatalf("terminal event steps = %+v, want 2 ordered results", terminal.Steps)
	}
	recipeStep := terminal.Steps[0]
	if recipeStep.Index != 1 || recipeStep.Type != models.AutomationStepTypeRecipe || recipeStep.Status != models.JobStatusSuccess || recipeStep.Name != testRecipeName {
		t.Fatalf("unexpected recipe step result: %+v", recipeStep)
	}
	if !reflect.DeepEqual(recipeStep.Outputs, []string{filepath.Join(output, "note-out.txt")}) {
		t.Fatalf("unexpected recipe outputs: %+v", recipeStep.Outputs)
	}
	organizeResult := terminal.Steps[1]
	moved := filepath.Join(target, "note-out-sorted.txt")
	if organizeResult.Index != 2 || organizeResult.Type != models.AutomationStepTypeOrganize || organizeResult.Status != models.JobStatusSuccess {
		t.Fatalf("unexpected organize step result: %+v", organizeResult)
	}
	if !reflect.DeepEqual(organizeResult.Outputs, []string{moved}) {
		t.Fatalf("unexpected organize outputs: %+v", organizeResult.Outputs)
	}
	if _, err := os.Stat(source); !os.IsNotExist(err) {
		t.Fatalf("deleteSource must remove the source after all steps succeed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(output, "note-out.txt")); !os.IsNotExist(err) {
		t.Fatalf("the recipe output must be moved by the organize step, err=%v", err)
	}
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("moved destination missing: %v", err)
	}

	waitFor(t, 3*time.Second, "the run record to include per-step results", func() bool {
		listed := runs.List(10)
		return len(listed) == 1 && len(listed[0].Steps) == 2
	})
	record := runs.List(1)[0]
	if !reflect.DeepEqual(record.Steps, terminal.Steps) {
		t.Fatalf("run record steps = %+v, want terminal event steps %+v", record.Steps, terminal.Steps)
	}
	stored, found := store.Get(rule.ID)
	if !found || !reflect.DeepEqual(stored.LastOutputs, []string{moved}) {
		t.Fatalf("unexpected stored last outputs: %+v", stored.LastOutputs)
	}
}

func TestWatcherStopsChainOnFailureAndKeepsOutputs(t *testing.T) {
	t.Run("recipe failure stops the organize step", func(t *testing.T) {
		runner := newFakeRecipeRunner()
		runner.terminalStatus = models.JobStatusFailed
		runner.terminalMessage = "The test recipe failed."
		service, store := newTestService(t, runner, nil)
		runs := NewRunStore(filepath.Join(t.TempDir(), runsFileName))
		service.SetRunStore(runs)

		watch := t.TempDir()
		output := t.TempDir()
		target := t.TempDir()
		rule := savePreviewedRule(t, service, models.AutomationRule{
			Name:         "Fails recipe",
			Enabled:      true,
			WatchDir:     watch,
			OutputDir:    output,
			DeleteSource: true,
			Extensions:   []string{"txt"},
			Steps:        append(recipeSteps(testRecipeID), organizeStep(target)),
		})
		startService(t, service)

		source := filepath.Join(watch, "note.txt")
		writeTestFile(t, source, "fail me")
		waitFor(t, 3*time.Second, "the failed chain run", func() bool {
			stored, found := store.Get(rule.ID)
			return found && stored.LastStatus == models.JobStatusFailed
		})
		if _, err := os.Stat(source); err != nil {
			t.Fatalf("a failed chain must keep the source: %v", err)
		}
		if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
			t.Fatalf("no later step may run after a failure, target entries=%v err=%v", entries, err)
		}
		listed := runs.List(1)
		if len(listed) != 1 || len(listed[0].Steps) != 1 {
			t.Fatalf("expected one step result for the failed recipe, got %+v", listed)
		}
		if listed[0].Steps[0].Status != models.JobStatusFailed || listed[0].Steps[0].Error == "" {
			t.Fatalf("unexpected failed step result: %+v", listed[0].Steps[0])
		}
	})

	t.Run("organize collision skip stops the chain and keeps the created output", func(t *testing.T) {
		runner := newFakeRecipeRunner()
		service, store := newTestService(t, runner, nil)
		runs := NewRunStore(filepath.Join(t.TempDir(), runsFileName))
		service.SetRunStore(runs)

		watch := t.TempDir()
		output := t.TempDir()
		target := t.TempDir()
		writeTestFile(t, filepath.Join(target, "note-out.txt"), "already here")

		rule := savePreviewedRule(t, service, models.AutomationRule{
			Name:         "Collision chain",
			Enabled:      true,
			WatchDir:     watch,
			OutputDir:    output,
			DeleteSource: true,
			Extensions:   []string{"txt"},
			Steps:        append(recipeSteps(testRecipeID), organizeStep(target)),
		})
		startService(t, service)

		source := filepath.Join(watch, "note.txt")
		writeTestFile(t, source, "keep both")
		waitFor(t, 3*time.Second, "the partial chain run", func() bool {
			stored, found := store.Get(rule.ID)
			return found && stored.LastStatus == models.JobStatusPartialSuccess
		})
		if _, err := os.Stat(source); err != nil {
			t.Fatalf("a partial chain must keep the source: %v", err)
		}
		if _, err := os.Stat(filepath.Join(output, "note-out.txt")); err != nil {
			t.Fatalf("the recipe output must stay where it was created: %v", err)
		}
		content, err := os.ReadFile(filepath.Join(target, "note-out.txt"))
		if err != nil || string(content) != "already here" {
			t.Fatalf("the existing destination must not be overwritten: %q (%v)", content, err)
		}
		listed := runs.List(1)
		if len(listed) != 1 || len(listed[0].Steps) != 2 {
			t.Fatalf("expected two step results, got %+v", listed)
		}
		if listed[0].Steps[0].Status != models.JobStatusSuccess || listed[0].Steps[1].Status != models.JobStatusPartialSuccess {
			t.Fatalf("unexpected step statuses: %+v", listed[0].Steps)
		}
		if !strings.Contains(listed[0].Steps[1].Message, "already exists") {
			t.Fatalf("skip reason missing from step result: %+v", listed[0].Steps[1])
		}
	})

	t.Run("recipe with no output stops the chain", func(t *testing.T) {
		runner := newFakeRecipeRunner()
		runner.planOutputs = func(models.RecipeRequest) []string { return nil }
		service, store := newTestService(t, runner, nil)
		runs := NewRunStore(filepath.Join(t.TempDir(), runsFileName))
		service.SetRunStore(runs)

		watch := t.TempDir()
		target := t.TempDir()
		rule := savePreviewedRule(t, service, models.AutomationRule{
			Name:       "Empty output",
			Enabled:    true,
			WatchDir:   watch,
			Extensions: []string{"txt"},
			Steps:      append(recipeSteps(testRecipeID), organizeStep(target)),
		})
		startService(t, service)

		source := filepath.Join(watch, "note.txt")
		writeTestFile(t, source, "no output")
		waitFor(t, 3*time.Second, "the failed empty-output run", func() bool {
			stored, found := store.Get(rule.ID)
			return found && stored.LastStatus == models.JobStatusFailed
		})
		listed := runs.List(1)
		if len(listed) != 1 || len(listed[0].Steps) != 1 {
			t.Fatalf("expected one failed step result, got %+v", listed)
		}
		if !strings.Contains(listed[0].Steps[0].Error, "no output") {
			t.Fatalf("unexpected empty-output error: %+v", listed[0].Steps[0])
		}
		if _, err := os.Stat(source); err != nil {
			t.Fatalf("source must be kept: %v", err)
		}
	})
}

func TestWatcherOrganizeMovesEveryRecipeOutput(t *testing.T) {
	runner := newFakeRecipeRunner()
	runner.planOutputs = func(req models.RecipeRequest) []string {
		base := strings.TrimSuffix(filepath.Base(firstPath(req.InputPaths)), filepath.Ext(firstPath(req.InputPaths)))
		dir := strings.TrimSpace(req.OutputDir)
		if dir == "" {
			dir = filepath.Dir(firstPath(req.InputPaths))
		}
		return []string{
			filepath.Join(dir, base+"_clean.pdf"),
			filepath.Join(dir, base+"_clean.txt"),
		}
	}
	service, store := newTestService(t, runner, nil)
	history := jobhistory.NewStore(filepath.Join(t.TempDir(), "history", "job_history.json"))
	service.SetMoveHistory(history)
	runs := NewRunStore(filepath.Join(t.TempDir(), runsFileName))
	service.SetRunStore(runs)

	watch := t.TempDir()
	output := t.TempDir()
	target := t.TempDir()
	rule := savePreviewedRule(t, service, models.AutomationRule{
		Name:       "Clean and file",
		Enabled:    true,
		WatchDir:   watch,
		OutputDir:  output,
		Extensions: []string{"txt"},
		Steps:      append(recipeSteps(testRecipeID), organizeStep(target)),
	})
	startService(t, service)

	writeTestFile(t, filepath.Join(watch, "report.txt"), "multi output")
	waitFor(t, 3*time.Second, "the multi-output chain run", func() bool {
		stored, found := store.Get(rule.ID)
		return found && stored.LastStatus == models.JobStatusSuccess
	})
	for _, name := range []string{"report_clean.pdf", "report_clean.txt"} {
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Fatalf("expected %s in target: %v", name, err)
		}
		if _, err := os.Stat(filepath.Join(output, name)); !os.IsNotExist(err) {
			t.Fatalf("recipe output %s must be moved, err=%v", name, err)
		}
	}
	listed := runs.List(1)
	if len(listed) != 1 || len(listed[0].Steps) != 2 {
		t.Fatalf("expected two step results, got %+v", listed)
	}
	if got := len(listed[0].Steps[1].Outputs); got != 2 {
		t.Fatalf("organize step outputs = %d, want 2", got)
	}
	entries := history.List()
	if len(entries) != 1 || len(entries[0].Outputs) != 2 {
		t.Fatalf("expected one history entry with two moves, got %+v", entries)
	}
}

func TestDeleteSourceOnlyAfterAllStepsAndFingerprintUnchanged(t *testing.T) {
	runner := newFakeRecipeRunner()
	runner.pollsBeforeTerminal = 20
	service, store := newTestService(t, runner, nil)
	service.statusPollInterval = 5 * time.Millisecond

	watch := t.TempDir()
	output := t.TempDir()
	rule := saveTestRule(t, service, models.AutomationRule{
		Name:         "Delete after success",
		Enabled:      true,
		WatchDir:     watch,
		OutputDir:    output,
		DeleteSource: true,
		Extensions:   []string{"txt"},
		Steps:        recipeSteps(testRecipeID),
	})
	startService(t, service)

	source := filepath.Join(watch, "note.txt")
	writeTestFile(t, source, "version one")
	waitFor(t, 3*time.Second, "the recipe run to start", func() bool {
		return runner.runCount() == 1 && runner.statusCallCount() > 0
	})
	// The source changes while the recipe is still running: the fingerprint
	// guard must keep it even though the step finishes successfully.
	writeTestFile(t, source, "version one changed a lot")

	waitFor(t, 3*time.Second, "the successful run", func() bool {
		stored, found := store.Get(rule.ID)
		return found && stored.LastStatus == models.JobStatusSuccess
	})
	stored, _ := store.Get(rule.ID)
	if !strings.Contains(stored.LastMessage, "changed during the run") {
		t.Fatalf("expected a fingerprint note in the message, got %q", stored.LastMessage)
	}
	if _, err := os.Stat(source); err != nil {
		t.Fatalf("a changed source must be kept even after success: %v", err)
	}
}
