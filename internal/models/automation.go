package models

// Automation step types. A rule runs its ordered steps for every accepted
// file: a recipe step processes the current files and an organize step moves
// and renames them into a target folder.
const (
	AutomationStepTypeRecipe   = "recipe"
	AutomationStepTypeOrganize = "organize"
)

// MaxAutomationSteps bounds the ordered step list of one rule.
const MaxAutomationSteps = 10

// Collision policies for organize steps. A destination that already exists is
// either left alone (CollisionSkip) or renamed with a -2, -3, ... suffix
// (CollisionSuffix). Nothing is ever overwritten.
const (
	AutomationCollisionSkip   = "skip"
	AutomationCollisionSuffix = "suffix"
)

// AutomationStep is one ordered operation of a rule. A recipe step carries
// RecipeID and optional recipe Options; an organize step carries TargetDir,
// FolderTemplate, NameTemplate and CollisionPolicy. Fields that belong to the
// other step type are rejected during validation so the persisted shape stays
// unambiguous.
type AutomationStep struct {
	Type            string         `json:"type"`
	RecipeID        string         `json:"recipeId,omitempty"`
	Options         map[string]any `json:"options,omitempty"`
	TargetDir       string         `json:"targetDir,omitempty"`
	FolderTemplate  string         `json:"folderTemplate,omitempty"`
	NameTemplate    string         `json:"nameTemplate,omitempty"`
	CollisionPolicy string         `json:"collisionPolicy,omitempty"`
}

// AutomationRule is one watch-folder rule: a folder, an accepted input kind,
// optional filters and the ordered steps that run for every arriving file.
// RuntimeStatus and RuntimeReason are response-only dynamic state and are
// never persisted.
//
// Steps are capped at MaxAutomationSteps and must contain at least one entry.
// A rule containing at least one organize step cannot be enabled until a
// preview of its exact configuration stored PreviewHash.
//
// Recursive and Patterns are optional filters; a rule persisted before they
// existed loads with recursion off and no patterns and keeps matching exactly
// the direct children of its folder. Patterns match the file base name with
// filepath.Match semantics; recursion comes from Recursive, never from the
// pattern.
//
// DocumentTextContains applies to PDFs only and is read with pdftotext.
// OCRTextContains applies to PDFs and images and is opt-in by its presence; it
// runs the managed tesseract on at most 20 pages per file. Both are
// case-insensitive substring lists where every entry must match (AND).
type AutomationRule struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Enabled    bool             `json:"enabled"`
	WatchDir   string           `json:"watchDir"`
	Steps      []AutomationStep `json:"steps"`
	Extensions []string         `json:"extensions,omitempty"`
	Recursive  bool             `json:"recursive,omitempty"`
	Patterns   []string         `json:"patterns,omitempty"`
	// OutputDir is the recipe output folder shared by recipe steps. It is
	// ignored by a rule without recipe steps.
	OutputDir    string `json:"outputDir,omitempty"`
	DeleteSource bool   `json:"deleteSource,omitempty"`

	DocumentTextContains []string `json:"documentTextContains,omitempty"`
	OCRTextContains      []string `json:"ocrTextContains,omitempty"`
	MinSizeBytes         int64    `json:"minSizeBytes,omitempty"`
	MaxSizeBytes         int64    `json:"maxSizeBytes,omitempty"`

	// PreviewHash is the hash of the rule configuration that produced the last
	// successful preview. A rule containing organize steps cannot be enabled
	// until this hash matches the current configuration.
	PreviewHash string `json:"previewHash,omitempty"`
	PreviewedAt int64  `json:"previewedAt,omitempty"`

	CreatedAt   int64    `json:"createdAt"`
	UpdatedAt   int64    `json:"updatedAt,omitempty"`
	LastRunAt   int64    `json:"lastRunAt,omitempty"`
	LastStatus  string   `json:"lastStatus,omitempty"`
	LastMessage string   `json:"lastMessage,omitempty"`
	LastFile    string   `json:"lastFile,omitempty"`
	LastOutputs []string `json:"lastOutputs,omitempty"`

	// Runtime-only state; never persisted.
	RuntimeStatus string `json:"runtimeStatus,omitempty"`
	RuntimeReason string `json:"runtimeReason,omitempty"`
}

// ListAutomationRulesResponse lists every saved automation rule with its
// current runtime state.
type ListAutomationRulesResponse struct {
	Success bool             `json:"success"`
	Message string           `json:"message"`
	Rules   []AutomationRule `json:"rules"`
}

// AutomationRuleActionResponse is the result of a rule mutation. Rule is the
// saved rule with its runtime state when the mutation succeeded.
type AutomationRuleActionResponse struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Rule    *AutomationRule `json:"rule,omitempty"`
	Error   *JobError       `json:"error,omitempty"`
}

// AutomationStatusResponse is the compact automation summary shown on Home.
// The last-run fields mirror the most recently run rule.
type AutomationStatusResponse struct {
	Success     bool   `json:"success"`
	Message     string `json:"message"`
	TotalRules  int    `json:"totalRules"`
	ActiveRules int    `json:"activeRules"`
	LastRunAt   int64  `json:"lastRunAt,omitempty"`
	LastStatus  string `json:"lastStatus,omitempty"`
	LastMessage string `json:"lastMessage,omitempty"`
	LastFile    string `json:"lastFile,omitempty"`
}

// AutomationStepResult is the ordered outcome of one step in a run event or
// run record. Index is 1-based so it matches the rule editor. Message carries
// the normal outcome; Error carries the failure or cancellation reason and
// ErrorCode the stable detail code.
type AutomationStepResult struct {
	Index     int      `json:"index"`
	Type      string   `json:"type"`
	Name      string   `json:"name,omitempty"`
	Status    string   `json:"status"`
	Message   string   `json:"message,omitempty"`
	Outputs   []string `json:"outputs,omitempty"`
	Warnings  []string `json:"warnings,omitempty"`
	ErrorCode string   `json:"errorCode,omitempty"`
	Error     string   `json:"error,omitempty"`
}

// AutomationRunEvent is emitted on automation/run when a rule starts
// processing a file and when that run reaches a terminal state. ErrorCode
// carries the stable detail code of a rule evaluation failure, such as
// AUTOMATION_DEPENDENCY_MISSING, so the UI never has to parse the message.
type AutomationRunEvent struct {
	RuleID    string                 `json:"ruleId"`
	RuleName  string                 `json:"ruleName"`
	FilePath  string                 `json:"filePath"`
	Status    string                 `json:"status"`
	Message   string                 `json:"message"`
	ErrorCode string                 `json:"errorCode,omitempty"`
	Outputs   []string               `json:"outputs,omitempty"`
	Steps     []AutomationStepResult `json:"steps,omitempty"`
	At        int64                  `json:"at"`
}

// AutomationRunRecord is one terminal automation run kept in the local run
// history. RuleName is captured at run time so the history survives rule
// deletion.
type AutomationRunRecord struct {
	ID        string                 `json:"id"`
	RuleID    string                 `json:"ruleId"`
	RuleName  string                 `json:"ruleName"`
	FilePath  string                 `json:"filePath"`
	Status    string                 `json:"status"`
	Message   string                 `json:"message"`
	ErrorCode string                 `json:"errorCode,omitempty"`
	Outputs   []string               `json:"outputs,omitempty"`
	Steps     []AutomationStepResult `json:"steps,omitempty"`
	At        int64                  `json:"at"`
}

// ListAutomationRunsResponse lists the persisted automation run history,
// newest first.
type ListAutomationRunsResponse struct {
	Success bool                  `json:"success"`
	Message string                `json:"message"`
	Runs    []AutomationRunRecord `json:"runs"`
}

// AutomationRunsActionResponse is the result of clearing the run history.
type AutomationRunsActionResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// AutomationTemplateRule describes one rule a template installs. It is catalog
// metadata: the resolved rule carries the concrete folders.
type AutomationTemplateRule struct {
	Name         string           `json:"name"`
	Extensions   []string         `json:"extensions"`
	DeleteSource bool             `json:"deleteSource"`
	Steps        []AutomationStep `json:"steps"`
}

// AutomationTemplate is one entry of the built-in automation catalog. Rules are
// installed disabled and stay editable and deletable like any other rule.
type AutomationTemplate struct {
	ID          string                   `json:"id"`
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Rules       []AutomationTemplateRule `json:"rules"`
}

// AutomationTemplateInstallRequest chooses a template and the watch folder to
// install it into. RuleNames optionally localizes the two rule names; an empty
// or short list falls back to the catalog names.
type AutomationTemplateInstallRequest struct {
	TemplateID string   `json:"templateId"`
	Folder     string   `json:"folder"`
	RuleNames  []string `json:"ruleNames,omitempty"`
}

// ListAutomationTemplatesResponse lists the built-in automation templates.
type ListAutomationTemplatesResponse struct {
	Success   bool                 `json:"success"`
	Message   string               `json:"message"`
	Templates []AutomationTemplate `json:"templates"`
}

// PreviewAutomationTemplateResponse shows the rules an install would create,
// with collision-safe names and the resolved folders. Nothing is written.
type PreviewAutomationTemplateResponse struct {
	Success    bool             `json:"success"`
	Message    string           `json:"message"`
	TemplateID string           `json:"templateId,omitempty"`
	Folder     string           `json:"folder,omitempty"`
	Rules      []AutomationRule `json:"rules"`
	Warnings   []string         `json:"warnings,omitempty"`
	Error      *JobError        `json:"error,omitempty"`
}

// InstallAutomationTemplateResponse reports the rules created by an install.
// Warnings explain missing runtime dependencies; the rules stay disabled.
type InstallAutomationTemplateResponse struct {
	Success  bool             `json:"success"`
	Message  string           `json:"message"`
	Template string           `json:"templateId,omitempty"`
	Rules    []AutomationRule `json:"rules"`
	Warnings []string         `json:"warnings,omitempty"`
	Error    *JobError        `json:"error,omitempty"`
}

// Planned move actions reported by an organize preview.
const (
	OrganizeMoveAction = "move"
	OrganizeSkipAction = "skip"
)

// OrganizePlannedMove is one item of an organize dry run: the source file, the
// destination the rule resolved for it (collisions included), and whether the
// item would be moved or left alone. Destination is empty for a skipped item.
type OrganizePlannedMove struct {
	Source      string `json:"source"`
	Destination string `json:"destination,omitempty"`
	Action      string `json:"action"`
	Reason      string `json:"reason,omitempty"`
	SizeBytes   int64  `json:"sizeBytes,omitempty"`
}

// AutomationPreviewStep is the dry-run plan of one organize step. StepIndex is
// the 1-based position of the step in the rule.
type AutomationPreviewStep struct {
	StepIndex             int                   `json:"stepIndex"`
	TargetDir             string                `json:"targetDir,omitempty"`
	Moves                 []OrganizePlannedMove `json:"moves"`
	Warnings              []string              `json:"warnings,omitempty"`
	ContentTokensDeferred bool                  `json:"contentTokensDeferred,omitempty"`
}

// AutomationOrganizePreviewResponse is the dry-run plan of every organize step
// in a rule. Moves is the flattened plan and Steps groups it per organize
// step. Nothing is moved or recorded. PreviewStored is true when the preview
// configuration matched the saved rule and the hash needed to enable it was
// stored.
type AutomationOrganizePreviewResponse struct {
	Success       bool                    `json:"success"`
	Message       string                  `json:"message"`
	RuleID        string                  `json:"ruleId,omitempty"`
	TargetDir     string                  `json:"targetDir,omitempty"`
	Steps         []AutomationPreviewStep `json:"steps,omitempty"`
	Moves         []OrganizePlannedMove   `json:"moves"`
	PreviewHash   string                  `json:"previewHash,omitempty"`
	PreviewStored bool                    `json:"previewStored"`
	// ContentConditionsDeferred is true when the rule also filters by content
	// or size. The preview applies the path filters only, so those conditions
	// are evaluated when the rule actually runs.
	ContentConditionsDeferred bool `json:"contentConditionsDeferred,omitempty"`
	// ContentTokensDeferred is true when an organize token needed extracted
	// text that could not be read during the preview (for example a missing
	// binary or a recipe output that does not exist yet).
	ContentTokensDeferred bool      `json:"contentTokensDeferred,omitempty"`
	Warnings              []string  `json:"warnings,omitempty"`
	GeneratedAt           int64     `json:"generatedAt,omitempty"`
	Error                 *JobError `json:"error,omitempty"`
}
