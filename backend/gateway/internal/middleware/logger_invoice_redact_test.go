package middleware

import "testing"

func TestInvoiceCredentials_ForcedRedactBeatsAllowlist(t *testing.T) {
	escapeHatch := map[string]struct{}{"appkey": {}, "carrierid": {}}
	for _, k := range []string{"appkey", "carrierid"} {
		t.Run(k, func(t *testing.T) {
			if !isSensitiveKey(k) {
				t.Fatalf("%q 必須在 forced-redact 清單內", k)
			}
			if !shouldRedact(k) {
				t.Fatalf("%q 必須被遮", k)
			}
			if !shouldRedact(k, escapeHatch) {
				t.Fatalf("%q 被 escape hatch 放行了——forced-redact 沒有勝過 allowlist", k)
			}
		})
	}
}

func TestAppKeyIsNotCoveredByApiKey(t *testing.T) {
	if normalizeKey("appKey") == normalizeKey("apiKey") {
		t.Fatal("appKey 與 apiKey 若正規化後相等，本測試的前提就不成立了")
	}
	if isSensitiveKey("apikey") && !isSensitiveKey("appkey") {
		t.Fatal(`"apikey" 在清單內但 "appkey" 不在——這正是設計書指出的涵蓋不到`)
	}
}

func TestInvoiceCredentials_BodyAndQueryUseTheSameDecision(t *testing.T) {
	const R = `"[REDACTED]"`
	bodyCases := []struct{ in, want string }{
		{`{"appKey":"AbCdEfGhIjKlMnOpQrSt"}`, `{"appKey":` + R + `}`},
		{`{"app_key":"AbCdEfGhIjKlMnOpQrSt"}`, `{"app_key":` + R + `}`},
		{`{"carrierId":"/ABC+123"}`, `{"carrierId":` + R + `}`},
		{`{"credential":{"appKey":"AbCdEfGhIjKlMnOpQrSt"}}`, `{"credential":{"appKey":` + R + `}}`},
	}
	for _, c := range bodyCases {
		if got := redactBody([]byte(c.in)); got != c.want {
			t.Fatalf("redactBody(%s)\n  got  %s\n  want %s", c.in, got, c.want)
		}
	}
	queryCases := []struct{ in, want string }{
		{"carrier_id=%2FABC%2B123", "carrier_id=" + R},
		{"carrierId=%2FABC%2B123", "carrierId=" + R},
		{"appKey=AbCdEfGhIjKlMnOpQrSt", "appKey=" + R},
		{"page=1&carrier_id=x&size=20", "page=1&carrier_id=" + R + "&size=20"},
	}
	for _, c := range queryCases {
		if got := redactQuery(c.in); got != c.want {
			t.Fatalf("redactQuery(%q)\n  got  %s\n  want %s", c.in, got, c.want)
		}
	}
}

func TestInvoiceBusinessKeysNotForcedRedacted(t *testing.T) {
	for _, k := range []string{"invoiceno", "documentid", "orderno", "merchantordernumber"} {
		if isSensitiveKey(k) {
			t.Fatalf("%q 不該進 forced-redact 清單（它不是憑證也不是 PII）", k)
		}
	}
}
