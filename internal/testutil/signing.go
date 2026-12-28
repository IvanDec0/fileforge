package testutil

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	pkcs12 "software.sslmate.com/src/go-pkcs12"
)

// SigningIdentity is a test certificate authority and leaf signer generated in
// memory. It is used by PDF signing and verification tests without touching the
// network or the host trust store.
type SigningIdentity struct {
	Kind     string
	RootCert *x509.Certificate
	LeafCert *x509.Certificate
	LeafKey  crypto.Signer
	RootKey  crypto.Signer
	RootPool *x509.CertPool
	CertPEM  []byte
	RootPEM  []byte
	KeyPEM   []byte
}

// NewSigningIdentity generates a root CA and a leaf signing certificate for
// kind "rsa" or "ecdsa". The leaf is valid around the current time and carries
// the digitalSignature and contentCommitment key usages.
func NewSigningIdentity(t testing.TB, kind string) SigningIdentity {
	t.Helper()

	var rootKey, leafKey crypto.Signer
	var err error
	switch kind {
	case "rsa":
		rootKey, err = rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatalf("generate RSA root key: %v", err)
		}
		leafKey, err = rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatalf("generate RSA leaf key: %v", err)
		}
	case "ecdsa":
		rootKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("generate ECDSA root key: %v", err)
		}
		leafKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("generate ECDSA leaf key: %v", err)
		}
	default:
		t.Fatalf("unknown signing identity kind %q", kind)
	}

	notBefore := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Second)
	notAfter := time.Now().UTC().Add(365 * 24 * time.Hour).Truncate(time.Second)

	rootTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(1001),
		Subject:               pkix.Name{CommonName: "FileForge Test Root", Organization: []string{"FileForge"}},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		SubjectKeyId:          []byte{1, 2, 3, 4, 5, 6, 7, 8},
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, rootTemplate, rootTemplate, rootKey.Public(), rootKey)
	if err != nil {
		t.Fatalf("create root certificate: %v", err)
	}
	rootCert, err := x509.ParseCertificate(rootDER)
	if err != nil {
		t.Fatalf("parse root certificate: %v", err)
	}

	leafTemplate := &x509.Certificate{
		SerialNumber:          big.NewInt(2002),
		Subject:               pkix.Name{CommonName: "FileForge Test Signer", Organization: []string{"FileForge"}},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
		SubjectKeyId:          []byte{8, 7, 6, 5, 4, 3, 2, 1},
		AuthorityKeyId:        rootCert.SubjectKeyId,
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTemplate, rootCert, leafKey.Public(), rootKey)
	if err != nil {
		t.Fatalf("create leaf certificate: %v", err)
	}
	leafCert, err := x509.ParseCertificate(leafDER)
	if err != nil {
		t.Fatalf("parse leaf certificate: %v", err)
	}

	keyPEM, err := KeyPEMFor(leafKey, "pkcs8")
	if err != nil {
		t.Fatalf("encode leaf key: %v", err)
	}
	rootPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: rootCert.Raw})
	certPEM := append(
		pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafCert.Raw}),
		rootPEM...,
	)

	rootPool := x509.NewCertPool()
	rootPool.AddCert(rootCert)

	return SigningIdentity{
		Kind:     kind,
		RootCert: rootCert,
		LeafCert: leafCert,
		LeafKey:  leafKey,
		RootKey:  rootKey,
		RootPool: rootPool,
		CertPEM:  certPEM,
		RootPEM:  rootPEM,
		KeyPEM:   keyPEM,
	}
}

// NewSelfSignedIdentity generates a single self-signed signing certificate for
// kind "rsa" or "ecdsa". No CA is involved: the leaf is its own trust anchor.
func NewSelfSignedIdentity(t testing.TB, kind string) SigningIdentity {
	t.Helper()

	var key crypto.Signer
	var err error
	switch kind {
	case "rsa":
		key, err = rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatalf("generate RSA self-signed key: %v", err)
		}
	case "ecdsa":
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("generate ECDSA self-signed key: %v", err)
		}
	default:
		t.Fatalf("unknown signing identity kind %q", kind)
	}

	notBefore := time.Now().UTC().Add(-24 * time.Hour).Truncate(time.Second)
	notAfter := time.Now().UTC().Add(365 * 24 * time.Hour).Truncate(time.Second)
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(3003),
		Subject:               pkix.Name{CommonName: "FileForge Self-Signed Signer", Organization: []string{"FileForge"}},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatalf("create self-signed certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse self-signed certificate: %v", err)
	}
	keyPEM, err := KeyPEMFor(key, "pkcs8")
	if err != nil {
		t.Fatalf("encode self-signed key: %v", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
	pool := x509.NewCertPool()
	pool.AddCert(cert)

	return SigningIdentity{
		Kind:     kind,
		RootCert: cert,
		LeafCert: cert,
		LeafKey:  key,
		RootKey:  key,
		RootPool: pool,
		CertPEM:  certPEM,
		RootPEM:  certPEM,
		KeyPEM:   keyPEM,
	}
}

// KeyPEMFor encodes a private key as PKCS#8, PKCS#1 or SEC 1 (EC) PEM.
func KeyPEMFor(key crypto.Signer, format string) ([]byte, error) {
	switch format {
	case "pkcs8":
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return nil, err
		}
		return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
	case "pkcs1":
		rsaKey, ok := key.(*rsa.PrivateKey)
		if !ok {
			return nil, os.ErrInvalid
		}
		return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsaKey)}), nil
	case "ec":
		ecKey, ok := key.(*ecdsa.PrivateKey)
		if !ok {
			return nil, os.ErrInvalid
		}
		der, err := x509.MarshalECPrivateKey(ecKey)
		if err != nil {
			return nil, err
		}
		return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), nil
	default:
		return nil, os.ErrInvalid
	}
}

// WritePEMFiles writes the certificate chain and private key into dir and
// returns both paths. keyFormat accepts pkcs8, pkcs1 (RSA only) or ec (ECDSA
// only); empty means pkcs8.
func (id SigningIdentity) WritePEMFiles(t testing.TB, dir, prefix, keyFormat string) (string, string) {
	t.Helper()
	if keyFormat == "" {
		keyFormat = "pkcs8"
	}
	keyPEM, err := KeyPEMFor(id.LeafKey, keyFormat)
	if err != nil {
		t.Fatalf("encode %s key: %v", keyFormat, err)
	}
	certPath := filepath.Join(dir, prefix+".pem")
	keyPath := filepath.Join(dir, prefix+"-key.pem")
	if err := os.WriteFile(certPath, id.CertPEM, 0o644); err != nil {
		t.Fatalf("write certificate PEM: %v", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatalf("write private key PEM: %v", err)
	}

	return certPath, keyPath
}

// WritePFX writes the leaf cert, root chain and private key as a PKCS#12
// container encrypted with password.
func (id SigningIdentity) WritePFX(t testing.TB, path, password string) {
	t.Helper()
	pfx, err := pkcs12.Modern.Encode(id.LeafKey, id.LeafCert, []*x509.Certificate{id.RootCert}, password)
	if err != nil {
		t.Fatalf("encode PKCS#12: %v", err)
	}
	if err := os.WriteFile(path, pfx, 0o600); err != nil {
		t.Fatalf("write PKCS#12: %v", err)
	}
}

// WriteRootBundle writes the root certificate as a PEM trust bundle.
func (id SigningIdentity) WriteRootBundle(t testing.TB, path string) {
	t.Helper()
	if err := os.WriteFile(path, id.RootPEM, 0o644); err != nil {
		t.Fatalf("write trust bundle: %v", err)
	}
}
