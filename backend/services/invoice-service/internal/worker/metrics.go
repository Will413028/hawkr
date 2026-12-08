package worker

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	workerNameIssue    = "op"
	workerNameOutbox   = "ob"
	workerNameDeadline = "dl"
	workerNameTrack    = "trk"
	workerNameHealth   = "hc"
	workerNameRecheck  = "rc"
	workerNameGov      = "gov"
	workerNamePDF      = "pdf"
)

var invoiceIssueResults = []string{
	"succeeded",
	"permanent_failed",
	"retry_exhausted",
	"unknown_terminal",
	"cancelled",
	"not_applicable",
	"resolved_externally",
}

var invoiceFulfillmentModes = []string{
	"AMEGO_AUTO",
	"SELLER_SELF_ISSUE",
	"PLATFORM_RECEIPT",
	"LEGACY_MANUAL",
}

var invoiceDocumentKinds = []string{"B2C", "B2B", "RECEIPT"}

type Metrics struct {
	IssueTotal *prometheus.CounterVec

	AmegoRateLimitQPS prometheus.Gauge

	IssueE2EDuration *prometheus.HistogramVec

	WorkerTickDuration *prometheus.HistogramVec

	WorkerTickInterval *prometheus.GaugeVec
}

func NewMetrics() *Metrics {
	m := &Metrics{
		IssueTotal: promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "invoice_issue_total",
			Help: "Invoice operations that left the automatic pipeline, by terminal result",
		}, []string{"result", "fulfillment_mode"}),

		AmegoRateLimitQPS: promauto.NewGauge(prometheus.GaugeOpts{
			Name: "invoice_amego_client_rate_limit_qps",
			Help: "Configured client-side rate limit toward AMEGO (the ceiling half of the quota pair)",
		}),

		IssueE2EDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name: "invoice_issue_e2e_duration_seconds",
			Help: "End-to-end issuance latency from payment instant to provider issue instant",
			Buckets: []float64{
				5, 10, 30, 60, 120, 300, 600, 1800, 3600, 7200, 21600, 86400, 172800,
			},
		}, []string{"document_kind"}),

		WorkerTickDuration: promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "invoice_worker_tick_duration_seconds",
			Help:    "Duration of one scheduler tick, per worker",
			Buckets: []float64{.05, .1, .25, .5, 1, 2, 5, 10, 30, 60, 120},
		}, []string{"worker"}),

		WorkerTickInterval: promauto.NewGaugeVec(prometheus.GaugeOpts{
			Name: "invoice_worker_tick_interval_seconds",
			Help: "Configured tick interval, per worker (the denominator for tick saturation)",
		}, []string{"worker"}),
	}
	m.preRegister()
	return m
}

func (m *Metrics) preRegister() {
	for _, result := range invoiceIssueResults {
		for _, mode := range invoiceFulfillmentModes {
			m.IssueTotal.WithLabelValues(result, mode).Add(0)
		}
	}
	for _, kind := range invoiceDocumentKinds {
		m.IssueE2EDuration.WithLabelValues(kind)
	}
	for _, w := range []string{workerNameIssue, workerNameOutbox, workerNameDeadline} {
		m.WorkerTickDuration.WithLabelValues(w)
		m.WorkerTickInterval.WithLabelValues(w).Set(0)
	}
}

func (m *Metrics) ObserveIssueResult(result, fulfillmentMode string) {
	if !containsString(invoiceIssueResults, result) {
		return
	}
	if !containsString(invoiceFulfillmentModes, fulfillmentMode) {
		return
	}
	m.IssueTotal.WithLabelValues(result, fulfillmentMode).Inc()
}

func (m *Metrics) ObserveIssueE2E(documentKind string, seconds float64) {
	if !containsString(invoiceDocumentKinds, documentKind) || seconds < 0 {
		return
	}
	m.IssueE2EDuration.WithLabelValues(documentKind).Observe(seconds)
}

func containsString(vals []string, v string) bool {
	for _, x := range vals {
		if x == v {
			return true
		}
	}
	return false
}
