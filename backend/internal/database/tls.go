package database

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-sql-driver/mysql"
)

const (
	RDSTLSConfigName = "rds"
)

var (
	ErrInvalidTLSConfig = errors.New("invalid database TLS configuration")
)

func ResolveDefaultRDSCAPath() string {
	candidates := []string{
		filepath.Join("certs", "rds-global-bundle.pem"),
		"/etc/ssl/certs/rds-global-bundle.pem",
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return "/etc/ssl/certs/rds-global-bundle.pem"
}

// RegisterMySQLTLSConfig loads a PEM CA bundle and registers a strict TLS 1.2+
// configuration verifying both certificate trust chain and server hostname.
func RegisterMySQLTLSConfig(name, caPath, serverName string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: TLS config name must not be empty", ErrInvalidTLSConfig)
	}
	if strings.TrimSpace(caPath) == "" {
		return fmt.Errorf("%w: DB_SSL_CA_PATH must not be empty when TLS is enabled", ErrInvalidTLSConfig)
	}

	pemBytes, err := os.ReadFile(caPath)
	if err != nil {
		return fmt.Errorf("%w: unable to read CA bundle %q: %v", ErrInvalidTLSConfig, caPath, err)
	}

	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pemBytes) {
		return fmt.Errorf("%w: CA bundle %q contains no valid PEM certificates", ErrInvalidTLSConfig, caPath)
	}

	tlsCfg := &tls.Config{
		RootCAs:    pool,
		MinVersion: tls.VersionTLS12,
		ServerName: strings.TrimSpace(serverName),
	}

	if err := mysql.RegisterTLSConfig(name, tlsCfg); err != nil {
		return fmt.Errorf("%w: register mysql TLS config %q: %v", ErrInvalidTLSConfig, name, err)
	}
	return nil
}

// ConfigureDSNWithTLS validates sslMode ("disabled" | "verify_full") and attaches
// the verified Amazon RDS TLS config to a MySQL DSN without ever allowing skip-verify.
func ConfigureDSNWithTLS(rawDSN, sslMode, caPath string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(sslMode))
	if mode == "" {
		mode = "disabled"
	}
	if mode == "skip-verify" || mode == "skip_verify" {
		return "", fmt.Errorf("%w: insecure sslMode %q is not permitted", ErrInvalidTLSConfig, mode)
	}

	parsed, err := mysql.ParseDSN(rawDSN)
	if err != nil {
		return "", fmt.Errorf("%w: parse DB_DSN: %v", ErrInvalidTLSConfig, err)
	}

	if strings.EqualFold(parsed.TLSConfig, "skip-verify") {
		return "", fmt.Errorf("%w: tls=skip-verify in DB_DSN is not permitted", ErrInvalidTLSConfig)
	}

	switch mode {
	case "disabled":
		return rawDSN, nil
	case "verify_full":
		serverName := extractHostname(parsed.Addr)
		if serverName == "" {
			return "", fmt.Errorf("%w: cannot extract hostname from DB_DSN address %q for verify_full", ErrInvalidTLSConfig, parsed.Addr)
		}
		if err := RegisterMySQLTLSConfig(RDSTLSConfigName, caPath, serverName); err != nil {
			return "", err
		}
		parsed.TLSConfig = RDSTLSConfigName
		return parsed.FormatDSN(), nil
	default:
		return "", fmt.Errorf("%w: unsupported DB_SSL_MODE %q (expected disabled or verify_full)", ErrInvalidTLSConfig, sslMode)
	}
}

func extractHostname(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		return host
	}
	return trimmed
}
