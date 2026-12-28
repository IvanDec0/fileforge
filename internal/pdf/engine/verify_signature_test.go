package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fileforge-desktop/internal/testutil"
)

func signTestPDFWithIdentity(t *testing.T, dir, name, kind string) (string, testutil.SigningIdentity, string) {
	t.Helper()
	input := filepath.Join(dir, name+".pdf")
	writeSignTestPDF(t, input)
	identity := testutil.NewSigningIdentity(t, kind)
	certPath, keyPath := identity.WritePEMFiles(t, dir, name+"-signer", "pkcs8")
	output := filepath.Join(dir, name+"_signed.pdf")
	if _, signErr := SignPDF(context.Background(), input, output, SignOptions{
		CertificatePath: certPath,
		PrivateKeyPath:  keyPath,
		Name:            "Test Signer",
		Reason:          "Testing",
	}); signErr != nil {
		t.Fatalf("sign fixture %s: %v", name, signErr)
	}

	return output, identity, certPath
}

func TestAnalyzeSignaturesReportsValidSignatureWithTrustBundle(t *testing.T) {
	dir := t.TempDir()
	signedPath, identity, _ := signTestPDFWithIdentity(t, dir, "doc", "rsa")
	bundlePath := filepath.Join(dir, "roots.pem")
	identity.WriteRootBundle(t, bundlePath)

	report, verifyErr := AnalyzeSignatures(context.Background(), signedPath, VerifySignatureOptions{
		TrustBundlePath: bundlePath,
	})
	if verifyErr != nil {
		t.Fatalf("AnalyzeSignatures: %v", verifyErr)
	}
	if !report.TrustBundleUsed || report.SignatureCount != 1 || !report.AllSignaturesValid {
		t.Fatalf("report summary = %+v", report)
	}
	if report.Message != "" {
		t.Fatalf("unexpected message = %q", report.Message)
	}
	if report.Summary.Total != 1 || report.Summary.Valid != 1 || report.Summary.Invalid != 0 ||
		report.Summary.Trusted != 1 || report.Summary.WithErrors != 0 || report.Summary.WithWarnings == 0 {
		t.Fatalf("summary = %+v", report.Summary)
	}
	if len(report.Signatures) != 1 {
		t.Fatalf("signatures = %d, want 1", len(report.Signatures))
	}
	signature := report.Signatures[0]
	if signature.FieldName == "" || signature.SubFilter != "ETSI.CAdES.detached" || signature.DigestAlgorithm != "SHA-256" {
		t.Fatalf("signature metadata = %+v", signature)
	}
	if !strings.Contains(signature.SignerSubject, "FileForge Test Signer") ||
		!strings.Contains(signature.SignerIssuer, "FileForge Test Root") ||
		signature.SerialNumber == "" {
		t.Fatalf("signer identity = %+v", signature)
	}
	if signature.SigningTime == "" || !signature.HasSigningTime {
		t.Fatalf("signing time = %+v", signature)
	}
	if !signature.SignatureValid || !signature.DigestValid || !signature.SignedAttributesValid ||
		!signature.CertValidAtSigningTime || !signature.ChainTrusted || !signature.CoversWholeDocument {
		t.Fatalf("signature flags = %+v", signature)
	}
	if signature.TrailingChanges != 0 || signature.ByteRangeValid != true || signature.ContentsRangeValid != true {
		t.Fatalf("signature coverage = %+v", signature)
	}
	if signature.Page != 1 {
		t.Fatalf("signature page = %d, want 1", signature.Page)
	}
	if signature.Timestamped || signature.RevocationChecked {
		t.Fatalf("PAdES B-B must report no timestamp/revocation: %+v", signature)
	}
	if len(signature.Warnings) == 0 {
		t.Fatal("expected honest no-timestamp/revocation warnings")
	}
	foundCodes := map[string]bool{}
	for _, warning := range signature.Warnings {
		foundCodes[warning.Code] = true
	}
	if !foundCodes["no-timestamp"] || !foundCodes["revocation-not-checked"] {
		t.Fatalf("warning codes = %v", foundCodes)
	}
	if foundCodes["untrusted-root"] {
		t.Fatalf("trusted root reported untrusted: %v", foundCodes)
	}
}

func TestAnalyzeSignaturesWithoutTrustBundleAndUntrustedBundle(t *testing.T) {
	dir := t.TempDir()
	signedPath, identity, _ := signTestPDFWithIdentity(t, dir, "doc", "ecdsa")

	withoutBundle, verifyErr := AnalyzeSignatures(context.Background(), signedPath, VerifySignatureOptions{})
	if verifyErr != nil {
		t.Fatalf("AnalyzeSignatures without bundle: %v", verifyErr)
	}
	if withoutBundle.TrustBundleUsed || withoutBundle.SignatureCount != 1 || !withoutBundle.AllSignaturesValid {
		t.Fatalf("report = %+v", withoutBundle)
	}
	if withoutBundle.Signatures[0].ChainTrusted {
		t.Fatal("without roots the chain must not be trusted")
	}
	warnings := map[string]bool{}
	for _, warning := range withoutBundle.Signatures[0].Warnings {
		warnings[warning.Code] = true
	}
	if !warnings["no-trust-roots"] {
		t.Fatalf("warnings = %v", warnings)
	}

	other := testutil.NewSigningIdentity(t, "ecdsa")
	otherBundle := filepath.Join(dir, "other-roots.pem")
	other.WriteRootBundle(t, otherBundle)
	untrusted, verifyErr := AnalyzeSignatures(context.Background(), signedPath, VerifySignatureOptions{
		TrustBundlePath: otherBundle,
	})
	if verifyErr != nil {
		t.Fatalf("AnalyzeSignatures untrusted: %v", verifyErr)
	}
	if untrusted.Summary.Trusted != 0 || untrusted.Signatures[0].ChainTrusted {
		t.Fatalf("untrusted root reported trusted: %+v", untrusted.Signatures[0])
	}

	leafAndRootBundle := filepath.Join(dir, "chain.pem")
	if err := os.WriteFile(leafAndRootBundle, identity.CertPEM, 0o644); err != nil {
		t.Fatalf("write chain bundle: %v", err)
	}
	withChain, verifyErr := AnalyzeSignatures(context.Background(), signedPath, VerifySignatureOptions{
		TrustBundlePath: leafAndRootBundle,
	})
	if verifyErr != nil {
		t.Fatalf("AnalyzeSignatures chain bundle: %v", verifyErr)
	}
	if !withChain.Signatures[0].ChainTrusted {
		t.Fatalf("bundle with root certificate must trust the signature: %+v", withChain.Signatures[0])
	}
}

func TestSelfSignedCertificateSignsAndVerifiesWithBundle(t *testing.T) {
	for _, kind := range []string{"rsa", "ecdsa"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "doc.pdf")
			output := filepath.Join(dir, "doc_signed.pdf")
			writeSignTestPDF(t, input)
			identity := testutil.NewSelfSignedIdentity(t, kind)
			pfxPath := filepath.Join(dir, "self-signed.p12")
			identity.WritePFX(t, pfxPath, signTestPassword)

			outcome, signErr := SignPDF(context.Background(), input, output, SignOptions{
				CertificatePath: pfxPath,
				Password:        signTestPassword,
				Name:            "Self Signed",
			})
			if signErr != nil {
				t.Fatalf("SignPDF self-signed: %v", signErr)
			}
			if !outcome.Verified || !outcome.SignatureValid || !outcome.DigestValid {
				t.Fatalf("self-signed outcome = %+v", outcome)
			}

			bundlePath := filepath.Join(dir, "self-signed-roots.pem")
			identity.WriteRootBundle(t, bundlePath)
			report, verifyErr := AnalyzeSignatures(context.Background(), output, VerifySignatureOptions{
				TrustBundlePath: bundlePath,
			})
			if verifyErr != nil {
				t.Fatalf("AnalyzeSignatures self-signed: %v", verifyErr)
			}
			if report.SignatureCount != 1 || len(report.Signatures) != 1 {
				t.Fatalf("self-signed report = %+v", report)
			}
			signature := report.Signatures[0]
			if !signature.SignatureValid || !signature.DigestValid || !signature.ChainTrusted {
				t.Fatalf("self-signed signature = %+v", signature)
			}
			if !strings.Contains(signature.SignerSubject, "FileForge Self-Signed Signer") {
				t.Fatalf("self-signed subject = %q", signature.SignerSubject)
			}
		})
	}
}

func TestAnalyzeSignaturesReportsTamperedAndTrailingChanges(t *testing.T) {
	dir := t.TempDir()
	signedPath, _, _ := signTestPDFWithIdentity(t, dir, "doc", "rsa")
	data, err := os.ReadFile(signedPath)
	if err != nil {
		t.Fatalf("read signed PDF: %v", err)
	}
	index := bytes.Index(data, []byte("HELLO-TAMPER"))
	if index < 0 {
		t.Fatal("signed PDF fixture has no raw text to tamper")
	}
	tampered := append([]byte(nil), data...)
	tampered[index] = 'X'
	tamperedPath := filepath.Join(dir, "tampered.pdf")
	if err := os.WriteFile(tamperedPath, tampered, 0o644); err != nil {
		t.Fatalf("write tampered PDF: %v", err)
	}

	report, verifyErr := AnalyzeSignatures(context.Background(), tamperedPath, VerifySignatureOptions{})
	if verifyErr != nil {
		t.Fatalf("AnalyzeSignatures tampered: %v", verifyErr)
	}
	if report.AllSignaturesValid || report.Summary.Valid != 0 || report.Summary.Invalid != 1 {
		t.Fatalf("tampered report summary = %+v", report.Summary)
	}
	signature := report.Signatures[0]
	if signature.DigestValid || signature.SignatureValid || signature.SignedAttributesValid {
		t.Fatalf("tampered signature flags = %+v", signature)
	}
	tamperWarnings := map[string]bool{}
	for _, warning := range signature.Warnings {
		tamperWarnings[warning.Code] = true
	}
	if !tamperWarnings["digest-mismatch"] {
		t.Fatalf("tampered warnings = %v", tamperWarnings)
	}

	trailingPath := filepath.Join(dir, "trailing.pdf")
	if err := os.WriteFile(trailingPath, append(append([]byte(nil), data...), []byte("\n% trailing\n")...), 0o644); err != nil {
		t.Fatalf("write trailing PDF: %v", err)
	}
	trailing, verifyErr := AnalyzeSignatures(context.Background(), trailingPath, VerifySignatureOptions{})
	if verifyErr != nil {
		t.Fatalf("AnalyzeSignatures trailing: %v", verifyErr)
	}
	if trailing.SignatureCount != 1 || trailing.Signatures[0].CoversWholeDocument ||
		trailing.Signatures[0].TrailingChanges == 0 {
		t.Fatalf("trailing report = %+v", trailing.Signatures[0])
	}
	trailingWarnings := map[string]bool{}
	for _, warning := range trailing.Signatures[0].Warnings {
		trailingWarnings[warning.Code] = true
	}
	if !trailingWarnings["trailing-changes"] {
		t.Fatalf("trailing warnings = %v", trailingWarnings)
	}
}

func TestAnalyzeSignaturesUnsignedEncryptedAndInvalidInputs(t *testing.T) {
	dir := t.TempDir()
	unsigned := filepath.Join(dir, "unsigned.pdf")
	writeSignTestPDF(t, unsigned)

	report, verifyErr := AnalyzeSignatures(context.Background(), unsigned, VerifySignatureOptions{})
	if verifyErr != nil {
		t.Fatalf("AnalyzeSignatures unsigned: %v", verifyErr)
	}
	if report.SignatureCount != 0 || len(report.Signatures) != 0 || report.AllSignaturesValid {
		t.Fatalf("unsigned report = %+v", report)
	}
	if report.Message != VerifyNoSignaturesMessage {
		t.Fatalf("message = %q, want %q", report.Message, VerifyNoSignaturesMessage)
	}
	if report.Signatures == nil {
		t.Fatal("signatures must be an empty slice, not nil")
	}

	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeSignTestEncryptedPDF(t, encrypted)
	if _, err := AnalyzeSignatures(context.Background(), encrypted, VerifySignatureOptions{}); err == nil || err.Code != ErrorCodeProtectedInputPDF {
		t.Fatalf("encrypted error = %+v, want %s", err, ErrorCodeProtectedInputPDF)
	}

	invalid := filepath.Join(dir, "invalid.pdf")
	if err := os.WriteFile(invalid, []byte("not a PDF"), 0o644); err != nil {
		t.Fatalf("write invalid PDF: %v", err)
	}
	if _, err := AnalyzeSignatures(context.Background(), invalid, VerifySignatureOptions{}); err == nil || err.Code != ErrorCodeInvalidInputPDF {
		t.Fatalf("invalid error = %+v, want %s", err, ErrorCodeInvalidInputPDF)
	}
}

func TestTrustBundleErrorsAreTyped(t *testing.T) {
	dir := t.TempDir()
	signedPath, _, _ := signTestPDFWithIdentity(t, dir, "doc", "rsa")

	missingBundle := filepath.Join(dir, "missing-roots.pem")
	if _, err := AnalyzeSignatures(context.Background(), signedPath, VerifySignatureOptions{
		TrustBundlePath: missingBundle,
	}); err == nil || err.Code != ErrorCodeVerifyTrustBundleLoadFailed {
		t.Fatalf("missing bundle error = %+v, want %s", err, ErrorCodeVerifyTrustBundleLoadFailed)
	}

	malformedBundle := filepath.Join(dir, "broken.pem")
	if err := os.WriteFile(malformedBundle, []byte("not a certificate"), 0o644); err != nil {
		t.Fatalf("write malformed bundle: %v", err)
	}
	if _, err := AnalyzeSignatures(context.Background(), signedPath, VerifySignatureOptions{
		TrustBundlePath: malformedBundle,
	}); err == nil || err.Code != ErrorCodeVerifyTrustBundleInvalid {
		t.Fatalf("malformed bundle error = %+v, want %s", err, ErrorCodeVerifyTrustBundleInvalid)
	}
}

func TestWriteAndVerifySignatureReport(t *testing.T) {
	dir := t.TempDir()
	signedPath, _, _ := signTestPDFWithIdentity(t, dir, "doc", "ecdsa")
	report, verifyErr := AnalyzeSignatures(context.Background(), signedPath, VerifySignatureOptions{})
	if verifyErr != nil {
		t.Fatalf("AnalyzeSignatures: %v", verifyErr)
	}

	reportPath := filepath.Join(dir, "doc_signatures.json")
	if writeErr := WriteVerifySignatureReport(reportPath, report); writeErr != nil {
		t.Fatalf("WriteVerifySignatureReport: %v", writeErr)
	}
	if verifyErr := VerifyVerifySignatureReport(reportPath, report.FileName); verifyErr != nil {
		t.Fatalf("VerifyVerifySignatureReport: %v", verifyErr)
	}

	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report: %v", err)
	}
	var decoded VerifySignatureReport
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if decoded.SignatureCount != 1 || len(decoded.Signatures) != 1 || !decoded.AllSignaturesValid {
		t.Fatalf("decoded report = %+v", decoded)
	}
	if strings.Contains(string(raw), "HELLO-TAMPER") {
		t.Fatal("report must not embed PDF contents")
	}

	if err := VerifyVerifySignatureReport(filepath.Join(dir, "missing.json"), "doc.pdf"); err == nil || err.Code != ErrorCodeVerifyReportVerifyFailed {
		t.Fatalf("missing report error = %+v, want %s", err, ErrorCodeVerifyReportVerifyFailed)
	}
	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{"), 0o644); err != nil {
		t.Fatalf("write corrupt report: %v", err)
	}
	if err := VerifyVerifySignatureReport(corrupt, "doc.pdf"); err == nil || err.Code != ErrorCodeVerifyReportVerifyFailed {
		t.Fatalf("corrupt report error = %+v, want %s", err, ErrorCodeVerifyReportVerifyFailed)
	}
}

func TestAnalyzeSignaturesCanceledContext(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeSignTestPDF(t, input)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, verifyErr := AnalyzeSignatures(ctx, input, VerifySignatureOptions{})
	if verifyErr == nil || verifyErr.Code != pageOpCanceledCode {
		t.Fatalf("canceled error = %+v, want %s", verifyErr, pageOpCanceledCode)
	}
}
