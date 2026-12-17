package config

import (
	"path/filepath"
	"testing"
)

func lookupFromMap(m map[string]string) func(string) string {
	return func(k string) string {
		return m[k]
	}
}

func TestConfigDevelopmentAndProductionValidation(t *testing.T) {
	caPath := filepath.Join("..", "..", "certs", "rds-global-bundle.pem")

	devCfg, err := LoadFromLookup(lookupFromMap(map[string]string{
		"APP_ENV":     "development",
		"DB_DSN":      "nexus:pass@tcp(127.0.0.1:3307)/nexus?parseTime=true&loc=UTC&multiStatements=true",
		"CORS_ORIGIN": "http://localhost:5174",
	}))
	if err != nil {
		t.Fatalf("development config failed: %v", err)
	}
	if devCfg.DBSSLMode != "disabled" || devCfg.TrustProxy || devCfg.TrustedProxyHops != 0 {
		t.Fatalf("unexpected dev defaults: %+v", devCfg)
	}

	prodCfg, err := LoadFromLookup(lookupFromMap(map[string]string{
		"APP_ENV":             "production",
		"DB_DSN":              "nexus:strong-pass@tcp(nexus-db.abcdef.us-east-1.rds.amazonaws.com:3306)/nexus?parseTime=true&loc=UTC",
		"DB_SSL_MODE":         "verify_full",
		"DB_SSL_CA_PATH":      caPath,
		"CORS_ORIGIN":         "https://app.nexus.example.com",
		"TRUST_PROXY":         "true",
		"TRUST_PROXY_HOPS":    "2",
		"TRUSTED_PROXY_CIDRS": "10.0.0.0/8",
	}))
	if err != nil {
		t.Fatalf("valid production config failed: %v", err)
	}
	if prodCfg.TrustedProxyHops != 2 || len(prodCfg.TrustedProxyCIDRs) != 1 {
		t.Fatalf("unexpected production proxy config: %+v", prodCfg)
	}

	// Production rejects disabled TLS
	if _, err := LoadFromLookup(lookupFromMap(map[string]string{
		"APP_ENV":     "production",
		"DB_DSN":      "nexus:pass@tcp(rds.example.com:3306)/nexus?parseTime=true",
		"DB_SSL_MODE": "disabled",
		"CORS_ORIGIN": "https://app.nexus.example.com",
	})); err == nil {
		t.Fatalf("expected error when DB_SSL_MODE=disabled in production")
	}

	// Production rejects non-HTTPS CORS_ORIGIN
	if _, err := LoadFromLookup(lookupFromMap(map[string]string{
		"APP_ENV":        "production",
		"DB_DSN":         "nexus:pass@tcp(rds.example.com:3306)/nexus?parseTime=true",
		"DB_SSL_MODE":    "verify_full",
		"DB_SSL_CA_PATH": caPath,
		"CORS_ORIGIN":    "http://app.nexus.example.com",
	})); err == nil {
		t.Fatalf("expected error when CORS_ORIGIN is plain http in production")
	}

	// Rejects TRUST_PROXY_HOPS > 0 while TRUST_PROXY=false
	if _, err := LoadFromLookup(lookupFromMap(map[string]string{
		"DB_DSN":           "nexus:pass@tcp(127.0.0.1:3307)/nexus?parseTime=true",
		"TRUST_PROXY":      "false",
		"TRUST_PROXY_HOPS": "2",
	})); err == nil {
		t.Fatalf("expected error when TRUST_PROXY_HOPS > 0 without TRUST_PROXY=true")
	}
}
