package payout

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/exposure"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/stint"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

type Identities interface {
	RecordBankFingerprints(ctx context.Context, q *store.Queries, storeID int64, provider string, fingerprints []string, now time.Time) error
}

type Deps struct {
	DB         *db.DB
	Jobs       jobs.Enqueuer
	Exposure   *exposure.Service
	Identities Identities
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	if d.DB == nil || d.Jobs == nil || d.Exposure == nil || d.Identities == nil {
		panic("seller/payout: missing dependency")
	}
	return &Service{d: d}
}

type Change struct {
	StoreID         int64
	Provider        string
	TransfersActive bool
	Fingerprints    []string
	At              time.Time
}

func (s *Service) Apply(ctx context.Context, c Change) error {
	q := store.New(s.d.DB.Conn(ctx))
	before, err := q.LockPayoutCapability(ctx, c.StoreID)
	if errors.Is(err, pgx.ErrNoRows) {
		before, err = false, nil
	}
	if err != nil {
		return err
	}
	if err := q.UpsertPayoutCapability(ctx, store.UpsertPayoutCapabilityParams{StoreID: c.StoreID, Provider: c.Provider, TransfersActive: c.TransfersActive, Now: c.At}); err != nil {
		return err
	}
	if err := s.d.Identities.RecordBankFingerprints(ctx, q, c.StoreID, c.Provider, c.Fingerprints, c.At); err != nil {
		return err
	}
	if before == c.TransfersActive {
		return nil
	}
	if err := s.d.Exposure.Announce(ctx, q, c.At, c.StoreID); err != nil {
		return err
	}
	return stint.InvalidateByID(ctx, q, s.d.Jobs, c.StoreID)
}
