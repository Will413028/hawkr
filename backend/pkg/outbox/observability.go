package outbox

import (
	"context"
	"fmt"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type MonitorRepo interface {
	CountPending(ctx context.Context) (int, error)

	OldestPendingAge(ctx context.Context, now time.Time) (age time.Duration, ok bool, err error)

	DeleteDoneBefore(ctx context.Context, cutoff time.Time, limit int) (deleted int, err error)
}

type Metrics struct {
	pending       prometheus.Gauge
	oldestAge     prometheus.Gauge
	failed        prometheus.Counter
	attemptFailed *prometheus.CounterVec
}

func NewMetrics(outboxName string) *Metrics {
	labels := prometheus.Labels{"outbox_name": outboxName}
	return &Metrics{
		pending: promauto.NewGauge(prometheus.GaugeOpts{
			Name:        "outbox_pending_rows",
			Help:        "Current count of pending outbox rows",
			ConstLabels: labels,
		}),
		oldestAge: promauto.NewGauge(prometheus.GaugeOpts{
			Name:        "outbox_oldest_pending_age_seconds",
			Help:        "Age in seconds of the oldest pending outbox row (0 when none pending)",
			ConstLabels: labels,
		}),
		failed: promauto.NewCounter(prometheus.CounterOpts{
			Name:        "outbox_failed_total",
			Help:        "Cumulative count of outbox rows reaching a terminal failed state",
			ConstLabels: labels,
		}),
		attemptFailed: promauto.NewCounterVec(prometheus.CounterOpts{
			Name:        "outbox_attempt_failed_total",
			Help:        "Cumulative count of failed outbox attempts (any cause, terminal or retried), labeled by cause",
			ConstLabels: labels,
		}, []string{"cause"}),
	}
}

func (m *Metrics) FailedTotal() prometheus.Counter { return m.failed }

func (m *Metrics) AttemptFailedTotal(cause string) prometheus.Counter {
	return m.attemptFailed.WithLabelValues(cause)
}

func (m *Metrics) Refresh(ctx context.Context, repo MonitorRepo, now time.Time) error {
	count, err := repo.CountPending(ctx)
	if err != nil {
		return fmt.Errorf("count pending: %w", err)
	}
	m.pending.Set(float64(count))

	age, ok, err := repo.OldestPendingAge(ctx, now)
	if err != nil {
		return fmt.Errorf("oldest pending age: %w", err)
	}
	if !ok {
		m.oldestAge.Set(0)
		return nil
	}
	m.oldestAge.Set(age.Seconds())
	return nil
}

func CleanupDone(ctx context.Context, repo MonitorRepo, now time.Time, retention time.Duration, batchLimit int) (int, error) {
	return repo.DeleteDoneBefore(ctx, now.Add(-retention), batchLimit)
}
