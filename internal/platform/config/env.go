package config

import (
	"fmt"
	"os"
	"strconv"
)

// GetEnv returns the value of the environment variable identified by key.
// It returns an error if the variable is not set or empty, allowing callers
// to decide how to handle the failure instead of calling os.Exit.
func GetEnv(key string) (string, error) {
	val := os.Getenv(key)
	if val == "" {
		return "", fmt.Errorf("required environment variable %q is not set", key)
	}
	return val, nil
}

func GetEnvOrDefault(key, defaultVal string) string {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	return val
}

// parseIntDefault parses s as an integer, returning fallback on any error.
func parseIntDefault(s string, fallback int) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return fallback
}

// parseIntAtLeast reads key as an integer, returning fallback when it is unset,
// unparseable or below minimum.
func parseIntAtLeast(key string, minimum, fallback int) int {
	if n := parseIntDefault(os.Getenv(key), fallback); n >= minimum {
		return n
	}
	return fallback
}

// parseBoolEnv reads key as a boolean (strconv.ParseBool spellings), returning
// fallback when it is unset and an error for anything else.
func parseBoolEnv(key string, fallback bool) (bool, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s=%q is not supported: use true or false", key, raw)
	}
	return b, nil
}

// parseNonNegativeIntEnv reads key as a whole number >= 0, returning fallback
// when it is unset and an error for anything else.
func parseNonNegativeIntEnv(key string, fallback int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s=%q is not supported: use a whole number, 0 or more", key, raw)
	}
	return n, nil
}
