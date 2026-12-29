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

func TestRestoreModelMetadataIsPinned(t *testing.T) {
	spec := DefaultRestoreModelSpec()

	if spec.FileName != "restoreformer_pp_fp16w.onnx" {
		t.Fatalf("file name = %q, want restoreformer_pp_fp16w.onnx", spec.FileName)
	}
	if spec.URL != "https://huggingface.co/Saimon8420/restoreformer-pp-web/resolve/9e5912e04026135bc1a7c8557a2da66f521a7b8e/restoreformer_pp_fp16w.onnx" {
		t.Fatalf("unexpected model URL: %q", spec.URL)
	}
	if !strings.Contains(spec.URL, "/resolve/9e5912e04026135bc1a7c8557a2da66f521a7b8e/") {
		t.Fatalf("the model URL must be commit-pinned, got %q", spec.URL)
	}
	if spec.SizeBytes != 147524528 {
		t.Fatalf("model size = %d, want 147524528", spec.SizeBytes)
	}
	if spec.SHA256 != "1242189ac358f6eb05952f82c2a8ed01c0b03f2c0a6da1fe0f495128fe3d8d8a" {
		t.Fatalf("model checksum = %q", spec.SHA256)
	}

	artifact := RestoreModelArtifact()
	if artifact.URL != spec.URL || artifact.SHA256 != spec.SHA256 || artifact.SizeBytes != spec.SizeBytes || artifact.FileName != spec.FileName {
		t.Fatalf("artifact drifted from the spec: %+v", artifact)
	}
}

func TestRestoreLayoutPathsAndStates(t *testing.T) {
	root := filepath.Join("tmp", "fileforge", ToolchainDirName)
	if got := restoreHomeDir(root); got != filepath.Join(root, "restore") {
		t.Fatalf("restore home = %q", got)
	}
	wantModel := filepath.Join(root, "restore", "restoreformer_pp_fp16w.onnx")
	if got := restoreModelPath(root); got != wantModel {
		t.Fatalf("restore model path = %q, want %q", got, wantModel)
	}

	dataDir := t.TempDir()
	if path, found := ManagedRestorePythonPath(dataDir); found || !strings.HasSuffix(path, "python"+PlatformFor(runtime.GOOS, runtime.GOARCH).ExeSuffix()) {
		t.Fatalf("managed restore interpreter before install = %q, %t", path, found)
	}
	if _, found := ManagedRestoreModelPath(dataDir); found {
		t.Fatal("the restore model must not be reported before it is downloaded")
	}
	if ready, reason := ManagedRestoreModelState(dataDir); ready || !strings.Contains(reason, "not installed") {
		t.Fatalf("missing model state = %t, %q", ready, reason)
	}
	if ready, reason := ManagedRestoreRuntimeState(dataDir); ready || !strings.Contains(reason, "ONNX engine") || !strings.Contains(reason, "Install / repair") {
		t.Fatalf("missing runtime state = %t, %q", ready, reason)
	}

	modelPath := restoreModelPath(ToolchainDir(dataDir))
	if err := os.MkdirAll(filepath.Dir(modelPath), 0o755); err != nil {
		t.Fatalf("create restore model folder: %v", err)
	}
	if err := os.WriteFile(modelPath, []byte("partial"), 0o644); err != nil {
		t.Fatalf("write partial restore model: %v", err)
	}
	if ready, reason := ManagedRestoreModelState(dataDir); ready || !strings.Contains(reason, "incomplete") || !strings.Contains(reason, "Install / repair") {
		t.Fatalf("incomplete model state = %t, %q", ready, reason)
	}

	if err := os.Truncate(modelPath, DefaultRestoreModelSpec().SizeBytes); err != nil {
		t.Fatalf("size restore model fixture: %v", err)
	}
	if path, found := ManagedRestoreModelPath(dataDir); !found || path != modelPath {
		t.Fatalf("managed restore model = %q, %t", path, found)
	}
	if ready, reason := ManagedRestoreModelState(dataDir); !ready || reason != "Local face restoration model" {
		t.Fatalf("ready model state = %t, %q", ready, reason)
	}
}

func TestRestoreModelPinsShareTheExistingONNXVenv(t *testing.T) {
	for _, pin := range []string{
		"onnxruntime==1.32.0",
		"numpy==2.3.5",
		"scipy==1.16.3",
		"pillow==12.3.0",
		"scikit-image==0.26.0",
	} {
		if !containsAll(rembgPins, pin) {
			t.Fatalf("restore runtime dependency %q is missing from rembgPins", pin)
		}
	}
	for _, pin := range upscalePins {
		if !containsAll(rembgPins, pin) {
			t.Fatalf("upscale pin %q is missing from rembgPins", pin)
		}
	}
}

func TestStandardRestoreComponentsInstallByDefault(t *testing.T) {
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
	for _, id := range []string{"restore", "restore-model"} {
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
	if calls := downloader.callsFor(restoreModelSpec.URL); calls != 1 {
		t.Fatalf("the default install must download the restore model once, got %d calls", calls)
	}
	modelPath, found := ManagedRestoreModelPath(dataDir)
	if !found {
		t.Fatal("the restore model must resolve after install")
	}
	installed, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read installed restore model: %v", err)
	}
	if len(installed) != int(restoreModelSpec.SizeBytes) {
		t.Fatalf("installed restore model size = %d, want %d", len(installed), restoreModelSpec.SizeBytes)
	}

	// Both the restore engine and the anonymisation engine resolve the shared
	// interpreter.
	restorePython, restoreOK := ManagedRestorePythonPath(dataDir)
	anonymizePython, anonymizeOK := ManagedAnonymizePythonPath(dataDir)
	if !restoreOK || !anonymizeOK || restorePython != anonymizePython {
		t.Fatalf("restore/anonymize interpreters = %q/%t, %q/%t; want one shared interpreter", restorePython, restoreOK, anonymizePython, anonymizeOK)
	}

	// Removing the shared venv reports the restore engine as missing while the
	// downloaded model survives for the repair.
	if err := os.RemoveAll(onnxVenvDir(ToolchainDir(dataDir))); err != nil {
		t.Fatalf("remove shared ONNX venv: %v", err)
	}
	if ready, reason := ManagedRestoreRuntimeState(dataDir); ready || !strings.Contains(reason, "ONNX engine") || !strings.Contains(reason, "Install / repair") {
		t.Fatalf("runtime state without shared venv = %t, %q", ready, reason)
	}
	if _, found := ManagedRestoreModelPath(dataDir); !found {
		t.Fatal("the restore model must survive a missing shared venv")
	}
}

func TestRestoreModelChecksumMismatchKeepsPreviousModel(t *testing.T) {
	preserveToolchainEnvironment(t)

	dataDir := t.TempDir()
	downloader := &fakeDownloader{payloads: linuxToolchainPayloads(t)}
	service, events := newTestToolchainService(t, dataDir, downloader, &fakeRunner{})

	service.Start(context.Background(), models.ToolchainInstallOptions{})
	waitForTerminalEvent(t, events)

	root := filepath.Join(dataDir, ToolchainDirName)
	modelPath := restoreModelPath(root)
	before, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read the installed restore model: %v", err)
	}

	original := restoreModelSpec
	injected := original
	injected.SHA256 = strings.Repeat("0", 64)
	restoreModelSpec = injected
	t.Cleanup(func() {
		restoreModelSpec = original
	})

	service.Start(context.Background(), models.ToolchainInstallOptions{Force: true})
	collected := waitForTerminalEvent(t, events)
	if terminal := collected[len(collected)-1]; terminal.Error != "" || terminal.Phase != PhaseReady {
		t.Fatalf("a restore model checksum failure must not fail the setup, got %+v", terminal)
	}

	after, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatalf("read the restore model after the failed repair: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("a failed checksum must keep the previous restore model")
	}
	if !restoreModelState(root) {
		t.Fatal("the previous restore model must stay ready after a failed repair")
	}

	matches, err := filepath.Glob(filepath.Join(restoreHomeDir(root), ".fileforge-restore-model-*"))
	if err != nil {
		t.Fatalf("glob the restore model temp files: %v", err)
	}
	if len(matches) != 0 {
		t.Fatalf("expected no restore model temp files, got %v", matches)
	}

	status := service.Status()
	if !status.Ready {
		t.Fatalf("the rest of the toolchain must stay ready: %+v", status)
	}
	component := componentsByID(t, status)["restore-model"]
	if !component.Ready || !strings.Contains(component.Error, "checksum") {
		t.Fatalf("expected the restore model component to keep the ready file and record the checksum failure: %+v", component)
	}
}

func TestRestoreModelDownloadFailureRecordsComponent(t *testing.T) {
	preserveToolchainEnvironment(t)

	dataDir := t.TempDir()
	payloads := linuxToolchainPayloads(t)
	downloader := &fakeDownloader{payloads: payloads}
	downloader.failURL = restoreModelSpec.URL
	service, events := newTestToolchainService(t, dataDir, downloader, &fakeRunner{})

	service.Start(context.Background(), models.ToolchainInstallOptions{})
	collected := waitForTerminalEvent(t, events)
	if terminal := collected[len(collected)-1]; terminal.Error != "" || terminal.Phase != PhaseReady {
		t.Fatalf("a restore model download failure must not fail the setup, got %+v", terminal)
	}

	status := service.Status()
	if !status.Ready {
		t.Fatalf("the rest of the toolchain must stay ready: %+v", status)
	}
	byID := componentsByID(t, status)
	component := byID["restore-model"]
	if component.Ready || component.Required {
		t.Fatalf("a failed restore model download must stay optional and not ready: %+v", component)
	}
	if !strings.Contains(component.Error, "fake download failure") {
		t.Fatalf("expected the download failure on the restore model component, got %+v", component)
	}
	if !byID["restore"].Ready {
		t.Fatalf("the restore engine must still be ready after a model download failure: %+v", byID["restore"])
	}
	if _, found := ManagedRestoreModelPath(dataDir); found {
		t.Fatal("a failed restore model download must not publish a model file")
	}
}
