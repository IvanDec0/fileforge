package automation

import (
	"strings"

	"fileforge-desktop/internal/models"
)

// ruleHasOrganizeStep reports whether any step moves files. A rule containing
// an organize step is preview-gated before it can be enabled.
func ruleHasOrganizeStep(rule models.AutomationRule) bool {
	for _, step := range rule.Steps {
		if normalizeStepType(step.Type) == models.AutomationStepTypeOrganize {
			return true
		}
	}

	return false
}

// ruleHasRecipeStep reports whether any step runs a recipe.
func ruleHasRecipeStep(rule models.AutomationRule) bool {
	for _, step := range rule.Steps {
		if normalizeStepType(step.Type) == models.AutomationStepTypeRecipe {
			return true
		}
	}

	return false
}

// firstRecipeStepIndex returns the index of the first recipe step, or -1.
func firstRecipeStepIndex(rule models.AutomationRule) int {
	for index, step := range rule.Steps {
		if normalizeStepType(step.Type) == models.AutomationStepTypeRecipe {
			return index
		}
	}

	return -1
}

// hasPrecedingRecipeStep reports whether a recipe step appears before index.
// A recipe produces fresh output files, so an organize step after it may move
// those files into a subfolder of the watch folder safely: the watcher excludes
// every organize target inside the watch tree.
func hasPrecedingRecipeStep(rule models.AutomationRule, index int) bool {
	for position := 0; position < index && position < len(rule.Steps); position++ {
		if normalizeStepType(rule.Steps[position].Type) == models.AutomationStepTypeRecipe {
			return true
		}
	}

	return false
}

// normalizeStepType lowercases and trims a step type. An empty type keeps the
// historical recipe meaning for hand-edited or legacy data.
func normalizeStepType(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == "" {
		return models.AutomationStepTypeRecipe
	}

	return trimmed
}

// normalizeStoredSteps trims and canonicalizes step fields without running
// validation. It is shared by the store loader and the validation pass so a
// hand-edited store cannot leave a raw collision policy or padded id behind.
func normalizeStoredSteps(steps []models.AutomationStep) []models.AutomationStep {
	if steps == nil {
		return nil
	}

	normalized := make([]models.AutomationStep, len(steps))
	for index, step := range steps {
		step.Type = normalizeStepType(step.Type)
		step.RecipeID = strings.TrimSpace(step.RecipeID)
		step.TargetDir = strings.TrimSpace(step.TargetDir)
		step.FolderTemplate = strings.TrimSpace(step.FolderTemplate)
		step.NameTemplate = strings.TrimSpace(step.NameTemplate)
		step.CollisionPolicy = strings.TrimSpace(step.CollisionPolicy)
		if step.Type == models.AutomationStepTypeOrganize {
			step.CollisionPolicy = normalizeCollisionPolicy(step.CollisionPolicy)
		}
		if len(step.Options) > 0 {
			step.Options = cloneOptions(step.Options)
		} else {
			step.Options = nil
		}
		normalized[index] = step
	}

	return normalized
}

func cloneSteps(steps []models.AutomationStep) []models.AutomationStep {
	if steps == nil {
		return nil
	}

	cloned := make([]models.AutomationStep, len(steps))
	for index, step := range steps {
		cloned[index] = step
		if step.Options != nil {
			cloned[index].Options = cloneOptions(step.Options)
		}
	}

	return cloned
}

func cloneStepResults(results []models.AutomationStepResult) []models.AutomationStepResult {
	if results == nil {
		return nil
	}

	cloned := make([]models.AutomationStepResult, len(results))
	for index, result := range results {
		result.Outputs = append([]string{}, result.Outputs...)
		result.Warnings = append([]string{}, result.Warnings...)
		cloned[index] = result
	}

	return cloned
}

func cloneOptions(options map[string]any) map[string]any {
	if options == nil {
		return nil
	}

	cloned := make(map[string]any, len(options))
	for key, value := range options {
		cloned[key] = cloneOptionValue(value)
	}

	return cloned
}

func cloneOptionValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneOptions(typed)
	case []any:
		cloned := make([]any, len(typed))
		for index, item := range typed {
			cloned[index] = cloneOptionValue(item)
		}

		return cloned
	default:
		return value
	}
}
