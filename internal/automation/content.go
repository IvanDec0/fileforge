package automation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/platform/execx"
	"fileforge-desktop/internal/platform/fsx"
)

// Content condition caps. They are exported only inside the package: the UI
// mirrors them, the backend is the authority.
const (
	maxContentConditionRunes = 2000
	maxContentConditions     = 3
	maxOCRConditionPages     = 20
	ocrConditionDPI          = 300
	contentTempDirPattern    = "fileforge-automation-ocr-*"
	contentPDFTextBinary     = "pdftotext"
	contentOCRBinary         = "tesseract"
	contentPDFRasterBinary   = "pdftoppm"

	// Bounds for content-derived organize tokens. Only the start of the
	// extracted text is scanned and every rendered value is capped so a huge
	// document can never produce an unbounded file or folder name.
	contentTokenScanBytes = 64 * 1024
	maxContentTokenRunes  = 80
)

// contentRunner runs one external binary. Its method set matches the command
// runners used by the document engines.
type contentRunner interface {
	Output(ctx context.Context, name string, args []string) ([]byte, error)
}

// execContentRunner runs real binaries with exec.CommandContext.
type execContentRunner struct{}

func (execContentRunner) Output(ctx context.Context, name string, args []string) ([]byte, error) {
	return execx.CommandContext(ctx, name, args...).CombinedOutput()
}

// contentEvaluator decides whether one accepted file satisfies a rule's content
// and size conditions. Binaries and the runner are injectable so tests can
// simulate a machine without poppler or tesseract.
type contentEvaluator struct {
	lookPath func(string) (string, error)
	runner   contentRunner
}

func defaultContentEvaluator() contentEvaluator {
	return contentEvaluator{
		lookPath: exec.LookPath,
		runner:   execContentRunner{},
	}
}

func (e contentEvaluator) resolveLookPath() func(string) (string, error) {
	if e.lookPath == nil {
		return exec.LookPath
	}

	return e.lookPath
}

func (e contentEvaluator) resolveRunner() contentRunner {
	if e.runner == nil {
		return execContentRunner{}
	}

	return e.runner
}

func (e contentEvaluator) available(binary string) bool {
	_, err := e.resolveLookPath()(binary)

	return err == nil
}

// hasContentConditions reports whether a rule filters by content or size.
func hasContentConditions(rule models.AutomationRule) bool {
	return len(rule.DocumentTextContains) > 0 ||
		len(rule.OCRTextContains) > 0 ||
		rule.MinSizeBytes > 0 ||
		rule.MaxSizeBytes > 0
}

// missingContentDependencies lists the binaries an active condition needs. OCR
// on PDFs needs pdftoppm too, so a rule that can receive PDFs requires it.
func (e contentEvaluator) missingContentDependencies(rule models.AutomationRule) []string {
	missing := make([]string, 0, 3)
	if len(rule.DocumentTextContains) > 0 && !e.available(contentPDFTextBinary) {
		missing = append(missing, contentPDFTextBinary)
	}
	if len(rule.OCRTextContains) > 0 {
		if !e.available(contentOCRBinary) {
			missing = append(missing, contentOCRBinary)
		}
		if ruleMayReceivePDF(rule) && !e.available(contentPDFRasterBinary) {
			missing = append(missing, contentPDFRasterBinary)
		}
	}

	return missing
}

// missingRuleDependencies lists the binaries a rule needs to be enabled. It
// combines the content-condition and content-token dependencies with the recipe
// dependencies the automation layer knows about: the Clean scan and Scan to PDF
// recipes both run the local tesseract pipeline.
func (s *Service) missingRuleDependencies(rule models.AutomationRule) (contentMissing, recipeMissing []string) {
	contentMissing = append(contentMissing, s.content.missingContentDependencies(rule)...)
	contentMissing = append(contentMissing, s.content.missingContentTokenDependencies(rule)...)
	contentMissing = dedupeBinaries(contentMissing)

	for _, step := range rule.Steps {
		if normalizeStepType(step.Type) != models.AutomationStepTypeRecipe {
			continue
		}
		recipeID := strings.TrimSpace(step.RecipeID)
		if recipeID != recipeIDCleanScan && recipeID != recipeIDScanToPDF {
			continue
		}
		for _, binary := range []string{contentOCRBinary, contentPDFRasterBinary} {
			if s.content.available(binary) {
				continue
			}
			recipeMissing = append(recipeMissing, binary)
		}
	}
	recipeMissing = dedupeBinaries(recipeMissing)

	return contentMissing, recipeMissing
}

func dedupeBinaries(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	unique := make([]string, 0, len(values))
	for _, value := range values {
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		unique = append(unique, value)
	}

	return unique
}

// missingContentTokenDependencies lists the binaries required to resolve the
// content-derived tokens used by organize templates. Extracting text from a PDF
// needs pdftotext and, for scanned PDFs without a text layer, tesseract plus
// pdftoppm. Images only need tesseract. A rule with no organize step can never
// use a content token in a template.
func (e contentEvaluator) missingContentTokenDependencies(rule models.AutomationRule) []string {
	if !ruleUsesContentTokens(rule) {
		return nil
	}
	missing := make([]string, 0, 3)
	if ruleTokensMayReceivePDF(rule) {
		if !e.available(contentPDFTextBinary) {
			missing = append(missing, contentPDFTextBinary)
		}
		if !e.available(contentPDFRasterBinary) {
			missing = append(missing, contentPDFRasterBinary)
		}
	}
	if !e.available(contentOCRBinary) {
		missing = append(missing, contentOCRBinary)
	}

	return missing
}

// ruleUsesContentTokens reports whether any organize step's templates use a
// token derived from extracted document or OCR text.
func ruleUsesContentTokens(rule models.AutomationRule) bool {
	for _, step := range rule.Steps {
		if normalizeStepType(step.Type) != models.AutomationStepTypeOrganize {
			continue
		}
		if templatesUseContentTokens(step.FolderTemplate, step.NameTemplate) {
			return true
		}
	}

	return false
}

// ruleTokensMayReceivePDF reports whether an organize step with content tokens
// may plan a PDF. A rule watching PDFs does; a rule with an organize step after
// a recipe step is treated conservatively because a recipe output may be a PDF.
func ruleTokensMayReceivePDF(rule models.AutomationRule) bool {
	for index, step := range rule.Steps {
		if normalizeStepType(step.Type) != models.AutomationStepTypeOrganize {
			continue
		}
		if hasPrecedingRecipeStep(rule, index) {
			return true
		}
		if ruleMayReceivePDF(rule) {
			return true
		}
	}

	return false
}

// dependencyErrorFor builds the typed error that blocks enabling a rule. A
// missing recipe dependency names the recipe pipeline; a content dependency
// keeps the condition wording.
func dependencyErrorFor(contentMissing, recipeMissing []string) *models.JobError {
	if len(recipeMissing) == 0 {
		return dependencyError(contentMissing)
	}

	names := make([]string, 0, len(contentMissing)+len(recipeMissing))
	seen := make(map[string]struct{}, len(contentMissing)+len(recipeMissing))
	for _, binary := range append(append([]string{}, contentMissing...), recipeMissing...) {
		if _, exists := seen[binary]; exists {
			continue
		}
		seen[binary] = struct{}{}
		names = append(names, binary)
	}

	return models.NewCanonicalJobError(
		"AUTOMATION_DEPENDENCY_MISSING",
		fmt.Sprintf(
			"This rule needs %s to run its recipe, but it is not installed. Install it from Settings → Tools & Models before enabling the rule.",
			strings.Join(names, " and "),
		),
		map[string]any{"binaries": names},
	)
}

// ruleMayReceivePDF reports whether a rule can ever see a PDF. A rule with no
// recipe steps and no extensions accepts every file, so it is included.
func ruleMayReceivePDF(rule models.AutomationRule) bool {
	if len(rule.Extensions) == 0 {
		return !ruleHasRecipeStep(rule)
	}
	for _, extension := range rule.Extensions {
		if normalizeExtension(extension) == "pdf" {
			return true
		}
	}

	return false
}

// dependencyError builds the typed error every missing content dependency
// reports. It is a RUNTIME_DEP_MISSING canonical error, never a silent
// no-match.
func dependencyError(binaries []string) *models.JobError {
	names := strings.Join(binaries, " and ")
	message := fmt.Sprintf(
		"This rule needs %s to evaluate its content conditions or naming tokens, but it is not installed. Install it from Settings → Tools & Models or remove the condition or token.",
		names,
	)

	return models.NewCanonicalJobError(
		"AUTOMATION_DEPENDENCY_MISSING",
		message,
		map[string]any{"binaries": binaries},
	)
}

// evaluate applies the conditions in cost order: path filters already ran, so
// size is checked first, then the cheap PDF text layer, then OCR.
//
// A condition that does not apply to a file (a PNG with a document text
// condition, a file with no text layer) is a no-match. Only a missing binary
// referenced by an active condition is an error.
func (e contentEvaluator) evaluate(
	ctx context.Context,
	rule models.AutomationRule,
	path string,
	info os.FileInfo,
) (bool, *models.JobError) {
	return e.evaluateWithCache(ctx, rule, path, info, nil)
}

// evaluateWithCache is evaluate with an optional per-run extraction cache. The
// same cache is shared with organize content tokens and across every organize
// step of one run so OCR never runs twice for the same file.
func (e contentEvaluator) evaluateWithCache(
	ctx context.Context,
	rule models.AutomationRule,
	path string,
	info os.FileInfo,
	cache *contentCache,
) (bool, *models.JobError) {
	if err := ctx.Err(); err != nil {
		return false, nil
	}
	if info == nil {
		return false, nil
	}

	size := info.Size()
	if rule.MinSizeBytes > 0 && size < rule.MinSizeBytes {
		return false, nil
	}
	if rule.MaxSizeBytes > 0 && size > rule.MaxSizeBytes {
		return false, nil
	}

	extension := normalizeExtension(filepath.Ext(path))

	if len(rule.DocumentTextContains) > 0 {
		// The condition is PDF-only. Any other file simply does not match.
		if extension != "pdf" {
			return false, nil
		}
		if !e.available(contentPDFTextBinary) {
			return false, dependencyError([]string{contentPDFTextBinary})
		}
		text, ok := cache.documentText(ctx, e, path)
		if !ok {
			return false, nil
		}
		if !containsAllFold(text, rule.DocumentTextContains) {
			return false, nil
		}
	}

	if len(rule.OCRTextContains) > 0 {
		text, ok, jobErr := cache.ocrText(ctx, e, path, extension)
		if jobErr != nil {
			return false, jobErr
		}
		if !ok {
			return false, nil
		}
		if !containsAllFold(text, rule.OCRTextContains) {
			return false, nil
		}
	}

	return true, nil
}

// cachedTextResult stores one extraction attempt for a single file path.
type cachedTextResult struct {
	text   string
	ok     bool
	jobErr *models.JobError
}

// contentCache memoizes document-text and OCR extraction for one run or one
// preview scan. A nil cache behaves like no cache.
type contentCache struct {
	mu       sync.Mutex
	document map[string]cachedTextResult
	ocr      map[string]cachedTextResult
}

func newContentCache(contentEvaluator) *contentCache {
	return &contentCache{
		document: make(map[string]cachedTextResult),
		ocr:      make(map[string]cachedTextResult),
	}
}

func (c *contentCache) documentText(ctx context.Context, e contentEvaluator, path string) (string, bool) {
	if c == nil {
		return e.documentText(ctx, path)
	}
	key := filepath.Clean(path)

	c.mu.Lock()
	if cached, found := c.document[key]; found {
		c.mu.Unlock()

		return cached.text, cached.ok
	}
	c.mu.Unlock()

	text, ok := e.documentText(ctx, path)
	c.mu.Lock()
	c.document[key] = cachedTextResult{text: text, ok: ok}
	c.mu.Unlock()

	return text, ok
}

// carryOver copies cached extraction results when a step moves or renames a
// file, so later organize steps in the same run reuse the extraction instead of
// running pdftotext or OCR again.
func (c *contentCache) carryOver(from, to string) {
	if c == nil {
		return
	}
	cleanFrom := filepath.Clean(from)
	cleanTo := filepath.Clean(to)
	if cleanFrom == cleanTo {
		return
	}
	extension := normalizeExtension(filepath.Ext(cleanFrom))

	c.mu.Lock()
	defer c.mu.Unlock()
	if cached, ok := c.document[cleanFrom]; ok {
		c.document[cleanTo] = cached
	}
	if cached, ok := c.ocr[cleanFrom+"\x00"+extension]; ok {
		c.ocr[cleanTo+"\x00"+extension] = cached
	}
}

func (c *contentCache) ocrText(
	ctx context.Context,
	e contentEvaluator,
	path, extension string,
) (string, bool, *models.JobError) {
	if c == nil {
		return e.ocrText(ctx, path, extension)
	}
	key := filepath.Clean(path) + "\x00" + extension

	c.mu.Lock()
	if cached, found := c.ocr[key]; found {
		c.mu.Unlock()

		return cached.text, cached.ok, cached.jobErr
	}
	c.mu.Unlock()

	text, ok, jobErr := e.ocrText(ctx, path, extension)
	c.mu.Lock()
	c.ocr[key] = cachedTextResult{text: text, ok: ok, jobErr: jobErr}
	c.mu.Unlock()

	return text, ok, jobErr
}

// contentTokenValues holds the bounded values derived from extracted text.
type contentTokenValues struct {
	docTitle  string
	docDate   string
	firstLine string
}

// contentTokens extracts the document text or OCR text for one file and
// derives the bounded content tokens. A missing binary referenced by the
// extraction is a typed dependency error; a file with no extractable text
// returns empty values so token rendering falls back safely.
func (e contentEvaluator) contentTokens(
	ctx context.Context,
	path, extension string,
	cache *contentCache,
) (contentTokenValues, *models.JobError) {
	if err := ctx.Err(); err != nil {
		return contentTokenValues{}, nil
	}

	text, jobErr := e.tokenSourceText(ctx, path, extension, cache)
	if jobErr != nil {
		return contentTokenValues{}, jobErr
	}

	return parseContentTokens(text), nil
}

// tokenSourceText reads the best available text for content tokens: the PDF
// text layer with pdftotext, falling back to OCR for scanned PDFs, and OCR for
// images. Other file types have no extractable text.
func (e contentEvaluator) tokenSourceText(
	ctx context.Context,
	path, extension string,
	cache *contentCache,
) (string, *models.JobError) {
	switch {
	case extension == "pdf":
		if !e.available(contentPDFTextBinary) {
			return "", dependencyError([]string{contentPDFTextBinary})
		}
		text, ok := cache.documentText(ctx, e, path)
		if ok && strings.TrimSpace(text) != "" {
			return text, nil
		}

		missing := make([]string, 0, 2)
		if !e.available(contentOCRBinary) {
			missing = append(missing, contentOCRBinary)
		}
		if !e.available(contentPDFRasterBinary) {
			missing = append(missing, contentPDFRasterBinary)
		}
		if len(missing) > 0 {
			return "", dependencyError(missing)
		}
		ocr, ok, jobErr := cache.ocrText(ctx, e, path, extension)
		if jobErr != nil {
			return "", jobErr
		}
		if !ok {
			return "", nil
		}

		return ocr, nil

	case ocrImageExtension(extension):
		if !e.available(contentOCRBinary) {
			return "", dependencyError([]string{contentOCRBinary})
		}
		text, ok, jobErr := cache.ocrText(ctx, e, path, extension)
		if jobErr != nil {
			return "", jobErr
		}
		if !ok {
			return "", nil
		}

		return text, nil

	default:
		return "", nil
	}
}

var (
	isoDatePattern = regexp.MustCompile(`\b(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})\b`)
	dmyDatePattern = regexp.MustCompile(`\b(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})\b`)
)

// parseContentTokens derives the bounded title, first line and normalized date
// from the start of the extracted text. Only the first contentTokenScanBytes
// bytes are inspected so the work stays bounded for very large documents.
func parseContentTokens(raw string) contentTokenValues {
	text := raw
	if len(text) > contentTokenScanBytes {
		text = strings.ToValidUTF8(text[:contentTokenScanBytes], "")
	}
	text = strings.ReplaceAll(text, "\f", "\n")

	values := contentTokenValues{}
	for _, line := range strings.Split(text, "\n") {
		collapsed := strings.Join(strings.Fields(line), " ")
		if collapsed == "" {
			continue
		}
		values.firstLine = sanitizeContentToken(collapsed)
		values.docTitle = values.firstLine
		break
	}
	values.docDate = firstNormalizedDate(text)

	return values
}

func sanitizeContentToken(value string) string {
	trimmed := strings.Join(strings.Fields(value), " ")
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) > maxContentTokenRunes {
		trimmed = string(runes[:maxContentTokenRunes])
	}

	return fsx.SanitizeBaseName(trimmed)
}

type dateCandidate struct {
	index int
	year  int
	month int
	day   int
}

// firstNormalizedDate finds the earliest recognizable date in the text and
// returns it as YYYY-MM-DD. ISO-like dates win ties; day-first is the default
// for ambiguous numeric dates unless one component proves it is month-first.
func firstNormalizedDate(text string) string {
	candidates := make([]dateCandidate, 0, 4)
	for _, match := range isoDatePattern.FindAllStringSubmatchIndex(text, -1) {
		year := atoiSubmatch(text, match, 2)
		month := atoiSubmatch(text, match, 4)
		day := atoiSubmatch(text, match, 6)
		candidates = append(candidates, dateCandidate{index: match[0], year: year, month: month, day: day})
	}
	for _, match := range dmyDatePattern.FindAllStringSubmatchIndex(text, -1) {
		first := atoiSubmatch(text, match, 2)
		second := atoiSubmatch(text, match, 4)
		year := atoiSubmatch(text, match, 6)
		day, month := first, second
		switch {
		case first > 12 && second <= 12:
			day, month = first, second
		case second > 12 && first <= 12:
			month, day = first, second
		}
		candidates = append(candidates, dateCandidate{index: match[0], year: year, month: month, day: day})
	}
	sort.SliceStable(candidates, func(left, right int) bool {
		return candidates[left].index < candidates[right].index
	})
	for _, candidate := range candidates {
		if normalized, ok := normalizeDate(candidate.year, candidate.month, candidate.day); ok {
			return normalized
		}
	}

	return ""
}

func atoiSubmatch(text string, indices []int, group int) int {
	if group+1 >= len(indices) {
		return 0
	}
	start, end := indices[group], indices[group+1]
	if start < 0 || end < 0 || start > end || end > len(text) {
		return 0
	}
	value, _ := strconv.Atoi(text[start:end])

	return value
}

func normalizeDate(year, month, day int) (string, bool) {
	if year < 1000 || year > 9999 || month < 1 || month > 12 || day < 1 || day > 31 {
		return "", false
	}
	parsed := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if parsed.Year() != year || int(parsed.Month()) != month || parsed.Day() != day {
		return "", false
	}

	return parsed.Format("2006-01-02"), true
}

// documentText reads a PDF text layer with pdftotext. A command failure means
// the condition cannot be evaluated and is reported as no text, not an error.
func (e contentEvaluator) documentText(ctx context.Context, path string) (string, bool) {
	output, err := e.resolveRunner().Output(ctx, contentPDFTextBinary, []string{
		"-layout", "-enc", "UTF-8", path, "-",
	})
	if err != nil {
		return "", false
	}

	return string(output), true
}

// ocrText recognizes a PDF or image with tesseract. PDFs are rasterized first,
// and at most maxOCRConditionPages pages are read. An unsupported file type, a
// failed command or unreadable output are no-match outcomes.
func (e contentEvaluator) ocrText(
	ctx context.Context,
	path string,
	extension string,
) (string, bool, *models.JobError) {
	if extension != "pdf" && !ocrImageExtension(extension) {
		return "", false, nil
	}
	if !e.available(contentOCRBinary) {
		return "", false, dependencyError([]string{contentOCRBinary})
	}

	language, languageErr := e.ocrLanguage(ctx)
	if languageErr != nil {
		return "", false, languageErr
	}

	if extension != "pdf" {
		tempDir, err := os.MkdirTemp("", contentTempDirPattern)
		if err != nil {
			return "", false, nil
		}
		defer func() { _ = os.RemoveAll(tempDir) }()

		text, ok := e.ocrImage(ctx, path, language, tempDir, "image")

		return text, ok, nil
	}

	if !e.available(contentPDFRasterBinary) {
		return "", false, dependencyError([]string{contentPDFRasterBinary})
	}

	tempDir, err := os.MkdirTemp("", contentTempDirPattern)
	if err != nil {
		return "", false, nil
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	prefix := filepath.Join(tempDir, "page")
	_, rasterErr := e.resolveRunner().Output(ctx, contentPDFRasterBinary, []string{
		"-r", strconv.Itoa(ocrConditionDPI),
		"-png",
		"-f", "1",
		"-l", strconv.Itoa(maxOCRConditionPages),
		path,
		prefix,
	})
	if rasterErr != nil {
		return "", false, nil
	}

	images, collectErr := collectOCRPageImages(tempDir)
	if collectErr != nil || len(images) == 0 {
		return "", false, nil
	}
	if len(images) > maxOCRConditionPages {
		images = images[:maxOCRConditionPages]
	}

	texts := make([]string, 0, len(images))
	for index, image := range images {
		if err := ctx.Err(); err != nil {
			return "", false, nil
		}
		text, ok := e.ocrImage(ctx, image, language, tempDir, fmt.Sprintf("text-%d", index+1))
		if !ok {
			return "", false, nil
		}
		texts = append(texts, text)
	}

	return strings.Join(texts, "\f"), true, nil
}

// ocrLanguage asks tesseract which languages are installed and picks eng, then
// spa, then the first one. Missing language data is a dependency problem, not a
// no-match: OCR cannot run at all.
func (e contentEvaluator) ocrLanguage(ctx context.Context) (string, *models.JobError) {
	output, err := e.resolveRunner().Output(ctx, contentOCRBinary, []string{"--list-langs"})
	if err != nil {
		return "", dependencyError([]string{contentOCRBinary + " language data"})
	}

	languages := parseOCRLanguages(string(output))
	if len(languages) == 0 {
		return "", dependencyError([]string{contentOCRBinary + " language data"})
	}
	for _, preferred := range []string{"eng", "spa"} {
		for _, installed := range languages {
			if installed == preferred {
				return preferred, nil
			}
		}
	}

	return languages[0], nil
}

// ocrImage recognizes one image. Tesseract writes its text next to the base
// path, which always lives in the caller's temporary directory, never next to
// the watched source.
func (e contentEvaluator) ocrImage(
	ctx context.Context,
	imagePath string,
	language string,
	tempDir string,
	name string,
) (string, bool) {
	base := filepath.Join(tempDir, name)
	_, err := e.resolveRunner().Output(ctx, contentOCRBinary, []string{
		imagePath,
		base,
		"-l", language,
		"--dpi", strconv.Itoa(ocrConditionDPI),
		"txt",
	})
	if err != nil {
		return "", false
	}

	data, err := os.ReadFile(base + ".txt")
	if err != nil {
		return "", false
	}

	return string(data), true
}

// parseOCRLanguages reads `tesseract --list-langs`: the header is skipped, osd
// is excluded (script detection, not a language), and the list is deduped and
// sorted.
func parseOCRLanguages(payload string) []string {
	languages := make([]string, 0, 8)
	seen := make(map[string]struct{}, 8)
	for _, line := range strings.Split(payload, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasSuffix(trimmed, ":") || strings.Contains(strings.ToLower(trimmed), "available languages") {
			continue
		}
		if trimmed == "osd" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		languages = append(languages, trimmed)
	}
	sort.Strings(languages)

	return languages
}

// collectOCRPageImages returns the rasterized pages in page order. pdftoppm
// names them page-1.png, page-01.png and so on, so the number is parsed instead
// of sorting the names lexically.
func collectOCRPageImages(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	type pageImage struct {
		path   string
		number int
	}
	images := make([]pageImage, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, "page-") || !strings.EqualFold(filepath.Ext(name), ".png") {
			continue
		}
		raw := strings.TrimSuffix(strings.TrimPrefix(name, "page-"), filepath.Ext(name))
		number, parseErr := strconv.Atoi(raw)
		if parseErr != nil {
			continue
		}
		images = append(images, pageImage{path: filepath.Join(dir, name), number: number})
	}
	sort.Slice(images, func(left, right int) bool { return images[left].number < images[right].number })

	paths := make([]string, len(images))
	for index, image := range images {
		paths[index] = image.path
	}

	return paths, nil
}

func ocrImageExtension(extension string) bool {
	switch extension {
	case "png", "jpg", "jpeg", "gif", "webp", "bmp", "tif", "tiff":
		return true
	default:
		return false
	}
}

func containsAllFold(text string, needles []string) bool {
	haystack := strings.ToLower(text)
	for _, needle := range needles {
		if !strings.Contains(haystack, strings.ToLower(needle)) {
			return false
		}
	}

	return true
}

// normalizeContentConditions trims, dedupes and validates the content fields.
// Invalid caps and size bounds are rejected at save time so a rule that can
// never behave as written is visible before it is enabled.
func normalizeContentConditions(rule models.AutomationRule) (models.AutomationRule, *models.JobError) {
	documentText, jobErr := normalizeConditionEntries(rule.DocumentTextContains, "document text")
	if jobErr != nil {
		return rule, jobErr
	}
	ocrText, jobErr := normalizeConditionEntries(rule.OCRTextContains, "OCR text")
	if jobErr != nil {
		return rule, jobErr
	}

	if rule.MinSizeBytes < 0 || rule.MaxSizeBytes < 0 {
		return rule, automationError(
			"AUTOMATION_RULE_SIZE_INVALID",
			"File size conditions cannot be negative.",
		)
	}
	if rule.MinSizeBytes > 0 && rule.MaxSizeBytes > 0 && rule.MinSizeBytes > rule.MaxSizeBytes {
		return rule, automationError(
			"AUTOMATION_RULE_SIZE_INVALID",
			"The minimum file size cannot be larger than the maximum file size.",
		)
	}

	rule.DocumentTextContains = documentText
	rule.OCRTextContains = ocrText

	return rule, nil
}

// normalizeConditionEntries enforces the per-kind caps: at most three entries,
// each at most 2,000 characters. Empty entries are dropped and duplicates are
// removed case-insensitively while keeping the first spelling.
func normalizeConditionEntries(values []string, label string) ([]string, *models.JobError) {
	normalized := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		condition := strings.TrimSpace(value)
		if condition == "" {
			continue
		}
		if utf8.RuneCountInString(condition) > maxContentConditionRunes {
			return nil, automationError(
				"AUTOMATION_RULE_CONDITION_TOO_LONG",
				fmt.Sprintf(
					"Each %s condition can have at most %d characters.",
					label,
					maxContentConditionRunes,
				),
			)
		}
		key := strings.ToLower(condition)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, condition)
	}

	if len(normalized) > maxContentConditions {
		return nil, automationError(
			"AUTOMATION_RULE_CONDITION_LIMIT",
			fmt.Sprintf(
				"A rule can have at most %d %s conditions.",
				maxContentConditions,
				label,
			),
		)
	}

	return normalized, nil
}
