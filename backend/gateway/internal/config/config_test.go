package config

import (
	"testing"
)

func TestConfig_LoadDefaults(t *testing.T) {
	cfg := &Config{
		Env:         "development",
		Port:        "9900",
		DebugPort:   "9901",
		MetricsPort: "9902",
	}

	if cfg.Env != "development" {
		t.Errorf("expected Env=development, got %s", cfg.Env)
	}
	if cfg.Port != "9900" {
		t.Errorf("expected Port=9900, got %s", cfg.Port)
	}
	if cfg.DebugPort != "9901" {
		t.Errorf("expected DebugPort=9901, got %s", cfg.DebugPort)
	}
	if cfg.MetricsPort != "9902" {
		t.Errorf("expected MetricsPort=9902, got %s", cfg.MetricsPort)
	}
}

func TestConfig_TLSEnabled(t *testing.T) {
	t.Run("both cert and key set", func(t *testing.T) {
		cfg := &Config{TLSCert: "/path/to/cert.pem", TLSKey: "/path/to/key.pem"}
		if !cfg.TLSEnabled() {
			t.Error("expected TLSEnabled=true when both cert and key are set")
		}
	})

	t.Run("only cert set", func(t *testing.T) {
		cfg := &Config{TLSCert: "/path/to/cert.pem"}
		if cfg.TLSEnabled() {
			t.Error("expected TLSEnabled=false when only cert is set")
		}
	})

	t.Run("only key set", func(t *testing.T) {
		cfg := &Config{TLSKey: "/path/to/key.pem"}
		if cfg.TLSEnabled() {
			t.Error("expected TLSEnabled=false when only key is set")
		}
	})

	t.Run("neither set", func(t *testing.T) {
		cfg := &Config{}
		if cfg.TLSEnabled() {
			t.Error("expected TLSEnabled=false when neither cert nor key is set")
		}
	})
}
