package social

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/post"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/stats"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type RecounterDeps struct {
	DB     *db.DB
	Events *events.Bus
	Jobs   *jobs.Client
	Stores *seller.Reader
	Now    func() time.Time
	Logger *slog.Logger
}

type Recounter struct{ stats *stats.Service }

func NewRecounter(d RecounterDeps) *Recounter {
	required.Deps("social.NewRecounter", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Jobs": d.Jobs == nil, "Stores": d.Stores == nil, "Now": d.Now == nil})
	required.Deps("social.NewRecounter", map[string]bool{"Logger": d.Logger == nil})
	return &Recounter{stats: stats.New(stats.Deps{
		DB: d.DB, Logger: d.Logger, Now: d.Now,
		Cache:  readcache.Cache{Jobs: d.Jobs, Stores: d.Stores},
		Cancel: schedule.Canceler{DB: d.DB, Events: d.Events},
	})}
}

func (r *Recounter) RecountAll(ctx context.Context) (RecountReport, error) {
	return r.stats.RecountAll(ctx)
}

type ScheduleCancelerDeps struct {
	Logger *slog.Logger

	DB     *db.DB
	Events *events.Bus
	Now    func() time.Time
}

type ScheduleCanceler struct {
	cancel schedule.Canceler
	post   *post.Service
	now    func() time.Time
}

func NewScheduleCanceler(d ScheduleCancelerDeps) *ScheduleCanceler {
	required.Deps("social.NewScheduleCanceler", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Now": d.Now == nil, "Logger": d.Logger == nil})
	return &ScheduleCanceler{cancel: schedule.Canceler{DB: d.DB, Events: d.Events}, post: post.New(post.Deps{DB: d.DB, Logger: d.Logger}), now: d.Now}
}

func (c *ScheduleCanceler) CancelScheduledBy(ctx context.Context, kind ScheduleKind, refs []string, reason CancelReason) ([]uuid.UUID, error) {
	if err := checkCancelArgs(kind, reason); err != nil {
		return nil, err
	}
	return c.cancel.ByScheduler(ctx, kind, refs, reason, c.now().UTC())
}

func (c *ScheduleCanceler) PendingSchedulerRefs(ctx context.Context, kind ScheduleKind) ([]string, error) {
	return c.post.PendingSchedulerRefs(ctx, kind)
}
