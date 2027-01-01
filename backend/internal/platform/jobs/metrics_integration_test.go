//go:build integration

package jobs_test

import (
	"context"
	"maps"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/telemetry"
)

func queueReader(t *testing.T, d *db.DB) *sdkmetric.ManualReader {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	if err := jobs.RegisterQueueMetrics(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)), d, []string{"default", "media"}); err != nil {
		t.Fatal(err)
	}
	return reader
}

func queueValues(t *testing.T, reader *sdkmetric.ManualReader) map[string]float64 {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			switch data := m.Data.(type) {
			case metricdata.Gauge[int64]:
				for _, p := range data.DataPoints {
					kind, _ := p.Attributes.Value(telemetry.AttrJobKind)
					out[m.Name+"/"+kind.AsString()] = float64(p.Value)
				}
			case metricdata.Gauge[float64]:
				for _, p := range data.DataPoints {
					queue, _ := p.Attributes.Value(telemetry.AttrJobQueue)
					out[m.Name+"/"+queue.AsString()] = p.Value
				}
			}
		}
	}
	return out
}

func exec(t *testing.T, d *db.DB, sql string) {
	t.Helper()
	if _, err := d.Pool().Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}

func TestQueueMetricsReportZeroWithoutRows(t *testing.T) {
	t.Parallel()
	got := queueValues(t, queueReader(t, migrated(t)))
	want := map[string]float64{
		telemetry.JobsDiscarded.Name + "/":        0,
		telemetry.JobsRetryable.Name + "/":        0,
		telemetry.JobsOldestAge.Name + "/default": 0,
		telemetry.JobsOldestAge.Name + "/media":   0,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("got %v，預期 %v", got, want)
	}
}

func TestQueueMetricsCountJobsByState(t *testing.T) {
	t.Parallel()
	d := migrated(t)
	reader := queueReader(t, d)
	exec(t, d, `
INSERT INTO river.river_job (state, attempt, max_attempts, attempted_at, finalized_at, kind, args, queue, errors)
VALUES ('discarded', 3, 3, now() - interval '1 hour', now(), 'test_rescued', '{}', 'default',
	ARRAY[jsonb_build_object('at', now(), 'attempt', 3, 'error', 'Stuck job rescued by Rescuer', 'trace', 'TODO')])`)
	exec(t, d, `
INSERT INTO river.river_job (state, attempt, max_attempts, kind, args, queue, scheduled_at)
VALUES ('retryable', 1, 3, 'test_retry', '{}', 'default', now() - interval '3 hours'),
	('retryable', 1, 3, 'test_retry', '{}', 'default', now() + interval '1 hour'),
	('available', 0, 3, 'test_wait', '{}', 'default', now() - interval '20 minutes'),
	('available', 0, 3, 'test_wait', '{}', 'default', now() - interval '5 minutes'),
	('available', 0, 3, 'test_wait', '{}', 'media', now() + interval '1 hour'),
	('scheduled', 0, 3, 'test_wait', '{}', 'media', now() - interval '2 hours')`)

	got := queueValues(t, reader)

	age := got[telemetry.JobsOldestAge.Name+"/default"]
	if age < 20*60 || age > 21*60 {
		t.Errorf("default 最老等待 = %v 秒，預期約 1200", age)
	}
	delete(got, telemetry.JobsOldestAge.Name+"/default")
	want := map[string]float64{
		telemetry.JobsDiscarded.Name + "/test_rescued": 1,
		telemetry.JobsRetryable.Name + "/test_retry":   2,
		telemetry.JobsOldestAge.Name + "/media":        0,
	}
	if !maps.Equal(got, want) {
		t.Fatalf("got %v，預期 %v", got, want)
	}
}

func TestQueueMetricsReturnTheErrorAndNoStaleValues(t *testing.T) {
	t.Parallel()
	d := migrated(t)
	reader := queueReader(t, d)
	queueValues(t, reader)
	exec(t, d, "ALTER TABLE river.river_job RENAME TO river_job_gone")

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err == nil {
		t.Fatal("查詢失敗要回傳錯誤")
	}
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			t.Errorf("查詢失敗時仍回報了 %s：%+v", m.Name, m.Data)
		}
	}
}
