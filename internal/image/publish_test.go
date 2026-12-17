package image

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestPublishOutput(t *testing.T) {
	t.Run("writes payload atomically", func(t *testing.T) {
		source := filepath.Join(t.TempDir(), "generated.png")
		payload := []byte("generated payload")
		if err := os.WriteFile(source, payload, 0o600); err != nil {
			t.Fatalf("write source: %v", err)
		}
		destinationDir := t.TempDir()
		destination := filepath.Join(destinationDir, "final.png")

		failure := publishOutput(source, destination, ".fileforge-publish-test-*.tmp")
		if failure != nil {
			t.Fatalf("publishOutput returned %v", failure)
		}

		published, err := os.ReadFile(destination)
		if err != nil {
			t.Fatalf("read destination: %v", err)
		}
		if string(published) != string(payload) {
			t.Fatalf("destination payload = %q, want %q", published, payload)
		}

		entries, err := os.ReadDir(destinationDir)
		if err != nil {
			t.Fatalf("read destination dir: %v", err)
		}
		if len(entries) != 1 || entries[0].Name() != "final.png" {
			t.Fatalf("expected only the published output, found %v", entries)
		}
	})

	t.Run("reports existing destination without overwriting", func(t *testing.T) {
		source := filepath.Join(t.TempDir(), "generated.png")
		if err := os.WriteFile(source, []byte("new"), 0o600); err != nil {
			t.Fatalf("write source: %v", err)
		}
		destinationDir := t.TempDir()
		destination := filepath.Join(destinationDir, "existing.png")
		if err := os.WriteFile(destination, []byte("old"), 0o600); err != nil {
			t.Fatalf("write destination: %v", err)
		}

		failure := publishOutput(source, destination, ".fileforge-publish-test-*.tmp")
		if failure == nil {
			t.Fatal("expected destination-exists failure")
		}
		if !failure.exists || failure.sourceRead || failure.cause != nil {
			t.Fatalf("unexpected failure classification: %+v", failure)
		}

		kept, err := os.ReadFile(destination)
		if err != nil {
			t.Fatalf("read destination: %v", err)
		}
		if string(kept) != "old" {
			t.Fatalf("existing destination was overwritten with %q", kept)
		}

		entries, err := os.ReadDir(destinationDir)
		if err != nil {
			t.Fatalf("read destination dir: %v", err)
		}
		if len(entries) != 1 || entries[0].Name() != "existing.png" {
			t.Fatalf("expected no temporary files, found %v", entries)
		}
	})

	t.Run("reports source read failure", func(t *testing.T) {
		source := filepath.Join(t.TempDir(), "missing.png")
		destinationDir := t.TempDir()
		destination := filepath.Join(destinationDir, "final.png")

		failure := publishOutput(source, destination, ".fileforge-publish-test-*.tmp")
		if failure == nil {
			t.Fatal("expected read failure")
		}
		if !failure.sourceRead || failure.exists || failure.cause == nil {
			t.Fatalf("unexpected failure classification: %+v", failure)
		}
		if !errors.Is(failure, failure.cause) {
			t.Fatalf("expected cause to be unwrappable, got %v", failure)
		}
		if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("destination must not exist after read failure, got %v", err)
		}
	})
}
