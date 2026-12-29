package image

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// eraseStubCall records one RunErase invocation.
type eraseStubCall struct {
	dir        string
	pythonPath string
	args       []string
	env        []string
}

func (c eraseStubCall) argAfter(flag string) string {
	for index, arg := range c.args {
		if arg == flag && index+1 < len(c.args) {
			return c.args[index+1]
		}
	}

	return ""
}

type eraseStubRunner struct {
	mu      sync.Mutex
	calls   []eraseStubCall
	handler func(ctx context.Context, call eraseStubCall, onLine func(string)) error
}

func (r *eraseStubRunner) RunErase(ctx context.Context, dir, pythonPath string, args []string, env []string, onLine func(string)) error {
	r.mu.Lock()
	call := eraseStubCall{
		dir:        dir,
		pythonPath: pythonPath,
		args:       append([]string{}, args...),
		env:        append([]string{}, env...),
	}
	r.calls = append(r.calls, call)
	r.mu.Unlock()

	if r.handler != nil {
		return r.handler(ctx, call, onLine)
	}

	return nil
}

func (r *eraseStubRunner) recorded() []eraseStubCall {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]eraseStubCall{}, r.calls...)
}

func eraseBridgeEventLine(t *testing.T, event string, index, width, height, regions int, output string) string {
	t.Helper()

	payload, err := json.Marshal(map[string]any{
		"event":   event,
		"index":   index,
		"total":   1,
		"output":  output,
		"width":   width,
		"height":  height,
		"regions": regions,
		"message": "stub bridge detail",
	})
	if err != nil {
		t.Fatalf("marshal stub event: %v", err)
	}

	return string(payload)
}

func writeErasePNG(t *testing.T, path string, width, height int) {
	t.Helper()

	writeUpscalePNG(t, path, width, height)
}

func writeEraseJPEG(t *testing.T, path string, width, height int) {
	t.Helper()

	writeRestoreJPEG(t, path, width, height)
}

func fakeEraseModelFile(t *testing.T, dir string) string {
	t.Helper()

	return fakeRestoreModelFile(t, dir, "lama_fp32.onnx")
}

func TestParseEraseRegionsJSON(t *testing.T) {
	valid := []struct {
		name string
		raw  string
		want []EraseRegion
	}{
		{
			name: "single region",
			raw:  `[{"x":0.1,"y":0.2,"w":0.3,"h":0.4}]`,
			want: []EraseRegion{{X: 0.1, Y: 0.2, W: 0.3, H: 0.4}},
		},
		{
			name: "boundary edges",
			raw:  `[{"x":0,"y":0,"w":1,"h":1},{"x":0.5,"y":0.5,"w":0.5,"h":0.5}]`,
			want: []EraseRegion{{X: 0, Y: 0, W: 1, H: 1}, {X: 0.5, Y: 0.5, W: 0.5, H: 0.5}},
		},
	}
	for _, test := range valid {
		t.Run(test.name, func(t *testing.T) {
			regions, err := ParseEraseRegionsJSON(test.raw)
			if err != nil {
				t.Fatalf("unexpected regions error: %+v", err)
			}
			if len(regions) != len(test.want) {
				t.Fatalf("regions = %+v, want %+v", regions, test.want)
			}
			for index := range regions {
				if regions[index] != test.want[index] {
					t.Fatalf("region %d = %+v, want %+v", index, regions[index], test.want[index])
				}
			}
		})
	}

	invalid := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: "  "},
		{name: "malformed", raw: "{"},
		{name: "not array", raw: `{"x":0,"y":0,"w":1,"h":1}`},
		{name: "null", raw: `null`},
		{name: "empty array", raw: `[]`},
		{name: "missing field", raw: `[{"x":0,"y":0,"w":1}]`},
		{name: "null field", raw: `[{"x":null,"y":0,"w":1,"h":1}]`},
		{name: "extra field", raw: `[{"x":0,"y":0,"w":1,"h":1,"z":2}]`},
		{name: "string field", raw: `[{"x":"0","y":0,"w":1,"h":1}]`},
		{name: "bool field", raw: `[{"x":0,"y":0,"w":true,"h":1}]`},
		{name: "trailing value", raw: `[{"x":0,"y":0,"w":1,"h":1}] []`},
		{name: "zero width", raw: `[{"x":0,"y":0,"w":0,"h":1}]`},
		{name: "negative x", raw: `[{"x":-0.1,"y":0,"w":0.2,"h":0.2}]`},
		{name: "exceeds right edge", raw: `[{"x":0.8,"y":0,"w":0.3,"h":0.2}]`},
		{name: "exceeds bottom edge", raw: `[{"x":0,"y":0.8,"w":0.2,"h":0.3}]`},
		{name: "x above one", raw: `[{"x":1.1,"y":0,"w":0.1,"h":0.1}]`},
		{name: "too many regions", raw: strings.Repeat(`{"x":0,"y":0,"w":0.1,"h":0.1},`, 21)},
	}
	for _, test := range invalid {
		t.Run(test.name, func(t *testing.T) {
			raw := test.raw
			if test.name == "too many regions" {
				raw = "[" + strings.TrimSuffix(raw, ",") + "]"
			}
			_, err := ParseEraseRegionsJSON(raw)
			if err == nil || err.Code != EraseCodeRegionsInvalid {
				t.Fatalf("expected a regions error, got %+v", err)
			}
		})
	}

	oversized := "[{\"x\":0,\"y\":0,\"w\":0.5,\"h\":0.5}]" + strings.Repeat(" ", eraseMaxRegionsJSONBytes)
	if _, err := ParseEraseRegionsJSON(oversized); err == nil || err.Code != EraseCodeRegionsInvalid {
		t.Fatalf("expected an oversized regions error, got %+v", err)
	}
}

func TestNormalizeEraseOptions(t *testing.T) {
	tests := []struct {
		name    string
		regions []EraseRegion
		wantErr bool
	}{
		{name: "one region", regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}},
		{name: "full canvas", regions: []EraseRegion{{X: 0, Y: 0, W: 1, H: 1}}},
		{name: "tolerance at edge", regions: []EraseRegion{{X: 0.3, Y: 0.3, W: 0.7 + 1e-9, H: 0.7}}},
		{name: "empty", regions: nil, wantErr: true},
		{name: "zero width", regions: []EraseRegion{{X: 0, Y: 0, W: 0, H: 0.2}}, wantErr: true},
		{name: "negative", regions: []EraseRegion{{X: -0.1, Y: 0, W: 0.2, H: 0.2}}, wantErr: true},
		{name: "overflow", regions: []EraseRegion{{X: 0.9, Y: 0, W: 0.2, H: 0.2}}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			normalized, err := NormalizeEraseOptions(EraseOptions{Regions: test.regions})
			if test.wantErr {
				if err == nil || err.Code != EraseCodeRegionsInvalid {
					t.Fatalf("expected a regions error, got %+v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %+v", err)
			}
			if len(normalized.Regions) != len(test.regions) {
				t.Fatalf("normalized regions = %+v", normalized.Regions)
			}
		})
	}
}

func TestEraseRunsBridgeWithExpectedArguments(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	output := filepath.Join(dir, "photo_erased.png")
	writeErasePNG(t, input, 24, 16)
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	runner := &eraseStubRunner{}
	runner.handler = func(_ context.Context, call eraseStubCall, onLine func(string)) error {
		outDir := call.argAfter("--out-dir")
		generated := filepath.Join(outDir, "out-0.png")
		writeErasePNG(t, generated, 24, 16)
		onLine(eraseBridgeEventLine(t, "done", 0, 24, 16, 2, generated))
		onLine(eraseBridgeEventLine(t, "progress", 0, 0, 0, 0, ""))

		return nil
	}

	regions := []EraseRegion{{X: 0.1, Y: 0.2, W: 0.3, H: 0.4}}
	var progress []int
	outcomes, err := EraseImages(context.Background(), runner, python, model, "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{Regions: regions}, func(current, total int) {
		if total != 1 {
			t.Fatalf("progress total = %d, want 1", total)
		}
		progress = append(progress, current)
	})
	if err != nil {
		t.Fatalf("unexpected erase error: %v", err)
	}
	if len(outcomes) != 1 || outcomes[0].Width != 24 || outcomes[0].Height != 16 || outcomes[0].Regions != 2 {
		t.Fatalf("unexpected outcomes: %+v", outcomes)
	}
	if len(progress) != 1 || progress[0] != 1 {
		t.Fatalf("unexpected progress: %v", progress)
	}
	if _, statErr := os.Stat(output); statErr != nil {
		t.Fatalf("expected the published output: %v", statErr)
	}

	calls := runner.recorded()
	if len(calls) != 1 {
		t.Fatalf("expected one bridge process, got %d", len(calls))
	}
	call := calls[0]
	if call.pythonPath != absoluteImagePath(python) {
		t.Fatalf("interpreter = %q", call.pythonPath)
	}
	if call.argAfter("--model") != absoluteImagePath(model) {
		t.Fatalf("model = %q", call.argAfter("--model"))
	}
	if call.argAfter("--format") != "png" || call.argAfter("--quality") != "92" {
		t.Fatalf("unexpected bridge flags: %v", call.args)
	}
	if got := call.argAfter("--regions-json"); got != `[{"x":0.1,"y":0.2,"w":0.3,"h":0.4}]` {
		t.Fatalf("regions JSON = %q", got)
	}
	if !strings.HasSuffix(call.argAfter("--out-dir"), string(filepath.Separator)+"out-0") {
		t.Fatalf("unexpected out dir: %q", call.argAfter("--out-dir"))
	}
	if last := call.args[len(call.args)-1]; last != absoluteImagePath(input) {
		t.Fatalf("input argument = %q, want %q", last, absoluteImagePath(input))
	}
	if !containsString(call.env, "PYTHONNOUSERSITE=1") {
		t.Fatalf("expected a sanitized environment, got %v", call.env)
	}
}

func TestEraseChunksMixedFormatsAndPreservesExtensions(t *testing.T) {
	dir := t.TempDir()
	inputs := []string{
		filepath.Join(dir, "first.png"),
		filepath.Join(dir, "second.jpg"),
		filepath.Join(dir, "third.jpeg"),
		filepath.Join(dir, "fourth.png"),
	}
	outputs := []string{
		filepath.Join(dir, "first_erased.png"),
		filepath.Join(dir, "second_erased.jpg"),
		filepath.Join(dir, "third_erased.jpeg"),
		filepath.Join(dir, "fourth_erased.png"),
	}
	writeErasePNG(t, inputs[0], 12, 10)
	writeEraseJPEG(t, inputs[1], 14, 10)
	writeEraseJPEG(t, inputs[2], 16, 10)
	writeErasePNG(t, inputs[3], 18, 10)
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	dimensions := map[string][2]int{
		"first.png":  {12, 10},
		"second.jpg": {14, 10},
		"third.jpeg": {16, 10},
		"fourth.png": {18, 10},
	}
	runner := &eraseStubRunner{}
	runner.handler = func(_ context.Context, call eraseStubCall, onLine func(string)) error {
		outDir := call.argAfter("--out-dir")
		format := call.argAfter("--format")
		extension := format
		if format == "jpeg" {
			extension = "jpg"
		}
		args := call.args
		outDirIndex := -1
		for index, arg := range args {
			if arg == "--out-dir" {
				outDirIndex = index
				break
			}
		}
		if outDirIndex < 0 || outDirIndex+1 >= len(args) {
			t.Fatal("missing out dir in bridge args")
		}
		chunkInputs := args[outDirIndex+2:]
		for localIndex, input := range chunkInputs {
			size := dimensions[filepath.Base(input)]
			generated := filepath.Join(outDir, fmt.Sprintf("out-%d.%s", localIndex, extension))
			if format == "jpeg" {
				writeEraseJPEG(t, generated, size[0], size[1])
			} else {
				writeErasePNG(t, generated, size[0], size[1])
			}
			onLine(eraseBridgeEventLine(t, "done", localIndex, size[0], size[1], 1, generated))
			onLine(eraseBridgeEventLine(t, "progress", localIndex, 0, 0, 0, ""))
		}

		return nil
	}

	items := make([]EraseItem, len(inputs))
	for index := range inputs {
		items[index] = EraseItem{InputPath: inputs[index], OutputPath: outputs[index]}
	}
	var progress []int
	outcomes, err := EraseImages(context.Background(), runner, python, model, "", items,
		EraseOptions{Regions: []EraseRegion{{X: 0.2, Y: 0.2, W: 0.2, H: 0.2}}},
		func(current, total int) {
			if total != len(inputs) {
				t.Fatalf("progress total = %d, want %d", total, len(inputs))
			}
			progress = append(progress, current)
		})
	if err != nil {
		t.Fatalf("unexpected erase error: %v", err)
	}
	if len(outcomes) != len(inputs) {
		t.Fatalf("expected %d outcomes, got %+v", len(inputs), outcomes)
	}
	for index, output := range outputs {
		meta, metaErr := readPlanImageMeta(output)
		if metaErr != nil {
			t.Fatalf("read output %d meta: %v", index, metaErr)
		}
		if meta.Width != outcomes[index].Width || meta.Height != outcomes[index].Height {
			t.Fatalf("output %d dimensions = %dx%d, outcome = %+v", index, meta.Width, meta.Height, outcomes[index])
		}
	}

	calls := runner.recorded()
	if len(calls) != 3 {
		t.Fatalf("expected three same-format chunks, got %d", len(calls))
	}
	if got := []string{calls[0].argAfter("--format"), calls[1].argAfter("--format"), calls[2].argAfter("--format")}; strings.Join(got, ",") != "png,jpeg,png" {
		t.Fatalf("chunk formats = %v, want png,jpeg,png", got)
	}
	if len(calls[1].args) < 2 || calls[1].args[len(calls[1].args)-2] != absoluteImagePath(inputs[1]) || calls[1].args[len(calls[1].args)-1] != absoluteImagePath(inputs[2]) {
		t.Fatalf("second chunk inputs = %v", calls[1].args)
	}
	if len(progress) != 4 || progress[0] != 1 || progress[1] != 2 || progress[2] != 3 || progress[3] != 4 {
		t.Fatalf("unexpected progress mapping: %v", progress)
	}
}

func TestEraseRejectsWrongOutputDimensions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	output := filepath.Join(dir, "photo_erased.png")
	writeErasePNG(t, input, 8, 8)
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	runner := &eraseStubRunner{}
	runner.handler = func(_ context.Context, call eraseStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.png")
		writeErasePNG(t, generated, 10, 10)
		onLine(eraseBridgeEventLine(t, "done", 0, 10, 10, 1, generated))

		return nil
	}

	_, err := EraseImages(context.Background(), runner, python, model, "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	if err == nil {
		t.Fatal("expected a wrong-size output to fail verification")
	}

	var eraseErr *EraseError
	if !errors.As(err, &eraseErr) {
		t.Fatalf("expected an EraseError, got %T", err)
	}
	if len(eraseErr.Failures) != 1 || eraseErr.Failures[0].Code != EraseCodeVerifyFailed {
		t.Fatalf("expected a verification failure, got %+v", eraseErr.Failures)
	}
	if !strings.Contains(eraseErr.Failures[0].Cause.Error(), "want 8x8") {
		t.Fatalf("expected the expected dimensions in the cause, got %v", eraseErr.Failures[0].Cause)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a failed verification must not publish output, got %v", statErr)
	}
}

func TestEraseRejectsWrongOutputFormat(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.webp")
	output := filepath.Join(dir, "photo_erased.webp")
	// A PNG payload behind a .webp name: the engine expects webp, then the
	// bridge output decodes as png and verification refuses it.
	writeErasePNG(t, input, 8, 8)
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	runner := &eraseStubRunner{}
	runner.handler = func(_ context.Context, call eraseStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.webp")
		writeErasePNG(t, generated, 8, 8)
		onLine(eraseBridgeEventLine(t, "done", 0, 8, 8, 1, generated))

		return nil
	}

	_, err := EraseImages(context.Background(), runner, python, model, "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	if err == nil {
		t.Fatal("expected a wrong-format output to fail verification")
	}
	var eraseErr *EraseError
	if !errors.As(err, &eraseErr) || len(eraseErr.Failures) != 1 || eraseErr.Failures[0].Code != EraseCodeVerifyFailed {
		t.Fatalf("expected a verification failure, got %+v", err)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a failed verification must not publish output, got %v", statErr)
	}
}

func TestEraseRejectsInvalidRegionCountFromBridge(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	output := filepath.Join(dir, "photo_erased.png")
	writeErasePNG(t, input, 8, 8)
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	runner := &eraseStubRunner{}
	runner.handler = func(_ context.Context, call eraseStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.png")
		writeErasePNG(t, generated, 8, 8)
		onLine(eraseBridgeEventLine(t, "done", 0, 8, 8, 0, generated))

		return nil
	}

	_, err := EraseImages(context.Background(), runner, python, model, "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	var eraseErr *EraseError
	if !errors.As(err, &eraseErr) || len(eraseErr.Failures) != 1 || eraseErr.Failures[0].Code != EraseCodeVerifyFailed {
		t.Fatalf("expected a verification failure for regions=0, got %+v", err)
	}
}

func TestEraseCancellationRollsBackPublishedOutputs(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	output := filepath.Join(dir, "photo_erased.png")
	writeErasePNG(t, input, 8, 8)
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runner := &eraseStubRunner{}
	runner.handler = func(runCtx context.Context, call eraseStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.png")
		writeErasePNG(t, generated, 8, 8)
		onLine(eraseBridgeEventLine(t, "done", 0, 8, 8, 1, generated))
		cancel()
		<-runCtx.Done()

		return runCtx.Err()
	}

	_, err := EraseImages(ctx, runner, python, model, "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	if err == nil {
		t.Fatal("expected a cancellation")
	}
	var eraseErr *EraseError
	if !errors.As(err, &eraseErr) || eraseErr.Code != EraseCodeCancelled {
		t.Fatalf("expected a cancelled error, got %+v", err)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("cancellation must roll back published output, got %v", statErr)
	}
}

func TestErasePerItemErrorRollsBackBatch(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.png")
	second := filepath.Join(dir, "second.png")
	firstOut := filepath.Join(dir, "first_erased.png")
	secondOut := filepath.Join(dir, "second_erased.png")
	writeErasePNG(t, first, 8, 8)
	writeErasePNG(t, second, 8, 8)
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	runner := &eraseStubRunner{}
	runner.handler = func(_ context.Context, call eraseStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.png")
		writeErasePNG(t, generated, 8, 8)
		onLine(eraseBridgeEventLine(t, "done", 0, 8, 8, 1, generated))
		onLine(eraseBridgeEventLine(t, "error", 1, 0, 0, 0, ""))
		onLine(eraseBridgeEventLine(t, "progress", 0, 0, 0, 0, ""))
		onLine(eraseBridgeEventLine(t, "progress", 1, 0, 0, 0, ""))

		return nil
	}

	_, err := EraseImages(context.Background(), runner, python, model, "", []EraseItem{
		{InputPath: first, OutputPath: firstOut},
		{InputPath: second, OutputPath: secondOut},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	if err == nil {
		t.Fatal("expected the job to fail")
	}
	var eraseErr *EraseError
	if !errors.As(err, &eraseErr) || eraseErr.Code != EraseCodeBatchFailed {
		t.Fatalf("expected a batch failure, got %+v", err)
	}
	if len(eraseErr.Failures) != 2 {
		t.Fatalf("expected two per-item failures, got %+v", eraseErr.Failures)
	}
	if eraseErr.Failures[1].Code != EraseCodeProcessFailed || !strings.Contains(eraseErr.Failures[1].Cause.Error(), "stub bridge detail") {
		t.Fatalf("expected the bridge error to map to the second item, got %+v", eraseErr.Failures[1])
	}
	if eraseErr.Failures[0].Code != EraseCodeBatchFailed {
		t.Fatalf("expected the published item to be rolled back, got %+v", eraseErr.Failures[0])
	}
	for _, path := range []string{firstOut, secondOut} {
		if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("a failed job must remove %s, got %v", path, statErr)
		}
	}
}

func TestErasePreflightRejectsUnsupportedInputAndTooLargeImage(t *testing.T) {
	dir := t.TempDir()
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	gif := filepath.Join(dir, "anim.gif")
	if err := os.WriteFile(gif, []byte("GIF89a"), 0o644); err != nil {
		t.Fatalf("write gif: %v", err)
	}
	_, err := EraseImages(context.Background(), &eraseStubRunner{}, python, model, "", []EraseItem{
		{InputPath: gif, OutputPath: filepath.Join(dir, "anim_erased.gif")},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	var eraseErr *EraseError
	if !errors.As(err, &eraseErr) || eraseErr.Code != EraseCodeInputUnsupported {
		t.Fatalf("expected unsupported input error, got %+v", err)
	}

	input := filepath.Join(dir, "large.png")
	writeErasePNG(t, input, 8, 8)
	originalLimit := eraseMaxImagePixels
	eraseMaxImagePixels = 10
	t.Cleanup(func() {
		eraseMaxImagePixels = originalLimit
	})
	_, err = EraseImages(context.Background(), &eraseStubRunner{}, python, model, "", []EraseItem{
		{InputPath: input, OutputPath: filepath.Join(dir, "large_erased.png")},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	if !errors.As(err, &eraseErr) || eraseErr.Code != EraseCodeInputTooLarge {
		t.Fatalf("expected too-large input error, got %+v", err)
	}
}

func TestErasePreflightRejectsInvalidModelAndOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	output := filepath.Join(dir, "photo_erased.png")
	writeErasePNG(t, input, 8, 8)
	python := fakeUpscalePython(t, dir)
	model := fakeEraseModelFile(t, dir)

	_, err := EraseImages(context.Background(), &eraseStubRunner{}, python, model, "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{}, nil)
	var eraseErr *EraseError
	if !errors.As(err, &eraseErr) || eraseErr.Code != EraseCodeRegionsInvalid {
		t.Fatalf("expected a regions error, got %+v", err)
	}

	_, err = EraseImages(context.Background(), &eraseStubRunner{}, python, filepath.Join(dir, "missing.onnx"), "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	if !errors.As(err, &eraseErr) || eraseErr.Code != EraseCodeModelUnavailable {
		t.Fatalf("expected a model error, got %+v", err)
	}

	_, err = EraseImages(context.Background(), &eraseStubRunner{}, filepath.Join(dir, "missing-python"), model, "", []EraseItem{
		{InputPath: input, OutputPath: output},
	}, EraseOptions{Regions: []EraseRegion{{X: 0.1, Y: 0.1, W: 0.2, H: 0.2}}}, nil)
	if !errors.As(err, &eraseErr) || eraseErr.Code != EraseCodeRuntimeUnavailable {
		t.Fatalf("expected a runtime error, got %+v", err)
	}
}

func TestEraseBridgeSourcePinsTheValidatedContract(t *testing.T) {
	source := string(eraseBridgeSource)
	for _, needle := range []string{
		"--model", "--regions-json", "--format", "--quality", "--out-dir",
		`"progress"`, `"done"`, `"error"`, "CPUExecutionProvider",
		"LAMA_SIZE", "CONTEXT_PIXELS", "DILATE_PIXELS",
		"plan_crop", "image_tensor", "mask_tensor", "decode_output",
		"composite_into", "ImageDraw", "GaussianBlur", "ImageOps.exif_transpose",
		"input named", "0..255", "Image.Resampling.BICUBIC", "Image.Resampling.LANCZOS",
	} {
		if !strings.Contains(source, needle) {
			t.Fatalf("bridge source is missing %q", needle)
		}
	}
}

func TestEraseRunnerBoundsStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stderr fixture uses a POSIX shell")
	}

	runner := &ExecEraseCommandRunner{}
	err := runner.RunErase(context.Background(), t.TempDir(), "/bin/sh", []string{
		"-c", "for i in $(seq 1 200); do echo line-$i >&2; done; exit 3",
	}, nil, nil)
	if err == nil {
		t.Fatal("expected the command to fail")
	}
	var commandErr *EraseCommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("expected an EraseCommandError, got %T", err)
	}
	if !strings.Contains(commandErr.Stderr, "line-200") {
		t.Fatalf("expected the newest stderr line, got %q", commandErr.Stderr)
	}
	if strings.Contains(commandErr.Stderr, "line-1\n") {
		t.Fatalf("expected old stderr lines to be dropped, got %q", commandErr.Stderr)
	}
	if len(commandErr.Stderr) > rembgStderrMaxBytes {
		t.Fatalf("stderr tail is not bounded: %d bytes", len(commandErr.Stderr))
	}
}

func TestEraseRunnerCancellationKillsTheProcessTree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the process-tree fixture uses a POSIX shell")
	}

	dir := t.TempDir()
	marker := filepath.Join(dir, "alive")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runner := &ExecEraseCommandRunner{}
	started := make(chan struct{})
	go func() {
		close(started)
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	<-started

	startedAt := time.Now()
	err := runner.RunErase(ctx, dir, "/bin/sh", []string{
		"-c", "sleep 1; echo alive > " + marker + " & wait",
	}, nil, nil)
	if err == nil {
		t.Fatal("expected the killed process to report an error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected a context cancellation error, got %v", err)
	}
	if elapsed := time.Since(startedAt); elapsed > 2*time.Second {
		t.Fatalf("cancellation took %s; the process tree was not killed", elapsed)
	}

	time.Sleep(1200 * time.Millisecond)
	if _, statErr := os.Stat(marker); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the child process survived cancellation, marker exists: %v", statErr)
	}
}
