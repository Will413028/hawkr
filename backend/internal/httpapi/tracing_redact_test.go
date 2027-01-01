package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestTracingRedactsSecureUploadToken(t *testing.T) {
	const token = "SECRETTOKEN123"
	for _, path := range []string{
		"/api/files/secure_uploads/" + token + "/chunks/0?x=1",
		"/api/files/secure_uploads/" + token,
		"/api/files/secure_uploads//" + token + "/chunks/0",
		"/api//files/secure_uploads/" + token,
		"/api/files/delegated/secure_uploads/" + token + "/chunks/0",
	} {
		rec := tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
		var seen string
		h := withTracing(tp, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			seen = r.URL.RequestURI()
		}))
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, path, nil)
		h.ServeHTTP(httptest.NewRecorder(), req)
		if seen != path {
			t.Errorf("內層看到 %q，預期 %q", seen, path)
		}
		spans := rec.Ended()
		if len(spans) == 0 {
			t.Fatal("沒有 span")
		}
		for _, s := range spans {
			if strings.Contains(s.Name(), token) {
				t.Errorf("span 名稱含 token：%q", s.Name())
			}
			for _, kv := range s.Attributes() {
				if strings.Contains(kv.Value.String(), token) {
					t.Errorf("屬性 %s 含 token：%s", kv.Key, kv.Value.String())
				}
			}
		}
	}
}

func TestTracingLeavesTheQueryOut(t *testing.T) {
	const secret = "SECRETCODE123"
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	path := "/api/auth/google/callback?code=" + secret + "&state=" + secret
	var seen string
	h := withTracing(tp, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.URL.RequestURI()
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	if seen != path {
		t.Errorf("內層看到 %q，預期 %q", seen, path)
	}
	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("span = %d，預期 1", len(spans))
	}
	if strings.Contains(spans[0].Name(), secret) {
		t.Errorf("span 名稱含授權碼：%q", spans[0].Name())
	}
	for _, kv := range spans[0].Attributes() {
		if strings.Contains(kv.Value.String(), secret) {
			t.Errorf("屬性 %s 含授權碼：%s", kv.Key, kv.Value.String())
		}
	}
}

func TestRedactedTokenPathKeepsTheRoute(t *testing.T) {
	for in, want := range map[string]string{
		"/api/files/secure_uploads/T/chunks/0":       "/api/files/secure_uploads/{token}/chunks/0",
		"/api/files/secure_uploads/T":                "/api/files/secure_uploads/{token}",
		"/api/files/secure_uploads/T/chunks/0/extra": "/api/files/secure_uploads/{redacted}",
		"/api/files/secure_uploads/T/other":          "/api/files/secure_uploads/{redacted}",
		"/api/files/delegated/secure_uploads/T":      "/api/files/{redacted}",
	} {
		if got, ok := redactedTokenPath(in); !ok || got != want {
			t.Errorf("redactedTokenPath(%q) = %q, %v，預期 %q", in, got, ok, want)
		}
	}
	if _, ok := redactedTokenPath("/api/files/admin/seller/kyc/1"); ok {
		t.Error("不是機敏上傳的路徑不該被遮")
	}
}
