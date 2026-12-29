package image

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// restoreStubCall records one RunRestore invocation.
type restoreStubCall struct {
	dir        string
	pythonPath string
	args       []string
	env        []string
}

func (c restoreStubCall) argAfter(flag string) string {
	for index, arg := range c.args {
		if arg == flag && index+1 < len(c.args) {
			return c.args[index+1]
		}
	}

	return ""
}

type restoreStubRunner struct {
	mu      sync.Mutex
	calls   []restoreStubCall
	handler func(ctx context.Context, call restoreStubCall, onLine func(string)) error
}

func (r *restoreStubRunner) RunRestore(ctx context.Context, dir, pythonPath string, args []string, env []string, onLine func(string)) error {
	r.mu.Lock()
	call := restoreStubCall{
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

func (r *restoreStubRunner) recorded() []restoreStubCall {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]restoreStubCall{}, r.calls...)
}

func restoreBridgeEventLine(t *testing.T, event string, index, width, height, faces int, output string) string {
	t.Helper()

	payload, err := json.Marshal(map[string]any{
		"event":   event,
		"index":   index,
		"total":   1,
		"output":  output,
		"width":   width,
		"height":  height,
		"faces":   faces,
		"message": "stub bridge detail",
	})
	if err != nil {
		t.Fatalf("marshal stub event: %v", err)
	}

	return string(payload)
}

func writeRestorePNG(t *testing.T, path string, width, height int) {
	t.Helper()

	writeUpscalePNG(t, path, width, height)
}

func writeRestoreJPEG(t *testing.T, path string, width, height int) {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 8), G: uint8(y * 8), B: 200, A: 255})
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer file.Close()
	if err := jpeg.Encode(file, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

func fakeRestoreModelFile(t *testing.T, dir, name string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	payload := make([]byte, restoreMinimumModelBytes)
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		t.Fatalf("write fake model %s: %v", name, err)
	}

	return path
}

func TestRestoreNormalizeOptions(t *testing.T) {
	tests := []struct {
		name    string
		blend   int
		wantErr bool
	}{
		{name: "zero", blend: 0},
		{name: "default", blend: 70},
		{name: "maximum", blend: 100},
		{name: "negative", blend: -1, wantErr: true},
		{name: "above maximum", blend: 101, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			normalized, err := NormalizeRestoreOptions(RestoreOptions{BlendPercent: test.blend})
			if test.wantErr {
				if err == nil || err.Code != RestoreCodeInvalidOption {
					t.Fatalf("expected an invalid option error, got %+v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if normalized.BlendPercent != test.blend {
				t.Fatalf("blend = %d, want %d", normalized.BlendPercent, test.blend)
			}
		})
	}
}

func TestRestoreRunsBridgeWithExpectedArguments(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	output := filepath.Join(dir, "photo_restored.png")
	writeRestorePNG(t, input, 24, 16)
	python := fakeUpscalePython(t, dir)
	detector := fakeRestoreModelFile(t, dir, "yunet.onnx")
	model := fakeRestoreModelFile(t, dir, "restoreformer.onnx")

	runner := &restoreStubRunner{}
	runner.handler = func(_ context.Context, call restoreStubCall, onLine func(string)) error {
		outDir := call.argAfter("--out-dir")
		generated := filepath.Join(outDir, "out-0.png")
		writeRestorePNG(t, generated, 24, 16)
		onLine(restoreBridgeEventLine(t, "done", 0, 24, 16, 2, generated))
		onLine(restoreBridgeEventLine(t, "progress", 0, 0, 0, 0, ""))

		return nil
	}

	var progress []int
	outcomes, err := RestoreImages(context.Background(), runner, python, detector, model, "", []RestoreItem{
		{InputPath: input, OutputPath: output},
	}, RestoreOptions{BlendPercent: 70}, func(current, total int) {
		if total != 1 {
			t.Fatalf("progress total = %d, want 1", total)
		}
		progress = append(progress, current)
	})
	if err != nil {
		t.Fatalf("unexpected restore error: %v", err)
	}
	if len(outcomes) != 1 || outcomes[0].Width != 24 || outcomes[0].Height != 16 || outcomes[0].Faces != 2 {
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
	if call.argAfter("--detector-model") != absoluteImagePath(detector) {
		t.Fatalf("detector = %q", call.argAfter("--detector-model"))
	}
	if call.argAfter("--restore-model") != absoluteImagePath(model) {
		t.Fatalf("restore model = %q", call.argAfter("--restore-model"))
	}
	if call.argAfter("--blend") != "70" || call.argAfter("--format") != "png" || call.argAfter("--quality") != "92" {
		t.Fatalf("unexpected bridge flags: %v", call.args)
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

func TestRestoreChunksMixedFormatsAndPreservesExtensions(t *testing.T) {
	dir := t.TempDir()
	inputs := []string{
		filepath.Join(dir, "first.png"),
		filepath.Join(dir, "second.jpg"),
		filepath.Join(dir, "third.jpeg"),
		filepath.Join(dir, "fourth.png"),
	}
	outputs := []string{
		filepath.Join(dir, "first_restored.png"),
		filepath.Join(dir, "second_restored.jpg"),
		filepath.Join(dir, "third_restored.jpeg"),
		filepath.Join(dir, "fourth_restored.png"),
	}
	writeRestorePNG(t, inputs[0], 12, 10)
	writeRestoreJPEG(t, inputs[1], 14, 10)
	writeRestoreJPEG(t, inputs[2], 16, 10)
	writeRestorePNG(t, inputs[3], 18, 10)
	python := fakeUpscalePython(t, dir)
	detector := fakeRestoreModelFile(t, dir, "yunet.onnx")
	model := fakeRestoreModelFile(t, dir, "restoreformer.onnx")

	dimensions := map[string][2]int{
		"first.png":  {12, 10},
		"second.jpg": {14, 10},
		"third.jpeg": {16, 10},
		"fourth.png": {18, 10},
	}
	runner := &restoreStubRunner{}
	runner.handler = func(_ context.Context, call restoreStubCall, onLine func(string)) error {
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
				writeRestoreJPEG(t, generated, size[0], size[1])
			} else {
				writeRestorePNG(t, generated, size[0], size[1])
			}
			onLine(restoreBridgeEventLine(t, "done", localIndex, size[0], size[1], 1, generated))
			onLine(restoreBridgeEventLine(t, "progress", localIndex, 0, 0, 0, ""))
		}

		return nil
	}

	items := make([]RestoreItem, len(inputs))
	for index := range inputs {
		items[index] = RestoreItem{InputPath: inputs[index], OutputPath: outputs[index]}
	}
	var progress []int
	outcomes, err := RestoreImages(context.Background(), runner, python, detector, model, "", items, RestoreOptions{BlendPercent: 55}, func(current, total int) {
		if total != len(inputs) {
			t.Fatalf("progress total = %d, want %d", total, len(inputs))
		}
		progress = append(progress, current)
	})
	if err != nil {
		t.Fatalf("unexpected restore error: %v", err)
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
	if calls[1].argAfter("--blend") != "55" {
		t.Fatalf("second chunk blend = %q", calls[1].argAfter("--blend"))
	}
	if len(calls[1].args) < 2 || calls[1].args[len(calls[1].args)-2] != absoluteImagePath(inputs[1]) || calls[1].args[len(calls[1].args)-1] != absoluteImagePath(inputs[2]) {
		t.Fatalf("second chunk inputs = %v", calls[1].args)
	}
	if len(progress) != 4 || progress[0] != 1 || progress[1] != 2 || progress[2] != 3 || progress[3] != 4 {
		t.Fatalf("unexpected progress mapping: %v", progress)
	}
}

func TestRestoreRejectsWrongOutputDimensions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	output := filepath.Join(dir, "photo_restored.png")
	writeRestorePNG(t, input, 8, 8)
	python := fakeUpscalePython(t, dir)
	detector := fakeRestoreModelFile(t, dir, "yunet.onnx")
	model := fakeRestoreModelFile(t, dir, "restoreformer.onnx")

	runner := &restoreStubRunner{}
	runner.handler = func(_ context.Context, call restoreStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.png")
		writeRestorePNG(t, generated, 10, 10)
		onLine(restoreBridgeEventLine(t, "done", 0, 10, 10, 1, generated))

		return nil
	}

	_, err := RestoreImages(context.Background(), runner, python, detector, model, "", []RestoreItem{
		{InputPath: input, OutputPath: output},
	}, RestoreOptions{BlendPercent: 70}, nil)
	if err == nil {
		t.Fatal("expected a wrong-size output to fail verification")
	}

	var restoreErr *RestoreError
	if !errors.As(err, &restoreErr) {
		t.Fatalf("expected a RestoreError, got %T", err)
	}
	if len(restoreErr.Failures) != 1 || restoreErr.Failures[0].Code != RestoreCodeVerifyFailed {
		t.Fatalf("expected a verification failure, got %+v", restoreErr.Failures)
	}
	if !strings.Contains(restoreErr.Failures[0].Cause.Error(), "want 8x8") {
		t.Fatalf("expected the expected dimensions in the cause, got %v", restoreErr.Failures[0].Cause)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a failed verification must not publish output, got %v", statErr)
	}
}

func TestRestoreRejectsWrongOutputFormat(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.webp")
	output := filepath.Join(dir, "photo_restored.webp")
	// A PNG payload behind a .webp name: the engine expects webp, then the
	// bridge output decodes as png and verification refuses it.
	writeRestorePNG(t, input, 8, 8)
	python := fakeUpscalePython(t, dir)
	detector := fakeRestoreModelFile(t, dir, "yunet.onnx")
	model := fakeRestoreModelFile(t, dir, "restoreformer.onnx")

	runner := &restoreStubRunner{}
	runner.handler = func(_ context.Context, call restoreStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.webp")
		writeRestorePNG(t, generated, 8, 8)
		onLine(restoreBridgeEventLine(t, "done", 0, 8, 8, 1, generated))

		return nil
	}

	_, err := RestoreImages(context.Background(), runner, python, detector, model, "", []RestoreItem{
		{InputPath: input, OutputPath: output},
	}, RestoreOptions{BlendPercent: 70}, nil)
	if err == nil {
		t.Fatal("expected a wrong-format output to fail verification")
	}
	var restoreErr *RestoreError
	if !errors.As(err, &restoreErr) || len(restoreErr.Failures) != 1 || restoreErr.Failures[0].Code != RestoreCodeVerifyFailed {
		t.Fatalf("expected a verification failure, got %+v", err)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a failed verification must not publish output, got %v", statErr)
	}
}

func TestRestoreCancellationRollsBackPublishedOutputs(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "photo.png")
	output := filepath.Join(dir, "photo_restored.png")
	writeRestorePNG(t, input, 8, 8)
	python := fakeUpscalePython(t, dir)
	detector := fakeRestoreModelFile(t, dir, "yunet.onnx")
	model := fakeRestoreModelFile(t, dir, "restoreformer.onnx")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runner := &restoreStubRunner{}
	runner.handler = func(runCtx context.Context, call restoreStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.png")
		writeRestorePNG(t, generated, 8, 8)
		onLine(restoreBridgeEventLine(t, "done", 0, 8, 8, 1, generated))
		cancel()
		<-runCtx.Done()

		return runCtx.Err()
	}

	_, err := RestoreImages(ctx, runner, python, detector, model, "", []RestoreItem{
		{InputPath: input, OutputPath: output},
	}, RestoreOptions{BlendPercent: 70}, nil)
	if err == nil {
		t.Fatal("expected a cancellation")
	}
	var restoreErr *RestoreError
	if !errors.As(err, &restoreErr) || restoreErr.Code != RestoreCodeCancelled {
		t.Fatalf("expected a cancelled error, got %+v", err)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("cancellation must roll back published output, got %v", statErr)
	}
}

func TestRestorePerItemErrorRollsBackBatch(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first.png")
	second := filepath.Join(dir, "second.png")
	firstOut := filepath.Join(dir, "first_restored.png")
	secondOut := filepath.Join(dir, "second_restored.png")
	writeRestorePNG(t, first, 8, 8)
	writeRestorePNG(t, second, 8, 8)
	python := fakeUpscalePython(t, dir)
	detector := fakeRestoreModelFile(t, dir, "yunet.onnx")
	model := fakeRestoreModelFile(t, dir, "restoreformer.onnx")

	runner := &restoreStubRunner{}
	runner.handler = func(_ context.Context, call restoreStubCall, onLine func(string)) error {
		generated := filepath.Join(call.argAfter("--out-dir"), "out-0.png")
		writeRestorePNG(t, generated, 8, 8)
		onLine(restoreBridgeEventLine(t, "done", 0, 8, 8, 1, generated))
		onLine(restoreBridgeEventLine(t, "error", 1, 0, 0, 0, ""))
		onLine(restoreBridgeEventLine(t, "progress", 0, 0, 0, 0, ""))
		onLine(restoreBridgeEventLine(t, "progress", 1, 0, 0, 0, ""))

		return nil
	}

	_, err := RestoreImages(context.Background(), runner, python, detector, model, "", []RestoreItem{
		{InputPath: first, OutputPath: firstOut},
		{InputPath: second, OutputPath: secondOut},
	}, RestoreOptions{BlendPercent: 70}, nil)
	if err == nil {
		t.Fatal("expected the batch to fail")
	}
	var restoreErr *RestoreError
	if !errors.As(err, &restoreErr) || restoreErr.Code != RestoreCodeBatchFailed {
		t.Fatalf("expected a batch failure, got %+v", err)
	}
	if len(restoreErr.Failures) != 2 {
		t.Fatalf("expected two per-item failures, got %+v", restoreErr.Failures)
	}
	if restoreErr.Failures[1].Code != RestoreCodeProcessFailed || !strings.Contains(restoreErr.Failures[1].Cause.Error(), "stub bridge detail") {
		t.Fatalf("expected the bridge error to map to the second item, got %+v", restoreErr.Failures[1])
	}
	if restoreErr.Failures[0].Code != RestoreCodeBatchFailed {
		t.Fatalf("expected the published item to be rolled back, got %+v", restoreErr.Failures[0])
	}
	for _, path := range []string{firstOut, secondOut} {
		if _, statErr := os.Stat(path); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("a failed batch must remove %s, got %v", path, statErr)
		}
	}
}

func TestRestorePreflightRejectsUnsupportedInputAndTooLargeImage(t *testing.T) {
	dir := t.TempDir()
	python := fakeUpscalePython(t, dir)
	detector := fakeRestoreModelFile(t, dir, "yunet.onnx")
	model := fakeRestoreModelFile(t, dir, "restoreformer.onnx")

	gif := filepath.Join(dir, "anim.gif")
	if err := os.WriteFile(gif, []byte("GIF89a"), 0o644); err != nil {
		t.Fatalf("write gif: %v", err)
	}
	_, err := RestoreImages(context.Background(), &restoreStubRunner{}, python, detector, model, "", []RestoreItem{
		{InputPath: gif, OutputPath: filepath.Join(dir, "anim_restored.gif")},
	}, RestoreOptions{BlendPercent: 70}, nil)
	var restoreErr *RestoreError
	if !errors.As(err, &restoreErr) || restoreErr.Code != RestoreCodeInputUnsupported {
		t.Fatalf("expected unsupported input error, got %+v", err)
	}

	input := filepath.Join(dir, "large.png")
	writeRestorePNG(t, input, 8, 8)
	originalLimit := restoreMaxImagePixels
	restoreMaxImagePixels = 10
	t.Cleanup(func() {
		restoreMaxImagePixels = originalLimit
	})
	_, err = RestoreImages(context.Background(), &restoreStubRunner{}, python, detector, model, "", []RestoreItem{
		{InputPath: input, OutputPath: filepath.Join(dir, "large_restored.png")},
	}, RestoreOptions{BlendPercent: 70}, nil)
	if !errors.As(err, &restoreErr) || restoreErr.Code != RestoreCodeInputTooLarge {
		t.Fatalf("expected too-large input error, got %+v", err)
	}
}

func TestRestoreBridgeSourcePinsTheValidatedContract(t *testing.T) {
	source := string(restoreBridgeSource)
	for _, needle := range []string{
		"--detector-model", "--restore-model", "--blend", "--format", "--quality", "--out-dir",
		`"progress"`, `"done"`, `"error"`, "CPUExecutionProvider", "kps_", "FFHQ_512_TEMPLATE",
		"ImageOps.exif_transpose", "np.linalg.lstsq", "blend_percent", "face",
	} {
		if !strings.Contains(source, needle) {
			t.Fatalf("bridge source is missing %q", needle)
		}
	}
}

func TestRestoreRunnerBoundsStderr(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stderr fixture uses a POSIX shell")
	}

	runner := &ExecRestoreCommandRunner{}
	err := runner.RunRestore(context.Background(), t.TempDir(), "/bin/sh", []string{
		"-c", "for i in $(seq 1 200); do echo line-$i >&2; done; exit 3",
	}, nil, nil)
	if err == nil {
		t.Fatal("expected the command to fail")
	}
	var commandErr *RestoreCommandError
	if !errors.As(err, &commandErr) {
		t.Fatalf("expected a RestoreCommandError, got %T", err)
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

func TestRestoreRunnerCancellationKillsTheProcessTree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the process-tree fixture uses a POSIX shell")
	}

	dir := t.TempDir()
	marker := filepath.Join(dir, "alive")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	runner := &ExecRestoreCommandRunner{}
	started := make(chan struct{})
	go func() {
		close(started)
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	<-started

	startedAt := time.Now()
	err := runner.RunRestore(ctx, dir, "/bin/sh", []string{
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
