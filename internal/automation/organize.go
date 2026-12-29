package automation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	// organizeDirPermissions matches the rest of the file stores.
	organizeDirPermissions = 0o755
	// organizeFilePermissions is the fallback mode when a source has no mode.
	organizeFilePermissions = 0o644

	// maxOrganizeSuffixAttempts bounds the -2, -3, ... collision loop.
	maxOrganizeSuffixAttempts = 1000

	// organizeHistoryToolID labels the synthetic history entries an organize
	// step creates, so the undo panel can tell them apart from tool jobs.
	organizeHistoryToolID = "automation.organize"
)

// organizePlanner resolves destinations for one organize step. Execution and
// the preview both build it, so template, collision and containment logic
// cannot drift between the dry run and a real run.
type organizePlanner struct {
	service        *Service
	rule           models.AutomationRule
	step           models.AutomationStep
	targetDir      string
	folderTemplate string
	nameTemplate   string
	collision      string
	ctx            context.Context
	cache          *contentCache
	preview        bool

	// reserved holds the destination keys already claimed during this planning
	// pass, so two files planned together never resolve to the same path.
	reserved map[string]struct{}

	warnings              []string
	contentTokensDeferred bool
}

func newOrganizePlanner(
	service *Service,
	rule models.AutomationRule,
	step models.AutomationStep,
	ctx context.Context,
	cache *contentCache,
	preview bool,
) (*organizePlanner, error) {
	targetDir := strings.TrimSpace(step.TargetDir)
	if targetDir == "" {
		return nil, fmt.Errorf("The rule has no target folder.")
	}
	if !filepath.IsAbs(targetDir) {
		return nil, fmt.Errorf("The target folder must be an absolute path.")
	}
	targetDir = filepath.Clean(targetDir)

	folderTemplate := strings.TrimSpace(step.FolderTemplate)
	nameTemplate := strings.TrimSpace(step.NameTemplate)
	if err := validateOrganizeTemplates(folderTemplate, nameTemplate); err != nil {
		return nil, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if cache == nil && service != nil {
		cache = newContentCache(service.content)
	}

	return &organizePlanner{
		service:        service,
		rule:           rule,
		step:           step,
		targetDir:      targetDir,
		folderTemplate: folderTemplate,
		nameTemplate:   nameTemplate,
		collision:      normalizeCollisionPolicy(step.CollisionPolicy),
		ctx:            ctx,
		cache:          cache,
		preview:        preview,
		reserved:       make(map[string]struct{}),
	}, nil
}

// planPath resolves the move for one existing file.
func (p *organizePlanner) planPath(path string, info os.FileInfo) (models.OrganizePlannedMove, *models.JobError) {
	return p.planFile(path, info.ModTime(), info.Size(), true)
}

// planSyntheticPath resolves the move for a planned output that does not exist
// yet during a preview. Content tokens cannot be extracted from a file that has
// not been created, so they are reported as deferred and fall back safely.
func (p *organizePlanner) planSyntheticPath(path string, modified time.Time) (models.OrganizePlannedMove, *models.JobError) {
	return p.planFile(path, modified, 0, false)
}

func (p *organizePlanner) planFile(
	path string,
	modified time.Time,
	size int64,
	canExtract bool,
) (models.OrganizePlannedMove, *models.JobError) {
	move := models.OrganizePlannedMove{
		Source:    path,
		Action:    models.OrganizeSkipAction,
		SizeBytes: size,
	}

	title := ""
	if p.service != nil {
		title = p.service.organizeTitle(path)
	}
	meta := organizeMetaFor(path, modified, title)

	if templatesUseContentTokens(p.folderTemplate, p.nameTemplate) {
		if !canExtract {
			p.deferContentTokens(fmt.Sprintf(
				"Content tokens for %s will be resolved when the rule runs.",
				filepath.Base(path),
			))
		} else if p.service != nil {
			values, jobErr := p.service.content.contentTokens(
				p.ctx,
				path,
				normalizeExtension(filepath.Ext(path)),
				p.cache,
			)
			if jobErr != nil {
				if !p.preview {
					return move, jobErr
				}
				p.deferContentTokens(fmt.Sprintf(
					"Content tokens for %s were not resolved during preview: %s",
					filepath.Base(path),
					jobErr.Message,
				))
			} else {
				meta.docTitle = values.docTitle
				meta.docDate = values.docDate
				meta.firstLine = values.firstLine
			}
		}
	}

	destination, err := renderOrganizeDestination(p.targetDir, p.folderTemplate, p.nameTemplate, meta)
	if err != nil {
		move.Reason = err.Error()

		return move, nil
	}

	if fsx.SameFile(path, destination) || fsx.HostPathKey(path) == fsx.HostPathKey(destination) {
		move.Reason = "The file is already at its destination."

		return move, nil
	}
	if !pathWithin(p.targetDir, destination) {
		move.Reason = "The rendered destination is outside the target folder."

		return move, nil
	}

	resolved, reason := p.resolveCollision(destination)
	if reason != "" {
		move.Reason = reason

		return move, nil
	}

	p.reserved[fsx.HostPathKey(resolved)] = struct{}{}
	move.Action = models.OrganizeMoveAction
	move.Destination = resolved

	return move, nil
}

func (p *organizePlanner) deferContentTokens(message string) {
	p.contentTokensDeferred = true
	for _, existing := range p.warnings {
		if existing == message {
			return
		}
	}
	if len(p.warnings) < 8 {
		p.warnings = append(p.warnings, message)
	}
}

// resolveCollision applies the step's collision policy to a desired path. The
// skipped reason is human-readable and is what the preview shows.
func (p *organizePlanner) resolveCollision(desired string) (string, string) {
	if !p.occupied(desired) {
		return desired, ""
	}
	if p.collision != models.AutomationCollisionSuffix {
		return "", "The destination already exists, so the file was left in place."
	}

	extension := filepath.Ext(desired)
	base := strings.TrimSuffix(desired, extension)
	for suffix := 2; suffix <= maxOrganizeSuffixAttempts; suffix++ {
		candidate := fmt.Sprintf("%s-%d%s", base, suffix, extension)
		if !p.occupied(candidate) {
			return candidate, ""
		}
	}

	return "", "The destination already exists and no free name was found, so the file was left in place."
}

func (p *organizePlanner) occupied(path string) bool {
	if _, claimed := p.reserved[fsx.HostPathKey(path)]; claimed {
		return true
	}

	return fsx.Exists(path)
}

// normalizeCollisionPolicy returns the effective policy; an empty value is the
// documented skip default.
func normalizeCollisionPolicy(value string) string {
	trimmed := strings.ToLower(strings.TrimSpace(value))
	if trimmed == models.AutomationCollisionSuffix {
		return models.AutomationCollisionSuffix
	}

	return models.AutomationCollisionSkip
}

// organizeTitle resolves {title} through the service seam. A nil title function
// (or a format without metadata) returns an empty string and the template
// falls back to {name}.
func (s *Service) organizeTitle(path string) string {
	if s == nil || s.titleFor == nil {
		return ""
	}

	return s.titleFor(path)
}

// previewItem is one file flowing through the preview simulation.
type previewItem struct {
	path     string
	modified time.Time
	size     int64
	exists   bool
}

// previewPlan is the completed dry run of every organize step.
type previewPlan struct {
	steps                 []models.AutomationPreviewStep
	moves                 []models.OrganizePlannedMove
	warnings              []string
	targetDir             string
	contentTokensDeferred bool
}

// planRulePreview simulates the ordered steps over every file the rule accepts
// right now. Recipe steps are planned without running tools and organize steps
// resolve their destinations with the same planner execution uses. Nothing is
// moved, created or recorded.
func (s *Service) planRulePreview(normalized models.AutomationRule) (*previewPlan, *models.JobError) {
	files, err := collectOrganizeCandidates(normalized)
	if err != nil {
		return nil, automationError(
			"AUTOMATION_RULE_WATCH_UNREADABLE",
			fmt.Sprintf("The watch folder could not be read: %v", err),
		)
	}

	previews := make([]models.AutomationPreviewStep, 0, len(normalized.Steps))
	stepPreviewIndex := make(map[int]int, len(normalized.Steps))
	for index, step := range normalized.Steps {
		if normalizeStepType(step.Type) != models.AutomationStepTypeOrganize {
			continue
		}
		stepPreviewIndex[index] = len(previews)
		previews = append(previews, models.AutomationPreviewStep{
			StepIndex: index + 1,
			TargetDir: step.TargetDir,
			Moves:     []models.OrganizePlannedMove{},
		})
	}

	ctx := context.Background()
	cache := newContentCache(s.content)
	planners := make(map[int]*organizePlanner, len(previews))
	orderedPlanners := make([]*organizePlanner, 0, len(previews))
	for index, step := range normalized.Steps {
		if normalizeStepType(step.Type) != models.AutomationStepTypeOrganize {
			continue
		}
		planner, plannerErr := newOrganizePlanner(s, normalized, step, ctx, cache, true)
		if plannerErr != nil {
			return nil, automationError("AUTOMATION_RULE_ORGANIZE_INVALID", plannerErr.Error())
		}
		planners[index] = planner
		orderedPlanners = append(orderedPlanners, planner)
	}

	topWarnings := make([]string, 0, 8)
	appendWarning := func(message string) {
		trimmed := strings.TrimSpace(message)
		if trimmed == "" {
			return
		}
		for _, existing := range topWarnings {
			if existing == trimmed {
				return
			}
		}
		if len(topWarnings) < 32 {
			topWarnings = append(topWarnings, trimmed)
		}
	}

	now := time.Now()
	for _, path := range files {
		info, statErr := os.Stat(path)
		if statErr != nil || info.IsDir() {
			continue
		}
		current := []previewItem{{
			path:     path,
			modified: info.ModTime(),
			size:     info.Size(),
			exists:   true,
		}}
		stopped := false
		for index, step := range normalized.Steps {
			if stopped || len(current) == 0 {
				break
			}
			switch normalizeStepType(step.Type) {
			case models.AutomationStepTypeRecipe:
				if s.recipes == nil {
					appendWarning(fmt.Sprintf(
						"Step %d (recipe) could not be planned for %s: recipes are not available.",
						index+1,
						filepath.Base(path),
					))
					stopped = true
					continue
				}
				inputs := make([]string, 0, len(current))
				for _, item := range current {
					inputs = append(inputs, item.path)
				}
				plan := s.recipes.Plan(models.RecipeRequest{
					RecipeID:   step.RecipeID,
					InputPaths: inputs,
					OutputDir:  normalized.OutputDir,
					Options:    cloneOptions(step.Options),
				})
				for _, warning := range plan.Warnings {
					appendWarning(warning)
				}
				if !plan.Success {
					message := strings.TrimSpace(plan.Message)
					if message == "" {
						message = "the recipe could not plan these inputs"
					}
					appendWarning(fmt.Sprintf(
						"Step %d (recipe) could not be planned for %s: %s",
						index+1,
						filepath.Base(path),
						message,
					))
					stopped = true
					continue
				}
				next := make([]previewItem, 0, len(plan.Outputs))
				for _, output := range plan.Outputs {
					outputPath := strings.TrimSpace(output.OutputPath)
					if outputPath == "" {
						continue
					}
					modified := now
					next = append(next, previewItem{
						path:     outputPath,
						modified: modified,
						size:     0,
						exists:   false,
					})
				}
				if len(next) == 0 {
					appendWarning(fmt.Sprintf(
						"Step %d (recipe) produced no planned output for %s.",
						index+1,
						filepath.Base(path),
					))
					stopped = true
					continue
				}
				current = next

			case models.AutomationStepTypeOrganize:
				planner := planners[index]
				previewIndex := stepPreviewIndex[index]
				next := make([]previewItem, 0, len(current))
				for _, item := range current {
					var (
						move   models.OrganizePlannedMove
						jobErr *models.JobError
					)
					if item.exists {
						var info os.FileInfo
						info, err = os.Stat(item.path)
						if err != nil || info.IsDir() {
							stopped = true
							break
						}
						move, jobErr = planner.planPath(item.path, info)
					} else {
						move, jobErr = planner.planSyntheticPath(item.path, item.modified)
					}
					if jobErr != nil {
						return nil, jobErr
					}
					previews[previewIndex].Moves = append(previews[previewIndex].Moves, move)
					if move.Action != models.OrganizeMoveAction {
						stopped = true
						continue
					}
					next = append(next, previewItem{
						path:     move.Destination,
						modified: item.modified,
						size:     item.size,
						exists:   false,
					})
				}
				current = next
			}
		}
	}

	moves := make([]models.OrganizePlannedMove, 0, len(files)*len(previews))
	contentTokensDeferred := false
	targetDir := ""
	for index, preview := range previews {
		moves = append(moves, preview.Moves...)
		if index < len(orderedPlanners) {
			planner := orderedPlanners[index]
			previews[index].Warnings = append([]string{}, planner.warnings...)
			previews[index].ContentTokensDeferred = planner.contentTokensDeferred
			contentTokensDeferred = contentTokensDeferred || planner.contentTokensDeferred
			for _, warning := range planner.warnings {
				appendWarning(warning)
			}
		}
		if targetDir == "" {
			targetDir = preview.TargetDir
		}
	}

	return &previewPlan{
		steps:                 previews,
		moves:                 moves,
		warnings:              topWarnings,
		targetDir:             targetDir,
		contentTokensDeferred: contentTokensDeferred || previewContentTokensDeferred(previews),
	}, nil
}

func previewContentTokensDeferred(previews []models.AutomationPreviewStep) bool {
	for _, preview := range previews {
		if preview.ContentTokensDeferred {
			return true
		}
	}

	return false
}

// collectOrganizeCandidates lists every file the rule would accept, in a
// deterministic order, using the same filter the watcher applies.
func collectOrganizeCandidates(rule models.AutomationRule) ([]string, error) {
	filter := newRuleFilter(rule)
	files := make([]string, 0, 16)
	root := rule.WatchDir

	if !rule.Recursive {
		entries, err := os.ReadDir(root)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			path := filepath.Join(root, entry.Name())
			if _, ok := filter.acceptsPath(path); ok {
				files = append(files, path)
			}
		}

		return files, nil
	}

	walkErr := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if path == root {
				return nil
			}
			if filter.skipsDirectory(path) {
				return filepath.SkipDir
			}

			return nil
		}
		if _, ok := filter.acceptsPath(path); ok {
			files = append(files, path)
		}

		return nil
	})

	return files, walkErr
}

// previewHashStep is one normalized step in the preview fingerprint.
type previewHashStep struct {
	Type            string         `json:"type"`
	RecipeID        string         `json:"recipeId,omitempty"`
	Options         map[string]any `json:"options,omitempty"`
	TargetDir       string         `json:"targetDir,omitempty"`
	FolderTemplate  string         `json:"folderTemplate,omitempty"`
	NameTemplate    string         `json:"nameTemplate,omitempty"`
	CollisionPolicy string         `json:"collisionPolicy,omitempty"`
}

// previewConfigHash fingerprints the whole functional rule configuration: steps,
// templates, tokens and conditions. Editing any field that can change what the
// preview plans or what the rule reads invalidates the stored preview. The
// rule name, enabled flag and timestamps stay out so renaming a rule does not
// force a new preview.
func previewConfigHash(rule models.AutomationRule) string {
	steps := make([]previewHashStep, 0, len(rule.Steps))
	for _, step := range rule.Steps {
		stepType := normalizeStepType(step.Type)
		normalized := previewHashStep{Type: stepType}
		switch stepType {
		case models.AutomationStepTypeRecipe:
			normalized.RecipeID = strings.TrimSpace(step.RecipeID)
			if len(step.Options) > 0 {
				normalized.Options = cloneOptions(step.Options)
			}
		case models.AutomationStepTypeOrganize:
			normalized.TargetDir = fsx.HostPathKey(step.TargetDir)
			normalized.FolderTemplate = strings.TrimSpace(step.FolderTemplate)
			normalized.NameTemplate = strings.TrimSpace(step.NameTemplate)
			normalized.CollisionPolicy = normalizeCollisionPolicy(step.CollisionPolicy)
		}
		steps = append(steps, normalized)
	}

	key := struct {
		WatchDir             string            `json:"watchDir"`
		Extensions           []string          `json:"extensions"`
		Recursive            bool              `json:"recursive"`
		Patterns             []string          `json:"patterns"`
		OutputDir            string            `json:"outputDir"`
		DeleteSource         bool              `json:"deleteSource"`
		DocumentTextContains []string          `json:"documentTextContains"`
		OCRTextContains      []string          `json:"ocrTextContains"`
		MinSizeBytes         int64             `json:"minSizeBytes"`
		MaxSizeBytes         int64             `json:"maxSizeBytes"`
		Steps                []previewHashStep `json:"steps"`
	}{
		WatchDir:             fsx.HostPathKey(rule.WatchDir),
		Extensions:           sortedCopy(rule.Extensions),
		Recursive:            rule.Recursive,
		Patterns:             sortedCopy(rule.Patterns),
		OutputDir:            fsx.HostPathKey(rule.OutputDir),
		DeleteSource:         rule.DeleteSource,
		DocumentTextContains: sortedCopy(rule.DocumentTextContains),
		OCRTextContains:      sortedCopy(rule.OCRTextContains),
		MinSizeBytes:         rule.MinSizeBytes,
		MaxSizeBytes:         rule.MaxSizeBytes,
		Steps:                steps,
	}

	payload, err := json.Marshal(key)
	if err != nil {
		// The key is a fixed struct of strings, numbers, bools and JSON-safe
		// option values; encoding cannot fail.
		return ""
	}
	sum := sha256.Sum256(payload)

	return hex.EncodeToString(sum[:])
}

func sortedCopy(values []string) []string {
	copied := append([]string{}, values...)
	sort.Strings(copied)

	return copied
}

// previewCurrent reports whether the stored preview matches the current
// configuration. It is the server-side enable gate for rules with organize
// steps.
func previewCurrent(rule models.AutomationRule) bool {
	if !ruleHasOrganizeStep(rule) {
		return true
	}
	if strings.TrimSpace(rule.PreviewHash) == "" {
		return false
	}

	return rule.PreviewHash == previewConfigHash(rule)
}

// recordOrganizeMoves records every successful move of one organize step in
// the shared undo history so the existing Undo/Restore UI can revert them. A
// single step records one history entry containing all its moves.
func (s *Service) recordOrganizeMoves(rule models.AutomationRule, moves []jobhistory.MoveRecord) {
	if s == nil || s.moveHistory == nil || len(moves) == 0 {
		return
	}

	jobID := fmt.Sprintf("automation_%s_%d", rule.ID, time.Now().UnixNano())
	s.moveHistory.RecordMoves(jobID, organizeHistoryToolID, moves)
}

// recordOrganizeMove records one successful move in the shared undo history.
func (s *Service) recordOrganizeMove(rule models.AutomationRule, source, destination string) {
	s.recordOrganizeMoves(rule, []jobhistory.MoveRecord{{
		Source:      source,
		Destination: destination,
	}})
}

// organizeMover is the filesystem seam for organize moves. Tests replace the
// fields to exercise the cross-volume and verification failure paths without a
// second real volume.
type organizeMover struct {
	rename      func(oldPath, newPath string) error
	copyFile    func(src, dst string) error
	verifyCopy  func(src, dst string) error
	remove      func(path string) error
	crossVolume func(src, dst string) bool
}

func defaultOrganizeMover() organizeMover {
	return organizeMover{
		rename:      os.Rename,
		copyFile:    copyOrganizeFile,
		verifyCopy:  verifyOrganizeCopy,
		remove:      os.Remove,
		crossVolume: differentVolume,
	}
}

// differentVolume reports whether src and dst live on different volumes. On
// POSIX both volume names are empty and a rename is attempted first, which is
// the fast path; Windows compares drive letters.
func differentVolume(src, dst string) bool {
	return !strings.EqualFold(filepath.VolumeName(src), filepath.VolumeName(dst))
}

// moveOrganizedFile implements the safety order for a move: rename on the same
// volume, otherwise copy, verify size and content hash, then remove the source.
// The source is never removed before its copy is verified, and a failed verify
// removes the partial copy and leaves the source untouched.
func (s *Service) moveOrganizedFile(source, destination string) error {
	mover := defaultOrganizeMover()
	if s != nil {
		mover = s.mover
	}
	if mover.rename == nil {
		mover.rename = os.Rename
	}
	if mover.copyFile == nil {
		mover.copyFile = copyOrganizeFile
	}
	if mover.verifyCopy == nil {
		mover.verifyCopy = verifyOrganizeCopy
	}
	if mover.remove == nil {
		mover.remove = os.Remove
	}
	if mover.crossVolume == nil {
		mover.crossVolume = differentVolume
	}

	if err := fsx.EnsureDir(filepath.Dir(destination), organizeDirPermissions); err != nil {
		return fmt.Errorf("The destination folder could not be created: %w", err)
	}

	// The planner resolved a free path; re-checking immediately before the move
	// keeps a file that appeared in the meantime from being overwritten.
	if fsx.Exists(destination) {
		return fmt.Errorf("The destination appeared while the rule was running, so the file was left in place: %s", destination)
	}

	if !mover.crossVolume(source, destination) {
		if err := mover.rename(source, destination); err == nil {
			return nil
		}
		// A rename can fail on Windows when the destination is briefly locked,
		// and on any platform when the volumes differ. Fall through to the
		// copy-and-verify path instead of failing the file.
	}

	if err := mover.copyFile(source, destination); err != nil {
		// The copy helper only removes a destination it created itself. A
		// failed create (for example because a file appeared at the resolved
		// path) must never delete the file that won the race.
		return fmt.Errorf("The file could not be copied, so it was left in place: %w", err)
	}

	copiedFingerprint, statErr := fingerprintFile(destination)
	if statErr != nil {
		return fmt.Errorf("The copied file could not be inspected, so the source was left in place: %w", statErr)
	}
	if err := mover.verifyCopy(source, destination); err != nil {
		// Remove only the copy this run made; if the destination changed
		// identity meanwhile it belongs to someone else and stays untouched.
		if current, currentErr := fingerprintFile(destination); currentErr == nil && current == copiedFingerprint {
			_ = mover.remove(destination)
		}

		return fmt.Errorf("The copied file could not be verified, so the source was left in place: %w", err)
	}
	if err := mover.remove(source); err != nil {
		// The verified copy is kept: removing it would discard the only
		// complete copy made by this run. The source is still in place.
		return fmt.Errorf("The file was copied but the source could not be removed: %w", err)
	}

	return nil
}

// copyOrganizeFile copies a regular file without ever overwriting the
// destination, preserving permissions and modification time so fingerprints
// recorded before the move stay valid.
func copyOrganizeFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("source is not a regular file")
	}

	source, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()

	permissions := info.Mode().Perm()
	if permissions == 0 {
		permissions = organizeFilePermissions
	}
	target, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, permissions)
	if err != nil {
		return err
	}

	if _, copyErr := io.Copy(target, source); copyErr != nil {
		_ = target.Close()
		_ = os.Remove(dst)

		return copyErr
	}
	if err := target.Sync(); err != nil {
		_ = target.Close()
		_ = os.Remove(dst)

		return err
	}
	if err := target.Close(); err != nil {
		_ = os.Remove(dst)

		return err
	}

	modified := info.ModTime()
	if err := os.Chtimes(dst, modified, modified); err != nil {
		_ = os.Remove(dst)

		return err
	}

	return nil
}

// verifyOrganizeCopy proves the destination is a faithful copy: the size must
// match and both files must hash to the same SHA-256 digest.
func verifyOrganizeCopy(src, dst string) error {
	srcInfo, err := os.Stat(src)
	if err != nil {
		return err
	}
	dstInfo, err := os.Stat(dst)
	if err != nil {
		return err
	}
	if srcInfo.Size() != dstInfo.Size() {
		return fmt.Errorf("size differs: source %d bytes, destination %d bytes", srcInfo.Size(), dstInfo.Size())
	}

	srcHash, err := hashFileContents(src)
	if err != nil {
		return err
	}
	dstHash, err := hashFileContents(dst)
	if err != nil {
		return err
	}
	if srcHash != dstHash {
		return fmt.Errorf("content hash differs")
	}

	return nil
}

func hashFileContents(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}
