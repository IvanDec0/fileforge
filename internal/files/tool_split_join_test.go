package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"fileforge-desktop/internal/models"
)

func splitFixtureData(size int, seed int64) []byte {
	data := make([]byte, size)
	source := rand.New(rand.NewSource(seed))
	_, _ = source.Read(data)

	return data
}

func writeSplitFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create fixture dir: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write fixture %s: %v", path, err)
	}
}

func splitFixtureSHA(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

func splitTestRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     ToolIDFilesSplit,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func joinRequestFor(inputs []string, outputDir string) models.JobRequest {
	options := map[string]any{}
	if outputDir != "" {
		options["outputDir"] = outputDir
	}

	return models.JobRequest{
		ToolID:     ToolIDFilesJoin,
		Mode:       "single",
		InputPaths: inputs,
		OutputDir:  outputDir,
		Options:    options,
	}
}

func planSplit(t *testing.T, req models.JobRequest) models.PlanJobResponse {
	t.Helper()
	plan, planErr := NewSplitTool().Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("split plan failed: %s (%s)", planErr.Message, planErr.DetailCode)
	}
	if !plan.Success {
		t.Fatalf("split plan not successful: %s", plan.Message)
	}

	return plan
}

func executeSplit(t *testing.T, req models.JobRequest, plan models.PlanJobResponse, ctx context.Context, progress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	t.Helper()
	return NewSplitTool().ExecutePlan(ctx, req, plan, progress)
}

func planJoin(t *testing.T, req models.JobRequest) models.PlanJobResponse {
	t.Helper()
	plan, planErr := NewJoinTool().Plan(context.Background(), req)
	if planErr != nil {
		t.Fatalf("join plan failed: %s (%s)", planErr.Message, planErr.DetailCode)
	}
	if !plan.Success {
		t.Fatalf("join plan not successful: %s", plan.Message)
	}

	return plan
}

func joinTestExecute(t *testing.T, req models.JobRequest, plan models.PlanJobResponse, ctx context.Context, progress func(models.JobProgress)) ([]models.JobResultItem, *models.JobError) {
	t.Helper()
	return NewJoinTool().ExecutePlan(ctx, req, plan, progress)
}

func TestSplitAndJoinManifests(t *testing.T) {
	splitTool := NewSplitTool()
	if splitTool.ID() != ToolIDFilesSplit || splitTool.Capability() != ToolIDFilesSplit {
		t.Fatalf("split identity = %q/%q", splitTool.ID(), splitTool.Capability())
	}
	splitManifest := splitTool.Manifest()
	if splitManifest.Domain != "files" || !splitManifest.SupportsSingle || !splitManifest.SupportsBatch {
		t.Fatalf("split manifest = %+v", splitManifest)
	}
	if len(splitManifest.InputExtensions) != 1 || splitManifest.InputExtensions[0] != "*" {
		t.Fatalf("split inputs = %v", splitManifest.InputExtensions)
	}
	if state := splitTool.RuntimeState(context.Background()); !state.Healthy {
		t.Fatalf("split runtime state = %+v", state)
	}

	joinTool := NewJoinTool()
	if joinTool.ID() != ToolIDFilesJoin || joinTool.Capability() != ToolIDFilesJoin {
		t.Fatalf("join identity = %q/%q", joinTool.ID(), joinTool.Capability())
	}
	joinManifest := joinTool.Manifest()
	if joinManifest.Domain != "files" || !joinManifest.SupportsSingle || joinManifest.SupportsBatch {
		t.Fatalf("join manifest = %+v", joinManifest)
	}
	if len(joinManifest.InputExtensions) != 1 || joinManifest.InputExtensions[0] != "part001" {
		t.Fatalf("join inputs = %v", joinManifest.InputExtensions)
	}
	if state := joinTool.RuntimeState(context.Background()); !state.Healthy {
		t.Fatalf("join runtime state = %+v", state)
	}
}

func TestSplitPlanAndExecuteWritePartsAndDeterministicManifest(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "data.bin")
	data := splitFixtureData(2500, 7)
	writeSplitFixture(t, input, data)

	req := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024})
	plan := planSplit(t, req)

	wantDir := filepath.Join(dir, "data_parts")
	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %d, want 1", len(plan.Outputs))
	}
	planned := plan.Outputs[0]
	if planned.OutputPath != wantDir || planned.OutputKind != "directory" || planned.OutputCount != 4 || planned.Adjusted {
		t.Fatalf("planned output = %+v", planned)
	}
	if plan.EffectiveOptions["partSizeBytes"] != int64(1024) {
		t.Fatalf("effective partSizeBytes = %#v", plan.EffectiveOptions["partSizeBytes"])
	}
	if _, err := os.Lstat(wantDir); !os.IsNotExist(err) {
		t.Fatalf("plan must not create output: %v", err)
	}
	if got, err := os.ReadFile(input); err != nil || string(got) != string(data) {
		t.Fatalf("plan must not modify input: err=%v", err)
	}

	var progress []models.JobProgress
	items, execErr := executeSplit(t, req, plan, context.Background(), func(event models.JobProgress) {
		progress = append(progress, event)
	})
	if execErr != nil {
		t.Fatalf("execute: %+v", execErr)
	}
	if len(items) != 1 || !items[0].Success {
		t.Fatalf("items = %+v", items)
	}
	if items[0].OutputPath != wantDir || items[0].Outputs[0] != wantDir || items[0].OutputCount != 1 {
		t.Fatalf("item = %+v", items[0])
	}
	if items[0].Details["partCount"] != 3 || items[0].Details["sizeBytes"] != int64(2500) || items[0].Details["sha256"] != splitFixtureSHA(data) || items[0].Details["verified"] != true {
		t.Fatalf("item details = %#v", items[0].Details)
	}
	if len(progress) != 1 || progress[0].Stage != "split" || progress[0].Current != 1 || progress[0].Total != 1 {
		t.Fatalf("progress = %+v", progress)
	}

	expectedParts := []struct {
		name string
		size int64
	}{
		{"data.part001", 1024},
		{"data.part002", 1024},
		{"data.part003", 452},
	}
	for _, expected := range expectedParts {
		info, err := os.Stat(filepath.Join(wantDir, expected.name))
		if err != nil || info.Size() != expected.size {
			t.Fatalf("%s stat = %+v err=%v, want size %d", expected.name, info, err, expected.size)
		}
	}

	manifestPath := filepath.Join(wantDir, "data.parts.json")
	rawManifest, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if !strings.HasSuffix(string(rawManifest), "\n") {
		t.Fatal("manifest must end with a newline")
	}
	if strings.Contains(string(rawManifest), dir) {
		t.Fatalf("manifest must not contain host paths: %s", rawManifest)
	}
	var manifest SplitManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Format != splitManifestFormat || manifest.Version != splitManifestVersion || manifest.OriginalName != "data.bin" ||
		manifest.SizeBytes != 2500 || manifest.SHA256 != splitFixtureSHA(data) || manifest.PartSizeBytes != 1024 || manifest.PartCount != 3 {
		t.Fatalf("manifest = %+v", manifest)
	}
	if len(manifest.Parts) != 3 || manifest.Parts[0].Name != "data.part001" || manifest.Parts[2].SizeBytes != 452 {
		t.Fatalf("manifest parts = %+v", manifest.Parts)
	}

	// Splitting the same bytes under the same name in another folder must
	// produce byte-identical manifest JSON.
	otherDir := t.TempDir()
	otherInput := filepath.Join(otherDir, "data.bin")
	writeSplitFixture(t, otherInput, data)
	otherReq := splitTestRequest("single", []string{otherInput}, map[string]any{"partSizeBytes": 1024})
	otherPlan := planSplit(t, otherReq)
	if _, otherErr := executeSplit(t, otherReq, otherPlan, context.Background(), nil); otherErr != nil {
		t.Fatalf("other execute: %+v", otherErr)
	}
	otherManifest, err := os.ReadFile(filepath.Join(otherDir, "data_parts", "data.parts.json"))
	if err != nil {
		t.Fatalf("read other manifest: %v", err)
	}
	if string(otherManifest) != string(rawManifest) {
		t.Fatalf("manifest is not deterministic:\n%s\n---\n%s", rawManifest, otherManifest)
	}
}

func TestSplitSinglePartExactMultipleAndEmptyInput(t *testing.T) {
	tests := []struct {
		name       string
		size       int
		partSize   int64
		wantParts  int
		wantSizes  []int64
		wantOutput string
	}{
		{name: "single part", size: 100, partSize: 1024, wantParts: 1, wantSizes: []int64{100}},
		{name: "exact multiple", size: 2048, partSize: 1024, wantParts: 2, wantSizes: []int64{1024, 1024}},
		{name: "remainder", size: 2049, partSize: 1024, wantParts: 3, wantSizes: []int64{1024, 1024, 1}},
		{name: "empty", size: 0, partSize: 1024, wantParts: 1, wantSizes: []int64{0}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "blob.dat")
			data := splitFixtureData(tt.size, 11)
			writeSplitFixture(t, input, data)

			req := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": tt.partSize})
			plan := planSplit(t, req)
			if plan.Outputs[0].OutputCount != tt.wantParts+1 {
				t.Fatalf("outputCount = %d, want parts+manifest = %d", plan.Outputs[0].OutputCount, tt.wantParts+1)
			}
			items, execErr := executeSplit(t, req, plan, context.Background(), nil)
			if execErr != nil || len(items) != 1 || !items[0].Success {
				t.Fatalf("execute = items %+v err %+v", items, execErr)
			}
			outputDir := plan.Outputs[0].OutputPath
			for index, wantSize := range tt.wantSizes {
				name := splitPartName("blob", index+1, 3)
				info, err := os.Stat(filepath.Join(outputDir, name))
				if err != nil || info.Size() != wantSize {
					t.Fatalf("%s stat = %+v err=%v, want size %d", name, info, err, wantSize)
				}
			}
			manifestBytes, err := os.ReadFile(filepath.Join(outputDir, "blob.parts.json"))
			if err != nil {
				t.Fatalf("read manifest: %v", err)
			}
			manifest, parseErr := parseSplitManifest(manifestBytes)
			if parseErr != nil {
				t.Fatalf("parse manifest: %v", parseErr)
			}
			if manifest.PartCount != tt.wantParts || manifest.SizeBytes != int64(tt.size) || manifest.SHA256 != splitFixtureSHA(data) {
				t.Fatalf("manifest = %+v", manifest)
			}
		})
	}
}

func TestSplitPartWidthExpandsForManyParts(t *testing.T) {
	cases := []struct {
		count int
		width int
		name  string
	}{
		{count: 1, width: 3, name: "x.part001"},
		{count: 999, width: 3, name: "x.part999"},
		{count: 1000, width: 4, name: "x.part1000"},
		{count: 10000, width: 5, name: "x.part10000"},
	}
	for _, tt := range cases {
		if got := splitPartWidth(tt.count); got != tt.width {
			t.Fatalf("splitPartWidth(%d) = %d, want %d", tt.count, got, tt.width)
		}
		if got := splitPartName("x", tt.count, tt.width); got != tt.name {
			t.Fatalf("splitPartName(%d) = %q, want %q", tt.count, got, tt.name)
		}
	}
}

func TestSplitBatchAndPartialFailure(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.bin")
	second := filepath.Join(dir, "second.bin")
	writeSplitFixture(t, first, splitFixtureData(3000, 21))
	writeSplitFixture(t, second, splitFixtureData(1500, 22))

	req := splitTestRequest("batch", []string{first, second}, map[string]any{"partSizeBytes": 1024})
	plan := planSplit(t, req)
	if len(plan.Outputs) != 2 {
		t.Fatalf("plan outputs = %d, want 2", len(plan.Outputs))
	}
	if plan.Outputs[0].OutputPath != filepath.Join(dir, "first_parts") || plan.Outputs[1].OutputPath != filepath.Join(dir, "second_parts") {
		t.Fatalf("plan outputs = %+v", plan.Outputs)
	}

	// Pre-create the second output directory after planning so the batch has
	// one success and one typed failure.
	if err := os.Mkdir(plan.Outputs[1].OutputPath, 0o755); err != nil {
		t.Fatalf("pre-create collision: %v", err)
	}
	items, execErr := executeSplit(t, req, plan, context.Background(), nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeSplitBatchItem {
		t.Fatalf("exec error = %+v, want %s", execErr, ErrorCodeSplitBatchItem)
	}
	if len(items) != 2 || !items[0].Success || items[1].Success || items[1].Error == nil || items[1].Error.DetailCode != ErrorCodeSplitOutputExists {
		t.Fatalf("items = %+v", items)
	}
	if _, err := os.Stat(plan.Outputs[0].OutputPath); err != nil {
		t.Fatalf("first output missing: %v", err)
	}

	// A clean batch succeeds end to end.
	cleanReq := splitTestRequest("batch", []string{first, second}, map[string]any{"partSizeBytes": 1024})
	cleanPlan, cleanErr := NewSplitTool().Plan(context.Background(), cleanReq)
	if cleanErr != nil {
		t.Fatalf("clean plan: %+v", cleanErr)
	}
	if cleanPlan.Outputs[1].OutputPath != filepath.Join(dir, "second_parts-2") || !cleanPlan.Outputs[1].Adjusted {
		t.Fatalf("clean plan second output = %+v, want collision suffix", cleanPlan.Outputs[1])
	}
	cleanItems, cleanExecErr := executeSplit(t, cleanReq, cleanPlan, context.Background(), nil)
	if cleanExecErr != nil || len(cleanItems) != 2 || !cleanItems[0].Success || !cleanItems[1].Success {
		t.Fatalf("clean execute = items %+v err %+v", cleanItems, cleanExecErr)
	}
}

func TestSplitPlanRejectsInvalidInputsAndOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "file.bin")
	writeSplitFixture(t, input, splitFixtureData(2048, 31))
	subdir := filepath.Join(dir, "folder")
	if err := os.Mkdir(subdir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	link := filepath.Join(dir, "link.bin")
	if err := os.Symlink(input, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	manyInputs := make([]string, 0, splitMaxInputs+1)
	for index := 0; index <= splitMaxInputs; index++ {
		manyInputs = append(manyInputs, input)
	}

	cases := []struct {
		name string
		req  models.JobRequest
		code string
	}{
		{name: "no input", req: splitTestRequest("batch", nil, nil), code: ErrorCodeSplitInputRequired},
		{name: "invalid mode", req: models.JobRequest{ToolID: ToolIDFilesSplit, Mode: "weird", InputPaths: []string{input}}, code: ErrorCodeSplitOptionInvalid},
		{name: "single with two inputs", req: splitTestRequest("single", []string{input, input}, nil), code: ErrorCodeSplitOptionInvalid},
		{name: "input limit", req: splitTestRequest("batch", manyInputs, nil), code: ErrorCodeSplitInputLimit},
		{name: "missing input", req: splitTestRequest("single", []string{filepath.Join(dir, "missing.bin")}, nil), code: ErrorCodeSplitInputNotFound},
		{name: "directory input", req: splitTestRequest("single", []string{subdir}, nil), code: ErrorCodeSplitInputDirectory},
		{name: "symlink input", req: splitTestRequest("single", []string{link}, nil), code: ErrorCodeSplitInputSymlink},
		{name: "string part size", req: splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": "1024"}), code: ErrorCodeSplitPartSizeInvalid},
		{name: "fraction part size", req: splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024.5}), code: ErrorCodeSplitPartSizeInvalid},
		{name: "part size too small", req: splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 512}), code: ErrorCodeSplitPartSizeTooSmall},
		{name: "part size too large", req: splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": int64(8<<30) + 1}), code: ErrorCodeSplitPartSizeTooLarge},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			plan, planErr := NewSplitTool().Plan(context.Background(), tt.req)
			if planErr == nil || planErr.DetailCode != tt.code {
				t.Fatalf("plan error = %+v, want %s", planErr, tt.code)
			}
			if plan.Success || plan.Error == nil {
				t.Fatalf("plan = %+v, want failed", plan)
			}
		})
	}

	sparse := filepath.Join(dir, "sparse.bin")
	file, err := os.Create(sparse)
	if err != nil {
		t.Fatalf("create sparse: %v", err)
	}
	if truncErr := file.Truncate(splitMaxParts*1024 + 1); truncErr != nil {
		_ = file.Close()
		t.Fatalf("truncate sparse: %v", truncErr)
	}
	_ = file.Close()
	if _, planErr := NewSplitTool().Plan(context.Background(), splitTestRequest("single", []string{sparse}, map[string]any{"partSizeBytes": 1024})); planErr == nil || planErr.DetailCode != ErrorCodeSplitTooManyParts {
		t.Fatalf("too many parts error = %+v", planErr)
	}

	badOut := filepath.Join(dir, "not-a-dir")
	writeSplitFixture(t, badOut, []byte("x"))
	if _, planErr := NewSplitTool().Plan(context.Background(), splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024, "outputDir": badOut})); planErr == nil || planErr.DetailCode != ErrorCodeSplitOutputDirInvalid {
		t.Fatalf("output dir error = %+v", planErr)
	}
}

func TestSplitPlanCollisionAndOutputDir(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "data.bin")
	writeSplitFixture(t, input, splitFixtureData(1500, 41))
	existing := filepath.Join(dir, "data_parts")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatalf("pre-create: %v", err)
	}
	marker := filepath.Join(existing, "keep.txt")
	writeSplitFixture(t, marker, []byte("keep"))

	req := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024})
	plan := planSplit(t, req)
	if plan.Outputs[0].OutputPath != filepath.Join(dir, "data_parts-2") || !plan.Outputs[0].Adjusted {
		t.Fatalf("planned = %+v, want data_parts-2", plan.Outputs[0])
	}
	if len(plan.Warnings) == 0 || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("collision must warn: plan=%v output=%v", plan.Warnings, plan.Outputs[0].Warnings)
	}
	if items, execErr := executeSplit(t, req, plan, context.Background(), nil); execErr != nil || !items[0].Success {
		t.Fatalf("execute = %+v err=%+v", items, execErr)
	}
	if got, err := os.ReadFile(marker); err != nil || string(got) != "keep" {
		t.Fatalf("existing directory changed: %q err=%v", got, err)
	}

	outDir := filepath.Join(dir, "dest")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatalf("mkdir dest: %v", err)
	}
	outReq := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024})
	outReq.OutputDir = outDir
	outPlan := planSplit(t, outReq)
	wantPath := filepath.Join(outDir, "data_parts")
	if outPlan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("outputPath = %q, want %q", outPlan.Outputs[0].OutputPath, wantPath)
	}
	if items, execErr := executeSplit(t, outReq, outPlan, context.Background(), nil); execErr != nil || !items[0].Success {
		t.Fatalf("execute outputDir = %+v err=%+v", items, execErr)
	}
	if _, err := os.Stat(filepath.Join(wantPath, "data.part001")); err != nil {
		t.Fatalf("part missing in outputDir: %v", err)
	}
}

// cancelAfterChecksContext cancels after a fixed number of Err calls so a test
// can interrupt streaming at a deterministic point without a real timer.
type cancelAfterChecksContext struct {
	context.Context
	remaining atomic.Int32
}

func newCancelAfterChecks(checks int32) *cancelAfterChecksContext {
	ctx := &cancelAfterChecksContext{Context: context.Background()}
	ctx.remaining.Store(checks)

	return ctx
}

func (c *cancelAfterChecksContext) Err() error {
	if c.remaining.Add(-1) < 0 {
		return context.Canceled
	}

	return nil
}

func TestSplitCancellationRemovesStagingAndPublishesNothing(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "data.bin")
	writeSplitFixture(t, input, splitFixtureData(3*1024, 51))
	req := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024})
	plan := planSplit(t, req)

	// Calls: loop check, part 1 check, first chunk check, part 2 check.
	ctx := newCancelAfterChecks(3)
	items, execErr := executeSplit(t, req, plan, ctx, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeSplitCancelled {
		t.Fatalf("cancel error = %+v, want %s", execErr, ErrorCodeSplitCancelled)
	}
	if len(items) != 1 || items[0].Success || items[0].Error == nil || items[0].Error.DetailCode != ErrorCodeSplitCancelled {
		t.Fatalf("cancel items = %+v", items)
	}
	if _, err := os.Lstat(plan.Outputs[0].OutputPath); !os.IsNotExist(err) {
		t.Fatalf("cancelled split must not publish output: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".fileforge-split-") {
			t.Fatalf("cancelled split left staging behind: %s", entry.Name())
		}
	}

	preCanceled, cancel := context.WithCancel(context.Background())
	cancel()
	items, execErr = executeSplit(t, req, plan, preCanceled, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeSplitCancelled || len(items) != 0 {
		t.Fatalf("pre-cancelled execute = items %+v err %+v", items, execErr)
	}
}

func TestSplitJoinRoundTripAndCollisionSuffix(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "sample.bin")
	data := splitFixtureData(5000, 61)
	writeSplitFixture(t, input, data)

	splitReq := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024})
	splitPlan := planSplit(t, splitReq)
	items, splitErr := executeSplit(t, splitReq, splitPlan, context.Background(), nil)
	if splitErr != nil || len(items) != 1 || !items[0].Success {
		t.Fatalf("split = %+v err=%+v", items, splitErr)
	}
	partsDir := splitPlan.Outputs[0].OutputPath

	outDir := filepath.Join(dir, "restored")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatalf("mkdir restored: %v", err)
	}
	// Selecting a non-first part still resolves the whole set from part001.
	part003 := filepath.Join(partsDir, "sample.part003")
	joinReq := joinRequestFor([]string{part003}, outDir)
	joinPlan := planJoin(t, joinReq)
	wantOutput := filepath.Join(outDir, "sample.bin")
	if len(joinPlan.Outputs) != 1 || joinPlan.Outputs[0].OutputPath != wantOutput || joinPlan.Outputs[0].OutputKind != "file" || joinPlan.Outputs[0].Adjusted {
		t.Fatalf("join plan = %+v", joinPlan.Outputs)
	}
	if joinPlan.EffectiveOptions["partCount"] != 5 || joinPlan.EffectiveOptions["sha256"] != splitFixtureSHA(data) || joinPlan.EffectiveOptions["manifest"] != "sample.parts.json" {
		t.Fatalf("join effective options = %#v", joinPlan.EffectiveOptions)
	}

	var progress []models.JobProgress
	joinItems, joinErr := joinTestExecute(t, joinReq, joinPlan, context.Background(), func(event models.JobProgress) {
		progress = append(progress, event)
	})
	if joinErr != nil || len(joinItems) != 1 || !joinItems[0].Success {
		t.Fatalf("join = %+v err=%+v", joinItems, joinErr)
	}
	restored, err := os.ReadFile(wantOutput)
	if err != nil || string(restored) != string(data) {
		t.Fatalf("restored bytes differ: err=%v size=%d", err, len(restored))
	}
	if joinItems[0].OutputPath != wantOutput || joinItems[0].OutputCount != 1 || joinItems[0].Details["verified"] != true || joinItems[0].Details["sha256"] != splitFixtureSHA(data) || joinItems[0].Details["partCount"] != 5 {
		t.Fatalf("join item = %+v", joinItems[0])
	}
	if len(progress) != 5 || progress[4].Current != 5 || progress[4].Total != 5 || progress[4].Stage != "join" {
		t.Fatalf("join progress = %+v", progress)
	}

	// Joining into the original folder collides with the original file and must
	// suffix the output instead of overwriting it.
	sameDirReq := joinRequestFor([]string{filepath.Join(partsDir, "sample.part001")}, dir)
	sameDirPlan := planJoin(t, sameDirReq)
	wantCollision := filepath.Join(dir, "sample-2.bin")
	if sameDirPlan.Outputs[0].OutputPath != wantCollision || !sameDirPlan.Outputs[0].Adjusted {
		t.Fatalf("collision plan = %+v, want %s", sameDirPlan.Outputs[0], wantCollision)
	}
	if len(sameDirPlan.Warnings) == 0 {
		t.Fatal("collision plan must warn")
	}
	if collisionItems, collisionErr := joinTestExecute(t, sameDirReq, sameDirPlan, context.Background(), nil); collisionErr != nil || !collisionItems[0].Success {
		t.Fatalf("collision join = %+v err=%+v", collisionItems, collisionErr)
	}
	if original, err := os.ReadFile(input); err != nil || string(original) != string(data) {
		t.Fatalf("original file changed: err=%v", err)
	}
	if collisionBytes, err := os.ReadFile(wantCollision); err != nil || string(collisionBytes) != string(data) {
		t.Fatalf("collision output differs: err=%v", err)
	}
}

func TestJoinManifestFallbackAndWarnings(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "report.txt")
	data := splitFixtureData(2600, 71)
	writeSplitFixture(t, input, data)

	splitReq := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024})
	splitPlan := planSplit(t, splitReq)
	if items, err := executeSplit(t, splitReq, splitPlan, context.Background(), nil); err != nil || !items[0].Success {
		t.Fatalf("split = %+v err=%+v", items, err)
	}
	partsDir := splitPlan.Outputs[0].OutputPath
	if err := os.Remove(filepath.Join(partsDir, "report.parts.json")); err != nil {
		t.Fatalf("remove manifest: %v", err)
	}

	req := joinRequestFor([]string{filepath.Join(partsDir, "report.part001")}, "")
	plan := planJoin(t, req)
	// Without a manifest the extension is unknown and the output is the stem.
	wantOutput := filepath.Join(partsDir, "report")
	if plan.Outputs[0].OutputPath != wantOutput {
		t.Fatalf("fallback output = %q, want %q", plan.Outputs[0].OutputPath, wantOutput)
	}
	if len(plan.Warnings) == 0 || !strings.Contains(strings.Join(plan.Warnings, "\n"), "No manifest") {
		t.Fatalf("warnings = %v, want missing manifest warning", plan.Warnings)
	}
	if plan.EffectiveOptions["manifest"] != "" {
		t.Fatalf("effective manifest = %#v, want empty", plan.EffectiveOptions["manifest"])
	}
	items, execErr := joinTestExecute(t, req, plan, context.Background(), nil)
	if execErr != nil || len(items) != 1 || !items[0].Success {
		t.Fatalf("join = %+v err=%+v", items, execErr)
	}
	joined, err := os.ReadFile(wantOutput)
	if err != nil || string(joined) != string(data) {
		t.Fatalf("joined bytes differ: err=%v", err)
	}
	if items[0].Details["manifest"] != "" || items[0].Details["sha256"] != splitFixtureSHA(data) {
		t.Fatalf("details = %#v", items[0].Details)
	}
}

func TestJoinMissingPartsAndNumberingGaps(t *testing.T) {
	makeSplit := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		input := filepath.Join(dir, "archive.dat")
		writeSplitFixture(t, input, splitFixtureData(4096, 81))
		req := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024})
		plan := planSplit(t, req)
		if items, err := executeSplit(t, req, plan, context.Background(), nil); err != nil || !items[0].Success {
			t.Fatalf("split fixture: %+v err=%+v", items, err)
		}
		return plan.Outputs[0].OutputPath
	}

	t.Run("missing first part", func(t *testing.T) {
		partsDir := makeSplit(t)
		if err := os.Remove(filepath.Join(partsDir, "archive.part001")); err != nil {
			t.Fatalf("remove part001: %v", err)
		}
		if _, planErr := NewJoinTool().Plan(context.Background(), joinRequestFor([]string{filepath.Join(partsDir, "archive.part002")}, "")); planErr == nil || planErr.DetailCode != ErrorCodeJoinPartMissing {
			t.Fatalf("missing first part error = %+v, want %s", planErr, ErrorCodeJoinPartMissing)
		}
	})

	t.Run("gap in numbering", func(t *testing.T) {
		partsDir := makeSplit(t)
		if err := os.Remove(filepath.Join(partsDir, "archive.part002")); err != nil {
			t.Fatalf("remove part002: %v", err)
		}
		if _, planErr := NewJoinTool().Plan(context.Background(), joinRequestFor([]string{filepath.Join(partsDir, "archive.part001")}, "")); planErr == nil || planErr.DetailCode != ErrorCodeJoinPartsNonContiguous {
			t.Fatalf("gap error = %+v, want %s", planErr, ErrorCodeJoinPartsNonContiguous)
		}
	})

	t.Run("missing last part with manifest", func(t *testing.T) {
		partsDir := makeSplit(t)
		if err := os.Remove(filepath.Join(partsDir, "archive.part004")); err != nil {
			t.Fatalf("remove part004: %v", err)
		}
		if _, planErr := NewJoinTool().Plan(context.Background(), joinRequestFor([]string{filepath.Join(partsDir, "archive.part001")}, "")); planErr == nil || planErr.DetailCode != ErrorCodeJoinManifestMismatch {
			t.Fatalf("missing last part error = %+v, want %s", planErr, ErrorCodeJoinManifestMismatch)
		}
	})
}

func TestJoinCorruptManifestAndMismatches(t *testing.T) {
	makeParts := func(t *testing.T) (string, string, []byte, SplitManifest) {
		t.Helper()
		dir := t.TempDir()
		input := filepath.Join(dir, "sample.dat")
		data := splitFixtureData(2500, 91)
		writeSplitFixture(t, input, data)
		req := splitTestRequest("single", []string{input}, map[string]any{"partSizeBytes": 1024})
		plan := planSplit(t, req)
		if items, err := executeSplit(t, req, plan, context.Background(), nil); err != nil || !items[0].Success {
			t.Fatalf("split fixture: %+v err=%+v", items, err)
		}
		partsDir := plan.Outputs[0].OutputPath
		raw, err := os.ReadFile(filepath.Join(partsDir, "sample.parts.json"))
		if err != nil {
			t.Fatalf("read manifest: %v", err)
		}
		var manifest SplitManifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			t.Fatalf("decode manifest: %v", err)
		}
		return dir, partsDir, data, manifest
	}

	t.Run("corrupt json", func(t *testing.T) {
		_, partsDir, _, _ := makeParts(t)
		if err := os.WriteFile(filepath.Join(partsDir, "sample.parts.json"), []byte("{not json"), 0o644); err != nil {
			t.Fatalf("write corrupt manifest: %v", err)
		}
		if _, planErr := NewJoinTool().Plan(context.Background(), joinRequestFor([]string{filepath.Join(partsDir, "sample.part001")}, "")); planErr == nil || planErr.DetailCode != ErrorCodeJoinManifestInvalid {
			t.Fatalf("corrupt manifest error = %+v, want %s", planErr, ErrorCodeJoinManifestInvalid)
		}
	})

	t.Run("unknown manifest field", func(t *testing.T) {
		_, partsDir, _, manifest := makeParts(t)
		manifestWithExtra := struct {
			SplitManifest
			Extra string `json:"extra"`
		}{SplitManifest: manifest, Extra: "boom"}
		raw, _ := json.Marshal(manifestWithExtra)
		if err := os.WriteFile(filepath.Join(partsDir, "sample.parts.json"), raw, 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		if _, planErr := NewJoinTool().Plan(context.Background(), joinRequestFor([]string{filepath.Join(partsDir, "sample.part001")}, "")); planErr == nil || planErr.DetailCode != ErrorCodeJoinManifestInvalid {
			t.Fatalf("unknown field error = %+v, want %s", planErr, ErrorCodeJoinManifestInvalid)
		}
	})

	t.Run("manifest part size mismatch", func(t *testing.T) {
		_, partsDir, _, manifest := makeParts(t)
		manifest.Parts[0].SizeBytes = 900
		raw, _ := json.Marshal(manifest)
		if err := os.WriteFile(filepath.Join(partsDir, "sample.parts.json"), raw, 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		if _, planErr := NewJoinTool().Plan(context.Background(), joinRequestFor([]string{filepath.Join(partsDir, "sample.part001")}, "")); planErr == nil || planErr.DetailCode != ErrorCodeJoinManifestInvalid && planErr.DetailCode != ErrorCodeJoinManifestMismatch {
			t.Fatalf("part size mismatch error = %+v", planErr)
		}
	})

	t.Run("disk part size differs from manifest", func(t *testing.T) {
		_, partsDir, _, _ := makeParts(t)
		partPath := filepath.Join(partsDir, "sample.part001")
		raw, err := os.ReadFile(partPath)
		if err != nil {
			t.Fatalf("read part: %v", err)
		}
		if err := os.WriteFile(partPath, append(raw, 'x'), 0o644); err != nil {
			t.Fatalf("grow part: %v", err)
		}
		if _, planErr := NewJoinTool().Plan(context.Background(), joinRequestFor([]string{partPath}, "")); planErr == nil || planErr.DetailCode != ErrorCodeJoinManifestMismatch {
			t.Fatalf("disk size mismatch error = %+v, want %s", planErr, ErrorCodeJoinManifestMismatch)
		}
	})

	t.Run("hash mismatch removes staged output", func(t *testing.T) {
		dir, partsDir, _, _ := makeParts(t)
		partPath := filepath.Join(partsDir, "sample.part001")
		raw, err := os.ReadFile(partPath)
		if err != nil {
			t.Fatalf("read part: %v", err)
		}
		raw[0] ^= 0xff
		if err := os.WriteFile(partPath, raw, 0o644); err != nil {
			t.Fatalf("tamper part: %v", err)
		}
		outDir := filepath.Join(dir, "out")
		if err := os.Mkdir(outDir, 0o755); err != nil {
			t.Fatalf("mkdir out: %v", err)
		}
		req := joinRequestFor([]string{partPath}, outDir)
		plan := planJoin(t, req)
		items, execErr := joinTestExecute(t, req, plan, context.Background(), nil)
		if execErr == nil || execErr.DetailCode != ErrorCodeJoinHashMismatch {
			t.Fatalf("hash mismatch error = %+v, want %s", execErr, ErrorCodeJoinHashMismatch)
		}
		if len(items) != 1 || items[0].Success || items[0].Error == nil || items[0].Error.DetailCode != ErrorCodeJoinHashMismatch {
			t.Fatalf("hash mismatch items = %+v", items)
		}
		entries, err := os.ReadDir(outDir)
		if err != nil {
			t.Fatalf("read out dir: %v", err)
		}
		if len(entries) != 0 {
			t.Fatalf("mismatch must leave no staged or output file: %v", entries)
		}
	})

	t.Run("tampered manifest sha is rejected at execute", func(t *testing.T) {
		dir, partsDir, _, manifest := makeParts(t)
		manifest.SHA256 = strings.Repeat("0", 64)
		raw, _ := json.Marshal(manifest)
		if err := os.WriteFile(filepath.Join(partsDir, "sample.parts.json"), raw, 0o644); err != nil {
			t.Fatalf("write manifest: %v", err)
		}
		outDir := filepath.Join(dir, "out-sha")
		if err := os.Mkdir(outDir, 0o755); err != nil {
			t.Fatalf("mkdir out: %v", err)
		}
		req := joinRequestFor([]string{filepath.Join(partsDir, "sample.part001")}, outDir)
		plan := planJoin(t, req)
		items, execErr := joinTestExecute(t, req, plan, context.Background(), nil)
		if execErr == nil || execErr.DetailCode != ErrorCodeJoinHashMismatch || len(items) != 1 || items[0].Success {
			t.Fatalf("sha mismatch = items %+v err %+v", items, execErr)
		}
		if _, err := os.Lstat(plan.Outputs[0].OutputPath); !os.IsNotExist(err) {
			t.Fatalf("sha mismatch must not publish output: %v", err)
		}
	})
}

func TestJoinSanitizesManifestNameAndNeverEscapesOutputDir(t *testing.T) {
	dir := t.TempDir()
	partsDir := filepath.Join(dir, "parts")
	if err := os.Mkdir(partsDir, 0o755); err != nil {
		t.Fatalf("mkdir parts: %v", err)
	}
	data := splitFixtureData(1500, 101)
	part1 := filepath.Join(partsDir, "payload.part001")
	part2 := filepath.Join(partsDir, "payload.part002")
	writeSplitFixture(t, part1, data[:1024])
	writeSplitFixture(t, part2, data[1024:])
	manifest := SplitManifest{
		Format:        splitManifestFormat,
		Version:       splitManifestVersion,
		OriginalName:  "../evil/name.bin",
		SizeBytes:     int64(len(data)),
		SHA256:        splitFixtureSHA(data),
		PartSizeBytes: 1024,
		PartCount:     2,
		Parts: []SplitManifestPart{
			{Name: "payload.part001", SizeBytes: 1024},
			{Name: "payload.part002", SizeBytes: int64(len(data) - 1024)},
		},
	}
	if err := writeSplitManifest(filepath.Join(partsDir, "payload.parts.json"), manifest); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatalf("mkdir out: %v", err)
	}

	req := joinRequestFor([]string{part1}, outDir)
	plan := planJoin(t, req)
	outputPath := plan.Outputs[0].OutputPath
	if filepath.Dir(outputPath) != outDir || filepath.Base(outputPath) != "evil name.bin" {
		t.Fatalf("sanitized output = %q, want %q", outputPath, filepath.Join(outDir, "evil name.bin"))
	}
	if len(plan.Warnings) == 0 || !strings.Contains(strings.Join(plan.Warnings, "\n"), "sanitized") {
		t.Fatalf("sanitize warning missing: %v", plan.Warnings)
	}
	items, execErr := joinTestExecute(t, req, plan, context.Background(), nil)
	if execErr != nil || len(items) != 1 || !items[0].Success {
		t.Fatalf("join = %+v err=%+v", items, execErr)
	}
	restored, err := os.ReadFile(outputPath)
	if err != nil || string(restored) != string(data) {
		t.Fatalf("restored bytes differ: err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "evil", "name.bin")); !os.IsNotExist(err) {
		t.Fatalf("manifest name must not create paths outside the output folder: %v", err)
	}
}

func TestJoinRejectsInvalidInputsAndOptions(t *testing.T) {
	dir := t.TempDir()
	partsDir := filepath.Join(dir, "parts")
	if err := os.Mkdir(partsDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	input := filepath.Join(partsDir, "sample.part001")
	writeSplitFixture(t, input, []byte("abc"))

	notPart := filepath.Join(dir, "plain.bin")
	writeSplitFixture(t, notPart, []byte("abc"))

	dirPart := filepath.Join(partsDir, "dirpart.part001")
	if err := os.Mkdir(dirPart, 0o755); err != nil {
		t.Fatalf("mkdir dirpart: %v", err)
	}
	linkPart := filepath.Join(partsDir, "linked.part001")
	if err := os.Symlink(input, linkPart); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	symlinkSiblingDir := filepath.Join(dir, "symlink-sibling")
	if err := os.Mkdir(symlinkSiblingDir, 0o755); err != nil {
		t.Fatalf("mkdir symlink sibling: %v", err)
	}
	writeSplitFixture(t, filepath.Join(symlinkSiblingDir, "set.part001"), []byte("hello"))
	if err := os.Symlink(filepath.Join(symlinkSiblingDir, "set.part001"), filepath.Join(symlinkSiblingDir, "set.part002")); err != nil {
		t.Fatalf("symlink sibling: %v", err)
	}

	badOutput := filepath.Join(dir, "file-as-dir")
	writeSplitFixture(t, badOutput, []byte("x"))

	cases := []struct {
		name string
		req  models.JobRequest
		code string
	}{
		{
			name: "missing input",
			req:  joinRequestFor([]string{filepath.Join(dir, "missing.part001")}, ""),
			code: ErrorCodeJoinInputNotFound,
		},
		{
			name: "no input",
			req:  joinRequestFor(nil, ""),
			code: ErrorCodeJoinInputRequired,
		},
		{
			name: "two inputs",
			req:  joinRequestFor([]string{input, input}, ""),
			code: ErrorCodeJoinInputRequired,
		},
		{
			name: "batch mode refused",
			req: models.JobRequest{
				ToolID:     ToolIDFilesJoin,
				Mode:       "batch",
				InputPaths: []string{input},
			},
			code: ErrorCodeJoinOptionInvalid,
		},
		{
			name: "directory input",
			req:  joinRequestFor([]string{dirPart}, ""),
			code: ErrorCodeJoinInputDirectory,
		},
		{
			name: "symlink input",
			req:  joinRequestFor([]string{linkPart}, ""),
			code: ErrorCodeJoinInputSymlink,
		},
		{
			name: "not a part name",
			req:  joinRequestFor([]string{notPart}, ""),
			code: ErrorCodeJoinInputInvalid,
		},
		{
			name: "symlink sibling part",
			req:  joinRequestFor([]string{filepath.Join(symlinkSiblingDir, "set.part001")}, ""),
			code: ErrorCodeJoinInputSymlink,
		},
		{
			name: "invalid output dir",
			req:  joinRequestFor([]string{input}, badOutput),
			code: ErrorCodeJoinOutputDirInvalid,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			plan, planErr := NewJoinTool().Plan(context.Background(), tt.req)
			if planErr == nil || planErr.DetailCode != tt.code {
				t.Fatalf("plan error = %+v, want %s", planErr, tt.code)
			}
			if plan.Success || plan.Error == nil {
				t.Fatalf("plan = %+v, want failed", plan)
			}
			if _, err := os.Lstat(filepath.Join(dir, "sample")); !os.IsNotExist(err) {
				t.Fatalf("failed plan must not write output: %v", err)
			}
		})
	}
}

func TestJoinPlanDoesNotWriteAndCollisionSuffix(t *testing.T) {
	dir := t.TempDir()
	partsDir := filepath.Join(dir, "parts")
	if err := os.Mkdir(partsDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	data := splitFixtureData(1200, 111)
	part1 := filepath.Join(partsDir, "data.part001")
	part2 := filepath.Join(partsDir, "data.part002")
	writeSplitFixture(t, part1, data[:1024])
	writeSplitFixture(t, part2, data[1024:])
	manifest := SplitManifest{
		Format:        splitManifestFormat,
		Version:       splitManifestVersion,
		OriginalName:  "data.bin",
		SizeBytes:     int64(len(data)),
		SHA256:        splitFixtureSHA(data),
		PartSizeBytes: 1024,
		PartCount:     2,
		Parts: []SplitManifestPart{
			{Name: "data.part001", SizeBytes: 1024},
			{Name: "data.part002", SizeBytes: int64(len(data) - 1024)},
		},
	}
	if err := writeSplitManifest(filepath.Join(partsDir, "data.parts.json"), manifest); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatalf("mkdir out: %v", err)
	}
	existing := filepath.Join(outDir, "data.bin")
	writeSplitFixture(t, existing, []byte("keep me"))

	req := joinRequestFor([]string{part1}, outDir)
	plan := planJoin(t, req)
	wantOutput := filepath.Join(outDir, "data-2.bin")
	if plan.Outputs[0].OutputPath != wantOutput || !plan.Outputs[0].Adjusted {
		t.Fatalf("planned = %+v, want %s", plan.Outputs[0], wantOutput)
	}
	if len(plan.Warnings) == 0 || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("collision must warn: %v / %v", plan.Warnings, plan.Outputs[0].Warnings)
	}
	if _, err := os.Lstat(wantOutput); !os.IsNotExist(err) {
		t.Fatalf("plan must not create output: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(partsDir, "data")); !os.IsNotExist(err) {
		t.Fatalf("plan must not create default output: %v", err)
	}

	items, execErr := joinTestExecute(t, req, plan, context.Background(), nil)
	if execErr != nil || len(items) != 1 || !items[0].Success {
		t.Fatalf("execute = %+v err=%+v", items, execErr)
	}
	if got, err := os.ReadFile(existing); err != nil || string(got) != "keep me" {
		t.Fatalf("existing output modified: %q err=%v", got, err)
	}
	restored, err := os.ReadFile(wantOutput)
	if err != nil || string(restored) != string(data) {
		t.Fatalf("restored bytes differ: err=%v", err)
	}
}

func TestJoinCancellationRemovesStagedFile(t *testing.T) {
	dir := t.TempDir()
	partsDir := filepath.Join(dir, "parts")
	if err := os.Mkdir(partsDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	data := splitFixtureData(3*1024, 121)
	for index := 0; index < 3; index++ {
		start := index * 1024
		end := start + 1024
		writeSplitFixture(t, filepath.Join(partsDir, splitPartName("data", index+1, 3)), data[start:end])
	}
	outDir := filepath.Join(dir, "out")
	if err := os.Mkdir(outDir, 0o755); err != nil {
		t.Fatalf("mkdir out: %v", err)
	}
	req := joinRequestFor([]string{filepath.Join(partsDir, "data.part001")}, outDir)
	plan := planJoin(t, req)

	// Calls: part 1 loop check, part 1 copy check, part 2 loop check.
	ctx := newCancelAfterChecks(2)
	items, execErr := joinTestExecute(t, req, plan, ctx, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeJoinCancelled {
		t.Fatalf("cancel error = %+v, want %s", execErr, ErrorCodeJoinCancelled)
	}
	if len(items) != 1 || items[0].Success || items[0].Error == nil || items[0].Error.DetailCode != ErrorCodeJoinCancelled {
		t.Fatalf("cancel items = %+v", items)
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatalf("read out dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("cancelled join left files behind: %v", entries)
	}
}

func TestSplitJoinErrorCodesAreCanonical(t *testing.T) {
	tests := map[string]string{
		ErrorCodeSplitInputRequired:     models.ErrorCodeValidationInvalidInput,
		ErrorCodeSplitInputNotFound:     models.ErrorCodeValidationInvalidInput,
		ErrorCodeSplitInputSymlink:      models.ErrorCodeValidationInvalidInput,
		ErrorCodeSplitInputDirectory:    models.ErrorCodeValidationInvalidInput,
		ErrorCodeSplitPartSizeTooSmall:  models.ErrorCodeValidationInvalidInput,
		ErrorCodeSplitTooManyParts:      models.ErrorCodeValidationInvalidInput,
		ErrorCodeSplitOutputExists:      models.ErrorCodeValidationInvalidInput,
		ErrorCodeSplitInputError:        models.ErrorCodeExecIOTransient,
		ErrorCodeSplitWriteFailed:       models.ErrorCodeExecIOTransient,
		ErrorCodeSplitVerifyFailed:      models.ErrorCodeUnclassified,
		ErrorCodeSplitCancelled:         models.ErrorCodeCancelledByUser,
		ErrorCodeJoinInputRequired:      models.ErrorCodeValidationInvalidInput,
		ErrorCodeJoinInputSymlink:       models.ErrorCodeValidationInvalidInput,
		ErrorCodeJoinPartMissing:        models.ErrorCodeValidationInvalidInput,
		ErrorCodeJoinPartsNonContiguous: models.ErrorCodeValidationInvalidInput,
		ErrorCodeJoinManifestInvalid:    models.ErrorCodeValidationInvalidInput,
		ErrorCodeJoinManifestMismatch:   models.ErrorCodeValidationInvalidInput,
		ErrorCodeJoinHashMismatch:       models.ErrorCodeUnclassified,
		ErrorCodeJoinSizeMismatch:       models.ErrorCodeUnclassified,
		ErrorCodeJoinVerifyFailed:       models.ErrorCodeUnclassified,
		ErrorCodeJoinReadFailed:         models.ErrorCodeExecIOTransient,
		ErrorCodeJoinWriteFailed:        models.ErrorCodeExecIOTransient,
		ErrorCodeJoinCancelled:          models.ErrorCodeCancelledByUser,
	}
	for code, want := range tests {
		if got := models.CanonicalErrorCode(code); got != want {
			t.Errorf("CanonicalErrorCode(%s) = %s, want %s", code, got, want)
		}
	}
}
