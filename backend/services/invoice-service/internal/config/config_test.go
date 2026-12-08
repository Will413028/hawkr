package config

import (
	"strings"
	"testing"
)

func baseValid() *Config {
	c := &Config{Env: "dev"}
	c.Server.HTTPPort = "10040"
	c.Server.GRPCPort = "10041"
	c.Server.FilePort = "10042"
	c.Database.Host = "postgresql"
	c.Database.User = "dbadmin"
	c.Database.Password = "pw"
	c.Database.DBName = "hawkr_invoice"
	c.Encryption.MasterKey = "master-key-32-bytes-for-unit-test"
	c.Encryption.MasterKeyVersion = 1
	c.Encryption.LookupHMACKey = "lookup-hmac-key-32-bytes-for-test"
	c.Amego.BaseURL = "https://invoice-api.amego.tw"
	c.Amego.TestInvoice = "12345678"
	c.Amego.PlatformInvoice = "12345678"
	c.Amego.AllowRealInvoice = false
	c.Amego.TimeoutIssueMS = 30000
	c.Amego.TimeoutQueryMS = 10000
	c.Schedule.IssueLeaseSeconds = 120
	c.Schedule.RecheckLeaseSeconds = 60
	c.Schedule.BackoffBaseSeconds = 30
	c.Schedule.BackoffMaxSeconds = 1800
	return c
}

func TestBaseValidConfigPasses(t *testing.T) {
	if err := baseValid().Validate(); err != nil {
		t.Fatalf("baseValid() 應該通過，卻回 %v", err)
	}
}

func TestValidate_RejectsRealTaxIDWhenRealInvoiceDisallowed(t *testing.T) {
	c := baseValid()
	c.Amego.AllowRealInvoice = false
	c.Amego.PlatformInvoice = "45444444"
	err := c.Validate()
	if err == nil {
		t.Fatal("ALLOW_REAL=false 配正式統編必須被擋下")
	}
	if !strings.Contains(err.Error(), "AMEGO_PLATFORM_INVOICE") {
		t.Fatalf("錯誤訊息要指名是哪個變數，實際：%v", err)
	}
}

func TestValidate_RejectsTestTaxIDWhenRealInvoiceAllowed(t *testing.T) {
	c := baseValid()
	c.Amego.AllowRealInvoice = true
	c.Amego.PlatformInvoice = "12345678"
	err := c.Validate()
	if err == nil {
		t.Fatal("ALLOW_REAL=true 配測試統編必須被擋下")
	}
	if !strings.Contains(err.Error(), "不會進入任何公司的帳") {
		t.Fatalf("錯誤訊息要說出後果，實際：%v", err)
	}
}

func TestValidate_RejectsProdWithoutAllowRealInvoice(t *testing.T) {
	for _, env := range []string{"prod", "production", "PROD", " production "} {
		t.Run(env, func(t *testing.T) {
			c := baseValid()
			c.Env = env
			c.Amego.AllowRealInvoice = false
			c.Amego.PlatformInvoice = "12345678"
			if err := c.Validate(); err == nil {
				t.Fatalf("ENV=%q 且 ALLOW_REAL=false 必須被擋下", env)
			}
		})
	}
}

func TestValidate_AllowRealIsTheGateNotEnvName(t *testing.T) {
	c := baseValid()
	c.Env = "dev"
	c.Amego.AllowRealInvoice = true
	c.Amego.PlatformInvoice = "45444444"
	if err := c.Validate(); err != nil {
		t.Fatalf("判準應該是 ALLOW_REAL 而不是 Env，實際被擋：%v", err)
	}
}

func TestValidate_TestInvoiceIsActuallyTheBaseline(t *testing.T) {
	c := baseValid()
	c.Amego.TestInvoice = "99999999"
	c.Amego.AllowRealInvoice = false
	c.Amego.PlatformInvoice = "12345678"
	if err := c.Validate(); err == nil {
		t.Fatal("換掉 AMEGO_TEST_INVOICE 之後 #1 必須翻轉成紅；沒翻轉代表比較沒發生")
	}

	c2 := baseValid()
	c2.Amego.TestInvoice = "99999999"
	c2.Amego.AllowRealInvoice = false
	c2.Amego.PlatformInvoice = "99999999"
	if err := c2.Validate(); err != nil {
		t.Fatalf("跟著新基準的設定應該合法，實際：%v", err)
	}
}

func TestValidate_TaxIDsAreRequired(t *testing.T) {
	for _, tc := range []struct {
		name string
		mut  func(*Config)
		want string
	}{
		{"缺 TEST_INVOICE", func(c *Config) { c.Amego.TestInvoice = "" }, "AMEGO_TEST_INVOICE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := baseValid()
			tc.mut(c)
			err := c.Validate()
			if err == nil {
				t.Fatalf("%s 必須被擋下", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("訊息要指名 %s，實際：%v", tc.want, err)
			}
		})
	}
}

func TestValidate_PlatformInvoiceOptional_ProdCombination(t *testing.T) {
	c := baseValid()
	c.Env = "prod"
	c.Amego.AllowRealInvoice = true
	c.Amego.PlatformInvoice = ""

	if err := c.Validate(); err != nil {
		t.Fatalf("prod 的實際組合（ENV=prod ＋ AllowReal=true ＋ 平台統編為空）必須通過，實際被擋下：%v", err)
	}
}

func TestValidate_OptionalPlatformInvoiceDoesNotWeakenGuards(t *testing.T) {
	c := baseValid()
	c.Amego.PlatformInvoice = "45444444"
	c.Amego.AllowRealInvoice = false
	if err := c.Validate(); err == nil {
		t.Fatal("放寬必填後，方向 A（未開放真發票卻用正式統編）仍必須被擋下")
	}

	c = baseValid()
	c.Env = "prod"
	c.Amego.PlatformInvoice = "12345678"
	c.Amego.AllowRealInvoice = true
	if err := c.Validate(); err == nil {
		t.Fatal("放寬必填後，方向 B（開放真發票卻用測試統編）仍必須被擋下")
	}
}

func TestValidate_LookupKeyMustDifferFromMasterKey(t *testing.T) {
	c := baseValid()
	c.Encryption.LookupHMACKey = c.Encryption.MasterKey
	if err := c.Validate(); err == nil {
		t.Fatal("兩把金鑰相同必須被擋下")
	}
}

func TestValidate_LeaseMustExceedHTTPTimeout(t *testing.T) {
	c := baseValid()
	c.Schedule.IssueLeaseSeconds = 20
	err := c.Validate()
	if err == nil {
		t.Fatal("租約小於 issue timeout 必須被擋下")
	}
	if !strings.Contains(err.Error(), "INVOICE_ISSUE_LEASE_SECONDS") {
		t.Fatalf("訊息要指名變數，實際：%v", err)
	}
}

func TestValidate_MasterKeyVersionRespectsSmallintUpperBound(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version int
		wantErr bool
	}{
		{"下界 1 合法", 1, false},
		{"smallint 上限 32767 合法", 32767, false},
		{"32768 超過 smallint", 32768, true},
		{"舊上界 99999 必須被擋", 99999, true},
		{"0 不合法", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := baseValid()
			c.Encryption.MasterKeyVersion = tc.version
			err := c.Validate()
			if tc.wantErr && err == nil {
				t.Fatalf("version=%d 必須被擋下", tc.version)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("version=%d 應該合法，實際：%v", tc.version, err)
			}
		})
	}
}
