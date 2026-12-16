package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

func MustGetEnv(key string) string {
	val := os.Getenv(key)
	if val == "" {
		panic(fmt.Sprintf("required environment variable %s is not set", key))
	}
	return val
}

func GetEnvOrDefault(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func MustGetEnvAsInt(key string) int {
	val := MustGetEnv(key)
	i, err := strconv.Atoi(val)
	if err != nil {
		panic(fmt.Sprintf("environment variable %s must be an integer: %v", key, err))
	}
	return i
}

func GetEnvAsIntOrDefault(key string, defaultVal int) int {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	i, err := strconv.Atoi(val)
	if err != nil {
		return defaultVal
	}
	return i
}

func GetEnvAsDurationOrDefault(key string, defaultVal time.Duration) time.Duration {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	d, err := time.ParseDuration(val)
	if err != nil {
		return defaultVal
	}
	return d
}

func GetEnvAsBoolOrDefault(key string, defaultVal bool) bool {
	val := os.Getenv(key)
	if val == "" {
		return defaultVal
	}
	b, err := strconv.ParseBool(val)
	if err != nil {
		return defaultVal
	}
	return b
}

type envCollector struct {
	missing []string
}

func (c *envCollector) Require(key string) string {
	val := os.Getenv(key)
	if val == "" {
		c.missing = append(c.missing, key)
	}
	return val
}

func (c *envCollector) Validate() error {
	if len(c.missing) > 0 {
		return fmt.Errorf("missing required environment variables: %v", c.missing)
	}
	return nil
}

func NewEnvCollector() *envCollector {
	return &envCollector{}
}

func IsProduction() bool {
	env := GetEnvOrDefault("ENV", "development")
	switch env {
	case "production", "prod", "prd":
		return true
	default:
		return false
	}
}

func IsDevelopment() bool {
	env := GetEnvOrDefault("ENV", "development")
	return env == "development" || env == "dev"
}
