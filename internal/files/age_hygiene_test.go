package files_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"fileforge-desktop/internal/files"
	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/mcp"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/registry"
)

const ageHygienePassword = "sentinel-Age-9f3c-Pa55word-never-on-disk"

type ageCapturingEmitter struct {
	mu       sync.Mutex
	progress []models.JobProgressEvent
	states   []models.JobResult
}

func (e *ageCapturingEmitter) JobProgress(event models.JobProgressEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.progress = append(e.progress, event)
}

func (e *ageCapturingEmitter) JobState(result models.JobResult) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.states = append(e.states, result)
}

func (e *ageCapturingEmitter) payloads() [][]byte {
	e.mu.Lock()
	defer e.mu.Unlock()

	payloads := make([][]byte, 0, 2)
	if encoded, err := json.Marshal(e.progress); err == nil {
		payloads = append(payloads, encoded)
	}
	if encoded, err := json.Marshal(e.states); err == nil {
		payloads = append(payloads, encoded)
	}

	return payloads
}

// TestAgePasswordNeverReachesDisk runs real encrypt and decrypt jobs through
// the job engine with a temporary user config directory, records the jobs in
// history, appends the audit line and greps every persisted file plus every
// JSON surface for the sentinel password.
func TestAgePasswordNeverReachesDisk(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)

	workDir := t.TempDir()
	input := filepath.Join(workDir, "secret.txt")
	if err := os.WriteFile(input, []byte("classified age bytes"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	emitter := &ageCapturingEmitter{}
	engine := jobs.NewEngine(registry.GetGlobalRegistry(), jobs.Options{
		PersistencePath:  filepath.Join(configDir, "fileforge", "jobs.json"),
		Emitter:          emitter,
		ProgressInterval: time.Millisecond,
		Debounce:         time.Millisecond,
	})

	ctx := context.Background()
	encryptRequest := models.JobRequest{
		ToolID:     files.ToolIDFilesEncrypt,
		Mode:       "single",
		InputPaths: []string{input},
		OutputDir:  workDir,
		Options: map[string]any{
			"mode":     "passphrase",
			"password": ageHygienePassword,
		},
	}
	encryptJob, submitErr := engine.Submit(ctx, encryptRequest)
	if submitErr != nil {
		t.Fatalf("submit encrypt: %v", submitErr)
	}
	encryptResult, waitErr := engine.Wait(ctx, encryptJob.JobID)
	if waitErr != nil {
		t.Fatalf("wait encrypt: %v", waitErr)
	}
	if !encryptResult.Success {
		t.Fatalf("encrypt job failed: %+v", encryptResult.Error)
	}
	cipherPath := encryptResult.Items[0].OutputPath

	decryptRequest := models.JobRequest{
		ToolID:     files.ToolIDFilesDecrypt,
		Mode:       "single",
		InputPaths: []string{cipherPath},
		OutputDir:  workDir,
		Options: map[string]any{
			"mode":     "passphrase",
			"password": ageHygienePassword,
		},
	}
	decryptJob, submitErr := engine.Submit(ctx, decryptRequest)
	if submitErr != nil {
		t.Fatalf("submit decrypt: %v", submitErr)
	}
	decryptResult, waitErr := engine.Wait(ctx, decryptJob.JobID)
	if waitErr != nil {
		t.Fatalf("wait decrypt: %v", waitErr)
	}
	if !decryptResult.Success {
		t.Fatalf("decrypt job failed: %+v", decryptResult.Error)
	}
	if shutdownErr := engine.Shutdown(ctx); shutdownErr != nil {
		t.Fatalf("shutdown: %v", shutdownErr)
	}

	surfaces := make(map[string][]byte)
	encryptPlan, encryptPlanErr := files.NewEncryptTool().Plan(ctx, encryptRequest)
	if encryptPlanErr != nil {
		t.Fatalf("encrypt plan: %v", encryptPlanErr)
	}
	decryptPlan, decryptPlanErr := files.NewDecryptTool().Plan(ctx, decryptRequest)
	if decryptPlanErr != nil {
		t.Fatalf("decrypt plan: %v", decryptPlanErr)
	}
	surfaces["encrypt-plan.json"] = mustAgeHygieneMarshal(t, encryptPlan)
	surfaces["decrypt-plan.json"] = mustAgeHygieneMarshal(t, decryptPlan)
	surfaces["encrypt-result.json"] = mustAgeHygieneMarshal(t, encryptResult)
	surfaces["decrypt-result.json"] = mustAgeHygieneMarshal(t, decryptResult)
	for index, payload := range emitter.payloads() {
		surfaces["events-"+string(rune('a'+index))+".json"] = payload
	}

	history := jobhistory.NewStore(jobhistory.DefaultPath())
	history.RecordJob(encryptResult)
	history.RecordJob(decryptResult)
	if raw, readErr := os.ReadFile(jobhistory.DefaultPath()); readErr == nil {
		surfaces["history.json"] = raw
	} else if !os.IsNotExist(readErr) {
		t.Fatalf("read history: %v", readErr)
	}

	audit := mcp.NewAuditLog(mcp.AuditPath(filepath.Join(configDir, "fileforge")))
	if err := audit.Append(mcp.AuditEntry{
		Tool:       files.ToolIDFilesEncrypt,
		InputCount: 1,
		OutputDir:  workDir,
		Status:     encryptResult.Status,
	}); err != nil {
		t.Fatalf("append audit: %v", err)
	}
	if raw, readErr := os.ReadFile(mcp.AuditPath(filepath.Join(configDir, "fileforge"))); readErr == nil {
		surfaces["mcp_audit.log"] = raw
	} else {
		t.Fatalf("read audit: %v", readErr)
	}

	for name, payload := range surfaces {
		if strings.Contains(string(payload), ageHygienePassword) {
			t.Fatalf("the sentinel password reached %s: %s", name, payload)
		}
	}

	written := 0
	walkErr := filepath.WalkDir(configDir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		written++
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(raw), ageHygienePassword) {
			t.Fatalf("the sentinel password reached %s", path)
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk config dir: %v", walkErr)
	}
	if written == 0 {
		t.Fatal("the job wrote no persisted file; the test proves nothing")
	}

	// The decrypt plan's effective options never carry the identityPath either.
	identityRequest := decryptRequest
	identityRequest.Options = map[string]any{
		"mode":         "identity",
		"identityPath": "/tmp/does-not-contain-the-secret",
	}
	identityPlan, identityErr := files.NewDecryptTool().Plan(ctx, identityRequest)
	if identityErr != nil {
		t.Fatalf("identity plan: %v", identityErr)
	}
	if _, leaked := identityPlan.EffectiveOptions["identityPath"]; leaked {
		t.Fatalf("identityPath leaked into effective options: %#v", identityPlan.EffectiveOptions)
	}
	if _, leaked := identityPlan.EffectiveOptions["password"]; leaked {
		t.Fatalf("password key present in decrypt effective options: %#v", identityPlan.EffectiveOptions)
	}
}

func mustAgeHygieneMarshal(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal surface: %v", err)
	}

	return encoded
}
