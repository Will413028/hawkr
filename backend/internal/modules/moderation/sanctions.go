package moderation

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retention"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

const (
	StoreOpenedMeasureSubscriber  = seller.StoreOpenedMeasureSubscriber
	StoreClosedMeasureSubscriber  = seller.StoreClosedMeasureSubscriber
	StoreRetiredMeasureSubscriber = seller.StoreRetiredMeasureSubscriber
)

type SanctionsDeps struct {
	Jobs         *jobs.Client
	DB           *db.DB
	Events       *events.Bus
	Social       *social.Module
	Review       *review.Module
	IM           *im.Module
	Seller       *seller.Module
	Catalog      *catalog.Module
	Identity     *identity.Module
	Media        *media.Module
	Payment      *payment.Module
	Calendar     *bizcalendar.Store
	ContentMatch *contentmatch.Module
	Audit        *adminaudit.Log
	Now          func() time.Time
	Logger       *slog.Logger
}

type AppealHoldDeps struct {
	DB     *db.DB
	Seller *seller.Module
	Now    func() time.Time
}

type AppealHolds struct{ measure *measure.Service }

func NewAppealHolds(d AppealHoldDeps) *AppealHolds {
	required.Deps("moderation.NewAppealHolds", map[string]bool{"DB": d.DB == nil, "Seller": d.Seller == nil, "Now": d.Now == nil})
	return &AppealHolds{measure: measure.New(measure.Deps{DB: d.DB, Stores: d.Seller, Now: d.Now})}
}

func (h *AppealHolds) OnStoreOpened(ctx context.Context, e seller.StoreOpened) error {
	return h.measure.OnStoreOpened(ctx, e)
}

type sanctionsPorts struct {
	Jobs         jobs.Enqueuer
	DB           *db.DB
	Events       *events.Bus
	Social       *social.Module
	Review       *review.Module
	IM           *im.Module
	Seller       *seller.Module
	Catalog      *catalog.Module
	Identity     *identity.Module
	Media        seller.Media
	Payment      *payment.Module
	Calendar     calendar
	ContentMatch measure.ContentMatch
	Audit        *adminaudit.Log
	Now          func() time.Time
	Logger       *slog.Logger
}

type Sanctions struct {
	db      *db.DB
	measure *measure.Service
	now     func() time.Time
}

func NewSanctions(d SanctionsDeps) *Sanctions {
	required.Deps("moderation.NewSanctions", map[string]bool{"Jobs": d.Jobs == nil, "DB": d.DB == nil, "Events": d.Events == nil, "Social": d.Social == nil, "Review": d.Review == nil, "IM": d.IM == nil, "Seller": d.Seller == nil, "Catalog": d.Catalog == nil, "Identity": d.Identity == nil, "Media": d.Media == nil, "Payment": d.Payment == nil, "Calendar": d.Calendar == nil, "ContentMatch": d.ContentMatch == nil, "Now": d.Now == nil})
	return newSanctions(sanctionsPorts{
		Jobs: d.Jobs, DB: d.DB, Events: d.Events, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Catalog: d.Catalog, Identity: d.Identity, Media: d.Media, Payment: d.Payment, Calendar: d.Calendar, ContentMatch: d.ContentMatch, Audit: d.Audit, Now: d.Now, Logger: d.Logger,
	}, contentOwners{catalog: d.Catalog, review: d.Review, im: d.IM, social: d.Social})
}

func newSanctions(d sanctionsPorts, content measure.Content) *Sanctions {
	if d.Audit == nil {
		d.Audit = adminaudit.New(d.DB, d.Now)
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Sanctions{db: d.DB, now: d.Now, measure: measure.New(measure.Deps{
		DB: d.DB, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Identity: d.Identity, Linked: d.Seller, Stores: d.Seller, Now: d.Now,
		Calendar: d.Calendar, ContentMatch: d.ContentMatch, Audit: d.Audit, Payment: d.Payment,
		Content: content,
	})}
}

func (s *Sanctions) OnStoreOpened(ctx context.Context, e seller.StoreOpened) error {
	return s.measure.OnStoreOpened(ctx, e)
}

func (s *Sanctions) OnStoreClosed(ctx context.Context, e seller.StoreClosed) error {
	return s.measure.OnStoreClosed(ctx, e)
}

func (s *Sanctions) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	if err := retention.ClearStoreReporterDescriptions(ctx, s.db, e.StoreID, s.now().UTC()); err != nil {
		return err
	}
	if err := s.measure.OnStoreRetired(ctx, e); err != nil {
		return err
	}
	return retention.ClearStoreReporterRecords(ctx, s.db, e.StoreID)
}

func (s *Sanctions) EffectTermination(ctx context.Context, measureID uuid.UUID) error {
	return s.measure.EffectTermination(ctx, measureID)
}

func (s *Sanctions) ReconcileTerminations(ctx context.Context) (int, error) {
	return s.measure.ReconcileTerminations(ctx)
}

func (s *Sanctions) CloseEndedMeasureRequests(ctx context.Context) (int, error) {
	return s.measure.CloseEndedRequests(ctx)
}

func (s *Sanctions) AddWorkers(workers *river.Workers) { s.measure.AddWorkers(workers) }

func (s *Sanctions) PeriodicJobs() []*river.PeriodicJob { return s.measure.PeriodicJobs() }
