package config

import (
	"fmt"
	"os"
	"strings"

	pkgconfig "github.com/Will413028/hawkr/go-pkg/config"
)

type Config struct {
	Env         string
	Port        string
	DebugPort   string
	MetricsPort string
	TLSCert     string
	TLSKey      string
	GinMode     string

	MediaBaseURL string

	WebBaseURL string

	RateLimitWindowSeconds     int
	RateLimitModeratePerWindow int

	RateLimitModerateSSRPerWindow int
	RateLimitModerateCIPerWindow  int
	RateLimitDefaultPerWindow     int
	RateLimitFallbackCapacity     int

	RateLimitAuthFailurePerWindow int

	OriginAuthSecret     string
	OriginAuthSecretPrev string
	OriginAuthCISecret   string

	TrustedProxyCIDRs []string

	Delegation DelegationConfig

	Docs DocsConfig
}

type DelegationConfig struct {
	GrpcDeadlinePreflightMs    int
	GrpcDeadlineCreateMs       int
	GrpcDeadlineCurrentMs      int
	GrpcDeadlineStoreStateMs   int
	GrpcDeadlineDomainReadMs   int
	GrpcDeadlineAuditIntentMs  int
	GrpcDeadlineAuditConfirmMs int
	GrpcDeadlineDomainWriteMs  int

	GrpcDeadlineBatchDomainReadMs   int
	GrpcDeadlineBatchAuditIntentMs  int
	GrpcDeadlineBatchDomainWriteMs  int
	GrpcDeadlineBatchAuditConfirmMs int

	AuditConfirmTotalBudgetMs int

	AuditConfirmBatchTotalBudgetMs int
}

type DocsConfig struct {
	Username string
	Password string
	SignKey  string
}

func (c *Config) TLSEnabled() bool {
	return c.TLSCert != "" && c.TLSKey != ""
}

func Load() (*Config, error) {
	cfg := &Config{
		Env:          pkgconfig.GetEnvOrDefault("APP_ENV", "development"),
		Port:         pkgconfig.GetEnvOrDefault("PORT", "9900"),
		DebugPort:    pkgconfig.GetEnvOrDefault("DEBUG_PORT", "9901"),
		MetricsPort:  pkgconfig.GetEnvOrDefault("METRICS_PORT", "9902"),
		TLSCert:      os.Getenv("TLS_CERT_PATH"),
		TLSKey:       os.Getenv("TLS_KEY_PATH"),
		GinMode:      os.Getenv("GIN_MODE"),
		MediaBaseURL: pkgconfig.GetEnvOrDefault("MEDIA_BASE_URL", ""),
		WebBaseURL:   pkgconfig.GetEnvOrDefault("WEB_BASE_URL", "http://localhost:3000"),

		RateLimitWindowSeconds:        pkgconfig.GetEnvAsIntOrDefault("RATE_LIMIT_WINDOW_SECONDS", 60),
		RateLimitModeratePerWindow:    pkgconfig.GetEnvAsIntOrDefault("RATE_LIMIT_MODERATE_PER_WINDOW", 600),
		RateLimitModerateSSRPerWindow: pkgconfig.GetEnvAsIntOrDefault("RATE_LIMIT_MODERATE_SSR_PER_WINDOW", 12000),
		RateLimitModerateCIPerWindow:  pkgconfig.GetEnvAsIntOrDefault("RATE_LIMIT_MODERATE_CI_PER_WINDOW", 300),
		RateLimitDefaultPerWindow:     pkgconfig.GetEnvAsIntOrDefault("RATE_LIMIT_DEFAULT_PER_WINDOW", 300),
		RateLimitFallbackCapacity:     pkgconfig.GetEnvAsIntOrDefault("RATE_LIMIT_FALLBACK_CAPACITY", 10000),
		RateLimitAuthFailurePerWindow: pkgconfig.GetEnvAsIntOrDefault("RATE_LIMIT_AUTH_FAILURE_PER_WINDOW", 100),
		TrustedProxyCIDRs:             splitCSV(pkgconfig.GetEnvOrDefault("TRUSTED_PROXY_CIDRS", "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16")),

		OriginAuthSecret:     os.Getenv("ORIGIN_AUTH_SECRET"),
		OriginAuthSecretPrev: os.Getenv("ORIGIN_AUTH_SECRET_PREV"),
		OriginAuthCISecret:   os.Getenv("ORIGIN_AUTH_CI_SECRET"),

		Delegation: DelegationConfig{
			GrpcDeadlinePreflightMs:    pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_PREFLIGHT_MS", 3000),
			GrpcDeadlineCreateMs:       pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_CREATE_MS", 2000),
			GrpcDeadlineCurrentMs:      pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_CURRENT_MS", 800),
			GrpcDeadlineStoreStateMs:   pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_STORE_STATE_MS", 800),
			GrpcDeadlineDomainReadMs:   pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_DOMAIN_READ_MS", 800),
			GrpcDeadlineAuditIntentMs:  pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_AUDIT_INTENT_MS", 800),
			GrpcDeadlineAuditConfirmMs: pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_AUDIT_CONFIRM_MS", 400),
			GrpcDeadlineDomainWriteMs:  pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_DOMAIN_WRITE_MS", 4000),

			GrpcDeadlineBatchDomainReadMs:   pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_BATCH_DOMAIN_READ_MS", 3000),
			GrpcDeadlineBatchAuditIntentMs:  pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_BATCH_AUDIT_INTENT_MS", 4000),
			GrpcDeadlineBatchDomainWriteMs:  pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_BATCH_DOMAIN_WRITE_MS", 20000),
			GrpcDeadlineBatchAuditConfirmMs: pkgconfig.GetEnvAsIntOrDefault("DELEGATION_GRPC_DEADLINE_BATCH_AUDIT_CONFIRM_MS", 3000),

			AuditConfirmTotalBudgetMs:      pkgconfig.GetEnvAsIntOrDefault("DELEGATION_AUDIT_CONFIRM_TOTAL_BUDGET_MS", 2000),
			AuditConfirmBatchTotalBudgetMs: pkgconfig.GetEnvAsIntOrDefault("DELEGATION_AUDIT_CONFIRM_BATCH_TOTAL_BUDGET_MS", 10000),
		},

		Docs: DocsConfig{
			Username: os.Getenv("DOCS_USERNAME"),
			Password: os.Getenv("DOCS_PASSWORD"),
			SignKey:  os.Getenv("DOCS_SIGN_KEY"),
		},
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func splitCSV(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (c *Config) Validate() error {
	if c.MediaBaseURL == "" {
		return fmt.Errorf("missing required config: MEDIA_BASE_URL")
	}
	return c.validateDelegation()
}

const (
	delegationSingleWriteBudgetMs = 12000
	delegationBatchWriteBudgetMs  = 50000
)

func (c *Config) validateDelegation() error {
	d := &c.Delegation

	single := d.GrpcDeadlineCurrentMs + d.GrpcDeadlineStoreStateMs + d.GrpcDeadlineDomainReadMs +
		d.GrpcDeadlineAuditIntentMs + d.GrpcDeadlineDomainWriteMs + d.AuditConfirmTotalBudgetMs
	if single > delegationSingleWriteBudgetMs {
		return fmt.Errorf("single-item delegated write budget is %dms, must be <= %dms (gateway handler budget, §7.3.1)",
			single, delegationSingleWriteBudgetMs)
	}

	batch := d.GrpcDeadlineCurrentMs + d.GrpcDeadlineStoreStateMs + d.GrpcDeadlineBatchDomainReadMs +
		d.GrpcDeadlineBatchAuditIntentMs + d.GrpcDeadlineBatchDomainWriteMs + d.AuditConfirmBatchTotalBudgetMs
	if batch > delegationBatchWriteBudgetMs {
		return fmt.Errorf("batch delegated write budget is %dms, must be <= %dms (gateway handler budget, §7.3.1)",
			batch, delegationBatchWriteBudgetMs)
	}

	return nil
}
