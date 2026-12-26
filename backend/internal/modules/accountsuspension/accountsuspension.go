package accountsuspension

import (
	"context"
	"log/slog"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
)

type Deps struct {
	DB       *db.DB
	Events   *events.Bus
	Identity *identity.Module
	Seller   *seller.Module
	Logger   *slog.Logger
}

type Module struct{ d Deps }

func New(d Deps) *Module {
	required.Deps("accountsuspension.New", map[string]bool{"DB": d.DB == nil, "Events": d.Events == nil, "Identity": d.Identity == nil, "Seller": d.Seller == nil})
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{d: d}
}

type Record struct {
	Category policy.Category

	Reason string

	SourceRef string
}

type Suspension = identity.AccountSuspension

func (m *Module) Suspend(ctx context.Context, accountID int64, rec Record) (Suspension, error) {
	var out Suspension
	err := m.d.DB.InTx(ctx, func(ctx context.Context) error {
		if _, err := m.d.Identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		if err := m.requireNoStore(ctx, accountID); err != nil {
			return err
		}
		s, created, err := m.d.Identity.SuspendAccount(ctx, identity.SuspendInput{
			AccountID: accountID, Category: rec.Category, Reason: rec.Reason, SourceRef: rec.SourceRef,
		})
		if err != nil {
			return err
		}
		out = s
		if !created {
			return nil
		}
		return events.Publish(ctx, m.d.Events, Suspended{
			AccountID: accountID, SuspensionID: s.ID, Category: s.Category, SuspendedAt: s.SuspendedAt,
		})
	})
	return out, err
}

func (m *Module) Unsuspend(ctx context.Context, accountID int64, reason string) (released bool, err error) {
	err = m.d.DB.InTx(ctx, func(ctx context.Context) error {
		if _, err := m.d.Identity.LockAccount(ctx, accountID); err != nil {
			return err
		}
		s, ok, err := m.d.Identity.UnsuspendAccount(ctx, accountID, reason)
		if err != nil || !ok {
			return err
		}
		released = true
		return events.Publish(ctx, m.d.Events, Unsuspended{
			AccountID: accountID, SuspensionID: s.ID, Category: s.Category, ReleasedAt: *s.ReleasedAt,
		})
	})
	if err != nil {
		return false, err
	}
	return released, nil
}

func (m *Module) requireNoStore(ctx context.Context, accountID int64) error {
	_, err := m.d.Seller.CurrentStore(ctx, accountID)
	switch {
	case err == nil:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "account owns a store and cannot be suspended").WithReason(apperr.ReasonAccountHasStore)
	case apperr.KindOf(err) == apperr.KindNotFound:
		return nil
	default:
		return err
	}
}
