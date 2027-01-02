package moderation

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/buyermeasure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/endnotice"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/measure"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/retain"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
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

	AccountDeletedSubscriber = "moderation.account_deleted"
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
	Buyer        *buyer.Module
	Media        *media.Module
	Payment      *payment.Module
	Calendar     *bizcalendar.Store
	ContentMatch *contentmatch.Module
	Audit        *adminaudit.Log
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type AppealHoldDeps struct {
	Logger *slog.Logger

	DB           *db.DB
	Seller       *seller.Module
	Now          func() time.Time
	Preservation *preservation.Module
}

type AppealHolds struct{ measure *measure.Service }

func NewAppealHolds(d AppealHoldDeps) *AppealHolds {
	required.Deps("moderation.NewAppealHolds", map[string]bool{"DB": d.DB == nil, "Seller": d.Seller == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil, "Logger": d.Logger == nil})
	return &AppealHolds{measure: measure.New(measure.Deps{Preservation: d.Preservation, DB: d.DB, Stores: d.Seller, Now: d.Now, Logger: d.Logger})}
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
	Buyer        *buyer.Module
	Media        sanction.Media
	Payment      *payment.Module
	Calendar     calendar
	ContentMatch measure.ContentMatch
	Audit        *adminaudit.Log
	Now          func() time.Time
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type Sanctions struct {
	db      *db.DB
	measure *measure.Service
	buyers  *buyermeasure.Service
	ends    *endnotice.Service
}

func NewSanctions(d SanctionsDeps) *Sanctions {
	required.Deps("moderation.NewSanctions", map[string]bool{"Jobs": d.Jobs == nil, "DB": d.DB == nil, "Events": d.Events == nil, "Social": d.Social == nil, "Review": d.Review == nil, "IM": d.IM == nil, "Seller": d.Seller == nil, "Catalog": d.Catalog == nil, "Identity": d.Identity == nil, "Buyer": d.Buyer == nil, "Media": d.Media == nil, "Payment": d.Payment == nil, "Calendar": d.Calendar == nil, "ContentMatch": d.ContentMatch == nil, "Now": d.Now == nil, "Preservation": d.Preservation == nil})
	return newSanctions(sanctionsPorts{
		Preservation: d.Preservation,
		Jobs:         d.Jobs, DB: d.DB, Events: d.Events, Social: d.Social, Review: d.Review, IM: d.IM, Seller: d.Seller, Catalog: d.Catalog, Identity: d.Identity, Buyer: d.Buyer, Media: d.Media, Payment: d.Payment, Calendar: d.Calendar, ContentMatch: d.ContentMatch, Audit: d.Audit, Now: d.Now, Logger: d.Logger,
	}, contentOwners{catalog: d.Catalog, review: d.Review, im: d.IM, social: d.Social})
}

func newSanctions(d sanctionsPorts, content measure.Content) *Sanctions {
	if d.Audit == nil {
		d.Audit = adminaudit.New(d.DB, d.Now)
	}
	required.Deps("moderation.newSanctions", map[string]bool{"Logger": d.Logger == nil})
	buyers := buyermeasure.New(buyermeasure.Deps{
		DB: d.DB, Content: content, Events: d.Events, Jobs: d.Jobs, Buyers: d.Buyer, Accounts: d.Identity, Stores: d.Seller, Retain: retain.New(d.DB, d.Now, d.Preservation),
		Audit: d.Audit, Now: d.Now,
	})
	s := &Sanctions{db: d.DB, buyers: buyers, measure: measure.New(measure.Deps{
		Preservation: d.Preservation,
		DB:           d.DB, Events: d.Events, Jobs: d.Jobs, Media: d.Media, Identity: d.Identity, Linked: d.Seller, Stores: d.Seller, Now: d.Now,
		Calendar: d.Calendar, ContentMatch: d.ContentMatch, Audit: d.Audit, Payment: d.Payment,
		Content: content,
		Logger:  d.Logger,
	})}
	s.ends = endnotice.New(endnotice.Deps{DB: d.DB, Jobs: d.Jobs, Now: d.Now, Buyer: s.buyers.NotifyEnd, Store: s.measure.NotifyEnd})
	return s
}

func (s *Sanctions) OnStoreOpened(ctx context.Context, e seller.StoreOpened) error {
	return s.measure.OnStoreOpened(ctx, e)
}

func (s *Sanctions) OnStoreClosed(ctx context.Context, e seller.StoreClosed) error {
	return s.measure.OnStoreClosed(ctx, e)
}

func (s *Sanctions) OnStoreRetired(ctx context.Context, e seller.StoreRetired) error {
	if err := retention.ClearStoreReporterRecords(ctx, s.db, e.StoreID); err != nil {
		return err
	}
	return s.measure.OnStoreRetired(ctx, e)
}

func (s *Sanctions) EffectTermination(ctx context.Context, measureID uuid.UUID) error {
	return s.measure.EffectTermination(ctx, measureID)
}

func (s *Sanctions) ReconcileTerminations(ctx context.Context) (int, error) {
	return s.measure.ReconcileTerminations(ctx)
}

func (s *Sanctions) OnAccountDeleted(ctx context.Context, e identity.AccountDeleted) error {
	return s.buyers.EnqueueCloseDeletedAccount(ctx, e.AccountID)
}

func (s *Sanctions) CloseDeletedAccount(ctx context.Context, accountID ids.AccountID) error {
	return s.buyers.CloseDeletedAccount(ctx, accountID)
}

func (s *Sanctions) NotifyMeasureEnd(ctx context.Context, measureID uuid.UUID, endsAt time.Time) error {
	return s.ends.Notify(ctx, endnotice.Args{MeasureID: measureID, EndsAt: endsAt})
}

func (s *Sanctions) SweepMeasureEndNotices(ctx context.Context) (int, error) {
	return s.ends.Sweep(ctx)
}

func (s *Sanctions) AddWorkers(workers *river.Workers) {
	s.measure.AddWorkers(workers)
	s.buyers.AddWorkers(workers)
	s.ends.AddWorkers(workers)
}

func (s *Sanctions) PeriodicJobs() []*river.PeriodicJob {
	return append(s.measure.PeriodicJobs(), s.ends.PeriodicJobs()...)
}
