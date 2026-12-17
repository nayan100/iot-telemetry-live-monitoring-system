package mqtt

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strings"
)

// UsesTLS reports whether the broker URL or CA path requires TLS.
func UsesTLS(brokerURL, caPath string) bool {
	lower := strings.ToLower(strings.TrimSpace(brokerURL))
	return strings.HasPrefix(lower, "ssl://") ||
		strings.HasPrefix(lower, "tls://") ||
		strings.HasPrefix(lower, "wss://") ||
		strings.TrimSpace(caPath) != ""
}

// BuildTLSConfig builds a TLS configuration backed by system CAs plus an optional custom CA PEM file.
func BuildTLSConfig(caPath string, insecureSkipVerify bool) (*tls.Config, error) {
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

	return &tls.Config{
		RootCAs:            rootCAs,
		InsecureSkipVerify: insecureSkipVerify, //nolint:gosec // Explicitly opt-in via env
		MinVersion:         tls.VersionTLS12,
	}, nil
}
