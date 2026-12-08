package amego

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var metricsOwnedHere = []string{
	"invoice_amego_request_duration_seconds",
	"invoice_amego_response_code_total",
	"invoice_amego_rate_limited_total",
	"invoice_audit_write_failed_total",
}

func TestAmegoMetricsArePreRegistered(t *testing.T) {
	if len(metricsOwnedHere) == 0 {
		t.Fatal("清單是空的 —— 這支測試會恆綠")
	}
	body := scrapeAmegoMetrics(t)
	for _, name := range metricsOwnedHere {
		if !strings.Contains(body, "# HELP "+name+" ") {
			t.Errorf("/metrics 缺少 %s —— 對應的告警規則永遠不會 fire", name)
		}
	}
}

func TestAmegoMetricsPreExpandEveryEndpoint(t *testing.T) {
	body := scrapeAmegoMetrics(t)
	eps := observedEndpoints()
	if len(eps) == 0 {
		t.Fatal("Endpoints() 是空的 —— 前提壞了")
	}
	for _, ep := range eps {
		want := `invoice_amego_response_code_total{code="0",endpoint="` + ep + `"} `
		if !strings.Contains(body, want) {
			t.Errorf("/metrics 缺少預先展開的序列：%s", want)
		}
	}
	for _, src := range []string{rateLimitSourceAMEGO, rateLimitSourceLocal} {
		if !strings.Contains(body, `invoice_amego_rate_limited_total{source="`+src+`"} `) {
			t.Errorf("/metrics 缺少 source=%s 的序列", src)
		}
	}
}

func TestOutcomeForSeparatesBizFromTransport(t *testing.T) {
	cases := []struct {
		kind string
		want string
	}{
		{ErrorKindProvider, outcomeBizError},
		{ErrorKindTimeout, outcomeTimeout},
		{ErrorKindConn, outcomeTransportError},
		{ErrorKindDecode, outcomeTransportError},
		{"", outcomeTransportError},
	}
	for _, c := range cases {
		if got := outcomeFor(&APIError{Kind: c.kind}); got != c.want {
			t.Errorf("outcomeFor(Kind=%q) = %q, want %q", c.kind, got, c.want)
		}
	}
	if len(amegoOutcomes) != 4 {
		t.Errorf("outcome 值域有 %d 值，§8.2.3 M2 是 4 值", len(amegoOutcomes))
	}
}

func TestDoObservesEveryCall(t *testing.T) {
	codeSeries := `invoice_amego_response_code_total{code="0",endpoint="` + EndpointIssue + `"}`
	durSeries := `invoice_amego_request_duration_seconds_count{endpoint="` + EndpointIssue + `",outcome="ok"}`
	codeBefore := counterValue(t, codeSeries)
	durBefore := counterValue(t, durSeries)

	h := newHarness(t, Options{AllowRealInvoice: true}, okJSON(`{"code":0,"msg":"","invoice_number":"AA00000001","random_number":"1234","invoice_time":1787578776}`))
	_, _ = h.client.IssueInvoice(context.Background(), testCred(realInvoiceBAN), sampleIssueRequest())

	if after := counterValue(t, codeSeries); after != codeBefore+1 {
		t.Errorf("M3 %s = %v, want %v —— 一次真的往返沒有留下計數", codeSeries, after, codeBefore+1)
	}
	if after := counterValue(t, durSeries); after != durBefore+1 {
		t.Errorf("M2 %s = %v, want %v —— SLO-4 的分子與分母都來自它", durSeries, after, durBefore+1)
	}
}

func TestServerTimeIsOutsideTheObservationWindow(t *testing.T) {
	for _, ep := range observedEndpoints() {
		if ep == EndpointServerTime {
			t.Fatal("EndpointServerTime 進了 observedEndpoints()，但它不經過 do()")
		}
	}
	body := scrapeAmegoMetrics(t)
	if strings.Contains(body, `invoice_amego_response_code_total{code="0",endpoint="`+EndpointServerTime+`"}`) {
		t.Error("/json/time 有預先展開的序列，但沒有任何東西會觀測它 —— 恆為 0 會被讀成「一切正常」")
	}
}

func TestCode21ObservesAmegoRateLimited(t *testing.T) {
	before := counterValue(t, `invoice_amego_rate_limited_total{source="amego"}`)
	bizBefore := counterValue(t,
		`invoice_amego_request_duration_seconds_count{endpoint="`+EndpointIssue+`",outcome="biz_error"}`)

	h := newHarness(t, Options{AllowRealInvoice: true, RateLimitQPS: 100}, okJSON(`{"code":21,"msg":"人數過多"}`))
	if _, err := h.client.IssueInvoice(context.Background(), testCred(realInvoiceBAN), sampleIssueRequest()); err == nil {
		t.Fatal("code 21 應回錯")
	}

	if after := counterValue(t, `invoice_amego_rate_limited_total{source="amego"}`); after != before+1 {
		t.Errorf("M4 source=amego = %v, want %v —— 對方觸頂是唯一能觀測到的限速訊號", after, before+1)
	}
	if after := counterValue(t,
		`invoice_amego_request_duration_seconds_count{endpoint="`+EndpointIssue+`",outcome="biz_error"}`); after != bizBefore+1 {
		t.Errorf("code 21 的 outcome 不是 biz_error（%v → %v）—— 往返成功了，記成傳輸失敗會把 SLO-4 算錯",
			bizBefore, after)
	}
}

func TestObserveAuditWriteFailedIncrements(t *testing.T) {
	before := counterValue(t, "invoice_audit_write_failed_total")
	ObserveAuditWriteFailed()
	if after := counterValue(t, "invoice_audit_write_failed_total"); after != before+1 {
		t.Errorf("invoice_audit_write_failed_total = %v, want %v", after, before+1)
	}
}

func scrapeAmegoMetrics(t *testing.T) string {
	t.Helper()
	rec := httptest.NewRecorder()
	promhttp.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics 回 %d", rec.Code)
	}
	return rec.Body.String()
}

func counterValue(t *testing.T, series string) float64 {
	t.Helper()
	for _, line := range strings.Split(scrapeAmegoMetrics(t), "\n") {
		rest, ok := strings.CutPrefix(line, series+" ")
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(rest), 64)
		if err != nil {
			t.Fatalf("解析 %q 的值失敗：%v", series, err)
		}
		return v
	}
	return 0
}
