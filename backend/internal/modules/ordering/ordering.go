package ordering

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/calendar"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/read"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type CalendarLoader = calendar.Loader

type Deps struct {
	DB       *db.DB
	Calendar CalendarLoader
	Now      func() time.Time
	Logger   *slog.Logger
}

type Module struct {
	calendar *calendar.Service
	read     *read.Service
}

func New(d Deps) *Module {
	if d.DB == nil {
		panic("ordering: missing dependency DB")
	}
	if d.Calendar == nil {
		panic("ordering: missing dependency Calendar")
	}
	if d.Now == nil {
		panic("ordering: missing dependency Now")
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{
		calendar: calendar.New(calendar.Deps{Calendar: d.Calendar, Now: d.Now, Logger: d.Logger}),
		read:     read.New(read.Deps{DB: d.DB}),
	}
}

func (m *Module) OwnsOrder(ctx context.Context, orderNo string) (bool, error) {
	return m.read.OwnsOrder(ctx, orderNo)
}

func (m *Module) CheckCalendarCoverage(ctx context.Context) error {
	return m.calendar.CheckCoverage(ctx)
}

func (m *Module) AddWorkers(workers *river.Workers) {
	calendar.AddWorkers(workers, m.calendar)
}

func (m *Module) PeriodicJobs() []*river.PeriodicJob {
	return calendar.PeriodicJobs()
}
