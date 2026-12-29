package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/outputplan"
	"fileforge-desktop/internal/platform/fsx"
)

const (
	joinMaxParts         = 10_000
	joinMaxManifestBytes = 8 << 20

	joinOutputKindFile = "file"

	// ErrorCodeJoin* are the stable detail codes of the join tool.
	ErrorCodeJoinInputRequired      = "FILES_JOIN_INPUT_REQUIRED"
	ErrorCodeJoinInputNotFound      = "FILES_JOIN_INPUT_NOT_FOUND"
	ErrorCodeJoinInputSymlink       = "FILES_JOIN_INPUT_SYMLINK"
	ErrorCodeJoinInputDirectory     = "FILES_JOIN_INPUT_DIRECTORY"
	ErrorCodeJoinInputNotRegular    = "FILES_JOIN_INPUT_NOT_REGULAR"
	ErrorCodeJoinInputInvalid       = "FILES_JOIN_INPUT_INVALID"
	ErrorCodeJoinOptionInvalid      = "FILES_JOIN_OPTION_INVALID"
	ErrorCodeJoinOutputDirInvalid   = "FILES_JOIN_OUTPUT_DIR_INVALID"
	ErrorCodeJoinOutputExists       = "FILES_JOIN_OUTPUT_EXISTS"
	ErrorCodeJoinPartMissing        = "FILES_JOIN_PART_MISSING"
	ErrorCodeJoinPartsNonContiguous = "FILES_JOIN_PARTS_NON_CONTIGUOUS"
	ErrorCodeJoinPartsLimit         = "FILES_JOIN_PARTS_LIMIT"
	ErrorCodeJoinManifestInvalid    = "FILES_JOIN_MANIFEST_INVALID"
	ErrorCodeJoinManifestMismatch   = "FILES_JOIN_MANIFEST_MISMATCH"
	ErrorCodeJoinSizeMismatch       = "FILES_JOIN_SIZE_MISMATCH"
	ErrorCodeJoinHashMismatch       = "FILES_JOIN_HASH_MISMATCH"
	ErrorCodeJoinReadFailed         = "FILES_JOIN_READ_FAILED"
	ErrorCodeJoinWriteFailed        = "FILES_JOIN_WRITE_FAILED"
	ErrorCodeJoinExecution          = "FILES_JOIN_EXECUTION"
	ErrorCodeJoinVerifyFailed       = "FILES_JOIN_VERIFY_FAILED"
	ErrorCodeJoinCancelled          = "FILES_JOIN_CANCELLED"
)

// JoinError is the typed failure shape the join tool maps to a JobError.
type JoinError struct {
	Code    string
	Message string
	Details map[string]any
}

func (e *JoinError) Error() string {
	if e == nil {
		return ""
	}

	return e.Message
}

func joinError(code, message string, details map[string]any) *JoinError {
	return &JoinError{Code: code, Message: message, Details: details}
}

func joinJobError(err *JoinError) *models.JobError {
	if err == nil {
		return nil
	}

	return models.NewCanonicalJobError(err.Code, err.Message, err.Details)
}

type joinRequest struct {
	inputPath string
	outputDir string
}

type joinPart struct {
	name      string
	path      string
	index     int
	sizeBytes int64
}

type joinResolution struct {
	inputPath    string
	dir          string
	stem         string
	parts        []joinPart
	manifest     *SplitManifest
	manifestPath string
	outputName   string
	totalSize    int64
	perm         os.FileMode
	warnings     []string
}

// parseSplitPartFileName parses `<stem>.partNNN`, the exact name shape split
// writes. The index is 1-based and must be positive.
func parseSplitPartFileName(name string) (stem string, index int, ok bool) {
	position := strings.LastIndex(name, splitPartMarker)
	if position <= 0 {
		return "", 0, false
	}
	digits := name[position+len(splitPartMarker):]
	if digits == "" {
		return "", 0, false
	}
	for _, char := range digits {
		if char < '0' || char > '9' {
			return "", 0, false
		}
	}
	parsed, err := strconv.Atoi(digits)
	if err != nil || parsed <= 0 {
		return "", 0, false
	}

	return name[:position], parsed, true
}

func joinRequestFrom(req models.JobRequest) (joinRequest, *JoinError) {
	if strings.TrimSpace(req.Mode) != "single" {
		return joinRequest{}, joinError(
			ErrorCodeJoinOptionInvalid,
			"a join job joins one part set and runs in single mode",
			map[string]any{"mode": req.Mode},
		)
	}
	if len(req.InputPaths) != 1 {
		return joinRequest{}, joinError(
			ErrorCodeJoinInputRequired,
			"exactly 1 part file is required",
			map[string]any{"count": len(req.InputPaths)},
		)
	}
	inputPath := strings.TrimSpace(req.InputPaths[0])
	if inputPath == "" {
		return joinRequest{}, joinError(ErrorCodeJoinInputRequired, "inputPath is required", nil)
	}

	outputDir := strings.TrimSpace(req.OutputDir)
	if outputDir == "" {
		outputDir = optionString(req.Options, "outputDir")
	}
	if outputDir != "" {
		outputDir = filepath.Clean(outputDir)
	}

	return joinRequest{inputPath: inputPath, outputDir: outputDir}, nil
}

// resolveJoin discovers the sibling parts and validates the optional manifest
// without writing anything.
func resolveJoin(inputPath string) (joinResolution, *JoinError) {
	info, err := os.Lstat(inputPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return joinResolution{}, joinError(
				ErrorCodeJoinInputNotFound,
				fmt.Sprintf("%s was not found", filepath.Base(inputPath)),
				map[string]any{"inputPath": inputPath},
			)
		}

		return joinResolution{}, joinError(
			ErrorCodeJoinInputInvalid,
			fmt.Sprintf("%s could not be accessed", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath, "reason": err.Error()},
		)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return joinResolution{}, joinError(
			ErrorCodeJoinInputSymlink,
			fmt.Sprintf("%s is a symbolic link; join refuses to follow links", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}
	if info.IsDir() {
		return joinResolution{}, joinError(
			ErrorCodeJoinInputDirectory,
			fmt.Sprintf("%s is a directory; join only accepts part files", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}
	if !info.Mode().IsRegular() {
		return joinResolution{}, joinError(
			ErrorCodeJoinInputNotRegular,
			fmt.Sprintf("%s is not a regular file", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}

	dir := filepath.Dir(inputPath)
	stem, _, parsed := parseSplitPartFileName(filepath.Base(inputPath))
	if !parsed {
		return joinResolution{}, joinError(
			ErrorCodeJoinInputInvalid,
			fmt.Sprintf("%s is not a .partNNN split file", filepath.Base(inputPath)),
			map[string]any{"inputPath": inputPath},
		)
	}

	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		return joinResolution{}, joinError(
			ErrorCodeJoinReadFailed,
			fmt.Sprintf("%s could not be read", filepath.Base(dir)),
			map[string]any{"inputPath": inputPath, "reason": readErr.Error()},
		)
	}

	candidates := make([]joinPart, 0, 4)
	for _, entry := range entries {
		entryName := entry.Name()
		entryStem, entryIndex, ok := parseSplitPartFileName(entryName)
		if !ok || entryStem != stem {
			continue
		}
		candidates = append(candidates, joinPart{
			name:  entryName,
			path:  filepath.Join(dir, entryName),
			index: entryIndex,
		})
	}
	if len(candidates) == 0 {
		return joinResolution{}, joinError(
			ErrorCodeJoinPartMissing,
			fmt.Sprintf("%s was not found", splitPartName(stem, 1, 3)),
			map[string]any{"inputPath": inputPath, "missingIndex": 1},
		)
	}

	// Insertion sort keeps this dependency-free while ordering by numeric index
	// and then by name for a stable duplicate diagnostic.
	for i := 1; i < len(candidates); i++ {
		for j := i; j > 0; j-- {
			left, right := candidates[j-1], candidates[j]
			if left.index < right.index || (left.index == right.index && left.name <= right.name) {
				break
			}
			candidates[j-1], candidates[j] = right, left
		}
	}
	if candidates[0].index != 1 {
		return joinResolution{}, joinError(
			ErrorCodeJoinPartMissing,
			fmt.Sprintf("%s was not found; join needs the first part", splitPartName(stem, 1, 3)),
			map[string]any{"inputPath": inputPath, "missingIndex": 1, "foundIndex": candidates[0].index},
		)
	}
	for offset, part := range candidates {
		expected := offset + 1
		if part.index != expected {
			return joinResolution{}, joinError(
				ErrorCodeJoinPartsNonContiguous,
				fmt.Sprintf("part numbering is not contiguous: expected part %d, found %s", expected, part.name),
				map[string]any{"inputPath": inputPath, "expectedIndex": expected, "foundIndex": part.index, "foundPart": part.name},
			)
		}
	}
	if len(candidates) > joinMaxParts {
		return joinResolution{}, joinError(
			ErrorCodeJoinPartsLimit,
			fmt.Sprintf("a join job accepts at most %d parts", joinMaxParts),
			map[string]any{"count": len(candidates), "limit": joinMaxParts},
		)
	}

	parts := make([]joinPart, 0, len(candidates))
	var totalSize int64
	for _, candidate := range candidates {
		partInfo, statErr := os.Lstat(candidate.path)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				return joinResolution{}, joinError(
					ErrorCodeJoinPartMissing,
					fmt.Sprintf("%s was not found", candidate.name),
					map[string]any{"inputPath": inputPath, "part": candidate.path, "missingIndex": candidate.index},
				)
			}
			return joinResolution{}, joinError(
				ErrorCodeJoinReadFailed,
				fmt.Sprintf("%s could not be read", candidate.name),
				map[string]any{"inputPath": inputPath, "part": candidate.path, "reason": statErr.Error()},
			)
		}
		if partInfo.Mode()&os.ModeSymlink != 0 {
			return joinResolution{}, joinError(
				ErrorCodeJoinInputSymlink,
				fmt.Sprintf("%s is a symbolic link; join refuses to follow links", candidate.name),
				map[string]any{"inputPath": inputPath, "part": candidate.path},
			)
		}
		if partInfo.IsDir() {
			return joinResolution{}, joinError(
				ErrorCodeJoinInputDirectory,
				fmt.Sprintf("%s is a directory, not a part file", candidate.name),
				map[string]any{"inputPath": inputPath, "part": candidate.path},
			)
		}
		if !partInfo.Mode().IsRegular() {
			return joinResolution{}, joinError(
				ErrorCodeJoinInputNotRegular,
				fmt.Sprintf("%s is not a regular file", candidate.name),
				map[string]any{"inputPath": inputPath, "part": candidate.path},
			)
		}
		candidate.sizeBytes = partInfo.Size()
		totalSize += candidate.sizeBytes
		parts = append(parts, candidate)
	}

	resolution := joinResolution{
		inputPath:    inputPath,
		dir:          dir,
		stem:         stem,
		parts:        parts,
		manifestPath: filepath.Join(dir, splitManifestName(stem)),
		totalSize:    totalSize,
		perm:         stageFilePermissions(info),
	}

	manifest, manifestErr := readJoinManifest(resolution.manifestPath)
	if manifestErr != nil {
		return joinResolution{}, manifestErr
	}
	if manifest != nil {
		if mismatchErr := validateJoinManifestAgainstParts(*manifest, parts, stem); mismatchErr != nil {
			return joinResolution{}, mismatchErr
		}
		resolution.manifest = manifest
		resolution.totalSize = manifest.SizeBytes
	}

	resolution.outputName = joinOutputName(resolution)
	if manifest != nil {
		sanitized := fsx.SanitizeBaseName(manifest.OriginalName)
		if sanitized != strings.TrimSpace(manifest.OriginalName) {
			resolution.warnings = append(resolution.warnings, fmt.Sprintf(
				"The manifest file name was sanitized to %s.", resolution.outputName,
			))
		}
	} else {
		resolution.warnings = append(resolution.warnings,
			"No manifest was found; the output name comes from the part names and no SHA-256 check is available.",
		)
	}

	return resolution, nil
}

func joinOutputName(resolution joinResolution) string {
	if resolution.manifest != nil {
		if sanitized := fsx.SanitizeBaseName(resolution.manifest.OriginalName); sanitized != "" {
			return sanitized
		}
	}
	if sanitized := fsx.SanitizeBaseName(resolution.stem); sanitized != "" {
		return sanitized
	}

	return "file"
}

func readJoinManifest(manifestPath string) (*SplitManifest, *JoinError) {
	info, err := os.Lstat(manifestPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}

		return nil, joinError(
			ErrorCodeJoinManifestInvalid,
			fmt.Sprintf("%s could not be read", filepath.Base(manifestPath)),
			map[string]any{"manifestPath": manifestPath, "reason": err.Error()},
		)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, joinError(
			ErrorCodeJoinManifestInvalid,
			fmt.Sprintf("%s is a symbolic link, not a manifest file", filepath.Base(manifestPath)),
			map[string]any{"manifestPath": manifestPath},
		)
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		return nil, joinError(
			ErrorCodeJoinManifestInvalid,
			fmt.Sprintf("%s is not a manifest file", filepath.Base(manifestPath)),
			map[string]any{"manifestPath": manifestPath},
		)
	}
	if info.Size() > joinMaxManifestBytes {
		return nil, joinError(
			ErrorCodeJoinManifestInvalid,
			fmt.Sprintf("%s is too large to be a parts manifest", filepath.Base(manifestPath)),
			map[string]any{"manifestPath": manifestPath, "sizeBytes": info.Size(), "limitBytes": joinMaxManifestBytes},
		)
	}

	data, readErr := os.ReadFile(manifestPath)
	if readErr != nil {
		return nil, joinError(
			ErrorCodeJoinManifestInvalid,
			fmt.Sprintf("%s could not be read", filepath.Base(manifestPath)),
			map[string]any{"manifestPath": manifestPath, "reason": readErr.Error()},
		)
	}
	manifest, parseErr := parseSplitManifest(data)
	if parseErr != nil {
		return nil, joinError(
			ErrorCodeJoinManifestInvalid,
			fmt.Sprintf("%s is not a valid parts manifest", filepath.Base(manifestPath)),
			map[string]any{"manifestPath": manifestPath, "reason": parseErr.Error()},
		)
	}

	return &manifest, nil
}

func validateJoinManifestAgainstParts(manifest SplitManifest, parts []joinPart, stem string) *JoinError {
	if manifest.PartCount != len(parts) || len(manifest.Parts) != len(parts) {
		return joinError(
			ErrorCodeJoinManifestMismatch,
			fmt.Sprintf("the manifest expects %d parts, but %d part files were found", manifest.PartCount, len(parts)),
			map[string]any{
				"expectedPartCount": manifest.PartCount,
				"actualPartCount":   len(parts),
				"stem":              stem,
			},
		)
	}
	for offset, part := range parts {
		expected := manifest.Parts[offset]
		if expected.Name != part.name {
			return joinError(
				ErrorCodeJoinManifestMismatch,
				fmt.Sprintf("the manifest expects %s, but the folder has %s", expected.Name, part.name),
				map[string]any{
					"index":        offset + 1,
					"expectedName": expected.Name,
					"actualName":   part.name,
				},
			)
		}
		if expected.SizeBytes != part.sizeBytes {
			return joinError(
				ErrorCodeJoinManifestMismatch,
				fmt.Sprintf("%s has %d bytes, but the manifest expects %d", part.name, part.sizeBytes, expected.SizeBytes),
				map[string]any{
					"index":         offset + 1,
					"part":          part.name,
					"expectedBytes": expected.SizeBytes,
					"actualBytes":   part.sizeBytes,
				},
			)
		}
	}

	return nil
}

func joinPlan(req models.JobRequest) (models.PlanJobResponse, *models.JobError) {
	plan := models.PlanJobResponse{Outputs: []models.PlannedOutput{}}

	parsed, parseErr := joinRequestFrom(req)
	if parseErr != nil {
		return joinPlanFailure(plan, joinJobError(parseErr))
	}
	if parsed.outputDir != "" {
		if dirErr := joinValidateOutputDir(parsed.outputDir); dirErr != nil {
			return joinPlanFailure(plan, joinJobError(dirErr))
		}
	}

	resolution, resolveErr := resolveJoin(parsed.inputPath)
	if resolveErr != nil {
		return joinPlanFailure(plan, joinJobError(resolveErr))
	}

	targetDir := parsed.outputDir
	if targetDir == "" {
		targetDir = resolution.dir
	}
	targetDir = filepath.Clean(targetDir)
	if parsed.outputDir == "" {
		if dirErr := joinValidateOutputDir(targetDir); dirErr != nil {
			return joinPlanFailure(plan, joinJobError(dirErr))
		}
	}

	used := make(map[string]struct{}, len(resolution.parts)+2)
	outputplan.MarkUsed(used, resolution.inputPath)
	outputplan.MarkUsed(used, resolution.manifestPath)
	for _, part := range resolution.parts {
		outputplan.MarkUsed(used, part.path)
	}

	base, ext := joinOutputBaseExt(resolution.outputName)
	outputPath, adjusted := outputplan.UniqueFilePath(targetDir, base, ext, used)
	planned := models.PlannedOutput{
		InputPath:   parsed.inputPath,
		OutputPath:  outputPath,
		OutputKind:  joinOutputKindFile,
		OutputCount: 1,
		Adjusted:    adjusted,
	}
	warnings := append([]string(nil), resolution.warnings...)
	if adjusted {
		planned.Warnings = append(planned.Warnings, fmt.Sprintf(
			"%s already exists. Saving as %s.",
			resolution.outputName, filepath.Base(outputPath),
		))
		warnings = append(warnings, planned.Warnings...)
	}

	effective := map[string]any{
		"partCount":      len(resolution.parts),
		"totalSizeBytes": resolution.totalSize,
		"outputName":     resolution.outputName,
	}
	if resolution.manifest != nil {
		effective["manifest"] = filepath.Base(resolution.manifestPath)
		effective["sha256"] = resolution.manifest.SHA256
	} else {
		effective["manifest"] = ""
	}
	if parsed.outputDir != "" {
		effective["outputDir"] = parsed.outputDir
	}

	plan.Success = true
	plan.Message = joinPlanMessage(len(resolution.parts), resolution.totalSize, filepath.Base(outputPath))
	plan.Outputs = []models.PlannedOutput{planned}
	plan.Warnings = warnings
	plan.EffectiveOptions = effective

	return plan, nil
}

func joinValidateOutputDir(dir string) *JoinError {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return joinError(
			ErrorCodeJoinOutputDirInvalid,
			fmt.Sprintf("%s is not a usable output folder", filepath.Base(dir)),
			map[string]any{"outputDir": dir},
		)
	}
	if probeErr := fsx.WriteProbe(dir); probeErr != nil {
		return joinError(
			ErrorCodeJoinOutputDirInvalid,
			fmt.Sprintf("%s is not writable", filepath.Base(dir)),
			map[string]any{"outputDir": dir},
		)
	}

	return nil
}

// joinOutputBaseExt splits an output base name into the base and extension
// without the dot, matching outputplan.UniqueFilePath.
func joinOutputBaseExt(name string) (base, ext string) {
	extension := filepath.Ext(name)
	if extension == "" || (strings.HasPrefix(name, ".") && strings.Count(name, ".") == 1) {
		return name, ""
	}
	base = strings.TrimSuffix(name, extension)
	if base == "" {
		return name, ""
	}

	return base, strings.TrimPrefix(extension, ".")
}

func joinPlanMessage(partCount int, totalSize int64, outputName string) string {
	if partCount == 1 {
		return fmt.Sprintf("Ready to join 1 part into %s (%s).", outputName, formatBytesShort(totalSize))
	}

	return fmt.Sprintf("Ready to join %d parts into %s (%s).", partCount, outputName, formatBytesShort(totalSize))
}

func joinPlanFailure(plan models.PlanJobResponse, jobErr *models.JobError) (models.PlanJobResponse, *models.JobError) {
	plan.Success = false
	plan.Message = jobErr.Message
	plan.Error = jobErr

	return plan, jobErr
}

func joinExecutePlan(ctx context.Context, req models.JobRequest, plan models.PlanJobResponse, onProgress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	if _, parseErr := joinRequestFrom(req); parseErr != nil {
		return nil, joinJobError(parseErr)
	}
	if len(plan.Outputs) != 1 || strings.TrimSpace(plan.Outputs[0].OutputPath) == "" || strings.TrimSpace(plan.Outputs[0].InputPath) == "" {
		return nil, joinJobError(joinError(ErrorCodeJoinOptionInvalid, "the plan does not name one output file", nil))
	}

	planned := plan.Outputs[0]
	resolution, resolveErr := resolveJoin(planned.InputPath)
	if resolveErr != nil {
		jobErr := joinJobError(resolveErr)
		return []models.JobResultItem{joinFailureItem(planned.InputPath, planned.OutputPath, nil, jobErr)}, jobErr
	}

	item := executeJoin(ctx, planned.InputPath, planned.OutputPath, resolution, onProgress)
	if item.Error != nil {
		return []models.JobResultItem{item}, item.Error
	}

	return []models.JobResultItem{item}, nil
}

func executeJoin(ctx context.Context, inputPath, outputPath string, resolution joinResolution, onProgress func(models.JobProgress)) models.JobResultItem {
	fail := func(jobErr *models.JobError) models.JobResultItem {
		return joinFailureItem(inputPath, outputPath, nil, jobErr)
	}

	if _, statErr := os.Lstat(outputPath); statErr == nil {
		return fail(joinJobError(joinError(
			ErrorCodeJoinOutputExists,
			fmt.Sprintf("%s already exists; nothing was overwritten", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath},
		)))
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fail(joinJobError(joinError(
			ErrorCodeJoinOutputDirInvalid,
			fmt.Sprintf("%s is not a usable output folder", filepath.Base(filepath.Dir(outputPath))),
			map[string]any{"outputPath": outputPath, "reason": statErr.Error()},
		)))
	}

	targetDir := filepath.Dir(outputPath)
	staged, createErr := os.CreateTemp(targetDir, ".fileforge-join-*.tmp")
	if createErr != nil {
		return fail(joinJobError(joinError(
			ErrorCodeJoinOutputDirInvalid,
			fmt.Sprintf("%s is not a writable output folder", filepath.Base(targetDir)),
			map[string]any{"outputPath": outputPath, "reason": createErr.Error()},
		)))
	}
	stagedPath := staged.Name()
	stagedClosed := false
	stagedPublished := false
	cleanupStaged := func() {
		if !stagedClosed {
			_ = staged.Close()
			stagedClosed = true
		}
		if !stagedPublished {
			_ = os.Remove(stagedPath)
		}
	}
	defer cleanupStaged()

	hasher := sha256.New()
	buffer := make([]byte, splitCopyBufferBytes)
	total := int64(0)
	for index, part := range resolution.parts {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fail(joinJobError(joinError(ErrorCodeJoinCancelled, ctxErr.Error(), map[string]any{"inputPath": inputPath})))
		}

		partInfo, statErr := os.Lstat(part.path)
		if statErr != nil {
			if errors.Is(statErr, os.ErrNotExist) {
				return fail(joinJobError(joinError(
					ErrorCodeJoinPartMissing,
					fmt.Sprintf("%s was not found", part.name),
					map[string]any{"inputPath": inputPath, "part": part.name},
				)))
			}
			return fail(joinJobError(joinError(
				ErrorCodeJoinReadFailed,
				fmt.Sprintf("%s could not be read", part.name),
				map[string]any{"inputPath": inputPath, "part": part.name, "reason": statErr.Error()},
			)))
		}
		if partInfo.Mode()&os.ModeSymlink != 0 {
			return fail(joinJobError(joinError(
				ErrorCodeJoinInputSymlink,
				fmt.Sprintf("%s is a symbolic link; join refuses to follow links", part.name),
				map[string]any{"inputPath": inputPath, "part": part.name},
			)))
		}
		if partInfo.Size() != part.sizeBytes {
			return fail(joinJobError(joinError(
				ErrorCodeJoinSizeMismatch,
				fmt.Sprintf("%s changed size since the plan was built", part.name),
				map[string]any{
					"inputPath":     inputPath,
					"part":          part.name,
					"expectedBytes": part.sizeBytes,
					"actualBytes":   partInfo.Size(),
				},
			)))
		}

		source, openErr := os.Open(part.path)
		if openErr != nil {
			return fail(joinJobError(joinError(
				ErrorCodeJoinReadFailed,
				fmt.Sprintf("%s could not be read", part.name),
				map[string]any{"inputPath": inputPath, "part": part.name, "reason": openErr.Error()},
			)))
		}
		copied, copyErr := copyJoinPart(ctx, staged, source, hasher, buffer)
		_ = source.Close()
		if copyErr != nil {
			if ctx.Err() != nil {
				return fail(joinJobError(joinError(ErrorCodeJoinCancelled, ctx.Err().Error(), map[string]any{"inputPath": inputPath})))
			}
			return fail(joinJobError(joinError(
				ErrorCodeJoinReadFailed,
				fmt.Sprintf("%s could not be read", part.name),
				map[string]any{"inputPath": inputPath, "part": part.name, "reason": copyErr.Error()},
			)))
		}
		if copied != part.sizeBytes {
			return fail(joinJobError(joinError(
				ErrorCodeJoinSizeMismatch,
				fmt.Sprintf("%s changed size while it was being joined", part.name),
				map[string]any{
					"inputPath":     inputPath,
					"part":          part.name,
					"expectedBytes": part.sizeBytes,
					"actualBytes":   copied,
				},
			)))
		}
		total += copied
		if onProgress != nil {
			onProgress(models.JobProgress{
				Current: index + 1,
				Total:   len(resolution.parts),
				Stage:   "join",
				Message: fmt.Sprintf("Joining %s", part.name),
			})
		}
	}

	if total != resolution.totalSize {
		return fail(joinJobError(joinError(
			ErrorCodeJoinSizeMismatch,
			fmt.Sprintf("the joined file has %d bytes, expected %d", total, resolution.totalSize),
			map[string]any{"inputPath": inputPath, "expectedBytes": resolution.totalSize, "actualBytes": total},
		)))
	}
	streamedDigest := hex.EncodeToString(hasher.Sum(nil))
	if resolution.manifest != nil && !strings.EqualFold(streamedDigest, resolution.manifest.SHA256) {
		return fail(joinJobError(joinError(
			ErrorCodeJoinHashMismatch,
			"the joined bytes do not match the manifest SHA-256",
			map[string]any{
				"inputPath":      inputPath,
				"expectedSha256": resolution.manifest.SHA256,
				"actualSha256":   streamedDigest,
			},
		)))
	}

	if chmodErr := staged.Chmod(resolution.perm); chmodErr != nil {
		return fail(joinJobError(joinError(
			ErrorCodeJoinWriteFailed,
			fmt.Sprintf("%s could not be written", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": chmodErr.Error()},
		)))
	}
	if syncErr := staged.Sync(); syncErr != nil {
		return fail(joinJobError(joinError(
			ErrorCodeJoinWriteFailed,
			fmt.Sprintf("%s could not be written", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": syncErr.Error()},
		)))
	}
	if closeErr := staged.Close(); closeErr != nil {
		stagedClosed = true
		return fail(joinJobError(joinError(
			ErrorCodeJoinWriteFailed,
			fmt.Sprintf("%s could not be written", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": closeErr.Error()},
		)))
	}
	stagedClosed = true

	// Re-open the staged file and hash it again so publishing proves the bytes
	// the filesystem stored, not only the bytes the writer saw.
	verifiedDigest, verifiedSize, verifyErr := fsx.DigestFile(ctx, stagedPath, fsx.DigestAlgorithmSHA256)
	if verifyErr != nil {
		if ctx.Err() != nil {
			return fail(joinJobError(joinError(ErrorCodeJoinCancelled, ctx.Err().Error(), map[string]any{"inputPath": inputPath})))
		}
		return fail(joinJobError(joinError(
			ErrorCodeJoinVerifyFailed,
			fmt.Sprintf("%s could not be verified after joining", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": verifyErr.Error()},
		)))
	}
	if verifiedSize != resolution.totalSize {
		return fail(joinJobError(joinError(
			ErrorCodeJoinSizeMismatch,
			fmt.Sprintf("the joined file has %d bytes after writing, expected %d", verifiedSize, resolution.totalSize),
			map[string]any{"outputPath": outputPath, "expectedBytes": resolution.totalSize, "actualBytes": verifiedSize},
		)))
	}
	if resolution.manifest != nil && !strings.EqualFold(verifiedDigest, resolution.manifest.SHA256) {
		return fail(joinJobError(joinError(
			ErrorCodeJoinHashMismatch,
			"the written file does not match the manifest SHA-256",
			map[string]any{
				"outputPath":     outputPath,
				"expectedSha256": resolution.manifest.SHA256,
				"actualSha256":   verifiedDigest,
			},
		)))
	}
	if !strings.EqualFold(verifiedDigest, streamedDigest) {
		return fail(joinJobError(joinError(
			ErrorCodeJoinVerifyFailed,
			fmt.Sprintf("%s changed while it was verified", filepath.Base(outputPath)),
			map[string]any{
				"outputPath":     outputPath,
				"streamedSha256": streamedDigest,
				"verifiedSha256": verifiedDigest,
			},
		)))
	}

	if publishErr := publishStagedFile(stagedPath, outputPath); publishErr != nil {
		if errors.Is(publishErr, os.ErrExist) {
			return fail(joinJobError(joinError(
				ErrorCodeJoinOutputExists,
				fmt.Sprintf("%s already exists; nothing was overwritten", filepath.Base(outputPath)),
				map[string]any{"outputPath": outputPath},
			)))
		}
		return fail(joinJobError(joinError(
			ErrorCodeJoinWriteFailed,
			fmt.Sprintf("%s could not be published", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath, "reason": publishErr.Error()},
		)))
	}
	stagedPublished = true

	outputInfo, statErr := os.Lstat(outputPath)
	if statErr != nil || outputInfo.Mode()&os.ModeSymlink != 0 || !outputInfo.Mode().IsRegular() || outputInfo.Size() != resolution.totalSize {
		_ = os.Remove(outputPath)
		return fail(joinJobError(joinError(
			ErrorCodeJoinVerifyFailed,
			fmt.Sprintf("%s is missing or wrong after publishing", filepath.Base(outputPath)),
			map[string]any{"outputPath": outputPath},
		)))
	}

	manifestName := ""
	if resolution.manifest != nil {
		manifestName = filepath.Base(resolution.manifestPath)
	}
	return models.JobResultItem{
		InputPath:   inputPath,
		OutputPath:  outputPath,
		Outputs:     []string{outputPath},
		OutputCount: 1,
		Success:     true,
		Message:     fmt.Sprintf("Joined %d %s into %s.", len(resolution.parts), pluralizePart(len(resolution.parts)), filepath.Base(outputPath)),
		Details: map[string]any{
			"partCount": len(resolution.parts),
			"sizeBytes": resolution.totalSize,
			"sha256":    verifiedDigest,
			"manifest":  manifestName,
			"verified":  true,
		},
	}
}

func copyJoinPart(ctx context.Context, dst io.Writer, src io.Reader, hasher io.Writer, buffer []byte) (int64, error) {
	var total int64
	for {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return total, ctxErr
		}
		read, readErr := src.Read(buffer)
		if read > 0 {
			if _, writeErr := dst.Write(buffer[:read]); writeErr != nil {
				return total, writeErr
			}
			_, _ = hasher.Write(buffer[:read])
			total += int64(read)
		}
		if errors.Is(readErr, io.EOF) {
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}

func joinFailureItem(inputPath, outputPath string, details map[string]any, jobErr *models.JobError) models.JobResultItem {
	item := models.JobResultItem{
		InputPath:  inputPath,
		OutputPath: outputPath,
		Success:    false,
		Message:    jobErr.Message,
		Error:      jobErr,
	}
	if len(details) > 0 {
		item.Details = details
	}

	return item
}
