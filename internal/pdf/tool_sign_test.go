package pdf

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/testutil"
)

const signToolSentinelPassword = "sentinel-9f3c-SignPa55word-never-on-disk"

func signToolRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		Mode:       mode,
		ToolID:     ToolIDPDFSign,
		InputPaths: inputs,
		Options:    options,
	}
}

func TestSignPlanResolvesOutputAndNeverLeaksPassword(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTextPagesPDFForTool(t, input, 1)
	identity := testutil.NewSigningIdentity(t, "rsa")
	pfxPath := filepath.Join(dir, "signer.p12")
	identity.WritePFX(t, pfxPath, signToolSentinelPassword)

	tool := NewSignTool()
	request := signToolRequest("single", []string{input}, map[string]any{
		"certificatePath": pfxPath,
		"password":        signToolSentinelPassword,
		"reason":          "Approval",
		"name":            "Ada Lovelace",
		"visible":         true,
		"page":            1,
		"x":               100.0,
		"y":               120.0,
		"width":           220.0,
		"height":          70.0,
		"fontSize":        10.0,
	})
	plan, planErr := tool.Plan(context.Background(), request)
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	wantPath := filepath.Join(dir, "doc_signed.pdf")
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if _, statErr := os.Stat(wantPath); !os.IsNotExist(statErr) {
		t.Fatalf("plan must not write outputs: %v", statErr)
	}
	if _, hasPassword := plan.EffectiveOptions["password"]; hasPassword {
		t.Fatal("effective options contain a password key")
	}
	if plan.EffectiveOptions["certificatePath"] != pfxPath || plan.EffectiveOptions["visible"] != true {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}
	payload, err := json.Marshal(plan)
	if err != nil {
		t.Fatalf("marshal plan: %v", err)
	}
	if strings.Contains(string(payload), signToolSentinelPassword) {
		t.Fatalf("the plan leaked the password: %s", payload)
	}
}

func TestSignPlanCollisionSafeAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	existing := filepath.Join(dir, "doc_signed.pdf")
	writeTextPagesPDFForTool(t, input, 1)
	if err := os.WriteFile(existing, []byte("existing-output"), 0o644); err != nil {
		t.Fatalf("write existing output: %v", err)
	}
	originalInput, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read input: %v", err)
	}

	tool := NewSignTool()
	plan, planErr := tool.Plan(context.Background(), signToolRequest("single", []string{input}, map[string]any{
		"certificatePath": filepath.Join(dir, "signer.p12"),
	}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	if len(plan.Outputs) != 1 {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if plan.Outputs[0].OutputPath == existing {
		t.Fatal("plan reused an existing output path")
	}
	if !plan.Outputs[0].Adjusted || len(plan.Outputs[0].Warnings) == 0 {
		t.Fatalf("collision adjustment missing: %+v", plan.Outputs[0])
	}
	if !strings.HasSuffix(plan.Outputs[0].OutputPath, "doc_signed-2.pdf") {
		t.Fatalf("adjusted output = %q", plan.Outputs[0].OutputPath)
	}
	content, readErr := os.ReadFile(existing)
	if readErr != nil || string(content) != "existing-output" {
		t.Fatalf("existing output was modified: %q (%v)", content, readErr)
	}
	afterInput, readErr := os.ReadFile(input)
	if readErr != nil || string(afterInput) != string(originalInput) {
		t.Fatal("plan modified the input PDF")
	}
}

func TestSignExecutePKCS12ThenVerifySignature(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTextPagesPDFForTool(t, input, 2)
	identity := testutil.NewSigningIdentity(t, "rsa")
	pfxPath := filepath.Join(dir, "signer.p12")
	identity.WritePFX(t, pfxPath, signToolSentinelPassword)
	bundlePath := filepath.Join(dir, "roots.pem")
	identity.WriteRootBundle(t, bundlePath)

	tool := NewSignTool()
	request := signToolRequest("single", []string{input}, map[string]any{
		"certificatePath": pfxPath,
		"password":        signToolSentinelPassword,
		"reason":          "Approval",
		"location":        "Buenos Aires",
		"name":            "Ada Lovelace",
		"contactInfo":     "ada@example.test",
	})
	item, execErr := tool.ExecuteSingle(context.Background(), request)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success || item.OutputCount != 1 || len(item.Outputs) != 1 {
		t.Fatalf("item = %+v", item)
	}
	if item.OutputPath != filepath.Join(dir, "doc_signed.pdf") {
		t.Fatalf("output path = %q", item.OutputPath)
	}
	payload, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("marshal item: %v", err)
	}
	if strings.Contains(string(payload), signToolSentinelPassword) {
		t.Fatalf("the result item leaked the password: %s", payload)
	}
	if item.Details["verified"] != true || item.Details["visible"] != false {
		t.Fatalf("details = %+v", item.Details)
	}
	if item.Details["fieldName"] == "" || !strings.Contains(item.Details["signerSubject"].(string), "FileForge Test Signer") {
		t.Fatalf("details identity = %+v", item.Details)
	}
	verification, ok := item.Details["verification"].(map[string]any)
	if !ok || verification["signatureValid"] != true || verification["digestValid"] != true {
		t.Fatalf("verification details = %+v", item.Details["verification"])
	}
	if item.Details["outputPath"] != item.OutputPath {
		t.Fatalf("details outputPath = %v", item.Details["outputPath"])
	}

	verifyTool := NewVerifySignatureTool()
	verifyRequest := models.JobRequest{
		Mode:       "single",
		ToolID:     ToolIDPDFVerifySignature,
		InputPaths: []string{item.OutputPath},
		Options:    map[string]any{"trustBundlePath": bundlePath},
	}
	verifyItem, verifyErr := verifyTool.ExecuteSingle(context.Background(), verifyRequest)
	if verifyErr != nil {
		t.Fatalf("verify signature tool: %v", verifyErr)
	}
	if !verifyItem.Success || verifyItem.Details["signatureCount"] != 1 || verifyItem.Details["allSignaturesValid"] != true {
		t.Fatalf("verify item details = %+v", verifyItem.Details)
	}
	signatures, ok := verifyItem.Details["signatures"].([]engine.VerifySignature)
	if !ok || len(signatures) != 1 {
		t.Fatalf("signatures = %#v", verifyItem.Details["signatures"])
	}
	if !signatures[0].SignatureValid || !signatures[0].ChainTrusted || !signatures[0].DigestValid {
		t.Fatalf("verified signature = %+v", signatures[0])
	}
	if signatures[0].Reason != "Approval" || signatures[0].Location != "Buenos Aires" ||
		signatures[0].Name != "Ada Lovelace" || signatures[0].ContactInfo != "ada@example.test" {
		t.Fatalf("verified metadata = %+v", signatures[0])
	}
}

func TestSignExecutePEMVisibleAndBatch(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "one.pdf")
	second := filepath.Join(dir, "two.pdf")
	writeTextPagesPDFForTool(t, first, 1)
	writeTextPagesPDFForTool(t, second, 3)
	identity := testutil.NewSigningIdentity(t, "ecdsa")
	certPath, keyPath := identity.WritePEMFiles(t, dir, "signer", "pkcs8")

	tool := NewSignTool()
	request := signToolRequest("batch", []string{first, second}, map[string]any{
		"certificatePath": certPath,
		"privateKeyPath":  keyPath,
		"visible":         true,
		"page":            1,
		"x":               50.0,
		"y":               60.0,
		"width":           180.0,
		"height":          50.0,
	})
	items, execErr := tool.ExecuteBatch(context.Background(), request, nil)
	if execErr != nil {
		t.Fatalf("batch execute: %v", execErr)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	for index, item := range items {
		if !item.Success {
			t.Fatalf("item %d failed: %+v", index, item)
		}
		if item.Details["visible"] != true || item.Details["page"] != engine.SignDefaultPage {
			t.Fatalf("item %d details = %+v", index, item.Details)
		}
	}
	if items[0].OutputPath != filepath.Join(dir, "one_signed.pdf") || items[1].OutputPath != filepath.Join(dir, "two_signed.pdf") {
		t.Fatalf("outputs = %q, %q", items[0].OutputPath, items[1].OutputPath)
	}
}

func TestSignPlanRejectsMissingAndInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTextPagesPDFForTool(t, input, 1)
	tool := NewSignTool()

	tests := []struct {
		name    string
		options map[string]any
		code    string
	}{
		{name: "missing certificate", options: map[string]any{}, code: engine.ErrorCodeSignCertificateMissing},
		{name: "unknown option", options: map[string]any{"certificatePath": "/tmp/x.p12", "bogus": true}, code: engine.ErrorCodeSignInvalidOptions},
		{name: "password wrong type", options: map[string]any{"certificatePath": "/tmp/x.p12", "password": 42}, code: engine.ErrorCodeSignInvalidOptions},
		{name: "visible false type", options: map[string]any{"certificatePath": "/tmp/x.p12", "visible": "yes"}, code: engine.ErrorCodeSignInvalidOptions},
		{name: "PEM cert without key", options: map[string]any{"certificatePath": "/tmp/cert.pem"}, code: engine.ErrorCodeSignPrivateKeyMissing},
		{name: "visible page zero", options: map[string]any{"certificatePath": "/tmp/x.p12", "visible": true, "page": 0}, code: engine.ErrorCodeSignInvalidPage},
		{name: "visible rect zero width", options: map[string]any{"certificatePath": "/tmp/x.p12", "visible": true, "width": 0}, code: engine.ErrorCodeSignInvalidRect},
		{name: "visible fontSize negative", options: map[string]any{"certificatePath": "/tmp/x.p12", "visible": true, "fontSize": -1}, code: engine.ErrorCodeSignInvalidOptions},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), signToolRequest("single", []string{input}, testCase.options))
			if planErr == nil || planErr.DetailCode != testCase.code {
				t.Fatalf("plan error = %+v, want %s", planErr, testCase.code)
			}
		})
	}
}

func TestSignExecuteMissingInvalidAndEncryptedAreTyped(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeTextPagesPDFForTool(t, input, 1)
	identity := testutil.NewSigningIdentity(t, "rsa")
	pfxPath := filepath.Join(dir, "signer.p12")
	identity.WritePFX(t, pfxPath, signToolSentinelPassword)
	tool := NewSignTool()

	missing := signToolRequest("single", []string{input}, map[string]any{
		"certificatePath": filepath.Join(dir, "missing.p12"),
		"password":        signToolSentinelPassword,
	})
	_, missingErr := tool.ExecuteSingle(context.Background(), missing)
	if missingErr == nil || missingErr.DetailCode != engine.ErrorCodeSignCertificateMissing {
		t.Fatalf("missing cert error = %+v, want %s", missingErr, engine.ErrorCodeSignCertificateMissing)
	}
	if strings.Contains(missingErr.Message, signToolSentinelPassword) {
		t.Fatal("error message leaked the password")
	}

	wrongPassword := signToolRequest("single", []string{input}, map[string]any{
		"certificatePath": pfxPath,
		"password":        "wrong-password",
	})
	item, wrongErr := tool.ExecuteSingle(context.Background(), wrongPassword)
	if wrongErr == nil || wrongErr.DetailCode != engine.ErrorCodeSignInvalidPassword {
		t.Fatalf("wrong password error = %+v, want %s", wrongErr, engine.ErrorCodeSignInvalidPassword)
	}
	if item.Success {
		t.Fatalf("wrong-password item must fail: %+v", item)
	}
	if strings.Contains(string(mustJSONBytes(t, item)), signToolSentinelPassword) {
		t.Fatal("result item leaked the password")
	}

	outOfBounds := signToolRequest("single", []string{input}, map[string]any{
		"certificatePath": pfxPath,
		"password":        signToolSentinelPassword,
		"visible":         true,
		"page":            9,
	})
	if _, pageErr := tool.ExecuteSingle(context.Background(), outOfBounds); pageErr == nil || pageErr.DetailCode != engine.ErrorCodeSignInvalidPage {
		t.Fatalf("out-of-bounds page error = %+v, want %s", pageErr, engine.ErrorCodeSignInvalidPage)
	}

	encrypted := filepath.Join(dir, "encrypted.pdf")
	encryptPDFForTool(t, input, encrypted, "secret", "owner")
	encryptedRequest := signToolRequest("single", []string{encrypted}, map[string]any{
		"certificatePath": pfxPath,
		"password":        signToolSentinelPassword,
	})
	if _, encryptedErr := tool.ExecuteSingle(context.Background(), encryptedRequest); encryptedErr == nil || encryptedErr.DetailCode != engine.ErrorCodeSignEncrypted {
		t.Fatalf("encrypted error = %+v, want %s", encryptedErr, engine.ErrorCodeSignEncrypted)
	}

	signedRequest := signToolRequest("single", []string{input}, map[string]any{
		"certificatePath": pfxPath,
		"password":        signToolSentinelPassword,
	})
	signedItem, signedErr := tool.ExecuteSingle(context.Background(), signedRequest)
	if signedErr != nil {
		t.Fatalf("sign fixture: %v", signedErr)
	}
	alreadySigned := signToolRequest("single", []string{signedItem.OutputPath}, map[string]any{
		"certificatePath": pfxPath,
		"password":        signToolSentinelPassword,
	})
	if _, againErr := tool.ExecuteSingle(context.Background(), alreadySigned); againErr == nil || againErr.DetailCode != engine.ErrorCodeSignAlreadySigned {
		t.Fatalf("already signed error = %+v, want %s", againErr, engine.ErrorCodeSignAlreadySigned)
	}
}

func mustJSONBytes(t *testing.T, value any) []byte {
	t.Helper()
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return payload
}
