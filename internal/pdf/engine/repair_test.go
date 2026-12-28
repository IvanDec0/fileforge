package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
)

func writeTruncatedRepairFixture(t *testing.T, path string) {
	t.Helper()
	base := filepath.Join(t.TempDir(), "base.pdf")
	writeTestPDF(t, base)
	payload, err := os.ReadFile(base)
	if err != nil {
		t.Fatalf("read base PDF: %v", err)
	}
	index := bytes.LastIndex(payload, []byte("\nxref\n"))
	if index < 0 {
		index = bytes.LastIndex(payload, []byte("xref"))
	}
	if index <= 0 {
		t.Fatal("fixture has no xref table")
	}
	if err := os.WriteFile(path, payload[:index], 0o644); err != nil {
		t.Fatalf("write truncated PDF: %v", err)
	}
	if _, err := pdfedit.OpenFile(path); err == nil {
		t.Fatal("truncated fixture must fail a strict open")
	}
}

func TestRepairPDFCleanFileCopiesUnchanged(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "clean.pdf")
	output := filepath.Join(dir, "clean_repaired.pdf")
	writeTestPDF(t, input)
	before := sha256File(t, input)

	outcome, repairErr := RepairPDF(context.Background(), input, output)
	if repairErr != nil {
		t.Fatalf("repair: %v", repairErr)
	}
	if outcome.Strategy != RepairStrategyCopy || outcome.Repaired || outcome.PageCount != 1 {
		t.Fatalf("outcome = %+v", outcome)
	}
	if after := sha256File(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	want, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("clean repair copy must match the input bytes")
	}
}

func TestRepairPDFNativeRecoversTruncatedFile(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "damaged.pdf")
	output := filepath.Join(dir, "damaged_repaired.pdf")
	writeTruncatedRepairFixture(t, input)
	before := sha256File(t, input)

	outcome, repairErr := RepairPDF(context.Background(), input, output)
	if repairErr != nil {
		t.Fatalf("repair: %v", repairErr)
	}
	if outcome.Strategy != RepairStrategyNative || !outcome.Repaired {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.PageCount != 1 || !outcome.Report.Repaired || outcome.Report.PagesRecovered != 1 {
		t.Fatalf("report = %+v pages=%d", outcome.Report, outcome.PageCount)
	}
	if len(outcome.Warnings) == 0 {
		t.Fatalf("expected recovery warnings, report = %+v", outcome.Report)
	}
	if after := sha256File(t, input); after != before {
		t.Fatalf("input changed: %s -> %s", before, after)
	}
	doc, openErr := pdfedit.OpenFile(output)
	if openErr != nil {
		t.Fatalf("open repaired output: %v", openErr)
	}
	if doc.PageCount() != 1 {
		t.Fatalf("output pages = %d, want 1", doc.PageCount())
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("validate repaired output: %v", err)
	}
}

func TestRepairPDFZeroPagesIsTypedError(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "empty.pdf")
	output := filepath.Join(dir, "empty_repaired.pdf")
	empty := []byte("%PDF-1.7\n" +
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n" +
		"2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n" +
		"startxref\n999999\n%%EOF\n")
	if err := os.WriteFile(input, empty, 0o644); err != nil {
		t.Fatalf("write empty PDF: %v", err)
	}
	_, repairErr := RepairPDF(context.Background(), input, output)
	if repairErr == nil || repairErr.Code != ErrorCodeRepairNoPages {
		t.Fatalf("error = %+v, want %s", repairErr, ErrorCodeRepairNoPages)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("zero-page repair must not create output, stat = %v", statErr)
	}
}

func TestRepairPDFEncryptedIsTypedError(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	encrypted := filepath.Join(dir, "encrypted.pdf")
	output := filepath.Join(dir, "encrypted_repaired.pdf")
	writeTestPDF(t, plain)
	encryptPDFForTest(t, plain, encrypted, "secret", "owner")

	_, repairErr := RepairPDF(context.Background(), encrypted, output)
	if repairErr == nil || repairErr.Code != ErrorCodeRepairEncrypted {
		t.Fatalf("error = %+v, want %s", repairErr, ErrorCodeRepairEncrypted)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("encrypted repair must not create output, stat = %v", statErr)
	}
}

func TestRepairFallbackGhostscriptSuccessAndTypedErrors(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "damaged.pdf")
	output := filepath.Join(dir, "damaged_repaired.pdf")
	writeTestPDF(t, input)
	before := sha256File(t, input)

	originalRunner := RepairGhostscriptRunner
	t.Cleanup(func() { RepairGhostscriptRunner = originalRunner })

	t.Run("rewrite fallback succeeds", func(t *testing.T) {
		RepairGhostscriptRunner = func(_ context.Context, _, outputPath string) *PageOpError {
			if err := os.WriteFile(outputPath, minimalValidPDF(), 0o644); err != nil {
				return &PageOpError{Code: ErrorCodeRepairFailed, Message: "write failed", Cause: err}
			}
			return nil
		}
		outcome, repairErr := repairWithFallback(context.Background(), input, output, errors.New("library repair failed"))
		if repairErr != nil {
			t.Fatalf("fallback: %v", repairErr)
		}
		if outcome.Strategy != RepairStrategyGhostscript || !outcome.FallbackUsed || !outcome.Repaired || outcome.PageCount != 1 {
			t.Fatalf("outcome = %+v", outcome)
		}
		if outcome.LibraryError != "library repair failed" || len(outcome.Warnings) == 0 {
			t.Fatalf("outcome details = %+v", outcome)
		}
		if _, statErr := os.Stat(output); statErr != nil {
			t.Fatalf("fallback output missing: %v", statErr)
		}
		if after := sha256File(t, input); after != before {
			t.Fatalf("input changed: %s -> %s", before, after)
		}
		_ = os.Remove(output)
	})

	t.Run("missing ghostscript is typed dependency error", func(t *testing.T) {
		RepairGhostscriptRunner = func(context.Context, string, string) *PageOpError {
			return RepairGhostscriptMissingError(nil)
		}
		_, repairErr := repairWithFallback(context.Background(), input, output, errors.New("library repair failed"))
		if repairErr == nil || repairErr.Code != ErrorCodeRepairGhostscriptMissing {
			t.Fatalf("error = %+v, want %s", repairErr, ErrorCodeRepairGhostscriptMissing)
		}
		if repairErr.Details["libraryError"] != "library repair failed" {
			t.Fatalf("details = %+v", repairErr.Details)
		}
	})

	t.Run("both engines failing is unrepairable", func(t *testing.T) {
		RepairGhostscriptRunner = func(context.Context, string, string) *PageOpError {
			return &PageOpError{Code: ErrorCodeRepairFailed, Message: "ghostscript failed"}
		}
		_, repairErr := repairWithFallback(context.Background(), input, output, errors.New("library repair failed"))
		if repairErr == nil || repairErr.Code != ErrorCodeRepairUnrepairable {
			t.Fatalf("error = %+v, want %s", repairErr, ErrorCodeRepairUnrepairable)
		}
		if repairErr.Details["fallbackMessage"] != "ghostscript failed" {
			t.Fatalf("details = %+v", repairErr.Details)
		}
	})
}

func TestRepairGhostscriptFallbackRealIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("real Ghostscript integration skipped in -short")
	}
	if _, err := exec.LookPath("gs"); err != nil {
		t.Skip("Ghostscript (gs) is not installed")
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "damaged.pdf")
	output := filepath.Join(dir, "damaged_repaired.pdf")
	writeTruncatedRepairFixture(t, input)

	if err := runRepairGhostscript(context.Background(), input, output); err != nil {
		t.Fatalf("ghostscript fallback: %v", err)
	}
	doc, openErr := pdfedit.OpenFile(output)
	if openErr != nil {
		t.Fatalf("open fallback output: %v", openErr)
	}
	if doc.PageCount() != 1 {
		t.Fatalf("fallback output pages = %d, want 1", doc.PageCount())
	}
}

func TestRepairGhostscriptMissingBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PATH isolation differs on Windows")
	}
	t.Setenv("PATH", t.TempDir())
	dir := t.TempDir()
	err := runRepairGhostscript(context.Background(), filepath.Join(dir, "in.pdf"), filepath.Join(dir, "out.pdf"))
	if err == nil || err.Code != ErrorCodeRepairGhostscriptMissing {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeRepairGhostscriptMissing)
	}
	if !strings.Contains(err.Message, "Ghostscript") {
		t.Fatalf("message = %q, want guidance", err.Message)
	}
}
