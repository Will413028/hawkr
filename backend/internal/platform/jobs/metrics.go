package jobs

import (
	"context"
	"fmt"
	"slices"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/telemetry"
)

const queueMetricsTimeout = 5 * time.Second

const (
	seriesDiscarded = "discarded"
	seriesRetryable = "retryable"
	seriesOldestAge = "oldest_age"
)

const queueMetricsSQL = `
SELECT 'discarded', kind, count(*)::float8
FROM river.river_job
WHERE state = 'discarded' AND finalized_at IS NOT NULL
GROUP BY kind
UNION ALL
SELECT 'retryable', kind, count(*)::float8
FROM river.river_job
WHERE state = 'retryable'
GROUP BY kind
UNION ALL
SELECT 'oldest_age', q.name, coalesce(extract(epoch FROM now() - min(j.scheduled_at)), 0)::float8
FROM unnest($1::text[]) AS q(name)
LEFT JOIN river.river_job j ON j.state = 'available' AND j.queue = q.name AND j.scheduled_at <= now()
GROUP BY q.name`

type queueSample struct {
	series string
	label  string
	value  float64
}

func RegisterQueueMetrics(mp metric.MeterProvider, d *db.DB, queues []string) error {
	meter := mp.Meter("github.com/Will413028/hawkr/backend/internal/platform/jobs")
	discarded, err := meter.Int64ObservableGauge(telemetry.JobsDiscarded.Name, metric.WithUnit(telemetry.JobsDiscarded.Unit))
	if err != nil {
		return fmt.Errorf("jobs：建立指標 %s：%w", telemetry.JobsDiscarded.Name, err)
	}
	retryable, err := meter.Int64ObservableGauge(telemetry.JobsRetryable.Name, metric.WithUnit(telemetry.JobsRetryable.Unit))
	if err != nil {
		return fmt.Errorf("jobs：建立指標 %s：%w", telemetry.JobsRetryable.Name, err)
	}
	age, err := meter.Float64ObservableGauge(telemetry.JobsOldestAge.Name, metric.WithUnit(telemetry.JobsOldestAge.Unit))
	if err != nil {
		return fmt.Errorf("jobs：建立指標 %s：%w", telemetry.JobsOldestAge.Name, err)
	}
	queues = slices.Sorted(slices.Values(queues))
	_, err = meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		samples, err := readQueueSamples(ctx, d, queues)
		if err != nil {
			return err
		}
		found := map[string]bool{}
		for _, s := range samples {
			found[s.series] = true
			switch s.series {
			case seriesDiscarded:
				o.ObserveInt64(discarded, int64(s.value), metric.WithAttributes(attribute.String(telemetry.AttrJobKind, s.label)))
			case seriesRetryable:
				o.ObserveInt64(retryable, int64(s.value), metric.WithAttributes(attribute.String(telemetry.AttrJobKind, s.label)))
			case seriesOldestAge:
				o.ObserveFloat64(age, s.value, metric.WithAttributes(attribute.String(telemetry.AttrJobQueue, s.label)))
			}
		}
		if !found[seriesDiscarded] {
			o.ObserveInt64(discarded, 0)
		}
		if !found[seriesRetryable] {
			o.ObserveInt64(retryable, 0)
		}
		return nil
	}, discarded, retryable, age)
	if err != nil {
		return fmt.Errorf("jobs：註冊佇列指標：%w", err)
	}
	return nil
}

func readQueueSamples(ctx context.Context, d *db.DB, queues []string) ([]queueSample, error) {
	ctx, cancel := context.WithTimeout(ctx, queueMetricsTimeout)
	defer cancel()
	rows, err := d.Pool().Query(ctx, queueMetricsSQL, queues)
	if err != nil {
		return nil, fmt.Errorf("jobs：讀佇列指標：%w", err)
	}
	defer rows.Close()
	var out []queueSample
	for rows.Next() {
		var s queueSample
		if err := rows.Scan(&s.series, &s.label, &s.value); err != nil {
			return nil, fmt.Errorf("jobs：讀佇列指標：%w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("jobs：讀佇列指標：%w", err)
	}
	return out, nil
}
