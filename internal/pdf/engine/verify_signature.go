package engine

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"fileforge-desktop/internal/platform/fsx"

	"github.com/IvanDec0/go-pdfgen/pdfsign"
)

// PDF signature inspection. The tool is read-only: it never rewrites the input
// PDF, and it writes a JSON report next to it. Document-level problems
// (encrypted or malformed PDFs, an unreadable trust bundle) are typed errors;
// individual malformed signatures are reported inside the report.

const (
	ErrorCodeVerifyInvalidOptions        = "PDF_VERIFY_INVALID_OPTIONS"
	ErrorCodeVerifyTrustBundleInvalid    = "PDF_VERIFY_TRUST_BUNDLE_INVALID"
	ErrorCodeVerifyTrustBundleLoadFailed = "PDF_VERIFY_TRUST_BUNDLE_LOAD_FAILED"
	ErrorCodeVerifyFailed                = "PDF_VERIFY_FAILED"
	ErrorCodeVerifyReportWriteFailed     = "PDF_VERIFY_REPORT_WRITE_FAILED"
	ErrorCodeVerifyReportVerifyFailed    = "PDF_VERIFY_REPORT_VERIFY_FAILED"
	ErrorCodeVerifyExecutionMissing      = "PDF_VERIFY_EXECUTION_MISSING_RESULT"

	// VerifyNoSignaturesMessage is the clear message shown when a PDF has no
	// signature fields. It is still a successful inspection with zero count.
	VerifyNoSignaturesMessage = "No signatures found in this PDF."
)

// VerifySignatureOptions configures signature verification. TrustBundlePath is
// an optional PEM bundle; self-signed certificates become roots and the rest
// are treated as intermediates.
type VerifySignatureOptions struct {
	TrustBundlePath string
}

// VerifyWarning is one structured non-fatal verification finding.
type VerifyWarning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// VerifySignature mirrors pdfsign.SignatureReport as JSON for the sidecar and
// the UI panel.
type VerifySignature struct {
	FieldName   string `json:"fieldName"`
	Page        int    `json:"page"`
	Filter      string `json:"filter"`
	SubFilter   string `json:"subFilter"`
	Name        string `json:"name,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Location    string `json:"location,omitempty"`
	ContactInfo string `json:"contactInfo,omitempty"`

	SigningTime     string `json:"signingTime,omitempty"`
	HasSigningTime  bool   `json:"hasSigningTime"`
	DigestAlgorithm string `json:"digestAlgorithm"`

	ByteRange           []int `json:"byteRange,omitempty"`
	ByteRangeValid      bool  `json:"byteRangeValid"`
	ContentsRangeValid  bool  `json:"contentsRangeValid"`
	CoversWholeDocument bool  `json:"coversWholeDocument"`
	TrailingChanges     int   `json:"trailingChanges"`
	ContentsLength      int   `json:"contentsLength"`
	CMSSize             int   `json:"cmsSize"`

	SignerSubject          string `json:"signerSubject"`
	SignerIssuer           string `json:"signerIssuer"`
	SerialNumber           string `json:"serialNumber"`
	CertNotBefore          string `json:"certNotBefore,omitempty"`
	CertNotAfter           string `json:"certNotAfter,omitempty"`
	CertValidAtSigningTime bool   `json:"certValidAtSigningTime"`
	ChainTrusted           bool   `json:"chainTrusted"`

	SignatureValid        bool `json:"signatureValid"`
	DigestValid           bool `json:"digestValid"`
	SignedAttributesValid bool `json:"signedAttributesValid"`

	Timestamped       bool `json:"timestamped"`
	RevocationChecked bool `json:"revocationChecked"`

	Warnings []VerifyWarning `json:"warnings"`
	Error    string          `json:"error,omitempty"`
}

// VerifySignatureSummary counts signatures and findings.
type VerifySignatureSummary struct {
	Total        int `json:"total"`
	Valid        int `json:"valid"`
	Invalid      int `json:"invalid"`
	Trusted      int `json:"trusted"`
	WithWarnings int `json:"withWarnings"`
	WithErrors   int `json:"withErrors"`
}

// VerifySignatureReport is the JSON document written next to the input PDF.
type VerifySignatureReport struct {
	FileName           string                 `json:"fileName"`
	TrustBundleUsed    bool                   `json:"trustBundleUsed"`
	SignatureCount     int                    `json:"signatureCount"`
	AllSignaturesValid bool                   `json:"allSignaturesValid"`
	Message            string                 `json:"message,omitempty"`
	Summary            VerifySignatureSummary `json:"summary"`
	Signatures         []VerifySignature      `json:"signatures"`
}

// ValidateVerifySignatureOptions validates the option shape without reading
// files. An empty trust bundle path means verification runs without trust
// anchors (chain trust is reported as untrusted, which is the honest result).
func ValidateVerifySignatureOptions(opts VerifySignatureOptions) *PageOpError {
	trimmed := strings.TrimSpace(opts.TrustBundlePath)
	if strings.ContainsRune(trimmed, 0) {
		return &PageOpError{
			Code:    ErrorCodeVerifyInvalidOptions,
			Message: "options.trustBundlePath must not contain NUL bytes",
		}
	}

	return nil
}

// LoadTrustBundle parses a PEM bundle and splits it into roots and
// intermediates. Self-signed certificates become roots so a self-signed leaf
// can also be explicitly trusted; every other certificate is an intermediate.
// A missing or unreadable file is a typed load error, and a bundle without a
// usable CERTIFICATE block is a typed invalid error.
func LoadTrustBundle(path string) (*x509.CertPool, *x509.CertPool, *PageOpError) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, nil, nil
	}
	data, readErr := os.ReadFile(trimmed)
	if readErr != nil {
		return nil, nil, &PageOpError{
			Code:    ErrorCodeVerifyTrustBundleLoadFailed,
			Message: fmt.Sprintf("the trust bundle could not be read: %s", filepath.Base(trimmed)),
			Cause:   readErr,
		}
	}

	roots, intermediates, parseErr := parseTrustBundle(data)
	if parseErr != nil {
		return nil, nil, &PageOpError{
			Code:    ErrorCodeVerifyTrustBundleInvalid,
			Message: fmt.Sprintf("the trust bundle is not a usable PEM certificate bundle: %s", filepath.Base(trimmed)),
			Cause:   parseErr,
		}
	}

	return roots, intermediates, nil
}

func parseTrustBundle(data []byte) (*x509.CertPool, *x509.CertPool, error) {
	roots := x509.NewCertPool()
	intermediates := x509.NewCertPool()
	count := 0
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
		cert, parseErr := x509.ParseCertificate(block.Bytes)
		if parseErr != nil {
			return nil, nil, parseErr
		}
		if bytes.Equal(cert.RawSubject, cert.RawIssuer) {
			roots.AddCert(cert)
		} else {
			intermediates.AddCert(cert)
		}
		count++
	}
	if count == 0 {
		return nil, nil, errors.New("no CERTIFICATE blocks found")
	}
	if len(roots.Subjects()) == 0 {
		roots = nil
	}
	if len(intermediates.Subjects()) == 0 {
		intermediates = nil
	}

	return roots, intermediates, nil
}

// AnalyzeSignatures inspects every signature in inputPath with pdfsign.Verify
// and builds the report. No signatures is a successful inspection with zero
// count and a clear message. Encrypted or malformed PDFs and trust bundle
// problems are typed errors.
func AnalyzeSignatures(ctx context.Context, inputPath string, opts VerifySignatureOptions) (VerifySignatureReport, *PageOpError) {
	report := VerifySignatureReport{
		FileName:   filepath.Base(strings.TrimSpace(inputPath)),
		Signatures: []VerifySignature{},
	}
	if err := ctx.Err(); err != nil {
		return report, pageOpCanceled("signature verification canceled", err)
	}
	if optionErr := ValidateVerifySignatureOptions(opts); optionErr != nil {
		return report, optionErr
	}

	inputBytes, readErr := os.ReadFile(strings.TrimSpace(inputPath))
	if readErr != nil {
		return report, &PageOpError{
			Code:    ErrorCodeInvalidInputPDF,
			Message: fmt.Sprintf("the input PDF could not be read: %s", filepath.Base(inputPath)),
			Cause:   readErr,
		}
	}

	trustPath := strings.TrimSpace(opts.TrustBundlePath)
	var (
		roots         *x509.CertPool
		intermediates *x509.CertPool
	)
	if trustPath != "" {
		loadedRoots, loadedIntermediates, bundleErr := LoadTrustBundle(trustPath)
		if bundleErr != nil {
			return report, bundleErr
		}
		roots = loadedRoots
		intermediates = loadedIntermediates
		report.TrustBundleUsed = true
	}

	reports, verifyErr := pdfsign.Verify(inputBytes, pdfsign.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		CurrentTime:   time.Now().UTC(),
	})
	if verifyErr != nil {
		if errors.Is(verifyErr, pdfsign.ErrEncrypted) {
			return report, &PageOpError{
				Code:    ErrorCodeProtectedInputPDF,
				Message: "the PDF is encrypted and its signatures cannot be verified; decrypt it with PDF Protect first",
				Cause:   verifyErr,
			}
		}
		if errors.Is(verifyErr, pdfsign.ErrInvalidPDF) {
			return report, &PageOpError{
				Code:    ErrorCodeInvalidInputPDF,
				Message: fmt.Sprintf("the input is not a valid PDF: %s", filepath.Base(inputPath)),
				Cause:   verifyErr,
			}
		}
		return report, &PageOpError{
			Code:    ErrorCodeVerifyFailed,
			Message: "the PDF signatures could not be verified",
			Cause:   verifyErr,
		}
	}

	report.SignatureCount = len(reports)
	report.Signatures = make([]VerifySignature, 0, len(reports))
	for _, signature := range reports {
		report.Signatures = append(report.Signatures, signatureToJSON(signature))
	}

	summary := VerifySignatureSummary{Total: len(reports)}
	allValid := len(reports) > 0
	for _, signature := range report.Signatures {
		valid := signature.Error == "" && signature.SignatureValid && signature.DigestValid && signature.SignedAttributesValid
		if valid {
			summary.Valid++
		} else {
			summary.Invalid++
			allValid = false
		}
		if signature.ChainTrusted {
			summary.Trusted++
		}
		if len(signature.Warnings) > 0 {
			summary.WithWarnings++
		}
		if signature.Error != "" {
			summary.WithErrors++
		}
	}
	report.Summary = summary
	report.AllSignaturesValid = allValid
	if len(reports) == 0 {
		report.Message = VerifyNoSignaturesMessage
	}

	return report, nil
}

func signatureToJSON(signature pdfsign.SignatureReport) VerifySignature {
	item := VerifySignature{
		FieldName:              signature.FieldName,
		Page:                   signature.Page,
		Filter:                 signature.Filter,
		SubFilter:              signature.SubFilter,
		Name:                   signature.Name,
		Reason:                 signature.Reason,
		Location:               signature.Location,
		ContactInfo:            signature.ContactInfo,
		HasSigningTime:         signature.HasSigningTime,
		DigestAlgorithm:        signature.DigestAlgorithm,
		ByteRange:              append([]int(nil), signature.ByteRange...),
		ByteRangeValid:         signature.ByteRangeValid,
		ContentsRangeValid:     signature.ContentsRangeValid,
		CoversWholeDocument:    signature.CoversWholeDocument,
		TrailingChanges:        signature.TrailingChanges,
		ContentsLength:         signature.ContentsLength,
		CMSSize:                signature.CMSSize,
		SignerSubject:          signature.SignerSubject,
		SignerIssuer:           signature.SignerIssuer,
		SerialNumber:           signature.SerialNumber,
		CertValidAtSigningTime: signature.CertValidAtSigningTime,
		ChainTrusted:           signature.ChainTrusted,
		SignatureValid:         signature.SignatureValid,
		DigestValid:            signature.DigestValid,
		SignedAttributesValid:  signature.SignedAttributesValid,
		Timestamped:            signature.Timestamped,
		RevocationChecked:      signature.RevocationChecked,
		Warnings:               make([]VerifyWarning, 0, len(signature.Warnings)),
		Error:                  signature.Error,
	}
	if signature.HasSigningTime && !signature.SigningTime.IsZero() {
		item.SigningTime = signature.SigningTime.UTC().Format(time.RFC3339)
	}
	if !signature.CertNotBefore.IsZero() {
		item.CertNotBefore = signature.CertNotBefore.UTC().Format(time.RFC3339)
	}
	if !signature.CertNotAfter.IsZero() {
		item.CertNotAfter = signature.CertNotAfter.UTC().Format(time.RFC3339)
	}
	for _, warning := range signature.Warnings {
		item.Warnings = append(item.Warnings, VerifyWarning{
			Code:    string(warning.Code),
			Message: warning.Message,
		})
	}

	return item
}

// WriteVerifySignatureReport publishes the JSON report atomically.
func WriteVerifySignatureReport(outputPath string, report VerifySignatureReport) *PageOpError {
	payload, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeVerifyReportWriteFailed,
			Message: "the signature report could not be encoded",
			Cause:   err,
		}
	}
	payload = append(payload, '\n')

	if writeErr := fsx.WriteAtomic(outputPath, payload, 0o644); writeErr != nil {
		return &PageOpError{
			Code:    ErrorCodeVerifyReportWriteFailed,
			Message: fmt.Sprintf("the signature report could not be written: %s", filepath.Base(outputPath)),
			Cause:   writeErr,
		}
	}

	return nil
}

// VerifyVerifySignatureReport reads the written report back and proves it
// describes the inspected file and has a consistent signature count.
func VerifyVerifySignatureReport(outputPath, fileName string) *PageOpError {
	payload, err := os.ReadFile(outputPath)
	if err != nil {
		return &PageOpError{
			Code:    ErrorCodeVerifyReportVerifyFailed,
			Message: fmt.Sprintf("the signature report could not be read back: %s", filepath.Base(outputPath)),
			Cause:   err,
		}
	}
	if !utf8.Valid(payload) {
		return &PageOpError{
			Code:    ErrorCodeVerifyReportVerifyFailed,
			Message: "the written signature report is not valid UTF-8",
		}
	}
	var decoded VerifySignatureReport
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return &PageOpError{
			Code:    ErrorCodeVerifyReportVerifyFailed,
			Message: "the written signature report is not valid JSON",
			Cause:   err,
		}
	}
	if fileName != "" && decoded.FileName != fileName {
		return &PageOpError{
			Code:    ErrorCodeVerifyReportVerifyFailed,
			Message: "the written signature report describes a different file",
		}
	}
	if decoded.SignatureCount != len(decoded.Signatures) {
		return &PageOpError{
			Code:    ErrorCodeVerifyReportVerifyFailed,
			Message: "the written signature report has an inconsistent signature count",
		}
	}

	return nil
}
