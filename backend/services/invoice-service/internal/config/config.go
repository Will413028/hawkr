package config

import (
	"fmt"
	"strconv"
	"strings"

	pkgconfig "github.com/Will413028/hawkr/go-pkg/config"
	"github.com/Will413028/hawkr/go-pkg/database"
)

type Config struct {
	Env        string
	Server     ServerConfig
	Database   DatabaseConfig
	Redis      RedisConfig
	MQ         MQConfig
	Encryption EncryptionConfig
	Amego      AmegoConfig
	Schedule   ScheduleConfig
	Governance GovernanceConfig
	Peers      PeerConfig
	MediaBase  string
	Receipt    ReceiptConfig
}

type ReceiptConfig struct {
	FontPath string
}

type ServerConfig struct {
	HTTPPort string
	GRPCPort string
	FilePort string
}

type DatabaseConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string
}

func (c *DatabaseConfig) DSN() string {
	return database.BuildDSNKeyword(database.DBConfig{
		Host:     c.Host,
		Port:     c.Port,
		User:     c.User,
		Password: c.Password,
		Name:     c.DBName,
		SSLMode:  c.SSLMode,
	})
}

type RedisConfig struct {
	Host     string
	Port     string
	Password string
}

type MQConfig struct {
	URL                  string
	PassiveDeclare       bool
	PublishTimeoutSecond int
}

type EncryptionConfig struct {
	MasterKey          string
	MasterKeyVersion   int
	PrevMasterKey      string
	PrevMasterKeyVer   int
	LookupHMACKey      string
	prevVersionPresent bool
}

type AmegoConfig struct {
	BaseURL            string
	AllowRealInvoice   bool
	TestInvoice        string
	PlatformInvoice    string
	PlatformAppKey     string
	ProxyCallerKeyFile string
	TimeoutIssueMS     int
	TimeoutQueryMS     int
	RateLimitQPS       int
	CBFailureThreshold int
	CBTimeoutSeconds   int
	CBMaxRequests      int
}

type ScheduleConfig struct {
	IssuePollIntervalSeconds int
	IssueBatchSize           int
	IssueLeaseSeconds        int
	IssueMaxRetry            int
	BackoffBaseSeconds       int
	BackoffMaxSeconds        int
	RecheckLeaseSeconds      int
	RecheckMaxAttempts       int
	RotationTimeoutMinutes   int
	PDFMaxBytes              int64
	TrackBalanceCheckHourUTC int
	TrackBalanceWarnThresh   int
}

type GovernanceConfig struct {
	TaxReviewGraceDays        int
	TaxReviewPendingMaxOrders int
	TaxReviewPendingMaxAmount int64
	ReapplyCooldownDays       int
	ComplaintSLAWorkingDays   int
	ViolationWindowDays       int
	ViolationSuspendThreshold int
	SuspensionDays            int
	DocumentRetentionDays     int
	AuditRetentionDays        int
	ManualCapacityPerDay      int
	TrackGrowthHeadroom       float64
	AllowanceB2CSplitTax      bool
}

type PeerConfig struct {
	OrderAddr string

	PaymentAddr string
	SellerAddr  string
	BuyerAddr   string
	MediaAddr   string
}

func Load() (*Config, error) {
	cfg := &Config{
		Env: pkgconfig.GetEnvOrDefault("ENV", "development"),
		Receipt: ReceiptConfig{
			FontPath: pkgconfig.GetEnvOrDefault("RECEIPT_FONT_PATH", "/app/fonts/NotoSansTC.ttf"),
		},
		Server: ServerConfig{
			HTTPPort: pkgconfig.GetEnvOrDefault("HTTP_PORT", "10040"),
			GRPCPort: pkgconfig.GetEnvOrDefault("GRPC_PORT", "10041"),
			FilePort: pkgconfig.GetEnvOrDefault("INVOICE_SERVICE_FILE_PORT", "10042"),
		},
		Database: DatabaseConfig{
			Host:     pkgconfig.GetEnvOrDefault("DB_HOST", "localhost"),
			Port:     database.ResolvePoolPort(),
			User:     pkgconfig.GetEnvOrDefault("DB_USER", "postgres"),
			Password: pkgconfig.GetEnvOrDefault("DB_PASSWORD", "postgres"),
			DBName:   pkgconfig.GetEnvOrDefault("DB_NAME", "hawkr_invoice"),
			SSLMode:  pkgconfig.GetEnvOrDefault("DB_SSLMODE", "disable"),
		},
		Redis: RedisConfig{
			Host:     pkgconfig.GetEnvOrDefault("REDIS_HOST", "localhost"),
			Port:     pkgconfig.GetEnvOrDefault("REDIS_PORT", "6379"),
			Password: pkgconfig.GetEnvOrDefault("REDIS_PASSWORD", ""),
		},
		MQ: MQConfig{
			URL:                  pkgconfig.GetEnvOrDefault("RABBITMQ_URL", ""),
			PassiveDeclare:       envBool("MQ_PASSIVE_DECLARE", false),
			PublishTimeoutSecond: envInt("INVOICE_MQ_PUBLISH_TIMEOUT_SECONDS", 10),
		},
		Encryption: EncryptionConfig{
			MasterKey:          pkgconfig.GetEnvOrDefault("INVOICE_ENCRYPTION_MASTER_KEY", ""),
			MasterKeyVersion:   envInt("INVOICE_ENCRYPTION_MASTER_KEY_VERSION", 1),
			PrevMasterKey:      pkgconfig.GetEnvOrDefault("INVOICE_ENCRYPTION_MASTER_KEY_PREV", ""),
			PrevMasterKeyVer:   envInt("INVOICE_ENCRYPTION_MASTER_KEY_PREV_VERSION", 0),
			LookupHMACKey:      pkgconfig.GetEnvOrDefault("INVOICE_LOOKUP_HMAC_KEY", ""),
			prevVersionPresent: strings.TrimSpace(pkgconfig.GetEnvOrDefault("INVOICE_ENCRYPTION_MASTER_KEY_PREV_VERSION", "")) != "",
		},
		Amego: AmegoConfig{
			BaseURL:            pkgconfig.GetEnvOrDefault("AMEGO_BASE_URL", ""),
			AllowRealInvoice:   envBool("AMEGO_ALLOW_REAL_INVOICE", false),
			TestInvoice:        pkgconfig.GetEnvOrDefault("AMEGO_TEST_INVOICE", ""),
			PlatformInvoice:    pkgconfig.GetEnvOrDefault("AMEGO_PLATFORM_INVOICE", ""),
			PlatformAppKey:     pkgconfig.GetEnvOrDefault("AMEGO_PLATFORM_APP_KEY", ""),
			ProxyCallerKeyFile: pkgconfig.GetEnvOrDefault("AMEGO_PROXY_CALLER_KEY_FILE", ""),
			TimeoutIssueMS:     envInt("AMEGO_HTTP_TIMEOUT_ISSUE_MS", 30000),
			TimeoutQueryMS:     envInt("AMEGO_HTTP_TIMEOUT_QUERY_MS", 10000),
			RateLimitQPS:       envInt("AMEGO_CLIENT_RATE_LIMIT_QPS", 5),
			CBFailureThreshold: envInt("AMEGO_CB_FAILURE_THRESHOLD", 5),
			CBTimeoutSeconds:   envInt("AMEGO_CB_TIMEOUT_SECONDS", 10),
			CBMaxRequests:      envInt("AMEGO_CB_MAX_REQUESTS", 3),
		},
		Schedule: ScheduleConfig{
			IssuePollIntervalSeconds: envInt("INVOICE_ISSUE_POLL_INTERVAL_SECONDS", 10),
			IssueBatchSize:           envInt("INVOICE_ISSUE_BATCH_SIZE", 50),
			IssueLeaseSeconds:        envInt("INVOICE_ISSUE_LEASE_SECONDS", 120),
			IssueMaxRetry:            envInt("INVOICE_ISSUE_MAX_RETRY", 13),
			BackoffBaseSeconds:       envInt("INVOICE_BACKOFF_BASE_SECONDS", 30),
			BackoffMaxSeconds:        envInt("INVOICE_BACKOFF_MAX_SECONDS", 1800),
			RecheckLeaseSeconds:      envInt("INVOICE_RECHECK_LEASE_SECONDS", 60),
			RecheckMaxAttempts:       envInt("INVOICE_RECHECK_MAX_ATTEMPTS", 12),
			RotationTimeoutMinutes:   envInt("INVOICE_ROTATION_TIMEOUT_MINUTES", 30),
			PDFMaxBytes:              int64(envInt("INVOICE_PDF_MAX_BYTES", 4194304)),
			TrackBalanceCheckHourUTC: envInt("INVOICE_TRACK_BALANCE_CHECK_HOUR_UTC", 1),
			TrackBalanceWarnThresh:   envInt("INVOICE_TRACK_BALANCE_WARN_THRESHOLD", 200),
		},
		Governance: GovernanceConfig{
			TaxReviewGraceDays:        envInt("INVOICE_TAX_REVIEW_GRACE_DAYS", 60),
			TaxReviewPendingMaxOrders: envInt("INVOICE_TAX_REVIEW_PENDING_MAX_ORDERS", 50),
			TaxReviewPendingMaxAmount: int64(envInt("INVOICE_TAX_REVIEW_PENDING_MAX_AMOUNT", 100000)),
			ReapplyCooldownDays:       envInt("INVOICE_REAPPLY_COOLDOWN_DAYS", 7),
			ComplaintSLAWorkingDays:   envInt("INVOICE_COMPLAINT_SLA_WORKING_DAYS", 3),
			ViolationWindowDays:       envInt("INVOICE_VIOLATION_WINDOW_DAYS", 90),
			ViolationSuspendThreshold: envInt("INVOICE_VIOLATION_SUSPEND_THRESHOLD", 3),
			SuspensionDays:            envInt("INVOICE_SUSPENSION_DAYS", 14),
			DocumentRetentionDays:     envInt("INVOICE_DOCUMENT_RETENTION_DAYS", 1826),
			AuditRetentionDays:        envInt("INVOICE_AUDIT_RETENTION_DAYS", 1826),
			ManualCapacityPerDay:      envInt("INVOICE_MANUAL_CAPACITY_PER_DAY", 20),
			TrackGrowthHeadroom:       envFloat("INVOICE_TRACK_GROWTH_HEADROOM", 0.5),
			AllowanceB2CSplitTax:      envBool("INVOICE_ALLOWANCE_B2C_SPLIT_TAX", true),
		},
		Peers: PeerConfig{
			OrderAddr:   pkgconfig.GetEnvOrDefault("ORDER_SERVICE_ADDR", "order-service:9915"),
			PaymentAddr: pkgconfig.GetEnvOrDefault("PAYMENT_SERVICE_ADDR", "payment-service:9925"),
			SellerAddr:  pkgconfig.GetEnvOrDefault("LEGACY_SELLER_GRPC_ADDR", "127.0.0.1:9941"),
			BuyerAddr:   pkgconfig.GetEnvOrDefault("BUYER_SERVICE_ADDR", "127.0.0.1:9941"),
			MediaAddr: pkgconfig.GetEnvOrDefault("MEDIA_SERVICE_HOST", "media-service") + ":" +
				pkgconfig.GetEnvOrDefault("MEDIA_SERVICE_GRPC_PORT", "9937"),
		},
		MediaBase: pkgconfig.GetEnvOrDefault("MEDIA_BASE_URL", ""),
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) Validate() error {
	var missing []string
	var conflicts []string

	if c.Database.Host == "" {
		missing = append(missing, "DB_HOST")
	}
	if c.Database.User == "" {
		missing = append(missing, "DB_USER")
	}
	if c.Database.Password == "" {
		missing = append(missing, "DB_PASSWORD")
	}
	if c.Server.HTTPPort == c.Server.GRPCPort ||
		c.Server.HTTPPort == c.Server.FilePort ||
		c.Server.GRPCPort == c.Server.FilePort {
		conflicts = append(conflicts, fmt.Sprintf(
			"HTTP_PORT/GRPC_PORT/INVOICE_SERVICE_FILE_PORT 必須三個互不相同（現值 %s/%s/%s）",
			c.Server.HTTPPort, c.Server.GRPCPort, c.Server.FilePort))
	}
	if c.Encryption.MasterKey == "" {
		missing = append(missing, "INVOICE_ENCRYPTION_MASTER_KEY")
	}
	if c.Encryption.LookupHMACKey == "" {
		missing = append(missing, "INVOICE_LOOKUP_HMAC_KEY")
	}
	if c.Encryption.MasterKey != "" && c.Encryption.MasterKey == c.Encryption.LookupHMACKey {
		conflicts = append(conflicts, "INVOICE_LOOKUP_HMAC_KEY 不得等於 INVOICE_ENCRYPTION_MASTER_KEY")
	}
	if c.Encryption.MasterKeyVersion < 1 || c.Encryption.MasterKeyVersion > 32767 {
		conflicts = append(conflicts, fmt.Sprintf(
			"INVOICE_ENCRYPTION_MASTER_KEY_VERSION 必須在 1~32767（smallint 上限，現值 %d）", c.Encryption.MasterKeyVersion))
	}
	prevKeySet := c.Encryption.PrevMasterKey != ""
	if prevKeySet != c.Encryption.prevVersionPresent {
		conflicts = append(conflicts,
			"INVOICE_ENCRYPTION_MASTER_KEY_PREV 與 INVOICE_ENCRYPTION_MASTER_KEY_PREV_VERSION 必須成對設定")
	}
	if prevKeySet && c.Encryption.PrevMasterKeyVer == c.Encryption.MasterKeyVersion {
		conflicts = append(conflicts, "INVOICE_ENCRYPTION_MASTER_KEY_PREV_VERSION 不得等於 _VERSION")
	}
	if c.Amego.BaseURL == "" {
		missing = append(missing, "AMEGO_BASE_URL")
	}
	if c.Amego.TestInvoice == "" {
		missing = append(missing, "AMEGO_TEST_INVOICE")
	}

	if c.Amego.TestInvoice != "" && c.Amego.PlatformInvoice != "" {
		if !c.Amego.AllowRealInvoice && c.Amego.PlatformInvoice != c.Amego.TestInvoice {
			conflicts = append(conflicts, fmt.Sprintf(
				"AMEGO_ALLOW_REAL_INVOICE=false 的環境禁止使用正式統編："+
					"AMEGO_PLATFORM_INVOICE(%s) != AMEGO_TEST_INVOICE(%s)，"+
					"這會對真實公司開出無法回收的真發票",
				c.Amego.PlatformInvoice, c.Amego.TestInvoice))
		}
		if c.Amego.AllowRealInvoice && c.Amego.PlatformInvoice == c.Amego.TestInvoice {
			conflicts = append(conflicts, fmt.Sprintf(
				"AMEGO_ALLOW_REAL_INVOICE=true 卻使用測試統編 %s："+
					"這樣開出的發票不會進入任何公司的帳",
				c.Amego.PlatformInvoice))
		}
	}
	if env := strings.ToLower(strings.TrimSpace(c.Env)); env == "prod" || env == "production" {
		if !c.Amego.AllowRealInvoice {
			conflicts = append(conflicts,
				"ENV="+c.Env+" 但 AMEGO_ALLOW_REAL_INVOICE 不是 true："+
					"這個環境一張發票都開不出來，且不會有任何錯誤訊號")
		}
	}
	if c.Schedule.IssueLeaseSeconds*1000 <= c.Amego.TimeoutIssueMS {
		conflicts = append(conflicts, fmt.Sprintf(
			"INVOICE_ISSUE_LEASE_SECONDS(%ds) 必須大於 AMEGO_HTTP_TIMEOUT_ISSUE_MS(%dms)",
			c.Schedule.IssueLeaseSeconds, c.Amego.TimeoutIssueMS))
	}
	if c.Schedule.RecheckLeaseSeconds*1000 <= c.Amego.TimeoutQueryMS {
		conflicts = append(conflicts, fmt.Sprintf(
			"INVOICE_RECHECK_LEASE_SECONDS(%ds) 必須大於 AMEGO_HTTP_TIMEOUT_QUERY_MS(%dms)",
			c.Schedule.RecheckLeaseSeconds, c.Amego.TimeoutQueryMS))
	}
	if c.Schedule.BackoffMaxSeconds < c.Schedule.BackoffBaseSeconds {
		conflicts = append(conflicts, "INVOICE_BACKOFF_MAX_SECONDS 不得小於 INVOICE_BACKOFF_BASE_SECONDS")
	}

	var msgs []string
	if len(missing) > 0 {
		msgs = append(msgs, "missing required config: "+strings.Join(missing, ", "))
	}
	if len(conflicts) > 0 {
		msgs = append(msgs, "invalid config: "+strings.Join(conflicts, "; "))
	}
	if len(msgs) > 0 {
		return fmt.Errorf("%s", strings.Join(msgs, " | "))
	}
	return nil
}

func envInt(key string, def int) int {
	raw := strings.TrimSpace(pkgconfig.GetEnvOrDefault(key, ""))
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return v
}

func envFloat(key string, def float64) float64 {
	raw := strings.TrimSpace(pkgconfig.GetEnvOrDefault(key, ""))
	if raw == "" {
		return def
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return def
	}
	return v
}

func envBool(key string, def bool) bool {
	raw := strings.TrimSpace(pkgconfig.GetEnvOrDefault(key, ""))
	if raw == "" {
		return def
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return def
	}
	return v
}
