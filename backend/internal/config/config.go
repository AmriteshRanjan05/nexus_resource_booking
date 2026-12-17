package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv          string
	Port            int
	CorsOrigin      string
	DBDSN           string
	SessionTTLHours int
	LogLevel        string
	TrustProxy      bool
}

func Load(envFilePath string) (Config, error) {
	if envFilePath != "" {
		_ = loadDotEnvIfPresent(envFilePath)
	}

	port, err := parseIntEnv("PORT", 8080)
	if err != nil {
		return Config{}, err
	}
	ttl, err := parseIntEnv("SESSION_TTL_HOURS", 168)
	if err != nil {
		return Config{}, err
	}

	dsn := strings.TrimSpace(os.Getenv("DB_DSN"))
	if dsn == "" {
		return Config{}, fmt.Errorf("DB_DSN is required")
	}

	trustProxy, err := parseBoolEnv("TRUST_PROXY", false)
	if err != nil {
		return Config{}, err
	}

	return Config{
		AppEnv:          getEnvOrDefault("APP_ENV", "development"),
		Port:            port,
		CorsOrigin:      getEnvOrDefault("CORS_ORIGIN", "http://localhost:5174"),
		DBDSN:           dsn,
		SessionTTLHours: ttl,
		LogLevel:        getEnvOrDefault("LOG_LEVEL", "info"),
		TrustProxy:      trustProxy,
	}, nil
}

func parseBoolEnv(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	if raw == "" {
		return fallback, nil
	}
	switch raw {
	case "true", "1", "yes":
		return true, nil
	case "false", "0", "no":
		return false, nil
	default:
		return false, fmt.Errorf("invalid boolean for %s: %q", key, raw)
	}
}

func getEnvOrDefault(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func parseIntEnv(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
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
