package mqtt

import (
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
)

func TestUsesTLS(t *testing.T) {
	if UsesTLS("tcp://broker.emqx.io:1883", "") {
		t.Fatal("expected tcp:// without CA cert not to enable TLS")
	}
	if !UsesTLS("ssl://g2ffd41b.ala.asia-southeast1.emqxsl.com:8883", "") {
		t.Fatal("expected ssl:// to enable TLS")
	}
	if !UsesTLS("tcp://localhost:1883", "/certs/emqxsl-ca.crt") {
		t.Fatal("expected CA path to enable TLS")
	}
}

func TestBuildTLSConfig(t *testing.T) {
	dir := t.TempDir()
	validCA := filepath.Join(dir, "emqxsl-ca.crt")
	badCA := filepath.Join(dir, "invalid.crt")

	if err := os.WriteFile(validCA, generateTestCAPEM(t), 0o600); err != nil {
		t.Fatalf("write valid CA: %v", err)
	}
	if err := os.WriteFile(badCA, []byte("not-a-pem"), 0o600); err != nil {
		t.Fatalf("write bad CA: %v", err)
	}

	cfg, err := BuildTLSConfig(validCA, false)
	if err != nil {
		t.Fatalf("BuildTLSConfig valid failed: %v", err)
	}
	if cfg.RootCAs == nil || cfg.InsecureSkipVerify {
		t.Fatalf("unexpected TLS config: %+v", cfg)
	}

	if _, err := BuildTLSConfig(filepath.Join(dir, "missing.crt"), false); err == nil {
		t.Fatal("expected error for missing CA file")
	}
	if _, err := BuildTLSConfig(badCA, false); err == nil {
		t.Fatal("expected error for invalid PEM CA file")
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
