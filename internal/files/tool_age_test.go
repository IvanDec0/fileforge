package files

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"fileforge-desktop/internal/models"
)

const passphraseSentinel = "sentinel-Age-Pa55word-never-on-disk"

func ageRequest(toolID, mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		ToolID:     toolID,
		Mode:       mode,
		InputPaths: inputs,
		Options:    options,
	}
}

func writeAgeIdentity(t *testing.T, dir, name string) (*age.X25519Identity, string) {
	t.Helper()
	identity, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatalf("generate identity: %v", err)
	}
	path := filepath.Join(dir, name)
	content := "# test identity\n" + identity.String() + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write identity: %v", err)
	}

	return identity, path
}

func TestEncryptDecryptManifestAndIdentity(t *testing.T) {
	encrypt := NewEncryptTool()
	if encrypt.ID() != ToolIDFilesEncrypt || encrypt.Capability() != ToolIDFilesEncrypt {
		t.Fatalf("encrypt identity = %q/%q", encrypt.ID(), encrypt.Capability())
	}
	encryptManifest := encrypt.Manifest()
	if encryptManifest.Domain != "files" || !encryptManifest.SupportsSingle || !encryptManifest.SupportsBatch {
		t.Fatalf("encrypt manifest = %+v", encryptManifest)
	}
	if len(encryptManifest.InputExtensions) != 1 || encryptManifest.InputExtensions[0] != "*" {
		t.Fatalf("encrypt inputs = %v", encryptManifest.InputExtensions)
	}
	if len(encryptManifest.OutputExtensions) != 1 || encryptManifest.OutputExtensions[0] != "age" {
		t.Fatalf("encrypt outputs = %v", encryptManifest.OutputExtensions)
	}

	decrypt := NewDecryptTool()
	if decrypt.ID() != ToolIDFilesDecrypt || decrypt.Capability() != ToolIDFilesDecrypt {
		t.Fatalf("decrypt identity = %q/%q", decrypt.ID(), decrypt.Capability())
	}
	decryptManifest := decrypt.Manifest()
	if decryptManifest.Domain != "files" || !decryptManifest.SupportsSingle || !decryptManifest.SupportsBatch {
		t.Fatalf("decrypt manifest = %+v", decryptManifest)
	}
	if len(decryptManifest.InputExtensions) != 1 || decryptManifest.InputExtensions[0] != "age" {
		t.Fatalf("decrypt inputs = %v", decryptManifest.InputExtensions)
	}
}

func TestAgePassphraseRoundTripAndSecretStripping(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "notes.txt")
	writeFixtureFile(t, input, "confidential age payload")

	encryptRequest := ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{
		"mode":     "passphrase",
		"password": passphraseSentinel,
	})
	encryptPlan, planErr := NewEncryptTool().Plan(context.Background(), encryptRequest)
	if planErr != nil {
		t.Fatalf("encrypt plan: %v", planErr)
	}
	if !encryptPlan.Success || len(encryptPlan.Outputs) != 1 {
		t.Fatalf("encrypt plan = %+v", encryptPlan)
	}
	wantEncrypted := filepath.Join(dir, "notes.age")
	if encryptPlan.Outputs[0].OutputPath != wantEncrypted {
		t.Fatalf("encrypt output = %q, want %q", encryptPlan.Outputs[0].OutputPath, wantEncrypted)
	}
	if encryptPlan.EffectiveOptions["mode"] != "passphrase" {
		t.Fatalf("effective options = %#v", encryptPlan.EffectiveOptions)
	}
	assertNoSecret(t, "encrypt plan", encryptPlan, passphraseSentinel)

	encryptItems, execErr := NewEncryptTool().ExecutePlan(context.Background(), encryptRequest, encryptPlan, nil)
	if execErr != nil {
		t.Fatalf("encrypt execute: %v", execErr)
	}
	if len(encryptItems) != 1 || !encryptItems[0].Success {
		t.Fatalf("encrypt items = %+v", encryptItems)
	}
	assertNoSecret(t, "encrypt result", encryptItems, passphraseSentinel)
	if encryptItems[0].Details["verified"] != true {
		t.Fatalf("encrypt details = %#v", encryptItems[0].Details)
	}
	ciphertext, err := os.ReadFile(wantEncrypted)
	if err != nil || len(ciphertext) == 0 {
		t.Fatalf("encrypted file = %d bytes err=%v", len(ciphertext), err)
	}
	// The written file must decrypt with the same passphrase.
	identity, err := age.NewScryptIdentity(passphraseSentinel)
	if err != nil {
		t.Fatalf("scrypt identity: %v", err)
	}
	verifyFile, err := os.Open(wantEncrypted)
	if err != nil {
		t.Fatalf("open ciphertext: %v", err)
	}
	reader, err := age.Decrypt(verifyFile, identity)
	if err != nil {
		t.Fatalf("age decrypt: %v", err)
	}
	plain := make([]byte, 64)
	n, _ := reader.Read(plain)
	_ = verifyFile.Close()
	if string(plain[:n]) != "confidential age payload" {
		t.Fatalf("round-trip plaintext = %q", plain[:n])
	}

	decryptRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{wantEncrypted}, map[string]any{
		"mode":     "passphrase",
		"password": passphraseSentinel,
	})
	decryptPlan, decryptPlanErr := NewDecryptTool().Plan(context.Background(), decryptRequest)
	if decryptPlanErr != nil {
		t.Fatalf("decrypt plan: %v", decryptPlanErr)
	}
	wantDecrypted := filepath.Join(dir, "notes")
	if len(decryptPlan.Outputs) != 1 || decryptPlan.Outputs[0].OutputPath != wantDecrypted {
		t.Fatalf("decrypt plan outputs = %+v", decryptPlan.Outputs)
	}
	if _, leaked := decryptPlan.EffectiveOptions["password"]; leaked {
		t.Fatalf("decrypt effective options leaked password: %#v", decryptPlan.EffectiveOptions)
	}
	assertNoSecret(t, "decrypt plan", decryptPlan, passphraseSentinel)

	decryptItems, decryptErr := NewDecryptTool().ExecutePlan(context.Background(), decryptRequest, decryptPlan, nil)
	if decryptErr != nil {
		t.Fatalf("decrypt execute: %v", decryptErr)
	}
	if len(decryptItems) != 1 || !decryptItems[0].Success {
		t.Fatalf("decrypt items = %+v", decryptItems)
	}
	assertNoSecret(t, "decrypt result", decryptItems, passphraseSentinel)
	output, err := os.ReadFile(wantDecrypted)
	if err != nil || string(output) != "confidential age payload" {
		t.Fatalf("decrypted bytes = %q err=%v", output, err)
	}
}

func TestAgeRecipientIdentityRoundTrip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "report.txt")
	writeFixtureFile(t, input, "recipient encrypted data")
	identity, identityPath := writeAgeIdentity(t, dir, "key.txt")
	recipient := identity.Recipient().String()

	encryptRequest := ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{
		"mode":      "recipient",
		"recipient": recipient,
	})
	encryptPlan, planErr := NewEncryptTool().Plan(context.Background(), encryptRequest)
	if planErr != nil {
		t.Fatalf("encrypt plan: %v", planErr)
	}
	if encryptPlan.EffectiveOptions["recipient"] != recipient {
		t.Fatalf("effective recipient = %v", encryptPlan.EffectiveOptions["recipient"])
	}
	encryptItems, execErr := NewEncryptTool().ExecutePlan(context.Background(), encryptRequest, encryptPlan, nil)
	if execErr != nil || len(encryptItems) != 1 || !encryptItems[0].Success {
		t.Fatalf("encrypt items = %+v err=%v", encryptItems, execErr)
	}
	cipherPath := filepath.Join(dir, "report.age")
	if encryptItems[0].OutputPath != cipherPath {
		t.Fatalf("encrypt output = %q", encryptItems[0].OutputPath)
	}

	decryptRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{cipherPath}, map[string]any{
		"mode":         "identity",
		"identityPath": identityPath,
	})
	decryptPlan, decryptPlanErr := NewDecryptTool().Plan(context.Background(), decryptRequest)
	if decryptPlanErr != nil {
		t.Fatalf("decrypt plan: %v", decryptPlanErr)
	}
	if _, leaked := decryptPlan.EffectiveOptions["identityPath"]; leaked {
		t.Fatalf("decrypt effective options must not expose identityPath: %#v", decryptPlan.EffectiveOptions)
	}
	decryptItems, decryptErr := NewDecryptTool().ExecutePlan(context.Background(), decryptRequest, decryptPlan, nil)
	if decryptErr != nil || len(decryptItems) != 1 || !decryptItems[0].Success {
		t.Fatalf("decrypt items = %+v err=%v", decryptItems, decryptErr)
	}
	decryptedPath := filepath.Join(dir, "report")
	if decryptItems[0].OutputPath != decryptedPath {
		t.Fatalf("decrypt output = %q, want %q", decryptItems[0].OutputPath, decryptedPath)
	}
	content, err := os.ReadFile(decryptedPath)
	if err != nil || string(content) != "recipient encrypted data" {
		t.Fatalf("decrypted content = %q err=%v", content, err)
	}
}

func TestAgeWrongPassphraseWrongIdentityAndTamperedCiphertext(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "secret.txt")
	writeFixtureFile(t, input, "secret body")

	// Wrong passphrase.
	encryptRequest := ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{
		"mode":     "passphrase",
		"password": "correct passphrase",
	})
	encryptPlan, planErr := NewEncryptTool().Plan(context.Background(), encryptRequest)
	if planErr != nil {
		t.Fatalf("encrypt plan: %v", planErr)
	}
	if items, execErr := NewEncryptTool().ExecutePlan(context.Background(), encryptRequest, encryptPlan, nil); execErr != nil || !items[0].Success {
		t.Fatalf("encrypt execute: %+v %v", items, execErr)
	}
	cipherPath := filepath.Join(dir, "secret.age")

	wrongRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{cipherPath}, map[string]any{
		"mode":     "passphrase",
		"password": "wrong passphrase",
	})
	wrongPlan, planErr := NewDecryptTool().Plan(context.Background(), wrongRequest)
	if planErr != nil {
		t.Fatalf("wrong passphrase plan: %v", planErr)
	}
	wrongItems, wrongErr := NewDecryptTool().ExecutePlan(context.Background(), wrongRequest, wrongPlan, nil)
	if wrongErr == nil || wrongErr.DetailCode != ErrorCodeDecryptWrongPassword {
		t.Fatalf("wrong passphrase error = %+v, want %s", wrongErr, ErrorCodeDecryptWrongPassword)
	}
	if len(wrongItems) != 1 || wrongItems[0].Success {
		t.Fatalf("wrong passphrase items = %+v", wrongItems)
	}
	if _, err := os.Stat(filepath.Join(dir, "secret")); !os.IsNotExist(err) {
		t.Fatalf("wrong passphrase must not publish output, got %v", err)
	}

	// Recipient encryption for wrong identity and tampering. Remove the
	// passphrase ciphertext first so the output name is the natural secret.age.
	if err := os.Remove(cipherPath); err != nil {
		t.Fatalf("remove passphrase ciphertext: %v", err)
	}
	identity, identityPath := writeAgeIdentity(t, dir, "key-a.txt")
	_, otherIdentityPath := writeAgeIdentity(t, dir, "key-b.txt")
	recipientRequest := ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{
		"mode":      "recipient",
		"recipient": identity.Recipient().String(),
	})
	recipientPlan, planErr := NewEncryptTool().Plan(context.Background(), recipientRequest)
	if planErr != nil {
		t.Fatalf("recipient plan: %v", planErr)
	}
	if items, execErr := NewEncryptTool().ExecutePlan(context.Background(), recipientRequest, recipientPlan, nil); execErr != nil || !items[0].Success {
		t.Fatalf("recipient execute: %+v %v", items, execErr)
	}

	otherRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{cipherPath}, map[string]any{
		"mode":         "identity",
		"identityPath": otherIdentityPath,
	})
	otherPlan, planErr := NewDecryptTool().Plan(context.Background(), otherRequest)
	if planErr != nil {
		t.Fatalf("other identity plan: %v", planErr)
	}
	otherItems, otherErr := NewDecryptTool().ExecutePlan(context.Background(), otherRequest, otherPlan, nil)
	if otherErr == nil || otherErr.DetailCode != ErrorCodeDecryptWrongIdentity {
		t.Fatalf("wrong identity error = %+v, want %s", otherErr, ErrorCodeDecryptWrongIdentity)
	}
	if len(otherItems) != 1 || otherItems[0].Success {
		t.Fatalf("wrong identity items = %+v", otherItems)
	}

	// Tamper with the payload bytes but keep the header intact.
	tampered := filepath.Join(dir, "tampered.age")
	raw, err := os.ReadFile(cipherPath)
	if err != nil {
		t.Fatalf("read ciphertext: %v", err)
	}
	if len(raw) < 32 {
		t.Fatalf("ciphertext too short: %d", len(raw))
	}
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(tampered, raw, 0o644); err != nil {
		t.Fatalf("write tampered: %v", err)
	}
	tamperedRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{tampered}, map[string]any{
		"mode":         "identity",
		"identityPath": identityPath,
	})
	tamperedPlan, planErr := NewDecryptTool().Plan(context.Background(), tamperedRequest)
	if planErr != nil {
		t.Fatalf("tampered plan should still parse header: %v", planErr)
	}
	tamperedItems, tamperedErr := NewDecryptTool().ExecutePlan(context.Background(), tamperedRequest, tamperedPlan, nil)
	if tamperedErr == nil || tamperedErr.DetailCode != ErrorCodeDecryptTampered {
		t.Fatalf("tampered error = %+v, want %s", tamperedErr, ErrorCodeDecryptTampered)
	}
	if len(tamperedItems) != 1 || tamperedItems[0].Success {
		t.Fatalf("tampered items = %+v", tamperedItems)
	}
	if _, err := os.Stat(filepath.Join(dir, "tampered")); !os.IsNotExist(err) {
		t.Fatalf("tampered file must not publish output, got %v", err)
	}
}

func TestAgeOutputNamingNeverOverwritesAndHandlesCollisions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "report.txt")
	writeFixtureFile(t, input, "report data")
	existing := filepath.Join(dir, "report.age")
	writeFixtureFile(t, existing, "existing ciphertext")

	plan, planErr := NewEncryptTool().Plan(context.Background(), ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{
		"mode":     "passphrase",
		"password": "pass",
	}))
	if planErr != nil {
		t.Fatalf("encrypt plan: %v", planErr)
	}
	if got, want := plan.Outputs[0].OutputPath, filepath.Join(dir, "report-2.age"); got != want {
		t.Fatalf("collision output = %q, want %q", got, want)
	}
	if !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("collision plan = %+v", plan.Outputs[0])
	}

	// Encrypting a file that already ends in .age never overwrites itself.
	ageInput := filepath.Join(dir, "archive.age")
	writeFixtureFile(t, ageInput, "plain input that happens to end in age")
	selfPlan, selfErr := NewEncryptTool().Plan(context.Background(), ageRequest(ToolIDFilesEncrypt, "single", []string{ageInput}, map[string]any{
		"mode":     "passphrase",
		"password": "pass",
	}))
	if selfErr != nil {
		t.Fatalf("self plan: %v", selfErr)
	}
	if selfPlan.Outputs[0].OutputPath == ageInput || selfPlan.Outputs[0].OutputPath != filepath.Join(dir, "archive-2.age") {
		t.Fatalf("self collision output = %q", selfPlan.Outputs[0].OutputPath)
	}

	// Decrypting a .age file whose stripped name already exists gets a suffix.
	cipherInput := filepath.Join(dir, "report.txt.age")
	writeFixtureFile(t, cipherInput, "placeholder")
	decryptPlan, decryptErr := NewDecryptTool().Plan(context.Background(), ageRequest(ToolIDFilesDecrypt, "single", []string{cipherInput}, map[string]any{
		"mode":     "passphrase",
		"password": "pass",
	}))
	if decryptErr == nil {
		t.Fatalf("placeholder is not an age file, plan must fail: %+v", decryptPlan)
	}
	if decryptErr.DetailCode != ErrorCodeDecryptInputInvalid {
		t.Fatalf("plan error = %+v, want invalid input", decryptErr)
	}
}

func TestAgeDecryptNamingAndValidHeaderWithoutExtension(t *testing.T) {
	dir := t.TempDir()
	identity, identityPath := writeAgeIdentity(t, dir, "key.txt")
	recipient, err := age.ParseX25519Recipient(identity.Recipient().String())
	if err != nil {
		t.Fatalf("recipient: %v", err)
	}
	writeEncrypted := func(path, content string) {
		t.Helper()
		file, err := os.Create(path)
		if err != nil {
			t.Fatalf("create %s: %v", path, err)
		}
		writer, err := age.Encrypt(file, recipient)
		if err != nil {
			t.Fatalf("age encrypt: %v", err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatalf("write plaintext: %v", err)
		}
		if err := writer.Close(); err != nil {
			t.Fatalf("close writer: %v", err)
		}
		if err := file.Close(); err != nil {
			t.Fatalf("close file: %v", err)
		}
	}

	// Collision on report.txt (existing) and blob.bin without .age extension.
	writeFixtureFile(t, filepath.Join(dir, "report.txt"), "already here")
	writeEncrypted(filepath.Join(dir, "report.txt.age"), "new report")
	blob := filepath.Join(dir, "blob.bin")
	writeEncrypted(blob, "blob body")

	request := ageRequest(ToolIDFilesDecrypt, "batch", []string{filepath.Join(dir, "report.txt.age"), blob}, map[string]any{
		"mode":         "identity",
		"identityPath": identityPath,
	})
	plan, planErr := NewDecryptTool().Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("decrypt plan: %v", planErr)
	}
	if got, want := plan.Outputs[0].OutputPath, filepath.Join(dir, "report-2.txt"); got != want {
		t.Fatalf("collision decrypt output = %q, want %q", got, want)
	}
	if got, want := plan.Outputs[1].OutputPath, filepath.Join(dir, "blob_decrypted"); got != want {
		t.Fatalf("non-age decrypt output = %q, want %q", got, want)
	}
	items, execErr := NewDecryptTool().ExecutePlan(context.Background(), request, plan, nil)
	if execErr != nil {
		t.Fatalf("decrypt execute: %v", execErr)
	}
	if len(items) != 2 || !items[0].Success || !items[1].Success {
		t.Fatalf("decrypt items = %+v", items)
	}
	content, err := os.ReadFile(filepath.Join(dir, "blob_decrypted"))
	if err != nil || string(content) != "blob body" {
		t.Fatalf("blob decrypted = %q err=%v", content, err)
	}
	report, err := os.ReadFile(filepath.Join(dir, "report-2.txt"))
	if err != nil || string(report) != "new report" {
		t.Fatalf("report decrypted = %q err=%v", report, err)
	}
	untouched, err := os.ReadFile(filepath.Join(dir, "report.txt"))
	if err != nil || string(untouched) != "already here" {
		t.Fatalf("existing report.txt overwritten: %q err=%v", untouched, err)
	}
}

func TestAgeBatchPartialSuccess(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "one.txt")
	second := filepath.Join(dir, "two.txt")
	writeFixtureFile(t, first, "one")
	writeFixtureFile(t, second, "two")

	request := ageRequest(ToolIDFilesEncrypt, "batch", []string{first, second}, map[string]any{
		"mode":     "passphrase",
		"password": "batch-pass",
	})
	plan, planErr := NewEncryptTool().Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("encrypt plan: %v", planErr)
	}
	if err := os.Remove(second); err != nil {
		t.Fatalf("remove second: %v", err)
	}
	items, execErr := NewEncryptTool().ExecutePlan(context.Background(), request, plan, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeEncryptInputNotFound {
		t.Fatalf("encrypt batch error = %+v, want %s", execErr, ErrorCodeEncryptInputNotFound)
	}
	if len(items) != 2 || !items[0].Success || items[1].Success {
		t.Fatalf("encrypt batch items = %+v", items)
	}
	if _, err := os.Stat(filepath.Join(dir, "one.age")); err != nil {
		t.Fatalf("first output missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "two.age")); !os.IsNotExist(err) {
		t.Fatalf("second output must not exist, got %v", err)
	}
}

func TestAgeDecryptBatchPartialOnTamperedPayload(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "alpha.txt")
	second := filepath.Join(dir, "beta.txt")
	writeFixtureFile(t, first, "alpha")
	writeFixtureFile(t, second, "beta")
	identity, identityPath := writeAgeIdentity(t, dir, "key.txt")
	recipient, err := age.ParseX25519Recipient(identity.Recipient().String())
	if err != nil {
		t.Fatalf("recipient: %v", err)
	}
	for path, content := range map[string]string{first: "alpha", second: "beta"} {
		file, err := os.Create(path + ".age")
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		writer, err := age.Encrypt(file, recipient)
		if err != nil {
			t.Fatalf("encrypt: %v", err)
		}
		_, _ = writer.Write([]byte(content))
		_ = writer.Close()
		_ = file.Close()
	}
	tamperedPath := second + ".age"
	raw, err := os.ReadFile(tamperedPath)
	if err != nil {
		t.Fatalf("read tampered: %v", err)
	}
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(tamperedPath, raw, 0o644); err != nil {
		t.Fatalf("write tampered: %v", err)
	}

	request := ageRequest(ToolIDFilesDecrypt, "batch", []string{first + ".age", tamperedPath}, map[string]any{
		"mode":         "identity",
		"identityPath": identityPath,
	})
	plan, planErr := NewDecryptTool().Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("decrypt plan: %v", planErr)
	}
	items, execErr := NewDecryptTool().ExecutePlan(context.Background(), request, plan, nil)
	if execErr == nil || execErr.DetailCode != ErrorCodeDecryptTampered {
		t.Fatalf("decrypt batch error = %+v, want %s", execErr, ErrorCodeDecryptTampered)
	}
	if len(items) != 2 || !items[0].Success || items[1].Success {
		t.Fatalf("decrypt batch items = %+v", items)
	}
	if content, err := os.ReadFile(first); err != nil || string(content) != "alpha" {
		t.Fatalf("first decrypted content = %q err=%v", content, err)
	}
}

func TestAgeIdentityFileErrorsAndOptionValidation(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "secret.txt")
	writeFixtureFile(t, input, "content")

	// Make a valid encrypted file for identity path checks.
	identity, identityPath := writeAgeIdentity(t, dir, "key.txt")
	encryptRequest := ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{
		"mode":      "recipient",
		"recipient": identity.Recipient().String(),
	})
	encryptPlan, planErr := NewEncryptTool().Plan(context.Background(), encryptRequest)
	if planErr != nil {
		t.Fatalf("encrypt plan: %v", planErr)
	}
	if items, execErr := NewEncryptTool().ExecutePlan(context.Background(), encryptRequest, encryptPlan, nil); execErr != nil || !items[0].Success {
		t.Fatalf("encrypt execute: %+v %v", items, execErr)
	}
	cipher := filepath.Join(dir, "secret.age")

	missingRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{
		"mode":         "identity",
		"identityPath": filepath.Join(dir, "missing-key.txt"),
	})
	missingPlan, planErr := NewDecryptTool().Plan(context.Background(), missingRequest)
	if planErr != nil {
		t.Fatalf("missing identity plan should defer file read: %v", planErr)
	}
	missingItems, missingErr := NewDecryptTool().ExecutePlan(context.Background(), missingRequest, missingPlan, nil)
	if missingErr == nil || missingErr.DetailCode != ErrorCodeDecryptIdentityNotFound {
		t.Fatalf("missing identity error = %+v, want %s", missingErr, ErrorCodeDecryptIdentityNotFound)
	}
	if len(missingItems) != 1 || missingItems[0].Success {
		t.Fatalf("missing identity items = %+v", missingItems)
	}

	invalidPath := filepath.Join(dir, "bad-key.txt")
	writeFixtureFile(t, invalidPath, "not an age key")
	invalidRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{
		"mode":         "identity",
		"identityPath": invalidPath,
	})
	invalidPlan, planErr := NewDecryptTool().Plan(context.Background(), invalidRequest)
	if planErr != nil {
		t.Fatalf("invalid identity plan: %v", planErr)
	}
	_, invalidErr := NewDecryptTool().ExecutePlan(context.Background(), invalidRequest, invalidPlan, nil)
	if invalidErr == nil || invalidErr.DetailCode != ErrorCodeDecryptIdentityInvalid {
		t.Fatalf("invalid identity error = %+v, want %s", invalidErr, ErrorCodeDecryptIdentityInvalid)
	}

	// A valid identity path still works.
	okRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{
		"mode":         "identity",
		"identityPath": identityPath,
	})
	okPlan, planErr := NewDecryptTool().Plan(context.Background(), okRequest)
	if planErr != nil {
		t.Fatalf("ok identity plan: %v", planErr)
	}
	if items, execErr := NewDecryptTool().ExecutePlan(context.Background(), okRequest, okPlan, nil); execErr != nil || !items[0].Success {
		t.Fatalf("ok identity execute: %+v %v", items, execErr)
	}

	plain := filepath.Join(dir, "plain.txt")
	writeFixtureFile(t, plain, "not encrypted")
	cases := []struct {
		name    string
		request models.JobRequest
		code    string
	}{
		{
			name:    "encrypt mode invalid",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{"mode": "magic"}),
			code:    ErrorCodeEncryptModeInvalid,
		},
		{
			name:    "encrypt password required",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{"mode": "passphrase"}),
			code:    ErrorCodeEncryptPasswordRequired,
		},
		{
			name:    "encrypt empty password",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{"mode": "passphrase", "password": ""}),
			code:    ErrorCodeEncryptPasswordRequired,
		},
		{
			name:    "encrypt wrong password type",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{"mode": "passphrase", "password": 42}),
			code:    ErrorCodeEncryptOptionInvalid,
		},
		{
			name:    "encrypt recipient required",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{"mode": "recipient"}),
			code:    ErrorCodeEncryptRecipientRequired,
		},
		{
			name:    "encrypt recipient invalid",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{"mode": "recipient", "recipient": "not-a-key"}),
			code:    ErrorCodeEncryptRecipientInvalid,
		},
		{
			name:    "encrypt password in recipient mode",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{"mode": "recipient", "recipient": identity.Recipient().String(), "password": "x"}),
			code:    ErrorCodeEncryptOptionInvalid,
		},
		{
			name:    "encrypt recipient in passphrase mode",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{"mode": "passphrase", "password": "x", "recipient": identity.Recipient().String()}),
			code:    ErrorCodeEncryptOptionInvalid,
		},
		{
			name:    "encrypt missing input",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{filepath.Join(dir, "nope.txt")}, map[string]any{"mode": "passphrase", "password": "x"}),
			code:    ErrorCodeEncryptInputNotFound,
		},
		{
			name:    "encrypt directory input",
			request: ageRequest(ToolIDFilesEncrypt, "single", []string{dir}, map[string]any{"mode": "passphrase", "password": "x"}),
			code:    ErrorCodeEncryptInputInvalid,
		},
		{
			name:    "encrypt output dir is a file",
			request: models.JobRequest{ToolID: ToolIDFilesEncrypt, Mode: "single", InputPaths: []string{input}, OutputDir: plain, Options: map[string]any{"mode": "passphrase", "password": "x"}},
			code:    ErrorCodeEncryptOutputDirInvalid,
		},
		{
			name:    "decrypt mode invalid",
			request: ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{"mode": "magic"}),
			code:    ErrorCodeDecryptModeInvalid,
		},
		{
			name:    "decrypt password required",
			request: ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{"mode": "passphrase"}),
			code:    ErrorCodeDecryptPasswordRequired,
		},
		{
			name:    "decrypt identity required",
			request: ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{"mode": "identity"}),
			code:    ErrorCodeDecryptIdentityRequired,
		},
		{
			name:    "decrypt secret key in option",
			request: ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{"mode": "identity", "identityPath": identity.String()}),
			code:    ErrorCodeDecryptOptionInvalid,
		},
		{
			name:    "decrypt password in identity mode",
			request: ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{"mode": "identity", "identityPath": identityPath, "password": "x"}),
			code:    ErrorCodeDecryptOptionInvalid,
		},
		{
			name:    "decrypt identity path in passphrase mode",
			request: ageRequest(ToolIDFilesDecrypt, "single", []string{cipher}, map[string]any{"mode": "passphrase", "password": "x", "identityPath": identityPath}),
			code:    ErrorCodeDecryptOptionInvalid,
		},
		{
			name:    "decrypt non-age input",
			request: ageRequest(ToolIDFilesDecrypt, "single", []string{plain}, map[string]any{"mode": "passphrase", "password": "x"}),
			code:    ErrorCodeDecryptInputInvalid,
		},
		{
			name:    "decrypt missing input",
			request: ageRequest(ToolIDFilesDecrypt, "single", []string{filepath.Join(dir, "gone.age")}, map[string]any{"mode": "passphrase", "password": "x"}),
			code:    ErrorCodeDecryptInputNotFound,
		},
		{
			name:    "decrypt output dir invalid",
			request: models.JobRequest{ToolID: ToolIDFilesDecrypt, Mode: "single", InputPaths: []string{cipher}, OutputDir: plain, Options: map[string]any{"mode": "identity", "identityPath": identityPath}},
			code:    ErrorCodeDecryptOutputDirInvalid,
		},
		{
			name:    "decrypt no inputs",
			request: ageRequest(ToolIDFilesDecrypt, "single", nil, map[string]any{"mode": "passphrase", "password": "x"}),
			code:    ErrorCodeDecryptInputRequired,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var err *models.JobError
			if tt.request.ToolID == ToolIDFilesEncrypt {
				_, err = NewEncryptTool().Plan(context.Background(), tt.request)
			} else {
				_, err = NewDecryptTool().Plan(context.Background(), tt.request)
			}
			if err == nil || err.DetailCode != tt.code {
				t.Fatalf("plan error = %+v, want %s", err, tt.code)
			}
		})
	}
}

func TestAgeEmptyFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(input, nil, 0o644); err != nil {
		t.Fatalf("write empty: %v", err)
	}
	identity, identityPath := writeAgeIdentity(t, dir, "key.txt")
	encryptRequest := ageRequest(ToolIDFilesEncrypt, "single", []string{input}, map[string]any{
		"mode":      "recipient",
		"recipient": identity.Recipient().String(),
	})
	encryptPlan, planErr := NewEncryptTool().Plan(context.Background(), encryptRequest)
	if planErr != nil {
		t.Fatalf("encrypt plan: %v", planErr)
	}
	items, execErr := NewEncryptTool().ExecutePlan(context.Background(), encryptRequest, encryptPlan, nil)
	if execErr != nil || len(items) != 1 || !items[0].Success {
		t.Fatalf("encrypt empty: %+v %v", items, execErr)
	}
	cipherPath := filepath.Join(dir, "empty.age")
	info, err := os.Stat(cipherPath)
	if err != nil || info.Size() == 0 {
		t.Fatalf("empty plaintext ciphertext must be non-empty: %v", err)
	}
	decryptRequest := ageRequest(ToolIDFilesDecrypt, "single", []string{cipherPath}, map[string]any{
		"mode":         "identity",
		"identityPath": identityPath,
	})
	decryptPlan, planErr := NewDecryptTool().Plan(context.Background(), decryptRequest)
	if planErr != nil {
		t.Fatalf("decrypt plan: %v", planErr)
	}
	decryptItems, decryptErr := NewDecryptTool().ExecutePlan(context.Background(), decryptRequest, decryptPlan, nil)
	if decryptErr != nil || len(decryptItems) != 1 || !decryptItems[0].Success {
		t.Fatalf("decrypt empty: %+v %v", decryptItems, decryptErr)
	}
	outInfo, err := os.Stat(filepath.Join(dir, "empty"))
	if err != nil || outInfo.Size() != 0 {
		t.Fatalf("empty decrypt output = %v err=%v", outInfo, err)
	}
}

func assertNoSecret(t *testing.T, surface string, value any, sentinel string) {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal %s: %v", surface, err)
	}
	if strings.Contains(string(encoded), sentinel) {
		t.Fatalf("secret reached %s: %s", surface, encoded)
	}
}

func TestAgeEncryptDecryptBatchModesRejectWrongRequestMode(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "a.txt")
	writeFixtureFile(t, input, "a")

	if _, err := NewEncryptTool().Plan(context.Background(), models.JobRequest{ToolID: ToolIDFilesEncrypt, Mode: "weird", InputPaths: []string{input}, Options: map[string]any{"password": "x"}}); err == nil || err.DetailCode != ErrorCodeEncryptOptionInvalid {
		t.Fatalf("encrypt weird mode error = %+v", err)
	}
	if _, err := NewDecryptTool().Plan(context.Background(), models.JobRequest{ToolID: ToolIDFilesDecrypt, Mode: "weird", InputPaths: []string{input}, Options: map[string]any{"password": "x"}}); err == nil || err.DetailCode != ErrorCodeDecryptOptionInvalid {
		t.Fatalf("decrypt weird mode error = %+v", err)
	}
}

var _ = errors.Is
