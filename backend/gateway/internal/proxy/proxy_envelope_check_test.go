package proxy

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteUpstreamFailureEnvelope_ShapeAndEscaping(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/app/whatever", nil)
	writeUpstreamFailureEnvelope(w, r, FailClientFacing, errors.New(`dial tcp "10.0.0.1:9999": refused`))

	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("回應不是合法 JSON（err 內的雙引號未 escape）：%v；body=%s", err, w.Body.String())
	}
	if _, leaked := body["msg"]; leaked {
		t.Errorf("仍使用 msg 欄名（契約只有 message）；body=%v", body)
	}
	if _, ok := body["message"].(string); !ok {
		t.Errorf("缺少 message；body=%v", body)
	}
	if body["code"] != float64(424) {
		t.Errorf("code = %v, want 424（鏡射 HTTP status）", body["code"])
	}
}

func TestWriteUpstreamFailureEnvelope_DoesNotLeakUpstreamError(t *testing.T) {
	for _, status := range []UpstreamFailureStatus{FailClientFacing} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/app/invoices/documents/1", nil)
		writeUpstreamFailureEnvelope(w, r, status,
			errors.New(`dial tcp 10.42.7.13:9936: connect: connection refused`))

		raw := w.Body.String()
		for _, secret := range []string{"10.42.7.13", "9936", "dial tcp", "connection refused"} {
			if strings.Contains(raw, secret) {
				t.Errorf("status=%d 的回應 body 洩漏上游錯誤內容 %q —— 這句會直接顯示在使用者畫面上；"+
					"err 只准進 log，body 用固定文案。body=%s", int(status), secret, raw)
			}
		}
		var body struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("回應不是合法 JSON：%v", err)
		}
		if body.Message != upstreamFailureMessage {
			t.Errorf("status=%d 的 message = %q, want 固定文案 %q", int(status), body.Message, upstreamFailureMessage)
		}
	}
}

func TestUpstreamFailureStatus_ByConsumerClass(t *testing.T) {
	cases := []struct {
		name       string
		status     UpstreamFailureStatus
		wantStatus int
	}{
		{"client-facing（web/admin/App）→ 424，避開 Cloudflare 換 body", FailClientFacing, http.StatusFailedDependency},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodPost, "/whatever", nil)
			writeUpstreamFailureEnvelope(w, r, tc.status, errors.New("boom"))

			if w.Code != tc.wantStatus {
				t.Fatalf("HTTP status = %d, want %d", w.Code, tc.wantStatus)
			}
			var body map[string]interface{}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatalf("回應不是合法 JSON：%v；body=%s", err, w.Body.String())
			}
			if body["code"] != float64(tc.wantStatus) {
				t.Errorf("envelope code = %v, want %d（鏡射 HTTP status）", body["code"], tc.wantStatus)
			}
		})
	}
}

func TestFailClientFacing_IsClientErrorStatus(t *testing.T) {
	if FailClientFacing < 400 || FailClientFacing > 499 {
		t.Fatalf("FailClientFacing = %d，必須是 4xx：origin 回 5xx 時 Cloudflare 會把 body "+
			"換成自己的錯誤頁，前端拿不到 envelope", int(FailClientFacing))
	}
}

func TestWriteUpstreamFailureEnvelope_TraceID(t *testing.T) {
	t.Run("from response header (TracingMiddleware)", func(t *testing.T) {
		w := httptest.NewRecorder()
		w.Header().Set("x-trace-id", "resp-trace-1")
		r := httptest.NewRequest(http.MethodGet, "/api/v1/app/whatever", nil)
		r.Header.Set("x-trace-id", "req-trace-1")
		writeUpstreamFailureEnvelope(w, r, FailClientFacing, errors.New("boom"))

		var body map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("回應不是合法 JSON：%v", err)
		}
		if body["traceId"] != "resp-trace-1" {
			t.Errorf("traceId = %v, want resp-trace-1", body["traceId"])
		}
	})

	t.Run("fallback to request header", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/app/whatever", nil)
		r.Header.Set("x-trace-id", "req-trace-2")
		writeUpstreamFailureEnvelope(w, r, FailClientFacing, errors.New("boom"))

		var body map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("回應不是合法 JSON：%v", err)
		}
		if body["traceId"] != "req-trace-2" {
			t.Errorf("traceId = %v, want req-trace-2", body["traceId"])
		}
	})

	t.Run("absent when unknown", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/app/whatever", nil)
		writeUpstreamFailureEnvelope(w, r, FailClientFacing, errors.New("boom"))

		var body map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("回應不是合法 JSON：%v", err)
		}
		if _, present := body["traceId"]; present {
			t.Errorf("取不到 traceId 時不應輸出該欄位；body=%v", body)
		}
	})
}
