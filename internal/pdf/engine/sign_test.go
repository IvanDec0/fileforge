package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fileforge-desktop/internal/testutil"

	"github.com/IvanDec0/go-pdfgen/pdfedit"
	"github.com/IvanDec0/go-pdfgen/pdfgen"
	"github.com/IvanDec0/go-pdfgen/pdfsign"
)

const signTestPassword = "sentinel-Sign-Pa55word-never-on-disk"

func writeSignTestPDF(t *testing.T, path string) {
	t.Helper()
	doc, err := pdfgen.New(
		pdfgen.WithUnit(pdfgen.UnitPoint),
		pdfgen.WithCompression(false),
		pdfgen.WithDeterministicOutput(true),
	)
	if err != nil {
		t.Fatalf("new test PDF: %v", err)
	}
	if err := doc.SetFont("Helvetica", "", 12); err != nil {
		t.Fatalf("set font: %v", err)
	}
	if err := doc.AddPage(); err != nil {
		t.Fatalf("add page: %v", err)
	}
	doc.Text(50, 100, "HELLO-TAMPER")
	if err := doc.SaveFile(path); err != nil {
		t.Fatalf("save test PDF: %v", err)
	}
}

func writeSignTestEncryptedPDF(t *testing.T, path string) {
	t.Helper()
	plain := filepath.Join(t.TempDir(), "plain.pdf")
	writeSignTestPDF(t, plain)
	doc, err := pdfedit.OpenFile(plain)
	if err != nil {
		t.Fatalf("open plain PDF: %v", err)
	}
	permissions := pdfedit.DefaultPermissions()
	if err := doc.Encrypt(pdfedit.EncryptionOptions{
		UserPassword:  "secret",
		OwnerPassword: "owner",
		Algorithm:     "aes-256",
		Permissions:   &permissions,
	}); err != nil {
		t.Fatalf("encrypt PDF: %v", err)
	}
	if err := doc.Save(path, pdfedit.SaveOptions{}); err != nil {
		t.Fatalf("save encrypted PDF: %v", err)
	}
}

func TestSignPDFPKCS12InvisibleAndVerify(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_signed.pdf")
	writeSignTestPDF(t, input)
	original, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read original: %v", err)
	}

	identity := testutil.NewSigningIdentity(t, "rsa")
	pfxPath := filepath.Join(dir, "signer.p12")
	identity.WritePFX(t, pfxPath, signTestPassword)

	signingTime := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	outcome, signErr := SignPDF(context.Background(), input, output, SignOptions{
		CertificatePath: pfxPath,
		Password:        signTestPassword,
		Name:            "Ada Lovelace",
		Reason:          "Approval",
		Location:        "Buenos Aires",
		ContactInfo:     "ada@example.test",
		SigningTime:     signingTime,
	})
	if signErr != nil {
		t.Fatalf("SignPDF: %v", signErr)
	}
	if !outcome.Verified || !outcome.SignatureValid || !outcome.DigestValid || !outcome.SignedAttributesValid {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.Visible {
		t.Fatalf("invisible signature reported visible: %+v", outcome)
	}
	if outcome.FieldName == "" || !strings.Contains(outcome.SignerSubject, "FileForge Test Signer") {
		t.Fatalf("outcome identity = %+v", outcome)
	}
	if outcome.DigestAlgorithm != "SHA-256" || !outcome.SigningTime.Equal(signingTime) {
		t.Fatalf("outcome algorithm/time = %+v", outcome)
	}
	if outcome.CertificateCount != 2 {
		t.Fatalf("certificate count = %d, want 2 (leaf + root)", outcome.CertificateCount)
	}

	afterOriginal, err := os.ReadFile(input)
	if err != nil {
		t.Fatalf("read original after signing: %v", err)
	}
	if !bytes.Equal(original, afterOriginal) {
		t.Fatal("signing modified the input PDF")
	}

	signedBytes, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read signed PDF: %v", err)
	}
	reports, err := pdfsign.Verify(signedBytes, pdfsign.VerifyOptions{
		Roots:       identity.RootPool,
		CurrentTime: signingTime,
	})
	if err != nil {
		t.Fatalf("verify signed PDF: %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("signature reports = %d, want 1", len(reports))
	}
	report := reports[0]
	if !report.SignatureValid || !report.DigestValid || !report.SignedAttributesValid ||
		!report.CertValidAtSigningTime || !report.ChainTrusted || !report.CoversWholeDocument {
		t.Fatalf("verify report = %+v", report)
	}
	if report.Name != "Ada Lovelace" || report.Reason != "Approval" ||
		report.Location != "Buenos Aires" || report.ContactInfo != "ada@example.test" {
		t.Fatalf("verify metadata = %+v", report)
	}
	if !report.SigningTime.Equal(signingTime) {
		t.Fatalf("verify signing time = %v, want %v", report.SigningTime, signingTime)
	}
}

func TestSignPDFPEMKeyFormatsAndVisibleSignature(t *testing.T) {
	tests := []struct {
		name      string
		kind      string
		keyFormat string
	}{
		{name: "RSA PKCS1", kind: "rsa", keyFormat: "pkcs1"},
		{name: "RSA PKCS8", kind: "rsa", keyFormat: "pkcs8"},
		{name: "ECDSA PKCS8", kind: "ecdsa", keyFormat: "pkcs8"},
		{name: "ECDSA SEC1", kind: "ecdsa", keyFormat: "ec"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, "doc.pdf")
			output := filepath.Join(dir, "doc_signed.pdf")
			writeSignTestPDF(t, input)

			identity := testutil.NewSigningIdentity(t, testCase.kind)
			certPath, keyPath := identity.WritePEMFiles(t, dir, "signer", testCase.keyFormat)

			outcome, signErr := SignPDF(context.Background(), input, output, SignOptions{
				CertificatePath: certPath,
				PrivateKeyPath:  keyPath,
				Name:            "Visible Signer",
				Visible:         true,
				Page:            1,
				X:               100,
				Y:               120,
				Width:           220,
				Height:          70,
				FontSize:        10,
			})
			if signErr != nil {
				t.Fatalf("SignPDF visible PEM: %v", signErr)
			}
			if !outcome.Visible || outcome.Page != 1 || !outcome.Verified {
				t.Fatalf("visible outcome = %+v", outcome)
			}

			signedBytes, err := os.ReadFile(output)
			if err != nil {
				t.Fatalf("read signed PDF: %v", err)
			}
			reports, err := pdfsign.Verify(signedBytes, pdfsign.VerifyOptions{Roots: identity.RootPool})
			if err != nil {
				t.Fatalf("verify visible signed PDF: %v", err)
			}
			if len(reports) != 1 || !reports[0].SignatureValid || !reports[0].DigestValid || !reports[0].ChainTrusted {
				t.Fatalf("verify reports = %+v", reports)
			}
			if reports[0].Page != 1 {
				t.Fatalf("verify page = %d, want 1", reports[0].Page)
			}
			if !bytes.Contains(signedBytes, []byte("/AP")) {
				t.Fatal("visible signature output has no appearance stream")
			}
		})
	}
}

func TestSignPDFWrongPasswordIsTyped(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_signed.pdf")
	writeSignTestPDF(t, input)
	identity := testutil.NewSigningIdentity(t, "rsa")
	pfxPath := filepath.Join(dir, "signer.p12")
	identity.WritePFX(t, pfxPath, signTestPassword)

	_, signErr := SignPDF(context.Background(), input, output, SignOptions{
		CertificatePath: pfxPath,
		Password:        "wrong-password",
	})
	if signErr == nil || signErr.Code != ErrorCodeSignInvalidPassword {
		t.Fatalf("error = %+v, want %s", signErr, ErrorCodeSignInvalidPassword)
	}
	if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("failed signing wrote an output: %v", statErr)
	}
}

func TestSignPDFMissingAndInvalidMaterialAreTyped(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_signed.pdf")
	writeSignTestPDF(t, input)
	identity := testutil.NewSigningIdentity(t, "rsa")
	other := testutil.NewSigningIdentity(t, "ecdsa")
	certPath, _ := identity.WritePEMFiles(t, dir, "signer", "pkcs8")

	malformedPFX := filepath.Join(dir, "broken.p12")
	if err := os.WriteFile(malformedPFX, []byte("not a pkcs12 file"), 0o600); err != nil {
		t.Fatalf("write malformed PFX: %v", err)
	}
	malformedKey := filepath.Join(dir, "bad-key.pem")
	if err := os.WriteFile(malformedKey, []byte("not a key"), 0o600); err != nil {
		t.Fatalf("write malformed key: %v", err)
	}
	mismatchedKey := filepath.Join(dir, "mismatched-key.pem")
	if err := os.WriteFile(mismatchedKey, other.KeyPEM, 0o600); err != nil {
		t.Fatalf("write mismatched key: %v", err)
	}

	tests := []struct {
		name string
		opts SignOptions
		code string
	}{
		{
			name: "missing certificate option",
			opts: SignOptions{},
			code: ErrorCodeSignCertificateMissing,
		},
		{
			name: "missing certificate file",
			opts: SignOptions{CertificatePath: filepath.Join(dir, "missing.p12")},
			code: ErrorCodeSignCertificateMissing,
		},
		{
			name: "PEM certificate without key option",
			opts: SignOptions{CertificatePath: certPath},
			code: ErrorCodeSignPrivateKeyMissing,
		},
		{
			name: "missing key file",
			opts: SignOptions{CertificatePath: certPath, PrivateKeyPath: filepath.Join(dir, "missing-key.pem")},
			code: ErrorCodeSignPrivateKeyMissing,
		},
		{
			name: "malformed PKCS12",
			opts: SignOptions{CertificatePath: malformedPFX, Password: "x"},
			code: ErrorCodeSignCertLoadFailed,
		},
		{
			name: "malformed PEM key",
			opts: SignOptions{CertificatePath: certPath, PrivateKeyPath: malformedKey},
			code: ErrorCodeSignKeyLoadFailed,
		},
		{
			name: "mismatched key and certificate",
			opts: SignOptions{CertificatePath: certPath, PrivateKeyPath: mismatchedKey},
			code: ErrorCodeSignInvalidCertificate,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, signErr := SignPDF(context.Background(), input, output, testCase.opts)
			if signErr == nil || signErr.Code != testCase.code {
				t.Fatalf("error = %+v, want %s", signErr, testCase.code)
			}
			if _, statErr := os.Stat(output); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("failed signing wrote an output: %v", statErr)
			}
		})
	}
}

func TestSignPDFEncryptedAndAlreadySignedAreTyped(t *testing.T) {
	dir := t.TempDir()
	encrypted := filepath.Join(dir, "encrypted.pdf")
	writeSignTestEncryptedPDF(t, encrypted)
	identity := testutil.NewSigningIdentity(t, "ecdsa")
	certPath, keyPath := identity.WritePEMFiles(t, dir, "signer", "pkcs8")

	_, encryptedErr := SignPDF(context.Background(), encrypted, filepath.Join(dir, "encrypted_signed.pdf"), SignOptions{
		CertificatePath: certPath,
		PrivateKeyPath:  keyPath,
	})
	if encryptedErr == nil || encryptedErr.Code != ErrorCodeSignEncrypted {
		t.Fatalf("encrypted error = %+v, want %s", encryptedErr, ErrorCodeSignEncrypted)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "encrypted_signed.pdf")); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("encrypted signing wrote an output: %v", statErr)
	}

	plain := filepath.Join(dir, "plain.pdf")
	writeSignTestPDF(t, plain)
	alreadySigned := filepath.Join(dir, "already_signed.pdf")
	if _, signErr := SignPDF(context.Background(), plain, alreadySigned, SignOptions{
		CertificatePath: certPath,
		PrivateKeyPath:  keyPath,
	}); signErr != nil {
		t.Fatalf("first sign: %v", signErr)
	}
	_, againErr := SignPDF(context.Background(), alreadySigned, filepath.Join(dir, "twice_signed.pdf"), SignOptions{
		CertificatePath: certPath,
		PrivateKeyPath:  keyPath,
	})
	if againErr == nil || againErr.Code != ErrorCodeSignAlreadySigned {
		t.Fatalf("already-signed error = %+v, want %s", againErr, ErrorCodeSignAlreadySigned)
	}
}

func TestSignPDFVisibleValidationAndInvalidInput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	writeSignTestPDF(t, input)
	identity := testutil.NewSigningIdentity(t, "ecdsa")
	certPath, keyPath := identity.WritePEMFiles(t, dir, "signer", "pkcs8")
	base := SignOptions{
		CertificatePath: certPath,
		PrivateKeyPath:  keyPath,
		Visible:         true,
		Page:            1,
		X:               10,
		Y:               10,
		Width:           100,
		Height:          40,
	}

	pageZero := base
	pageZero.Page = 0
	if _, err := SignPDF(context.Background(), input, filepath.Join(dir, "p0.pdf"), pageZero); err == nil || err.Code != ErrorCodeSignInvalidPage {
		t.Fatalf("page 0 error = %+v, want %s", err, ErrorCodeSignInvalidPage)
	}

	outOfBounds := base
	outOfBounds.Page = 5
	if _, err := SignPDF(context.Background(), input, filepath.Join(dir, "p5.pdf"), outOfBounds); err == nil || err.Code != ErrorCodeSignInvalidPage {
		t.Fatalf("page 5 error = %+v, want %s", err, ErrorCodeSignInvalidPage)
	}

	zeroWidth := base
	zeroWidth.Width = 0
	if _, err := SignPDF(context.Background(), input, filepath.Join(dir, "w0.pdf"), zeroWidth); err == nil || err.Code != ErrorCodeSignInvalidRect {
		t.Fatalf("zero width error = %+v, want %s", err, ErrorCodeSignInvalidRect)
	}

	invalid := filepath.Join(dir, "not-a-pdf.pdf")
	if err := os.WriteFile(invalid, []byte("not a PDF"), 0o644); err != nil {
		t.Fatalf("write invalid PDF: %v", err)
	}
	if _, err := SignPDF(context.Background(), invalid, filepath.Join(dir, "invalid_signed.pdf"), SignOptions{
		CertificatePath: certPath,
		PrivateKeyPath:  keyPath,
	}); err == nil || err.Code != ErrorCodeInvalidInputPDF {
		t.Fatalf("invalid PDF error = %+v, want %s", err, ErrorCodeInvalidInputPDF)
	}
}

func TestSignPDFNeverOverwritesExistingOutput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "doc.pdf")
	output := filepath.Join(dir, "doc_signed.pdf")
	writeSignTestPDF(t, input)
	if err := os.WriteFile(output, []byte("existing"), 0o644); err != nil {
		t.Fatalf("write existing output: %v", err)
	}
	identity := testutil.NewSigningIdentity(t, "ecdsa")
	certPath, keyPath := identity.WritePEMFiles(t, dir, "signer", "pkcs8")

	_, err := SignPDF(context.Background(), input, output, SignOptions{
		CertificatePath: certPath,
		PrivateKeyPath:  keyPath,
	})
	if err == nil || err.Code != ErrorCodeOutputAlreadyExists {
		t.Fatalf("error = %+v, want %s", err, ErrorCodeOutputAlreadyExists)
	}
	content, readErr := os.ReadFile(output)
	if readErr != nil || string(content) != "existing" {
		t.Fatalf("existing output was modified: %q (%v)", content, readErr)
	}
}
