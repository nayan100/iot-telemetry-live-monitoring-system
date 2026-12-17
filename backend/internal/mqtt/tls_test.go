package mqtt

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUsesTLS(t *testing.T) {
	if UsesTLS("tcp://broker.emqx.io:1883", "", "") {
		t.Fatal("expected tcp:// without CA cert not to enable TLS")
	}
	if !UsesTLS("ssl://g2ffd41b.ala.asia-southeast1.emqxsl.com:8883", "", "") {
		t.Fatal("expected ssl:// to enable TLS")
	}
	if !UsesTLS("tcp://localhost:1883", "/certs/emqxsl-ca.crt", "") {
		t.Fatal("expected CA path to enable TLS")
	}
	if !UsesTLS("tcp://localhost:1883", "", "-----BEGIN CERTIFICATE-----") {
		t.Fatal("expected inline CA PEM to enable TLS")
	}
}

func TestBuildTLSConfig(t *testing.T) {
	dir := t.TempDir()
	validCA := filepath.Join(dir, "emqxsl-ca.crt")
	badCA := filepath.Join(dir, "invalid.crt")
	pemBytes := generateTestCAPEM(t)

	if err := os.WriteFile(validCA, pemBytes, 0o600); err != nil {
		t.Fatalf("write valid CA: %v", err)
	}
	if err := os.WriteFile(badCA, []byte("not-a-pem"), 0o600); err != nil {
		t.Fatalf("write bad CA: %v", err)
	}

	cfg, err := BuildTLSConfig(validCA, "", false)
	if err != nil {
		t.Fatalf("BuildTLSConfig valid file failed: %v", err)
	}
	if cfg.RootCAs == nil || cfg.InsecureSkipVerify {
		t.Fatalf("unexpected TLS config: %+v", cfg)
	}

	// Inline raw PEM
	if _, err := BuildTLSConfig("", string(pemBytes), false); err != nil {
		t.Fatalf("BuildTLSConfig inline raw PEM failed: %v", err)
	}

	// Escaped newline single-line PEM
	escaped := strings.ReplaceAll(string(pemBytes), "\n", `\n`)
	if _, err := BuildTLSConfig("", escaped, false); err != nil {
		t.Fatalf("BuildTLSConfig escaped PEM failed: %v", err)
	}

	// Base64-encoded PEM
	b64 := base64.StdEncoding.EncodeToString(pemBytes)
	if _, err := BuildTLSConfig("", b64, false); err != nil {
		t.Fatalf("BuildTLSConfig base64 PEM failed: %v", err)
	}

	if _, err := BuildTLSConfig(filepath.Join(dir, "missing.crt"), "", false); err == nil {
		t.Fatal("expected error for missing CA file")
	}
	if _, err := BuildTLSConfig(badCA, "", false); err == nil {
		t.Fatal("expected error for invalid PEM CA file")
	}
	if _, err := BuildTLSConfig("", "invalid-pem", false); err == nil {
		t.Fatal("expected error for invalid inline PEM")
	}
}

func generateTestCAPEM(t *testing.T) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Test EMQX CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}
