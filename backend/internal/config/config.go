package config

import (
	"bufio"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/database"
	"github.com/AmriteshRanjan05/nexus_resource_booking/internal/httpapi"
)

type Config struct {
	AppEnv            string
	Port              int
	CorsOrigin        string
	DBDSN             string
	DBSSLMode         string
	DBSSLCAPath       string
	SessionTTLHours   int
	LogLevel          string
	TrustProxy        bool
	TrustedProxyHops  int
	TrustedProxyCIDRs []netip.Prefix
}

func (c Config) ProxyTrustConfig() httpapi.ProxyTrustConfig {
	return httpapi.ProxyTrustConfig{
		Enabled:      c.TrustProxy,
		TrustedHops:  c.TrustedProxyHops,
		TrustedCIDRs: c.TrustedProxyCIDRs,
	}
}

func Load(envFilePath string) (Config, error) {
	if envFilePath != "" {
		_ = loadDotEnvIfPresent(envFilePath)
	}
	return LoadFromLookup(os.Getenv)
}

func LoadFromLookup(getenv func(string) string) (Config, error) {
	lookup := func(key string) string {
		if getenv == nil {
			return ""
		}
		return strings.TrimSpace(getenv(key))
	}
	getOrDefault := func(key, fallback string) string {
		if val := lookup(key); val != "" {
			return val
		}
		return fallback
	}

	port, err := parsePositiveInt(lookup("PORT"), "PORT", 8080)
	if err != nil {
		return Config{}, err
	}
	ttl, err := parsePositiveInt(lookup("SESSION_TTL_HOURS"), "SESSION_TTL_HOURS", 168)
	if err != nil {
		return Config{}, err
	}

	dsn := lookup("DB_DSN")
	if dsn == "" {
		return Config{}, fmt.Errorf("DB_DSN is required")
	}

	trustProxy, err := parseBoolString("TRUST_PROXY", lookup("TRUST_PROXY"), false)
	if err != nil {
		return Config{}, err
	}

	trustedHops := 0
	if rawHops := lookup("TRUST_PROXY_HOPS"); rawHops != "" {
		parsedHops, convErr := strconv.Atoi(rawHops)
		if convErr != nil || parsedHops < 0 || parsedHops > 5 {
			return Config{}, fmt.Errorf("invalid integer for TRUST_PROXY_HOPS (0..5): %q", rawHops)
		}
		trustedHops = parsedHops
	} else if trustProxy {
		trustedHops = 1
	}

	if trustedHops > 0 && !trustProxy {
		return Config{}, fmt.Errorf("TRUST_PROXY_HOPS > 0 requires TRUST_PROXY=true")
	}

	cidrs, err := httpapi.ParseTrustedProxyCIDRs(lookup("TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return Config{}, err
	}

	appEnv := strings.ToLower(getOrDefault("APP_ENV", "development"))
	switch appEnv {
	case "development", "test", "production":
	default:
		return Config{}, fmt.Errorf("invalid APP_ENV %q (expected development, test, or production)", appEnv)
	}

	dbSSLMode := strings.ToLower(getOrDefault("DB_SSL_MODE", "disabled"))
	switch dbSSLMode {
	case "disabled", "verify_full":
	default:
		return Config{}, fmt.Errorf("invalid DB_SSL_MODE %q (expected disabled or verify_full)", dbSSLMode)
	}

	caPath := lookup("DB_SSL_CA_PATH")
	if dbSSLMode != "disabled" && caPath == "" {
		caPath = database.ResolveDefaultRDSCAPath()
	}

	corsOrigin := getOrDefault("CORS_ORIGIN", "http://localhost:5174")

	cfg := Config{
		AppEnv:            appEnv,
		Port:              port,
		CorsOrigin:        corsOrigin,
		DBDSN:             dsn,
		DBSSLMode:         dbSSLMode,
		DBSSLCAPath:       caPath,
		SessionTTLHours:   ttl,
		LogLevel:          getOrDefault("LOG_LEVEL", "info"),
		TrustProxy:        trustProxy,
		TrustedProxyHops:  trustedHops,
		TrustedProxyCIDRs: cidrs,
	}

	if appEnv == "production" {
		if err := validateProductionConfig(cfg); err != nil {
			return Config{}, err
		}
	} else if _, err := database.ConfigureDSNWithTLS(cfg.DBDSN, cfg.DBSSLMode, cfg.DBSSLCAPath); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func validateProductionConfig(cfg Config) error {
	if cfg.DBSSLMode != "verify_full" {
		return fmt.Errorf("DB_SSL_MODE must be 'verify_full' when APP_ENV=production")
	}
	if _, err := database.ConfigureDSNWithTLS(cfg.DBDSN, cfg.DBSSLMode, cfg.DBSSLCAPath); err != nil {
		return err
	}
	for _, rawOrigin := range strings.Split(cfg.CorsOrigin, ",") {
		origin := strings.TrimSpace(rawOrigin)
		if origin == "" {
			continue
		}
		if origin == "*" {
			return fmt.Errorf("CORS_ORIGIN must not contain wildcard '*' when APP_ENV=production")
		}
		u, err := url.Parse(origin)
		if err != nil || u.Scheme != "https" || u.Host == "" {
			return fmt.Errorf("CORS_ORIGIN entries must use https:// in production (got %q)", origin)
		}
	}
	return nil
}

func parseBoolString(key, raw string, fallback bool) (bool, error) {
	trimmed := strings.TrimSpace(strings.ToLower(raw))
	if trimmed == "" {
		return fallback, nil
	}
	switch trimmed {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean for %s: %q", key, raw)
	}
}

func parsePositiveInt(raw, key string, fallback int) (int, error) {
	if raw == "" {
		return fallback, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("invalid integer for %s: %q", key, raw)
	}
	return v, nil
}

func loadDotEnvIfPresent(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
		if _, exists := os.LookupEnv(k); !exists {
			_ = os.Setenv(k, v)
		}
	}
	return scanner.Err()
}
