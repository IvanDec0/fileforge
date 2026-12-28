package pdf

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/models"
	"fileforge-desktop/internal/pdf/engine"
	"fileforge-desktop/internal/testutil"

	"github.com/IvanDec0/go-pdfgen/pdfgen"
)

func writeVerifiablePDF(t *testing.T, path string) {
	t.Helper()
	doc, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithCompression(false),
		pdfgen.WithDeterministicOutput(true),
	)
	if err != nil {
		t.Fatalf("new verifiable PDF: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("set font: %v", err)
	}
	if err := doc.AddPage(); err != nil {
		t.Fatalf("add page: %v", err)
	}
	doc.Text(50, 100, "HELLO-TAMPER")
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save verifiable PDF: %v", err)
	}
}

func verifyToolRequest(mode string, inputs []string, options map[string]any) models.JobRequest {
	return models.JobRequest{
		Mode:       mode,
		ToolID:     ToolIDPDFVerifySignature,
		InputPaths: inputs,
		Options:    options,
	}
}

func signedFixtureForVerify(t *testing.T, dir, name, kind string) (string, testutil.SigningIdentity, string) {
	t.Helper()
	plain := filepath.Join(dir, name+".pdf")
	writeVerifiablePDF(t, plain)
	identity := testutil.NewSigningIdentity(t, kind)
	certPath, keyPath := identity.WritePEMFiles(t, dir, name+"-signer", "pkcs8")
	signedPath := filepath.Join(dir, name+"_signed.pdf")
	if _, signErr := engine.SignPDF(context.Background(), plain, signedPath, engine.SignOptions{
		CertificatePath: certPath,
		PrivateKeyPath:  keyPath,
		Name:            "Test Signer",
		Reason:          "Testing",
		Visible:         true,
		Page:            1,
		X:               40,
		Y:               40,
		Width:           180,
		Height:          50,
	}); signErr != nil {
		t.Fatalf("sign verify fixture: %v", signErr)
	}
	bundlePath := filepath.Join(dir, name+"-roots.pem")
	identity.WriteRootBundle(t, bundlePath)

	return signedPath, identity, bundlePath
}

func TestVerifySignaturePlanAndOptionValidation(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeVerifiablePDF(t, input)
	tool := NewVerifySignatureTool()

	plan, planErr := tool.Plan(context.Background(), verifyToolRequest("single", []string{input}, map[string]any{}))
	if planErr != nil {
		t.Fatalf("plan: %v", planErr)
	}
	wantPath := filepath.Join(dir, "doc_signatures.json")
	if len(plan.Outputs) != 1 || plan.Outputs[0].OutputPath != wantPath {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if _, statErr := os.Stat(wantPath); !os.IsNotExist(statErr) {
		t.Fatalf("plan must not write the report: %v", statErr)
	}
	if plan.EffectiveOptions["trustBundlePath"] != "" {
		t.Fatalf("effective options = %+v", plan.EffectiveOptions)
	}

	tests := []struct {
		name    string
		options map[string]any
		code    string
	}{
		{
			name:    "unknown option",
			options: map[string]any{"bogus": true},
			code:    engine.ErrorCodeVerifyInvalidOptions,
		},
		{
			name:    "trust bundle wrong type",
			options: map[string]any{"trustBundlePath": 5},
			code:    engine.ErrorCodeVerifyInvalidOptions,
		},
		{
			name:    "missing trust bundle file",
			options: map[string]any{"trustBundlePath": filepath.Join(dir, "missing.pem")},
			code:    engine.ErrorCodeVerifyTrustBundleLoadFailed,
		},
	}
	malformed := filepath.Join(dir, "malformed.pem")
	if err := os.WriteFile(malformed, []byte("not a cert"), 0o644); err != nil {
		t.Fatalf("write malformed bundle: %v", err)
	}
	tests = append(tests, struct {
		name    string
		options map[string]any
		code    string
	}{
		name:    "malformed trust bundle",
		options: map[string]any{"trustBundlePath": malformed},
		code:    engine.ErrorCodeVerifyTrustBundleInvalid,
	})
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, planErr := tool.Plan(context.Background(), verifyToolRequest("single", []string{input}, testCase.options))
			if planErr == nil || planErr.DetailCode != testCase.code {
				t.Fatalf("plan error = %+v, want %s", planErr, testCase.code)
			}
		})
	}
}

func TestVerifySignatureExecuteReportsSignaturesAndSidecar(t *testing.T) {
	dir := t.TempDir()
	signedPath, identity, bundlePath := signedFixtureForVerify(t, dir, "doc", "rsa")
	before, err := os.ReadFile(signedPath)
	if err != nil {
		t.Fatalf("read signed input: %v", err)
	}

	tool := NewVerifySignatureTool()
	request := verifyToolRequest("single", []string{signedPath}, map[string]any{
		"trustBundlePath": bundlePath,
	})
	item, execErr := tool.ExecuteSingle(context.Background(), request)
	if execErr != nil {
		t.Fatalf("execute: %v", execErr)
	}
	if !item.Success || item.OutputCount != 1 || len(item.Outputs) != 1 {
		t.Fatalf("item = %+v", item)
	}
	if item.OutputPath != filepath.Join(dir, "doc_signed_signatures.json") {
		t.Fatalf("output path = %q", item.OutputPath)
	}
	if item.Details["signatureCount"] != 1 || item.Details["allSignaturesValid"] != true || item.Details["trustBundleUsed"] != true {
		t.Fatalf("details = %+v", item.Details)
	}
	signatures, ok := item.Details["signatures"].([]engine.VerifySignature)
	if !ok || len(signatures) != 1 {
		t.Fatalf("signatures = %#v", item.Details["signatures"])
	}
	signature := signatures[0]
	if !signature.SignatureValid || !signature.DigestValid || !signature.SignedAttributesValid ||
		!signature.CertValidAtSigningTime || !signature.ChainTrusted || !signature.CoversWholeDocument {
		t.Fatalf("signature = %+v", signature)
	}
	if signature.Page != 1 || signature.Reason != "Testing" || signature.Name != "Test Signer" {
		t.Fatalf("signature metadata = %+v", signature)
	}
	if signature.SubFilter != "ETSI.CAdES.detached" || signature.DigestAlgorithm != "SHA-256" {
		t.Fatalf("signature algorithm = %+v", signature)
	}
	if len(signature.Warnings) == 0 || signature.SignerSubject == "" || signature.SignerIssuer == "" {
		t.Fatalf("signature identity/warnings = %+v", signature)
	}

	after, err := os.ReadFile(signedPath)
	if err != nil {
		t.Fatalf("read signed input after: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("verification modified the input PDF")
	}

	raw, err := os.ReadFile(item.OutputPath)
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	var decoded engine.VerifySignatureReport
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode sidecar: %v", err)
	}
	if decoded.FileName != "doc_signed.pdf" || decoded.SignatureCount != 1 || len(decoded.Signatures) != 1 {
		t.Fatalf("sidecar = %+v", decoded)
	}
	if !decoded.Signatures[0].ChainTrusted || !decoded.Signatures[0].SignatureValid {
		t.Fatalf("sidecar signature = %+v", decoded.Signatures[0])
	}
	if strings.Contains(string(raw), "HELLO-TAMPER") {
		t.Fatal("the sidecar must not embed PDF contents")
	}

	withoutBundle, verifyErr := tool.ExecuteSingle(context.Background(), verifyToolRequest("single", []string{signedPath}, map[string]any{
		"trustBundlePath": "",
	}))
	if verifyErr != nil {
		t.Fatalf("execute without bundle: %v", verifyErr)
	}
	noBundleSignatures := withoutBundle.Details["signatures"].([]engine.VerifySignature)
	if withoutBundle.Details["trustBundleUsed"] != false || noBundleSignatures[0].ChainTrusted {
		t.Fatalf("without bundle signature = %+v", noBundleSignatures[0])
	}

	other := testutil.NewSigningIdentity(t, "ecdsa")
	otherBundle := filepath.Join(dir, "other-roots.pem")
	other.WriteRootBundle(t, otherBundle)
	untrusted, verifyErr := tool.ExecuteSingle(context.Background(), verifyToolRequest("single", []string{signedPath}, map[string]any{
		"trustBundlePath": otherBundle,
	}))
	if verifyErr != nil {
		t.Fatalf("execute untrusted bundle: %v", verifyErr)
	}
	untrustedSignatures := untrusted.Details["signatures"].([]engine.VerifySignature)
	if untrustedSignatures[0].ChainTrusted {
		t.Fatal("unrelated trust bundle must not trust the signature")
	}
	_ = identity
}

func TestVerifySignatureTamperedAndUnsignedStaySuccessful(t *testing.T) {
	dir := t.TempDir()
	signedPath, _, _ := signedFixtureForVerify(t, dir, "doc", "ecdsa")
	data, err := os.ReadFile(signedPath)
	if err != nil {
		t.Fatalf("read signed PDF: %v", err)
	}
	index := bytes.Index(data, []byte("HELLO-TAMPER"))
	if index < 0 {
		t.Fatal("signed fixture has no raw text to tamper")
	}
	tampered := append([]byte(nil), data...)
	tampered[index] = 'X'
	tamperedPath := filepath.Join(dir, "tampered.pdf")
	if err := os.WriteFile(tamperedPath, tampered, 0o644); err != nil {
		t.Fatalf("write tampered PDF: %v", err)
	}

	tool := NewVerifySignatureTool()
	item, verifyErr := tool.ExecuteSingle(context.Background(), verifyToolRequest("single", []string{tamperedPath}, map[string]any{}))
	if verifyErr != nil {
		t.Fatalf("tampered execute: %v", verifyErr)
	}
	if !item.Success || item.Details["allSignaturesValid"] != false || item.Details["signatureCount"] != 1 {
		t.Fatalf("tampered item = %+v", item)
	}
	tamperedSignatures := item.Details["signatures"].([]engine.VerifySignature)
	if tamperedSignatures[0].DigestValid || tamperedSignatures[0].SignatureValid {
		t.Fatalf("tampered signature = %+v", tamperedSignatures[0])
	}

	unsigned := filepath.Join(dir, "unsigned.pdf")
	writeVerifiablePDF(t, unsigned)
	unsignedItem, unsignedErr := tool.ExecuteSingle(context.Background(), verifyToolRequest("single", []string{unsigned}, map[string]any{}))
	if unsignedErr != nil {
		t.Fatalf("unsigned execute: %v", unsignedErr)
	}
	if !unsignedItem.Success || unsignedItem.Details["signatureCount"] != 0 || unsignedItem.Details["allSignaturesValid"] != false {
		t.Fatalf("unsigned item = %+v", unsignedItem)
	}
	if unsignedItem.Details["message"] != engine.VerifyNoSignaturesMessage {
		t.Fatalf("unsigned message = %v", unsignedItem.Details["message"])
	}
	if unsignedItem.Message != "No signatures found" {
		t.Fatalf("unsigned item message = %q", unsignedItem.Message)
	}
	raw, readErr := os.ReadFile(unsignedItem.OutputPath)
	if readErr != nil {
		t.Fatalf("read unsigned report: %v", readErr)
	}
	if !strings.Contains(string(raw), engine.VerifyNoSignaturesMessage) {
		t.Fatalf("unsigned report has no zero-signature message: %s", raw)
	}
}

func TestVerifySignatureEncryptedAndInvalidAreTyped(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.pdf")
	writeVerifiablePDF(t, plain)
	encrypted := filepath.Join(dir, "encrypted.pdf")
	encryptPDFForTool(t, plain, encrypted, "secret", "owner")

	tool := NewVerifySignatureTool()
	item, encryptedErr := tool.ExecuteSingle(context.Background(), verifyToolRequest("single", []string{encrypted}, map[string]any{}))
	if encryptedErr == nil || encryptedErr.DetailCode != engine.ErrorCodeProtectedInputPDF {
		t.Fatalf("encrypted error = %+v, want %s", encryptedErr, engine.ErrorCodeProtectedInputPDF)
	}
	if item.Success {
		t.Fatalf("encrypted item must fail: %+v", item)
	}

	invalid := filepath.Join(dir, "invalid.pdf")
	if err := os.WriteFile(invalid, []byte("not a PDF"), 0o644); err != nil {
		t.Fatalf("write invalid PDF: %v", err)
	}
	if _, invalidErr := tool.ExecuteSingle(context.Background(), verifyToolRequest("single", []string{invalid}, map[string]any{})); invalidErr == nil || invalidErr.DetailCode != engine.ErrorCodeInvalidInputPDF {
		t.Fatalf("invalid error = %+v, want %s", invalidErr, engine.ErrorCodeInvalidInputPDF)
	}
}

func TestVerifySignaturePlanCollisionSafeAndBatch(t *testing.T) {
	dir := t.TempDir()
	first, _, _ := signedFixtureForVerify(t, dir, "one", "rsa")
	second, _, _ := signedFixtureForVerify(t, dir, "two", "ecdsa")
	existing := filepath.Join(dir, "one_signed_signatures.json")
	if err := os.WriteFile(existing, []byte("existing-report"), 0o644); err != nil {
		t.Fatalf("write existing report: %v", err)
	}

	tool := NewVerifySignatureTool()
	plan, planErr := tool.Plan(context.Background(), verifyToolRequest("batch", []string{first, second}, map[string]any{}))
	if planErr != nil {
		t.Fatalf("batch plan: %v", planErr)
	}
	if len(plan.Outputs) != 2 {
		t.Fatalf("outputs = %+v", plan.Outputs)
	}
	if plan.Outputs[0].OutputPath != filepath.Join(dir, "one_signed_signatures-2.json") || !plan.Outputs[0].Adjusted {
		t.Fatalf("adjusted first output = %+v", plan.Outputs[0])
	}
	if plan.Outputs[1].OutputPath != filepath.Join(dir, "two_signed_signatures.json") {
		t.Fatalf("second output = %+v", plan.Outputs[1])
	}
	content, readErr := os.ReadFile(existing)
	if readErr != nil || string(content) != "existing-report" {
		t.Fatalf("existing report changed: %q (%v)", content, readErr)
	}

	items, execErr := tool.ExecuteBatch(context.Background(), verifyToolRequest("batch", []string{first, second}, map[string]any{}), nil)
	if execErr != nil {
		t.Fatalf("batch execute: %v", execErr)
	}
	if len(items) != 2 || !items[0].Success || !items[1].Success {
		t.Fatalf("batch items = %+v", items)
	}
	if items[0].Details["signatureCount"] != 1 || items[1].Details["signatureCount"] != 1 {
		t.Fatalf("batch details = %+v / %+v", items[0].Details, items[1].Details)
	}
}
