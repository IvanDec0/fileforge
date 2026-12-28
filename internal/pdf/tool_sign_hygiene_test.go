package pdf_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fileforge-desktop/internal/jobhistory"
	"fileforge-desktop/internal/jobs"
	"fileforge-desktop/internal/mcp"
	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf"
	"fileforge-desktop/internal/registry"
	"fileforge-desktop/internal/testutil"
)

const signHygienePassword = "sentinel-Sign-9f3c-Pa55word-never-on-disk"

// TestSignPasswordNeverReachesDisk runs a real sign job through the job engine
// with a temporary user config directory, records the job in history, appends
// the audit line, and greps every file the app wrote plus every JSON surface
// for the sentinel password.
func TestSignPasswordNeverReachesDisk(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)

	workDir := t.TempDir()
	input := filepath.Join(workDir, "secret.pdf")
	writeHygieneFixture(t, input)
	identity := testutil.NewSigningIdentity(t, "ecdsa")
	pfxPath := filepath.Join(workDir, "signer.p12")
	identity.WritePFX(t, pfxPath, signHygienePassword)

	emitter := &capturingEmitter{}
	engine := jobs.NewEngine(registry.GetGlobalRegistry(), jobs.Options{
		PersistencePath:  filepath.Join(configDir, "fileforge", "jobs.json"),
		Emitter:          emitter,
		ProgressInterval: time.Millisecond,
		Debounce:         time.Millisecond,
	})
	request := models.JobRequest{
		ToolID:     pdf.ToolIDPDFSign,
		Mode:       "single",
		InputPaths: []string{input},
		Options: map[string]any{
			"certificatePath": pfxPath,
			"password":        signHygienePassword,
			"reason":          "Approval",
		},
	}

	ctx := context.Background()
	submitted, submitErr := engine.Submit(ctx, request)
	if submitErr != nil {
		t.Fatalf("submit: %v", submitErr)
	}
	result, waitErr := engine.Wait(ctx, submitted.JobID)
	if waitErr != nil {
		t.Fatalf("wait: %v", waitErr)
	}
	if !result.Success {
		t.Fatalf("job failed: %+v", result.Error)
	}
	if shutdownErr := engine.Shutdown(ctx); shutdownErr != nil {
		t.Fatalf("shutdown: %v", shutdownErr)
	}

	surfaces := make(map[string][]byte)
	if plan, planErr := pdf.NewSignTool().Plan(ctx, request); planErr == nil {
		surfaces["plan.json"] = mustMarshal(t, plan)
	} else {
		t.Fatalf("plan: %v", planErr)
	}
	surfaces["result.json"] = mustMarshal(t, result)
	for index, payload := range emitter.payloads() {
		surfaces["events-"+string(rune('a'+index))+".json"] = payload
	}

	history := jobhistory.NewStore(jobhistory.DefaultPath())
	history.RecordJob(result)
	if raw, readErr := os.ReadFile(jobhistory.DefaultPath()); readErr == nil {
		surfaces["history.json"] = raw
	} else if !os.IsNotExist(readErr) {
		t.Fatalf("read history: %v", readErr)
	}

	audit := mcp.NewAuditLog(mcp.AuditPath(filepath.Join(configDir, "fileforge")))
	if err := audit.Append(mcp.AuditEntry{
		Tool:       pdf.ToolIDPDFSign,
		InputCount: 1,
		OutputDir:  workDir,
		Status:     result.Status,
	}); err != nil {
		t.Fatalf("append audit: %v", err)
	}
	if raw, readErr := os.ReadFile(mcp.AuditPath(filepath.Join(configDir, "fileforge"))); readErr == nil {
		surfaces["mcp_audit.log"] = raw
	} else {
		t.Fatalf("read audit: %v", readErr)
	}

	for name, payload := range surfaces {
		if strings.Contains(string(payload), signHygienePassword) {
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
		if strings.Contains(string(raw), signHygienePassword) {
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
}
