package engine

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/IvanDec0/go-pdfgen/pdfsign"
	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// PDF signing with a local certificate material (PKCS#12 or PEM certificate
// chain plus private key). Passwords live in memory only: they never reach the
// plan, a result item, an error, the history or the logs. Signing verifies the
// produced bytes before publishing them, and every write is staged atomically
// without ever overwriting the input or an existing output.

const (
	ErrorCodeSignFailed             = "PDF_SIGN_FAILED"
	ErrorCodeSignEncrypted          = "PDF_SIGN_ENCRYPTED"
	ErrorCodeSignAlreadySigned      = "PDF_SIGN_ALREADY_SIGNED"
	ErrorCodeSignInvalidCertificate = "PDF_SIGN_INVALID_CERTIFICATE"
	ErrorCodeSignInvalidPassword    = "PDF_SIGN_INVALID_PASSWORD"
	ErrorCodeSignCertLoadFailed     = "PDF_SIGN_CERT_LOAD_FAILED"
	ErrorCodeSignKeyLoadFailed      = "PDF_SIGN_KEY_LOAD_FAILED"
	ErrorCodeSignCertificateMissing = "PDF_SIGN_CERTIFICATE_MISSING"
	ErrorCodeSignPrivateKeyMissing  = "PDF_SIGN_PRIVATE_KEY_MISSING"
	ErrorCodeSignInvalidOptions     = "PDF_SIGN_INVALID_OPTIONS"
	ErrorCodeSignInvalidPage        = "PDF_SIGN_INVALID_PAGE"
	ErrorCodeSignInvalidRect        = "PDF_SIGN_INVALID_RECT"
	ErrorCodeSignSignatureTooLarge  = "PDF_SIGN_SIGNATURE_TOO_LARGE"
	ErrorCodeSignUnsupportedDigest  = "PDF_SIGN_UNSUPPORTED_DIGEST"
	ErrorCodeSignVerifyFailed       = "PDF_SIGN_VERIFY_FAILED"
	ErrorCodeSignMissingResult      = "PDF_SIGN_EXECUTION_MISSING_RESULT"

	SignDefaultPage   = 1
	SignDefaultX      = 36.0
	SignDefaultY      = 36.0
	SignDefaultWidth  = 200.0
	SignDefaultHeight = 60.0

	signMaxTextLength = 1024
	signMaxFontSize   = 200.0
)

// SignOptions is one validated signing request. Password is a secret and is
// only ever passed to PKCS#12 decoding; callers must never echo it.
type SignOptions struct {
	CertificatePath string
	PrivateKeyPath  string
	Password        string
	Reason          string
	Location        string
	Name            string
	ContactInfo     string
	Visible         bool
	Page            int
	X               float64
	Y               float64
	Width           float64
	Height          float64
	FontSize        float64
	SigningTime     time.Time
}

// SignOutcome reports the signature that was written and the verification
// summary computed from the produced bytes before publishing.
type SignOutcome struct {
	FieldName             string
	SignerSubject         string
	SignerIssuer          string
	SerialNumber          string
	SigningTime           time.Time
	DigestAlgorithm       string
	Page                  int
	Visible               bool
	CertificateCount      int
	SizeBytes             int64
	Verified              bool
	SignatureValid        bool
	DigestValid           bool
	SignedAttributesValid bool
	ChainTrusted          bool
	CoversWholeDocument   bool
	WarningCount          int
}

// ValidateSignOptions checks every option rule without reading any key or
// certificate file. Password presence is not required: an empty password is
// valid for a PKCS#12 container created without one.
func ValidateSignOptions(opts SignOptions) *PageOpError {
	if strings.TrimSpace(opts.CertificatePath) == "" {
		return &PageOpError{
			Code:    ErrorCodeSignCertificateMissing,
			Message: "options.certificatePath is required; provide a PKCS#12 (.p12/.pfx) file or a PEM certificate",
		}
	}
	certPath := strings.TrimSpace(opts.CertificatePath)
	if strings.TrimSpace(opts.PrivateKeyPath) == "" && isPEMCertificatePath(certPath) {
		return &PageOpError{
			Code:    ErrorCodeSignPrivateKeyMissing,
			Message: "options.privateKeyPath is required when certificatePath is a PEM certificate",
		}
	}

	for name, value := range map[string]string{
		"reason":      opts.Reason,
		"location":    opts.Location,
		"name":        opts.Name,
		"contactInfo": opts.ContactInfo,
	} {
		if len(value) > signMaxTextLength {
			return &PageOpError{
				Code:    ErrorCodeSignInvalidOptions,
				Message: fmt.Sprintf("options.%s must be at most %d characters", name, signMaxTextLength),
			}
		}
		if strings.ContainsRune(value, 0) {
			return &PageOpError{
				Code:    ErrorCodeSignInvalidOptions,
				Message: fmt.Sprintf("options.%s must not contain NUL bytes", name),
			}
		}
	}

	if !opts.Visible {
		return nil
	}
	if opts.Page < 1 {
		return &PageOpError{
			Code:    ErrorCodeSignInvalidPage,
			Message: fmt.Sprintf("options.page must be a 1-based page number, got %d", opts.Page),
		}
	}
	if !isFinite(opts.X) || !isFinite(opts.Y) || !isFinite(opts.Width) || !isFinite(opts.Height) ||
		opts.Width <= 0 || opts.Height <= 0 {
		return &PageOpError{
			Code:    ErrorCodeSignInvalidRect,
			Message: "the visible signature rectangle needs a finite position and positive width and height",
		}
	}
	if opts.Width > 10000 || opts.Height > 10000 {
		return &PageOpError{
			Code:    ErrorCodeSignInvalidRect,
			Message: "the visible signature rectangle is too large; keep width and height at or below 10000 points",
		}
	}
	if opts.FontSize != 0 && (!isFinite(opts.FontSize) || opts.FontSize <= 0 || opts.FontSize > signMaxFontSize) {
		return &PageOpError{
			Code:    ErrorCodeSignInvalidOptions,
			Message: fmt.Sprintf("options.fontSize must be greater than 0 and at most %.0f", signMaxFontSize),
		}
	}

	return nil
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func isPEMCertificatePath(path string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(path))) {
	case ".pem", ".crt", ".cer", ".cert":
		return true
	default:
		return false
	}
}

// SignPDF signs inputPath into a new outputPath after verifying the produced
// bytes with pdfsign.Verify. The input is never modified and an existing output
// is never overwritten.
func SignPDF(ctx context.Context, inputPath, outputPath string, opts SignOptions) (SignOutcome, *PageOpError) {
	outcome := SignOutcome{}
	if err := ctx.Err(); err != nil {
		return outcome, pageOpCanceled("signing canceled", err)
	}
	if optionErr := ValidateSignOptions(opts); optionErr != nil {
		return outcome, optionErr
	}
	if outputErr := validatePageOpFileOutput(inputPath, outputPath); outputErr != nil {
		return outcome, outputErr
	}

	inputBytes, readErr := os.ReadFile(strings.TrimSpace(inputPath))
	if readErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the input PDF could not be read: %s", filepath.Base(inputPath)),
			Cause:   readErr,
		}
	}

	signer, leaf, chain, materialErr := loadSigningMaterial(opts)
	if materialErr != nil {
		return outcome, materialErr
	}

	signingTime := opts.SigningTime
	if signingTime.IsZero() {
		signingTime = time.Now().UTC()
	} else {
		signingTime = signingTime.UTC()
	}

	signOpts := pdfsign.SignOptions{
		Signer:       signer,
		Certificate:  leaf,
		Certificates: chain,
		SigningTime:  signingTime,
		Name:         opts.Name,
		Reason:       opts.Reason,
		Location:     opts.Location,
		ContactInfo:  opts.ContactInfo,
	}
	if opts.Visible {
		appearance := &pdfsign.Appearance{
			Page: opts.Page,
			Rect: pdfsign.Rect{
				X1: opts.X,
				Y1: opts.Y,
				X2: opts.X + opts.Width,
				Y2: opts.Y + opts.Height,
			},
		}
		if opts.FontSize > 0 {
			appearance.FontSize = opts.FontSize
		}
		signOpts.Appearance = appearance
	}

	signed, signReport, signErr := pdfsign.Sign(inputBytes, signOpts)
	if signErr != nil {
		return outcome, mapSignError(signErr)
	}
	if len(signed) == 0 || signReport == nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeSignFailed,
			Message: "the signing engine returned no output",
		}
	}

	reports, verifyErr := pdfsign.Verify(signed, pdfsign.VerifyOptions{})
	if verifyErr != nil {
		return outcome, &PageOpError{
			Code:    ErrorCodeSignVerifyFailed,
			Message: "the signed output could not be verified before publishing",
			Cause:   verifyErr,
		}
	}
	if len(reports) != 1 {
		return outcome, &PageOpError{
			Code:    ErrorCodeSignVerifyFailed,
			Message: fmt.Sprintf("the signed output contains %d signatures; expected 1", len(reports)),
		}
	}
	verified := reports[0]
	if verified.Error != "" || !verified.SignatureValid || !verified.DigestValid {
		return outcome, &PageOpError{
			Code:    ErrorCodeSignVerifyFailed,
			Message: "the signed output failed signature verification before publishing",
			Details: map[string]any{
				"signatureValid": verified.SignatureValid,
				"digestValid":    verified.DigestValid,
			},
		}
	}

	sizeBytes, writeErr := publishSignedPDF(inputPath, outputPath, signed)
	if writeErr != nil {
		return outcome, writeErr
	}

	outcome = SignOutcome{
		FieldName:             signReport.FieldName,
		SignerSubject:         signReport.SignerSubject,
		SignerIssuer:          signReport.SignerIssuer,
		SerialNumber:          signReport.SerialNumber,
		SigningTime:           signReport.SigningTime,
		DigestAlgorithm:       signReport.DigestAlgorithm,
		Page:                  signReport.Page,
		Visible:               signReport.Visible,
		CertificateCount:      signReport.CertificateCount,
		SizeBytes:             sizeBytes,
		Verified:              true,
		SignatureValid:        verified.SignatureValid,
		DigestValid:           verified.DigestValid,
		SignedAttributesValid: verified.SignedAttributesValid,
		ChainTrusted:          verified.ChainTrusted,
		CoversWholeDocument:   verified.CoversWholeDocument,
		WarningCount:          len(verified.Warnings),
	}

	return outcome, nil
}

func publishSignedPDF(inputPath, outputPath string, signed []byte) (int64, *PageOpError) {
	dir := filepath.Dir(outputPath)
	staged, err := os.CreateTemp(dir, ".fileforge-sign-*.pdf")
	if err != nil {
		return 0, &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output directory is not writable: %s", dir),
			Cause:   err,
		}
	}
	stagedPath := staged.Name()
	cleanup := func() {
		_ = staged.Close()
		_ = os.Remove(stagedPath)
	}

	if _, err := staged.Write(signed); err != nil {
		cleanup()
		return 0, &PageOpError{
			Code:    ErrorCodeSignFailed,
			Message: "failed to write the signed PDF",
			Cause:   err,
		}
	}
	if err := staged.Sync(); err != nil {
		cleanup()
		return 0, &PageOpError{
			Code:    ErrorCodeSignFailed,
			Message: "failed to flush the signed PDF",
			Cause:   err,
		}
	}
	if err := staged.Chmod(outputFilePermissions(inputPath)); err != nil {
		cleanup()
		return 0, &PageOpError{
			Code:    ErrorCodeSignFailed,
			Message: "failed to set the signed PDF permissions",
			Cause:   err,
		}
	}
	if err := staged.Close(); err != nil {
		_ = os.Remove(stagedPath)
		return 0, &PageOpError{
			Code:    ErrorCodeSignFailed,
			Message: "failed to close the signed PDF",
			Cause:   err,
		}
	}

	if _, statErr := os.Stat(outputPath); statErr == nil {
		_ = os.Remove(stagedPath)
		return 0, &PageOpError{
			Code:    ErrorCodeOutputAlreadyExists,
			Message: fmt.Sprintf("output already exists: %s", outputPath),
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		_ = os.Remove(stagedPath)
		return 0, &PageOpError{
			Code:    ErrorCodeOutputDirNotWritable,
			Message: fmt.Sprintf("output path is not accessible: %s", outputPath),
			Cause:   statErr,
		}
	}
	if err := os.Rename(stagedPath, outputPath); err != nil {
		_ = os.Remove(stagedPath)
		return 0, &PageOpError{
			Code:    ErrorCodeSignFailed,
			Message: "failed to publish the signed PDF",
			Cause:   err,
		}
	}
	info, statErr := os.Stat(outputPath)
	if statErr != nil {
		return 0, &PageOpError{
			Code:    ErrorCodeSignFailed,
			Message: "failed to inspect the signed PDF",
			Cause:   statErr,
		}
	}

	return info.Size(), nil
}

func loadSigningMaterial(opts SignOptions) (crypto.Signer, *x509.Certificate, []*x509.Certificate, *PageOpError) {
	if strings.TrimSpace(opts.PrivateKeyPath) != "" {
		return loadPEMSigningMaterial(strings.TrimSpace(opts.CertificatePath), strings.TrimSpace(opts.PrivateKeyPath))
	}

	pfxPath := strings.TrimSpace(opts.CertificatePath)
	pfxData, readErr := os.ReadFile(pfxPath)
	if readErr != nil {
		return nil, nil, nil, &PageOpError{
			Code:    ErrorCodeSignCertificateMissing,
			Message: fmt.Sprintf("the certificate file could not be read: %s", filepath.Base(pfxPath)),
			Cause:   readErr,
		}
	}

	key, leaf, chain, decodeErr := pkcs12.DecodeChain(pfxData, opts.Password)
	if decodeErr != nil {
		if errors.Is(decodeErr, pkcs12.ErrIncorrectPassword) || errors.Is(decodeErr, pkcs12.ErrDecryption) {
			return nil, nil, nil, &PageOpError{
				Code:    ErrorCodeSignInvalidPassword,
				Message: "the PKCS#12 password is incorrect",
				Cause:   decodeErr,
			}
		}
		return nil, nil, nil, &PageOpError{
			Code:    ErrorCodeSignCertLoadFailed,
			Message: fmt.Sprintf("the PKCS#12 certificate could not be loaded: %s", filepath.Base(pfxPath)),
			Cause:   decodeErr,
		}
	}
	if leaf == nil {
		return nil, nil, nil, &PageOpError{
			Code:    ErrorCodeSignInvalidCertificate,
			Message: "the PKCS#12 file contains no certificate",
		}
	}

	signer, signerErr := signerFromKey(key)
	if signerErr != nil {
		return nil, nil, nil, signerErr
	}
	if err := checkKeyMatchesCertificate(signer, leaf); err != nil {
		return nil, nil, nil, err
	}

	return signer, leaf, chain, nil
}

func loadPEMSigningMaterial(certPath, keyPath string) (crypto.Signer, *x509.Certificate, []*x509.Certificate, *PageOpError) {
	certData, certReadErr := os.ReadFile(certPath)
	if certReadErr != nil {
		return nil, nil, nil, &PageOpError{
			Code:    ErrorCodeSignCertificateMissing,
			Message: fmt.Sprintf("the certificate file could not be read: %s", filepath.Base(certPath)),
			Cause:   certReadErr,
		}
	}
	certs, certParseErr := parsePEMCertificateChain(certData)
	if certParseErr != nil || len(certs) == 0 {
		return nil, nil, nil, &PageOpError{
			Code:    ErrorCodeSignCertLoadFailed,
			Message: fmt.Sprintf("the PEM certificate could not be loaded: %s", filepath.Base(certPath)),
			Cause:   certParseErr,
		}
	}

	keyData, keyReadErr := os.ReadFile(keyPath)
	if keyReadErr != nil {
		return nil, nil, nil, &PageOpError{
			Code:    ErrorCodeSignPrivateKeyMissing,
			Message: fmt.Sprintf("the private key file could not be read: %s", filepath.Base(keyPath)),
			Cause:   keyReadErr,
		}
	}
	signer, keyParseErr := parsePEMPrivateKey(keyData)
	if keyParseErr != nil {
		return nil, nil, nil, &PageOpError{
			Code:    ErrorCodeSignKeyLoadFailed,
			Message: fmt.Sprintf("the PEM private key could not be loaded: %s", filepath.Base(keyPath)),
			Cause:   keyParseErr,
		}
	}
	if err := checkKeyMatchesCertificate(signer, certs[0]); err != nil {
		return nil, nil, nil, err
	}

	return signer, certs[0], certs[1:], nil
}

func parsePEMCertificateChain(data []byte) ([]*x509.Certificate, error) {
	certs := make([]*x509.Certificate, 0, 2)
	rest := data
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, err
		}
		certs = append(certs, cert)
	}
	if len(certs) == 0 {
		return nil, errors.New("no PEM CERTIFICATE block found")
	}

	return certs, nil
}

func parsePEMPrivateKey(data []byte) (crypto.Signer, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("no PEM private key block found")
	}
	if strings.Contains(block.Type, "ENCRYPTED") || block.Headers["Proc-Type"] != "" {
		return nil, errors.New("encrypted PEM private keys are not supported; use a PKCS#12 file or an unencrypted PKCS#8/PKCS#1/EC key")
	}

	var key any
	if parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		key = parsed
	} else if parsed, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		key = parsed
	} else if parsed, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
		key = parsed
	} else {
		return nil, fmt.Errorf("unsupported or malformed private key (PKCS#8/PKCS#1/EC): %w", err)
	}

	signer, signerErr := signerFromKey(key)
	if signerErr != nil {
		return nil, signerErr
	}

	return signer, nil
}

func signerFromKey(key any) (crypto.Signer, *PageOpError) {
	switch typed := key.(type) {
	case *rsa.PrivateKey:
		if typed == nil {
			break
		}
		return typed, nil
	case *ecdsa.PrivateKey:
		if typed == nil {
			break
		}
		return typed, nil
	default:
		return nil, &PageOpError{
			Code:    ErrorCodeSignInvalidCertificate,
			Message: fmt.Sprintf("unsupported private key type %T; use an RSA or ECDSA key", key),
		}
	}

	return nil, &PageOpError{
		Code:    ErrorCodeSignInvalidCertificate,
		Message: "the private key is empty",
	}
}

func checkKeyMatchesCertificate(signer crypto.Signer, cert *x509.Certificate) *PageOpError {
	if cert == nil {
		return &PageOpError{
			Code:    ErrorCodeSignInvalidCertificate,
			Message: "the certificate is missing",
		}
	}
	if signer == nil || signer.Public() == nil {
		return &PageOpError{
			Code:    ErrorCodeSignInvalidCertificate,
			Message: "the private key has no public key",
		}
	}
	signerPub, signerErr := x509.MarshalPKIXPublicKey(signer.Public())
	certPub, certErr := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if signerErr != nil || certErr != nil || string(signerPub) != string(certPub) {
		return &PageOpError{
			Code:    ErrorCodeSignInvalidCertificate,
			Message: "the private key does not match the certificate public key",
		}
	}

	return nil
}

func mapSignError(err error) *PageOpError {
	switch {
	case errors.Is(err, pdfsign.ErrEncrypted):
		return &PageOpError{
			Code:    ErrorCodeSignEncrypted,
			Message: "the PDF is encrypted and cannot be signed; decrypt it with PDF Protect first",
			Cause:   err,
		}
	case errors.Is(err, pdfsign.ErrAlreadySigned):
		return &PageOpError{
			Code:    ErrorCodeSignAlreadySigned,
			Message: "the PDF already contains a signature; PAdES B-B signing does not support countersigning",
			Cause:   err,
		}
	case errors.Is(err, pdfsign.ErrInvalidSigner):
		return &PageOpError{
			Code:    ErrorCodeSignInvalidCertificate,
			Message: "the signer certificate or private key is invalid for signing",
			Cause:   err,
		}
	case errors.Is(err, pdfsign.ErrInvalidPage):
		return &PageOpError{
			Code:    ErrorCodeSignInvalidPage,
			Message: "the visible signature page does not exist in this PDF",
			Cause:   err,
		}
	case errors.Is(err, pdfsign.ErrInvalidRect):
		return &PageOpError{
			Code:    ErrorCodeSignInvalidRect,
			Message: "the visible signature rectangle is invalid",
			Cause:   err,
		}
	case errors.Is(err, pdfsign.ErrUnsupportedDigest):
		return &PageOpError{
			Code:    ErrorCodeSignUnsupportedDigest,
			Message: "the digest algorithm is not supported",
			Cause:   err,
		}
	case errors.Is(err, pdfsign.ErrSignatureTooLarge):
		return &PageOpError{
			Code:    ErrorCodeSignSignatureTooLarge,
			Message: "the signature is too large for the PDF placeholder",
			Cause:   err,
		}
	case errors.Is(err, pdfsign.ErrInvalidOptions):
		return &PageOpError{
			Code:    ErrorCodeSignInvalidOptions,
			Message: "the signing options are invalid",
			Cause:   err,
		}
	case errors.Is(err, pdfsign.ErrInvalidPDF):
		return &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: "the input is not a valid PDF",
			Cause:   err,
		}
	default:
		return &PageOpError{
			Code:    ErrorCodeSignFailed,
			Message: "the PDF could not be signed",
			Cause:   err,
		}
	}
}
