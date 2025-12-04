package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds the integration configuration.
type Config struct {
	// Vault settings
	VaultAddr                  string
	VaultToken                 string
	VaultTokenFile             string
	UnauthMetricsAccessEnabled bool
	Timeout                    time.Duration

	// Metric filtering
	MetricsToIgnore []string
	LabelsToIgnore  []string
}

// LoadFromEnv loads configuration from environment variables.
func LoadFromEnv() *Config {
	config := &Config{
		// Vault settings
		VaultAddr:                  getEnvOrDefault("VAULT_ADDR", "http://127.0.0.1:8200"),
		VaultToken:                 os.Getenv("VAULT_TOKEN"),
		VaultTokenFile:             os.Getenv("VAULT_TOKEN_FILE"),
		UnauthMetricsAccessEnabled: getEnvBool("UNAUTH_METRICS_ACCESS_ENABLED"),
		Timeout:                    getEnvDuration("TIMEOUT", 60*time.Second),

		// Metric filtering
		MetricsToIgnore: parseStringArray(os.Getenv("METRICS_TO_IGNORE")),
		LabelsToIgnore:  parseStringArray(os.Getenv("LABELS_TO_IGNORE")),
	}

	// If VaultTokenFile is set, try to read the token from the file
	if config.VaultTokenFile != "" {
		if tokenBytes, err := os.ReadFile(config.VaultTokenFile); err == nil {
			config.VaultToken = strings.TrimSpace(string(tokenBytes))
		}
	}

	return config
}

// getEnvOrDefault returns the environment variable value or a default.
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvBool parses a boolean environment variable.
func getEnvBool(key string) bool {
	value := strings.ToLower(os.Getenv(key))
	return value == "true" || value == "1" || value == "yes"
}

// getEnvDuration parses a duration from an environment variable.
// Accepts duration strings like "60s", "1m", "30s" or plain integers (treated as seconds).
func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	// Try parsing as a duration string first (e.g., "60s", "1m")
	if d, err := time.ParseDuration(value); err == nil {
		return d
	}
	// Fall back to treating it as seconds
	if seconds, err := strconv.Atoi(value); err == nil {
		return time.Duration(seconds) * time.Second
	}
	return defaultValue
}

// parseStringArray parses a comma-separated string into a slice of strings.
func parseStringArray(s string) []string {
	if s == "" {
		return nil
	}

	// Parse as comma-separated values
	parts := strings.Split(s, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// Validate checks if the configuration is valid
func (c *Config) Validate() error {
	// If token file is specified, it must be readable
	if c.VaultTokenFile != "" && c.VaultToken == "" && !c.UnauthMetricsAccessEnabled {
		return &ConfigError{
			Field:   "VAULT_TOKEN_FILE",
			Message: fmt.Sprintf("failed to read token from VAULT_TOKEN_FILE: %s (check file exists and has correct permissions)", c.VaultTokenFile),
		}
	}

	// Token is required unless unauthenticated access is enabled
	if c.VaultToken == "" && !c.UnauthMetricsAccessEnabled {
		return &ConfigError{
			Field:   "VAULT_TOKEN",
			Message: "VAULT_TOKEN or VAULT_TOKEN_FILE is required when UNAUTH_METRICS_ACCESS_ENABLED is not set to true",
		}
	}

	return nil
}

// ConfigError represents a configuration error.
type ConfigError struct {
	Field   string
	Message string
}

func (e *ConfigError) Error() string {
	return e.Message
}
