package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

var errConfigAccepted = errors.New("config accepted")

func baseRoleEnv() map[string]string {
	key := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	return map[string]string{
		"DATABASE_URL":               "postgres://unused.invalid/hawkr",
		"KYC_HASH_KEYS":              "test1:" + key,
		"MEDIA_ORIGIN":               "https://media.example.test",
		"PUBLIC_WEB_ORIGIN":          "https://web.example.test",
		"GATEWAY_URL":                "http://127.0.0.1:9900",
		"LEGACY_GRPC_ADDR":           "127.0.0.1:0",
		"MEDIA_STORAGE":              "s3compat",
		"MEDIA_S3_ENDPOINT":          "http://127.0.0.1:9000",
		"MEDIA_S3_REGION":            "test",
		"MEDIA_S3_BUCKET":            "media",
		"MEDIA_S3_ACCESS_KEY_ID":     "id",
		"MEDIA_S3_SECRET_ACCESS_KEY": "secret",
		"MEDIA_KEKS":                 "test1:" + key,
	}
}

func deployedProviderEnv(t *testing.T) map[string]string {
	t.Helper()
	pemKey, err := os.ReadFile(writeDevKey(t))
	if err != nil {
		t.Fatal(err)
	}
	account, err := json.Marshal(map[string]string{ //nolint:gosec // G101：假的設定值，不是憑證
		"type": "service_account", "project_id": "p", "private_key": string(pemKey),
		"client_email": "push@p.iam.gserviceaccount.com", "token_uri": "https://oauth2.googleapis.com/token",
	})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"FCM_PROJECT_ID": "p", "FCM_SERVICE_ACCOUNT_JSON": string(account),
		"RESEND_API_KEY": "k", "RESEND_FROM": "Hawkr <noreply@mail.example>",
		"EMAIL_SUPPRESSION_HMAC_KEY":  strings.Repeat("a", 32),
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://127.0.0.1:4318",
	}
}

func accessEnv() map[string]string {
	return map[string]string{"CF_ACCESS_TEAM_DOMAIN": "https://team.cloudflareaccess.com", "CF_ACCESS_ADMIN_AUD": "aud"}
}

func mergeEnv(parts ...map[string]string) map[string]string {
	m := map[string]string{}
	for _, p := range parts {
		maps.Copy(m, p)
	}
	return m
}

func stubbedOptions(env map[string]string) appOptions {
	options := productionAppOptions(config.FromMap(env))
	options.logger = slog.New(slog.DiscardHandler)
	options.openDB = func(context.Context, db.Config) (*db.DB, error) { return nil, errConfigAccepted }
	return options
}

func TestServeStartupByDevMode(t *testing.T) {
	keyFile := map[string]string{"DEV_AUTH_KEY_FILE": writeDevKey(t)}
	devOn := map[string]string{"HAWKR_DEV": "1"}
	originSecret := map[string]string{"ORIGIN_AUTH_SECRET": "origin-secret"}
	providers := deployedProviderEnv(t)
	for name, tc := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"開 dev＋dev 金鑰可啟動":                      {env: mergeEnv(devOn, keyFile)},
		"沒開 dev＋Access＋ORIGIN_AUTH_SECRET 可啟動": {env: mergeEnv(accessEnv(), originSecret, providers)},
		"沒開 dev＋dev 金鑰失敗": {
			env:  mergeEnv(keyFile, originSecret, providers),
			want: []string{"DEV_AUTH_KEY_FILE 只能在 dev 環境使用"},
		},
		"沒開 dev＋dev 金鑰＋Access 失敗": {
			env:  mergeEnv(keyFile, accessEnv(), originSecret, providers),
			want: []string{"DEV_AUTH_KEY_FILE 只能在 dev 環境使用"},
		},
		"開 dev＋Access 失敗": {
			env:  mergeEnv(devOn, accessEnv(), providers),
			want: []string{"HAWKR_DEV=1 不能與 Cloudflare Access 設定同時使用"},
		},
		"開 dev＋dev 金鑰＋Access 失敗": {
			env:  mergeEnv(devOn, keyFile, accessEnv(), providers),
			want: []string{"HAWKR_DEV=1 不能與 Cloudflare Access 設定同時使用"},
		},
		"沒開 dev＋Access＋沒有 ORIGIN_AUTH_SECRET 失敗": {
			env:  mergeEnv(accessEnv(), providers),
			want: []string{"缺少必填的環境變數 ORIGIN_AUTH_SECRET"},
		},
		"沒開 dev＋沒有 Access 失敗": {
			env:  mergeEnv(originSecret, providers),
			want: []string{"缺少必填的環境變數 CF_ACCESS_TEAM_DOMAIN", "缺少必填的環境變數 CF_ACCESS_ADMIN_AUD"},
		},
		"沒開 dev＋什麼都沒設失敗": {
			env: map[string]string{},
			want: []string{
				"缺少必填的環境變數 CF_ACCESS_TEAM_DOMAIN", "缺少必填的環境變數 CF_ACCESS_ADMIN_AUD",
				"缺少必填的環境變數 ORIGIN_AUTH_SECRET",
			},
		},
		"HAWKR_DEV=true 失敗": {
			env:  mergeEnv(map[string]string{"HAWKR_DEV": "true"}, accessEnv(), originSecret, providers),
			want: []string{"HAWKR_DEV 只接受 1"},
		},
		"HAWKR_DEV=0 失敗": {
			env:  mergeEnv(map[string]string{"HAWKR_DEV": "0"}, accessEnv(), originSecret, providers),
			want: []string{"HAWKR_DEV 只接受 1"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := buildServeApp(t.Context(), stubbedOptions(mergeEnv(baseRoleEnv(), tc.env)))
			assertStartup(t, err, tc.want)
		})
	}
}

func TestWorkerStartupByDevMode(t *testing.T) {
	keyFile := map[string]string{"DEV_AUTH_KEY_FILE": writeDevKey(t)}
	providers := deployedProviderEnv(t)
	for name, tc := range map[string]struct {
		env  map[string]string
		want []string
	}{
		"開 dev＋dev 金鑰可啟動":                        {env: mergeEnv(map[string]string{"HAWKR_DEV": "1"}, keyFile)},
		"沒開 dev 不需要 Access 與 ORIGIN_AUTH_SECRET": {env: providers},
		"沒開 dev＋dev 金鑰失敗": {
			env:  mergeEnv(keyFile, providers),
			want: []string{"DEV_AUTH_KEY_FILE 只能在 dev 環境使用"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := buildWorkerApp(t.Context(), stubbedOptions(mergeEnv(baseRoleEnv(), tc.env)))
			assertStartup(t, err, tc.want)
		})
	}
}

func assertStartup(t *testing.T, err error, want []string) {
	t.Helper()
	if len(want) == 0 {
		if !errors.Is(err, errConfigAccepted) {
			t.Fatalf("設定應該通過：%v", err)
		}
		return
	}
	if err == nil || errors.Is(err, errConfigAccepted) {
		t.Fatalf("啟動必須失敗：%v", err)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("err = %v，預期含 %q", err, w)
		}
	}
}

func TestFakesNeedTheDevSwitch(t *testing.T) {
	keyFile := map[string]string{"DEV_AUTH_KEY_FILE": writeDevKey(t)}
	fake := map[string]string{"PAYMENT_PROVIDER": "fake"}
	for name, env := range map[string]map[string]string{
		"什麼都沒設":           {},
		"只有 dev 金鑰":       keyFile,
		"HAWKR_DEV=true":  {"HAWKR_DEV": "true"},
		"開 dev＋Access 設定": mergeEnv(map[string]string{"HAWKR_DEV": "1"}, accessEnv()),
	} {
		t.Run(name, func(t *testing.T) {
			if p, err := readPaymentWith(mergeEnv(fake, env)); p != nil || err == nil {
				t.Errorf("fake 金流不能選到：%v %v", p, err)
			}
			p, err := readProviders(env)
			if p.push != nil || p.mail != nil || p.suppression.Current != nil || err == nil {
				t.Errorf("通知替身不能選到：%+v %v", p, err)
			}
		})
	}
	on := map[string]string{"HAWKR_DEV": "1"}
	if p, err := readPaymentWith(mergeEnv(fake, on)); p == nil || err != nil {
		t.Errorf("開 dev 可選 fake 金流：%v %v", p, err)
	}
	if p, err := readProviders(on); p.push == nil || p.mail == nil || err != nil {
		t.Errorf("開 dev 可選通知替身：%+v %v", p, err)
	}
}

func TestTelemetryEndpointIsRequiredOutsideDev(t *testing.T) {
	deployed := mergeEnv(baseRoleEnv(), accessEnv(), map[string]string{"ORIGIN_AUTH_SECRET": "origin-secret"}, deployedProviderEnv(t))
	for name, tc := range map[string]struct {
		endpoint string
		want     []string
	}{
		"沒設端點":   {want: []string{"缺少必填的環境變數 OTEL_EXPORTER_OTLP_ENDPOINT"}},
		"不是 URL": {endpoint: "alloy:4318", want: []string{"環境變數 OTEL_EXPORTER_OTLP_ENDPOINT 必須是"}},
	} {
		t.Run(name, func(t *testing.T) {
			env := mergeEnv(deployed, map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": tc.endpoint})
			_, serveErr := buildServeApp(t.Context(), stubbedOptions(env))
			assertStartup(t, serveErr, tc.want)
			_, workerErr := buildWorkerApp(t.Context(), stubbedOptions(env))
			assertStartup(t, workerErr, tc.want)
		})
	}
}
