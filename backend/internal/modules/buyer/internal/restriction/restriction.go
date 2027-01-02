package restriction

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Service struct {
	deps Deps
}

func New(deps Deps) *Service {
	return &Service{deps: deps}
}

func (s *Service) q(ctx context.Context) *store.Queries {
	return store.New(s.deps.DB.Conn(ctx))
}

func (s *Service) Restrict(ctx context.Context, in model.RestrictInput) error {
	if err := model.Positive(in.BuyerID); err != nil {
		return err
	}
	return s.deps.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := lockOpenBuyer(ctx, q, in.BuyerID); err != nil {
			return err
		}
		if _, err := q.InsertRestriction(ctx, store.InsertRestrictionParams{
			MeasureID: in.MeasureID, BuyerID: in.BuyerID, Now: in.At, EndsAt: in.EndsAt,
		}); err != nil {
			return fmt.Errorf("buyer：寫入限制紀錄：%w", err)
		}
		return nil
	})
}

func (s *Service) Reschedule(ctx context.Context, buyerID ids.BuyerID, measureID ids.MeasureID, endsAt *time.Time) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	return s.deps.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := lockOpenBuyer(ctx, q, buyerID); err != nil {
			return err
		}
		n, err := q.RescheduleRestriction(ctx, store.RescheduleRestrictionParams{BuyerID: buyerID, MeasureID: measureID, EndsAt: endsAt})
		if err != nil {
			return fmt.Errorf("buyer：改限制期限：%w", err)
		}
		if n != 1 {
			return fmt.Errorf("buyer：買家 %s 沒有措施 %s 的未解除限制", buyerID, measureID)
		}
		return nil
	})
}

func (s *Service) Lift(ctx context.Context, buyerID ids.BuyerID, measureID ids.MeasureID, at time.Time) error {
	if err := model.Positive(buyerID); err != nil {
		return err
	}
	return s.deps.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if _, err := q.LockBuyerForTransition(ctx, buyerID); err != nil {
			return model.Error(ctx, err)
		}
		if _, err := q.ReleaseRestriction(ctx, store.ReleaseRestrictionParams{BuyerID: buyerID, MeasureID: measureID, Now: at}); err != nil {
			return fmt.Errorf("buyer：記錄解除限制：%w", err)
		}
		return nil
	})
}

func (s *Service) Require(ctx context.Context, buyerID ids.BuyerID) error {
	restricted, err := s.q(ctx).IsRestricted(ctx, store.IsRestrictedParams{BuyerID: buyerID, Now: s.deps.Now()})
	if err != nil {
		return fmt.Errorf("buyer：讀取買家 %s 是否受限：%w", buyerID, err)
	}
	if restricted {
		return model.RestrictedError()
	}
	return nil
}

func (s *Service) RequireAccount(ctx context.Context, accountID ids.AccountID) error {
	restricted, err := s.AccountRestricted(ctx, accountID)
	if err != nil {
		return err
	}
	if restricted {
		return model.RestrictedError()
	}
	return nil
}

func (s *Service) AccountRestricted(ctx context.Context, accountID ids.AccountID) (bool, error) {
	restricted, err := s.q(ctx).IsRestrictedByAccount(ctx, store.IsRestrictedByAccountParams{AccountID: accountID, Now: s.deps.Now()})
	if err != nil {
		return false, fmt.Errorf("buyer：讀取帳號 %s 的買家是否受限：%w", accountID, err)
	}
	return restricted, nil
}

func (s *Service) Current(ctx context.Context, accountID ids.AccountID) (model.CurrentRestriction, bool, error) {
	row, err := s.q(ctx).CurrentRestriction(ctx, store.CurrentRestrictionParams{AccountID: accountID, Now: s.deps.Now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.CurrentRestriction{}, false, nil
	}
	if err != nil {
		return model.CurrentRestriction{}, false, fmt.Errorf("buyer：讀取帳號 %s 的限制紀錄：%w", accountID, err)
	}
	return model.CurrentRestriction{MeasureID: row.MeasureID, RestrictedAt: row.RestrictedAt}, true, nil
}

func lockOpenBuyer(ctx context.Context, q *store.Queries, buyerID ids.BuyerID) error {
	buyerRow, err := q.LockBuyerForTransition(ctx, buyerID)
	if err != nil {
		return model.Error(ctx, err)
	}
	if buyerRow.Status == string(model.Closed) {
		return apperr.ForUser(apperr.KindNotFound, text.BuyerClosed(uitext.LocaleFrom(ctx)))
	}
	return nil
}
