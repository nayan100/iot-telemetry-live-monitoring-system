package mqtt

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

// UsesTLS reports whether the broker URL or CA configuration requires TLS.
func UsesTLS(brokerURL, caPath, caPEM string) bool {
	lower := strings.ToLower(strings.TrimSpace(brokerURL))
	return strings.HasPrefix(lower, "ssl://") ||
		strings.HasPrefix(lower, "tls://") ||
		strings.HasPrefix(lower, "wss://") ||
		strings.TrimSpace(caPath) != "" ||
		strings.TrimSpace(caPEM) != ""
}

// BuildTLSConfig builds a TLS configuration backed by system CAs plus an optional CA PEM file or inline PEM/base64 string.
func BuildTLSConfig(caPath, caPEM string, insecureSkipVerify bool) (*tls.Config, error) {
	rootCAs, err := x509.SystemCertPool()
	if err != nil || rootCAs == nil {
		rootCAs = x509.NewCertPool()
	}

	if trimmed := strings.TrimSpace(caPath); trimmed != "" {
		pemBytes, err := os.ReadFile(trimmed)
		if err != nil {
			return nil, fmt.Errorf("read MQTT_TLS_CA_CERT %q: %w", trimmed, err)
		}
		if !rootCAs.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("no valid PEM certificates found in %q", trimmed)
		}
	}

	if trimmedPEM := strings.TrimSpace(caPEM); trimmedPEM != "" {
		pemBytes, err := decodePEMInput(trimmedPEM)
		if err != nil {
			return nil, fmt.Errorf("decode MQTT_TLS_CA_CERT_PEM: %w", err)
		}
		if !rootCAs.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("no valid PEM certificates found in MQTT_TLS_CA_CERT_PEM")
		}
	}

	return &tls.Config{
		RootCAs:            rootCAs,
		InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // Explicitly opt-in via env
		MinVersion:         tls.VersionTLS12,
	}, nil
}

func decodePEMInput(raw string) ([]byte, error) {
	normalized := strings.ReplaceAll(raw, `\n`, "\n")
	if strings.Contains(normalized, "-----BEGIN ") {
		return []byte(normalized), nil
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return nil, err
	}
	return decoded, nil
}
