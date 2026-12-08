package bizcalendar

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "bizcalendar"

const AuditTargetType = "holiday_calendar"

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Store struct {
	db    *db.DB
	audit *adminaudit.Log
	bus   *events.Bus
}

type CalendarImported struct {
	Year int
}

func New(d *db.DB, audit *adminaudit.Log, bus *events.Bus) *Store {
	if d == nil || audit == nil || bus == nil {
		panic("bizcalendar: missing dependency")
	}
	return &Store{db: d, audit: audit, bus: bus}
}

type ImportResult struct {
	Year int

	DayCount     int
	HolidayCount int

	ReplacedDayCount int
}

const (
	upsertSQL = `WITH up AS (
INSERT INTO bizcalendar.days (day, holiday, note)
SELECT t.day, t.holiday, t.note FROM unnest($1::date[], $2::boolean[], $3::text[]) AS t(day, holiday, note) ORDER BY t.day
ON CONFLICT (day) DO UPDATE SET holiday = EXCLUDED.holiday, note = EXCLUDED.note
RETURNING (xmax <> 0) AS replaced)
SELECT count(*) FILTER (WHERE replaced) FROM up`
)

func importColumns(days []Day) (dates []time.Time, holidays []bool, notes []string) {
	sorted := slices.SortedFunc(slices.Values(days), func(a, b Day) int { return a.Date.Compare(b.Date) })
	dates = make([]time.Time, len(sorted))
	holidays = make([]bool, len(sorted))
	notes = make([]string, len(sorted))
	for i, d := range sorted {
		dates[i], holidays[i], notes[i] = d.Date, d.Holiday, d.Note
	}
	return dates, holidays, notes
}

func (s *Store) Import(ctx context.Context, actor adminaudit.Actor, year int, content string) (ImportResult, error) {
	days, err := ParseOfficeCalendar(year, content)
	if err != nil {
		return ImportResult{}, err
	}
	dates, holidays, notes := importColumns(days)
	res := ImportResult{Year: year, DayCount: len(days)}
	for _, d := range days {
		if d.Holiday {
			res.HolidayCount++
		}
	}
	err = s.db.InTx(ctx, func(ctx context.Context) error {
		conn := s.db.Conn(ctx)
		if err := conn.QueryRow(ctx, upsertSQL, dates, holidays, notes).Scan(&res.ReplacedDayCount); err != nil {
			return fmt.Errorf("bizcalendar: import year: %w", err)
		}
		if err := s.audit.Record(ctx, adminaudit.Entry{
			Actor: actor, TargetType: AuditTargetType, TargetID: fmt.Sprint(year),
			Detail: map[string]any{"days": res.DayCount, "holidays": res.HolidayCount, "replaced_days": res.ReplacedDayCount},
		}); err != nil {
			return err
		}
		return events.Publish(ctx, s.bus, CalendarImported{Year: year})
	})
	if err != nil {
		return ImportResult{}, err
	}
	return res, nil
}

const loadSQL = `SELECT day, holiday, note FROM bizcalendar.days ORDER BY day`

func (s *Store) Load(ctx context.Context) (*Calendar, error) {
	rows, err := s.db.Conn(ctx).Query(ctx, loadSQL)
	if err != nil {
		return nil, fmt.Errorf("bizcalendar: load: %w", err)
	}
	days, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Day, error) {
		var d Day
		err := r.Scan(&d.Date, &d.Holiday, &d.Note)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("bizcalendar: load: %w", err)
	}
	return NewCalendar(days)
}
