package calendar

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
)

type fakeLoader struct {
	cal   *bizcalendar.Calendar
	err   error
	calls int
}

func (f *fakeLoader) Load(context.Context) (*bizcalendar.Calendar, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return f.cal, nil
}

type logRecord struct {
	level slog.Level
	msg   string
	attrs map[string]any
}

type captureHandler struct {
	mu      sync.Mutex
	records []logRecord
}

func (h *captureHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	attrs := map[string]any{}
	r.Attrs(func(a slog.Attr) bool {
		attrs[a.Key] = a.Value.Any()
		return true
	})
	h.records = append(h.records, logRecord{level: r.Level, msg: r.Message, attrs: attrs})
	return nil
}

func (h *captureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h *captureHandler) WithGroup(string) slog.Handler { return h }

func (h *captureHandler) snapshot() []logRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]logRecord, len(h.records))
	copy(out, h.records)
	return out
}

func fullYearCalendar(t *testing.T, years ...int) *bizcalendar.Calendar {
	t.Helper()
	var days []bizcalendar.Day
	for _, y := range years {
		for d := time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC); d.Year() == y; d = d.AddDate(0, 0, 1) {
			wd := d.Weekday()
			days = append(days, bizcalendar.Day{Date: d, Holiday: wd == time.Saturday || wd == time.Sunday})
		}
	}
	cal, err := bizcalendar.NewCalendar(days)
	if err != nil {
		t.Fatal(err)
	}
	return cal
}

func TestCheckCoverageSkipsBeforeDecember(t *testing.T) {
	t.Parallel()
	h := &captureHandler{}
	loader := &fakeLoader{cal: fullYearCalendar(t, 2026)}
	svc := New(Deps{
		Calendar: loader,
		Now:      func() time.Time { return time.Date(2026, time.November, 30, 15, 59, 59, 0, time.UTC) },
		Logger:   slog.New(h),
	})
	if err := svc.CheckCoverage(context.Background()); err != nil {
		t.Fatalf("CheckCoverage() error = %v", err)
	}
	if loader.calls != 0 {
		t.Fatalf("loader calls = %d, want 0 in November", loader.calls)
	}
	if recs := h.snapshot(); len(recs) != 0 {
		t.Fatalf("unexpected log records in November: %+v", recs)
	}
}

func TestCheckCoverageAlertsFromDecemberFirstWhenNextYearMissing(t *testing.T) {
	t.Parallel()
	h := &captureHandler{}
	loader := &fakeLoader{cal: fullYearCalendar(t, 2026)}
	svc := New(Deps{
		Calendar: loader,
		Now:      func() time.Time { return time.Date(2026, time.November, 30, 16, 0, 0, 0, time.UTC) },
		Logger:   slog.New(h),
	})
	if err := svc.CheckCoverage(context.Background()); err != nil {
		t.Fatalf("CheckCoverage() error = %v", err)
	}
	recs := h.snapshot()
	if len(recs) != 1 {
		t.Fatalf("got %d log records, want 1: %+v", len(recs), recs)
	}
	rec := recs[0]
	if rec.level != slog.LevelError {
		t.Fatalf("level = %v, want ERROR", rec.level)
	}
	if !strings.Contains(rec.msg, "ordering.calendar_next_year_missing") {
		t.Fatalf("msg = %q, want ordering.calendar_next_year_missing", rec.msg)
	}
	if rec.attrs["next_year"] != int64(2027) {
		t.Fatalf("next_year = %v (%T), want 2027", rec.attrs["next_year"], rec.attrs["next_year"])
	}
	if rec.attrs["ordering_calendar_next_year_missing"] != int64(1) {
		t.Fatalf("ordering_calendar_next_year_missing = %v (%T), want 1", rec.attrs["ordering_calendar_next_year_missing"], rec.attrs["ordering_calendar_next_year_missing"])
	}
}

func TestCheckCoverageSilentInDecemberWhenNextYearCovered(t *testing.T) {
	t.Parallel()
	h := &captureHandler{}
	loader := &fakeLoader{cal: fullYearCalendar(t, 2026, 2027)}
	svc := New(Deps{
		Calendar: loader,
		Now:      func() time.Time { return time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC) },
		Logger:   slog.New(h),
	})
	if err := svc.CheckCoverage(context.Background()); err != nil {
		t.Fatalf("CheckCoverage() error = %v", err)
	}
	if loader.calls != 1 {
		t.Fatalf("loader calls = %d, want 1", loader.calls)
	}
	if recs := h.snapshot(); len(recs) != 0 {
		t.Fatalf("unexpected log records when next year is covered: %+v", recs)
	}
}

func TestCheckCoveragePropagatesLoaderError(t *testing.T) {
	t.Parallel()
	want := errors.New("load failed")
	svc := New(Deps{
		Calendar: &fakeLoader{err: want},
		Now:      func() time.Time { return time.Date(2026, time.December, 15, 0, 0, 0, 0, time.UTC) },
		Logger:   slog.New(&captureHandler{}),
	})
	if err := svc.CheckCoverage(context.Background()); !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestCoverageCheckUniquenessIsPeriodWindow(t *testing.T) {
	t.Parallel()
	u := (CoverageCheckArgs{}).InsertOpts().UniqueOpts
	if u.ByPeriod != CoverageCheckInterval {
		t.Fatalf("ByPeriod = %v, want %v", u.ByPeriod, CoverageCheckInterval)
	}
	if u.ByArgs || len(u.ByState) != 0 {
		t.Fatalf("unexpected UniqueOpts: %+v", u)
	}
	pjobs := PeriodicJobs()
	if len(pjobs) != 1 {
		t.Fatalf("PeriodicJobs len = %d, want 1", len(pjobs))
	}
}

func TestRiverAcceptsInsertOpts(t *testing.T) {
	t.Parallel()
	pool, err := pgxpool.New(context.Background(), "postgres://u:p@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	c, err := river.NewClient(riverpgxv5.New(pool), &river.Config{})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Insert(context.Background(), CoverageCheckArgs{}, nil)
	if err != nil && (strings.Contains(err.Error(), "UniqueOpts") || strings.Contains(err.Error(), "InsertOpts")) {
		t.Fatalf("River rejected insert opts: %v", err)
	}
	if err == nil {
		t.Fatal("expected DB connection error")
	}
}
