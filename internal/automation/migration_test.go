package automation

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"fileforge-desktop/internal/models"
)

func TestNewStoreIgnoresVersionedRulesFile(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, "automation_rules_v1.json")
	currentPath := filepath.Join(dir, rulesFileName)
	writeLegacyRulesFile(t, legacyPath, "rule_legacy")

	store := NewStore(currentPath)

	if rules := store.List(); len(rules) != 0 {
		t.Fatalf("expected no versioned rules file to be read, got %+v", rules)
	}
	if _, err := os.Stat(currentPath); !os.IsNotExist(err) {
		t.Fatalf("expected no rules file to be created, got err=%v", err)
	}
}

func TestNewStoreKeepsCurrentRulesFileUntouched(t *testing.T) {
	dir := t.TempDir()
	currentPath := filepath.Join(dir, rulesFileName)
	original := writeCurrentRulesFile(t, currentPath, "rule_current")

	store := NewStore(currentPath)

	rules := store.List()
	if len(rules) != 1 || rules[0].ID != "rule_current" {
		t.Fatalf("expected the current rule to be loaded, got %+v", rules)
	}
	content, err := os.ReadFile(currentPath)
	if err != nil {
		t.Fatalf("read current file: %v", err)
	}
	if !bytes.Equal(content, original) {
		t.Fatalf("a current-shape store must stay untouched, got %q", content)
	}
}

func TestNewStoreWithoutAnyRulesFileIsNoOp(t *testing.T) {
	dir := t.TempDir()
	currentPath := filepath.Join(dir, rulesFileName)

	store := NewStore(currentPath)

	if rules := store.List(); len(rules) != 0 {
		t.Fatalf("expected no rules, got %+v", rules)
	}
	if _, err := os.Stat(currentPath); !os.IsNotExist(err) {
		t.Fatalf("expected no rules file to be created, got err=%v", err)
	}
}

func TestNewRunStoreMigratesLegacyRunsFile(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, legacyRunsFileName)
	currentPath := filepath.Join(dir, runsFileName)
	writeRunsFile(t, legacyPath, "run_legacy")

	store := NewRunStore(currentPath)

	runs := store.List(0)
	if len(runs) != 1 || runs[0].ID != "run_legacy" {
		t.Fatalf("expected the legacy run to be loaded, got %+v", runs)
	}
	if _, err := os.Stat(currentPath); err != nil {
		t.Fatalf("expected the migrated file to exist: %v", err)
	}
	if _, err := os.Stat(legacyPath); err != nil {
		t.Fatalf("expected the legacy file to be preserved: %v", err)
	}
}

func TestNewRunStoreKeepsExistingRunsFile(t *testing.T) {
	dir := t.TempDir()
	legacyPath := filepath.Join(dir, legacyRunsFileName)
	currentPath := filepath.Join(dir, runsFileName)
	writeRunsFile(t, legacyPath, "run_legacy")
	original := writeRunsFile(t, currentPath, "run_current")

	store := NewRunStore(currentPath)

	runs := store.List(0)
	if len(runs) != 1 || runs[0].ID != "run_current" {
		t.Fatalf("expected the current run to win, got %+v", runs)
	}
	content, err := os.ReadFile(currentPath)
	if err != nil {
		t.Fatalf("read current file: %v", err)
	}
	if !bytes.Equal(content, original) {
		t.Fatalf("expected the current file to stay untouched, got %q", content)
	}
}

func TestNewRunStoreWithoutAnyRunsFileIsNoOp(t *testing.T) {
	dir := t.TempDir()
	currentPath := filepath.Join(dir, runsFileName)

	store := NewRunStore(currentPath)

	if runs := store.List(0); len(runs) != 0 {
		t.Fatalf("expected no runs, got %+v", runs)
	}
	if _, err := os.Stat(currentPath); !os.IsNotExist(err) {
		t.Fatalf("expected no runs file to be created, got err=%v", err)
	}
}

// TestStoreNormalizesLegacyRecipeRuleAndRewritesInPlace proves an old
// single-action recipe rule loads as a one-step rule and the store file is
// immediately rewritten in the final steps shape, without a version key.
func TestStoreNormalizesLegacyRecipeRuleAndRewritesInPlace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, rulesFileName)
	legacy := `[
  {
    "id": "rule_legacy",
    "name": "Legacy",
    "enabled": true,
    "watchDir": "/tmp/watch",
    "recipeId": "recipe.email_pdf",
    "options": {"targetSizeBytes": 1048576},
    "extensions": ["pdf"],
    "createdAt": 1
  }
]`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatalf("write legacy rules: %v", err)
	}

	store := NewStore(path)
	rule, found := store.Get("rule_legacy")
	if !found {
		t.Fatal("legacy rule was not loaded")
	}
	if len(rule.Steps) != 1 {
		t.Fatalf("legacy recipe rule must load as one step, got %+v", rule.Steps)
	}
	step := rule.Steps[0]
	if step.Type != models.AutomationStepTypeRecipe || step.RecipeID != "recipe.email_pdf" {
		t.Fatalf("unexpected normalized recipe step: %+v", step)
	}
	if step.Options["targetSizeBytes"] != float64(1048576) {
		t.Fatalf("legacy options must move into the recipe step, got %+v", step.Options)
	}
	if rule.Recursive {
		t.Fatalf("a legacy rule must load with recursion off: %+v", rule)
	}
	if len(rule.Patterns) != 0 {
		t.Fatalf("a legacy rule must load with no patterns: %+v", rule.Patterns)
	}

	assertRewrittenRuleShape(t, path)

	// A recursive rule with patterns round-trips in the same shape.
	rule.Recursive = true
	rule.Patterns = []string{"invoice-*.pdf"}
	if _, err := store.Save(rule); err != nil {
		t.Fatalf("save recursive rule: %v", err)
	}
	reloaded, found := NewStore(path).Get("rule_legacy")
	if !found || !reloaded.Recursive || len(reloaded.Patterns) != 1 || reloaded.Patterns[0] != "invoice-*.pdf" {
		t.Fatalf("recursive rule did not persist: %+v", reloaded)
	}
	if len(reloaded.Steps) != 1 || reloaded.Steps[0].RecipeID != "recipe.email_pdf" {
		t.Fatalf("steps changed across reload: %+v", reloaded)
	}
}

// TestStoreNormalizesLegacyOrganizeRuleAndRewritesInPlace proves old root
// organize fields become one organize step and disappear from the file.
func TestStoreNormalizesLegacyOrganizeRuleAndRewritesInPlace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, rulesFileName)
	legacy := `[
  {
    "id": "rule_organize",
    "name": "Invoices",
    "enabled": false,
    "watchDir": "/tmp/watch",
    "action": "organize",
    "targetDir": "/tmp/target",
    "folderTemplate": "{year}/{month}",
    "nameTemplate": "{title}{ext}",
    "collisionPolicy": "suffix",
    "previewHash": "abc123",
    "previewedAt": 1700000000000,
    "createdAt": 1
  }
]`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatalf("write legacy organize rule: %v", err)
	}

	store := NewStore(path)
	rule, found := store.Get("rule_organize")
	if !found {
		t.Fatal("legacy organize rule was not loaded")
	}
	if len(rule.Steps) != 1 {
		t.Fatalf("legacy organize rule must load as one step, got %+v", rule.Steps)
	}
	step := rule.Steps[0]
	if step.Type != models.AutomationStepTypeOrganize ||
		step.TargetDir != "/tmp/target" ||
		step.FolderTemplate != "{year}/{month}" ||
		step.NameTemplate != "{title}{ext}" ||
		step.CollisionPolicy != models.AutomationCollisionSuffix {
		t.Fatalf("unexpected normalized organize step: %+v", step)
	}
	if rule.PreviewHash != "abc123" || rule.PreviewedAt != 1700000000000 {
		t.Fatalf("preview fields must survive normalization: %+v", rule)
	}

	assertRewrittenRuleShape(t, path)
}

// assertRewrittenRuleShape checks the raw file has the flat steps shape, no
// legacy root fields and no schema/version key.
func assertRewrittenRuleShape(t *testing.T, path string) {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read rewritten store: %v", err)
	}
	var rawRules []map[string]json.RawMessage
	if err := json.Unmarshal(content, &rawRules); err != nil {
		t.Fatalf("decode rewritten store: %v", err)
	}
	if len(rawRules) == 0 {
		t.Fatalf("rewritten store is empty: %s", content)
	}
	for _, raw := range rawRules {
		if _, ok := raw["steps"]; !ok {
			t.Fatalf("rewritten rule has no steps key: %s", content)
		}
		for _, legacyKey := range []string{
			"action",
			"recipeId",
			"targetDir",
			"folderTemplate",
			"nameTemplate",
			"collisionPolicy",
			"options",
			"schemaVersion",
			"version",
		} {
			if _, ok := raw[legacyKey]; ok {
				t.Fatalf("rewritten rule still has legacy key %q: %s", legacyKey, content)
			}
		}
	}
}

// TestStoreRoundTripsStepRules proves multi-step recipe and organize rules
// persist and reload without introducing legacy root fields.
func TestStoreRoundTripsStepRules(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, rulesFileName)
	store := NewStore(path)

	organize := models.AutomationRule{
		ID:       "rule_organize",
		Name:     "Invoices",
		WatchDir: "/tmp/watch",
		Steps: []models.AutomationStep{{
			Type:            models.AutomationStepTypeOrganize,
			TargetDir:       "/tmp/target",
			FolderTemplate:  "{year}/{month}",
			NameTemplate:    "{title}{ext}",
			CollisionPolicy: models.AutomationCollisionSuffix,
		}},
		PreviewHash: "abc123",
		PreviewedAt: 1700000000000,
		CreatedAt:   1,
	}
	if _, err := store.Save(organize); err != nil {
		t.Fatalf("save organize rule: %v", err)
	}
	recipe := models.AutomationRule{
		ID:       "rule_recipe",
		Name:     "Recipes",
		WatchDir: "/tmp/watch",
		Steps: []models.AutomationStep{
			{
				Type:     models.AutomationStepTypeRecipe,
				RecipeID: "recipe.email_pdf",
				Options:  map[string]any{"targetSizeBytes": float64(1024)},
			},
			{
				Type:      models.AutomationStepTypeOrganize,
				TargetDir: "/tmp/target",
			},
		},
		CreatedAt: 1,
	}
	if _, err := store.Save(recipe); err != nil {
		t.Fatalf("save recipe rule: %v", err)
	}

	reloaded := NewStore(path)
	stored, found := reloaded.Get("rule_organize")
	if !found {
		t.Fatal("organize rule did not persist")
	}
	if len(stored.Steps) != 1 {
		t.Fatalf("organize steps changed across reload: %+v", stored.Steps)
	}
	step := stored.Steps[0]
	if step.Type != models.AutomationStepTypeOrganize ||
		step.TargetDir != "/tmp/target" ||
		step.FolderTemplate != "{year}/{month}" ||
		step.NameTemplate != "{title}{ext}" ||
		step.CollisionPolicy != models.AutomationCollisionSuffix ||
		stored.PreviewHash != "abc123" ||
		stored.PreviewedAt != 1700000000000 {
		t.Fatalf("organize fields changed across reload: %+v", stored)
	}

	recipeStored, found := reloaded.Get("rule_recipe")
	if !found {
		t.Fatal("recipe rule did not persist")
	}
	if len(recipeStored.Steps) != 2 ||
		recipeStored.Steps[0].Type != models.AutomationStepTypeRecipe ||
		recipeStored.Steps[0].RecipeID != "recipe.email_pdf" ||
		recipeStored.Steps[0].Options["targetSizeBytes"] != float64(1024) ||
		recipeStored.Steps[1].Type != models.AutomationStepTypeOrganize ||
		recipeStored.Steps[1].TargetDir != "/tmp/target" {
		t.Fatalf("recipe steps changed across reload: %+v", recipeStored.Steps)
	}
	assertRewrittenRuleShape(t, path)
}

func writeLegacyRulesFile(t *testing.T, path, ruleID string) []byte {
	t.Helper()

	legacy := `[{"id": "` + ruleID + `", "name": "` + ruleID + `", "enabled": true, "watchDir": "/tmp/watch", "recipeId": "recipe.email_pdf"}]`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatalf("write legacy rules: %v", err)
	}

	return []byte(legacy)
}

func writeCurrentRulesFile(t *testing.T, path, ruleID string) []byte {
	t.Helper()

	rules := []models.AutomationRule{{
		ID:       ruleID,
		Name:     ruleID,
		Enabled:  true,
		WatchDir: "/tmp/watch",
		Steps: []models.AutomationStep{{
			Type:     models.AutomationStepTypeRecipe,
			RecipeID: "recipe.email_pdf",
		}},
	}}
	payload, err := json.Marshal(rules)
	if err != nil {
		t.Fatalf("encode current rules: %v", err)
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("write current rules: %v", err)
	}

	return payload
}

func writeRunsFile(t *testing.T, path, runID string) []byte {
	t.Helper()

	runs := []models.AutomationRunRecord{{
		ID:       runID,
		RuleID:   "rule_1",
		RuleName: "Rule",
		FilePath: "/tmp/input.pdf",
		Status:   "success",
		Message:  "done",
		At:       1700000000,
	}}
	payload, err := json.Marshal(runs)
	if err != nil {
		t.Fatalf("encode runs: %v", err)
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("write runs: %v", err)
	}

	return payload
}
