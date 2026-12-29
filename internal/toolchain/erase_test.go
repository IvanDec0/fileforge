package toolchain

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
)

func TestEraseModelMetadataIsPinned(t *testing.T) {
	spec := DefaultEraseModelSpec()

	if spec.FileName != "lama_fp32.onnx" {
		t.Fatalf("file name = %q, want lama_fp32.onnx", spec.FileName)
	}
	if spec.URL != "https://huggingface.co/Carve/LaMa-ONNX/resolve/c3c0c9e468934d62e79c329e35d82dd09ff8c444/lama_fp32.onnx" {
		t.Fatalf("unexpected model URL: %q", spec.URL)
	}
	if !strings.Contains(spec.URL, "/resolve/c3c0c9e468934d62e79c329e35d82dd09ff8c444/") {
		t.Fatalf("the model URL must be commit-pinned, got %q", spec.URL)
	}
	if spec.SizeBytes != 208044816 {
		t.Fatalf("model size = %d, want 208044816", spec.SizeBytes)
	}
	if spec.SHA256 != "1faef5301d78db7dda502fe59966957ec4b79dd64e16f03ed96913c7a4eb68d6" {
		t.Fatalf("model checksum = %q", spec.SHA256)
	}

	artifact := EraseModelArtifact()
	if artifact.URL != spec.URL || artifact.SHA256 != spec.SHA256 || artifact.SizeBytes != spec.SizeBytes || artifact.FileName != spec.FileName {
		t.Fatalf("artifact drifted from the spec: %+v", artifact)
	}
}

func TestEraseModelStatusNeverDownloadsOnItsOwn(t *testing.T) {
	preserveToolchainEnvironment(t)

	dataDir := t.TempDir()
	downloader := &fakeDownloader{payloads: linuxToolchainPayloads(t)}
	service, _ := newTestToolchainService(t, dataDir, downloader, &fakeRunner{})

	status := service.Status()
	if downloader.callCount() != 0 {
		t.Fatalf("status downloaded %d artifacts without consent", downloader.callCount())
	}
	byID := componentsByID(t, status)
	for _, id := range []string{"erase", "erase-model"} {
		if byID[id].Ready {
			t.Fatalf("component %q must not be ready before an explicit install", id)
		}
	}
}

func TestEraseLayoutPathsAndStates(t *testing.T) {
	root := filepath.Join("tmp", "fileforge", ToolchainDirName)
	if got := eraseHomeDir(root); got != filepath.Join(root, "erase") {
		t.Fatalf("erase home = %q", got)
	}
	wantModel := filepath.Join(root, "erase", "lama_fp32.onnx")
	if got := eraseModelPath(root); got != wantModel {
		t.Fatalf("erase model path = %q, want %q", got, wantModel)
	}

	dataDir := t.TempDir()
	if path, found := ManagedErasePythonPath(dataDir); found || !strings.HasSuffix(path, "python"+PlatformFor(runtime.GOOS, runtime.GOARCH).ExeSuffix()) {
		t.Fatalf("managed erase interpreter before install = %q, %t", path, found)
	}
	if _, found := ManagedEraseModelPath(dataDir); found {
		t.Fatal("the erase model must not be reported before it is downloaded")
	}
	if ready, reason := ManagedEraseModelState(dataDir); ready || !strings.Contains(reason, "not installed") {
		t.Fatalf("missing model state = %t, %q", ready, reason)
	}
	if ready, reason := ManagedEraseRuntimeState(dataDir); ready || !strings.Contains(reason, "ONNX engine") || !strings.Contains(reason, "Install / repair") {
		t.Fatalf("missing runtime state = %t, %q", ready, reason)
	}

	modelPath := eraseModelPath(ToolchainDir(dataDir))
	if err := os.MkdirAll(filepath.Dir(modelPath), 0o755); err != nil {
		t.Fatalf("create erase model folder: %v", err)
	}
	if err := os.WriteFile(modelPath, []byte("partial"), 0o644); err != nil {
		t.Fatalf("write partial erase model: %v", err)
	}
	if ready, reason := ManagedEraseModelState(dataDir); ready || !strings.Contains(reason, "incomplete") || !strings.Contains(reason, "Install / repair") {
		t.Fatalf("incomplete model state = %t, %q", ready, reason)
	}

	if err := os.Truncate(modelPath, DefaultEraseModelSpec().SizeBytes); err != nil {
		t.Fatalf("size erase model fixture: %v", err)
	}
	if path, found := ManagedEraseModelPath(dataDir); !found || path != modelPath {
		t.Fatalf("managed erase model = %q, %t", path, found)
	}
	if ready, reason := ManagedEraseModelState(dataDir); !ready || reason != "Local object erase model" {
		t.Fatalf("ready model state = %t, %q", ready, reason)
	}
}

func TestEraseModelPinsShareTheExistingONNXVenv(t *testing.T) {
	for _, pin := range []string{
		"onnxruntime==1.32.0",
		"numpy==2.3.5",
		"pillow==12.3.0",
	} {
		if !containsAll(rembgPins, pin) {
			t.Fatalf("erase runtime dependency %q is missing from rembgPins", pin)
		}
	}
	for _, pin := range upscalePins {
		if !containsAll(rembgPins, pin) {
			t.Fatalf("upscale pin %q is missing from rembgPins", pin)
		}
	}
}

func TestStandardEraseComponentsInstallByDefault(t *testing.T) {
	preserveToolchainEnvironment(t)

	dataDir := t.TempDir()
	downloader := &fakeDownloader{payloads: linuxToolchainPayloads(t)}
	service, events := newTestToolchainService(t, dataDir, downloader, &fakeRunner{})

	service.Start(context.Background(), models.ToolchainInstallOptions{})
	waitForTerminalEvent(t, events)

	status := service.Status()
	if !status.Ready {
		t.Fatalf("expected the default install to be ready: %+v", status)
	}
	byID := componentsByID(t, status)
	for _, id := range []string{"erase", "erase-model"} {
		component := byID[id]
		if !component.Standard {
			t.Fatalf("component %q must be part of the standard install set: %+v", id, component)
		}
		if !component.Ready {
			t.Fatalf("component %q must be installed by the default run: %+v", id, component)
		}
		if component.Required {
			t.Fatalf("component %q must not gate readiness: %+v", id, component)
		}
		if component.Path == "" {
			t.Fatalf("component %q must expose its installed path: %+v", id, component)
		}
	}
	if calls := downloader.callsFor(eraseModelSpec.URL); calls != 1 {
		t.Fatalf("the default install must download the erase model once, got %d calls", calls)
	}
	modelPath, found := ManagedEraseModelPath(dataDir)
	if !found {
		t.Fatal("the erase model must resolve after install")
	}
	installed, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read installed erase model: %v", err)
	}
	if len(installed) != int(eraseModelSpec.SizeBytes) {
		t.Fatalf("installed erase model size = %d, want %d", len(installed), eraseModelSpec.SizeBytes)
	}

	erasePython, eraseOK := ManagedErasePythonPath(dataDir)
	restorePython, restoreOK := ManagedRestorePythonPath(dataDir)
	if !eraseOK || !restoreOK || erasePython != restorePython {
		t.Fatalf("erase/restore interpreters = %q/%t, %q/%t; want one shared interpreter", erasePython, eraseOK, restorePython, restoreOK)
	}

	// Removing the shared venv reports the erase engine as missing while the
	// downloaded model survives for the repair.
	if err := os.RemoveAll(onnxVenvDir(ToolchainDir(dataDir))); err != nil {
		t.Fatalf("remove shared ONNX venv: %v", err)
	}
	if ready, reason := ManagedEraseRuntimeState(dataDir); ready || !strings.Contains(reason, "ONNX engine") || !strings.Contains(reason, "Install / repair") {
		t.Fatalf("runtime state without shared venv = %t, %q", ready, reason)
	}
	if _, found := ManagedEraseModelPath(dataDir); !found {
		t.Fatal("the erase model must survive a missing shared venv")
	}
}

func TestEraseModelChecksumMismatchKeepsPreviousModel(t *testing.T) {
	preserveToolchainEnvironment(t)

	dataDir := t.TempDir()
	downloader := &fakeDownloader{payloads: linuxToolchainPayloads(t)}
	service, events := newTestToolchainService(t, dataDir, downloader, &fakeRunner{})

	service.Start(context.Background(), models.ToolchainInstallOptions{})
	waitForTerminalEvent(t, events)

	root := filepath.Join(dataDir, ToolchainDirName)
	modelPath := eraseModelPath(root)
	before, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read the installed erase model: %v", err)
	}

	original := eraseModelSpec
	injected := original
	injected.SHA256 = strings.Repeat("0", 64)
	eraseModelSpec = injected
	t.Cleanup(func() {
		eraseModelSpec = original
	})

	service.Start(context.Background(), models.ToolchainInstallOptions{Force: true})
	collected := waitForTerminalEvent(t, events)
	if terminal := collected[len(collected)-1]; terminal.Error != "" || terminal.Phase != PhaseReady {
		t.Fatalf("an erase model checksum failure must not fail the setup, got %+v", terminal)
	}

	after, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read the erase model after the failed repair: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a failed checksum must keep the previous erase model")
	}
	if !eraseModelState(root) {
		t.Fatal("the previous erase model must stay ready after a failed repair")
	}

	matches, err := filepath.Glob(filepath.Join(eraseHomeDir(root), ".fileforge-erase-model-*"))
	if err != nil {
		t.Fatalf("glob the erase model temp files: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("expected no erase model temp files, got %v", matches)
	}

	status := service.Status()
	if !status.Ready {
		t.Fatalf("the rest of the toolchain must stay ready: %+v", status)
	}
	component := componentsByID(t, status)["erase-model"]
	if !component.Ready || !strings.Contains(component.Error, "checksum") {
		t.Fatalf("expected the erase model component to keep the ready file and record the checksum failure: %+v", component)
	}
}

func TestEraseModelDownloadFailureRecordsComponent(t *testing.T) {
	preserveToolchainEnvironment(t)

	dataDir := t.TempDir()
	payloads := linuxToolchainPayloads(t)
	downloader := &fakeDownloader{payloads: payloads}
	downloader.failURL = eraseModelSpec.URL
	service, events := newTestToolchainService(t, dataDir, downloader, &fakeRunner{})

	service.Start(context.Background(), models.ToolchainInstallOptions{})
	collected := waitForTerminalEvent(t, events)
	if terminal := collected[len(collected)-1]; terminal.Error != "" || terminal.Phase != PhaseReady {
		t.Fatalf("an erase model download failure must not fail the setup, got %+v", terminal)
	}

	status := service.Status()
	if !status.Ready {
		t.Fatalf("the rest of the toolchain must stay ready: %+v", status)
	}
	byID := componentsByID(t, status)
	component := byID["erase-model"]
	if component.Ready || component.Required {
		t.Fatalf("a failed erase model download must stay optional and not ready: %+v", component)
	}
	if !strings.Contains(component.Error, "fake download failure") {
		t.Fatalf("expected the download failure on the erase model component, got %+v", component)
	}
	if !byID["erase"].Ready {
		t.Fatalf("the erase engine must still be ready after a model download failure: %+v", byID["erase"])
	}
	if _, found := ManagedEraseModelPath(dataDir); found {
		t.Fatal("a failed erase model download must not publish a model file")
	}
}
