package restriction

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/auditreason"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Now    func() time.Time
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

func (s *Service) Restrict(ctx context.Context, in model.RestrictInput) (rec model.Restriction, created bool, err error) {
	if err := model.Positive(in.BuyerID); err != nil {
		return rec, false, err
	}
	row, err := newRow(ctx, in)
	if err != nil {
		return rec, false, err
	}
	err = s.deps.DB.InTx(ctx, func(ctx context.Context) error {
		rec, created = model.Restriction{}, false
		q := s.q(ctx)
		buyerRow, err := lockOpenBuyer(ctx, q, in.BuyerID)
		if err != nil {
			return err
		}
		current, err := q.ActiveRestrictionBySource(ctx, store.ActiveRestrictionBySourceParams{BuyerID: in.BuyerID, SourceRef: row.SourceRef})
		if err == nil {
			rec = restrictionOf(current)
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("buyer：讀取限制紀錄：%w", err)
		}
		restricted, err := q.IsRestricted(ctx, in.BuyerID)
		if err != nil {
			return fmt.Errorf("buyer：讀取是否受限：%w", err)
		}
		row.Now = s.deps.Now().UTC()
		inserted, err := q.InsertRestriction(ctx, row)
		if err != nil {
			return fmt.Errorf("buyer：寫入限制紀錄：%w", err)
		}
		rec, created = restrictionOf(inserted), true
		if restricted {
			return nil
		}
		return events.Publish(ctx, s.deps.Events, model.BuyerRestricted{
			EventID: uuid.NewV7(), OccurredAt: inserted.RestrictedAt, BuyerID: in.BuyerID, AccountID: buyerRow.AccountID,
			RestrictionID: inserted.ID, Category: policy.Category(inserted.ReasonCategory),
		})
	})
	if err != nil {
		return model.Restriction{}, false, err
	}
	return rec, created, nil
}

func (s *Service) Lift(ctx context.Context, buyerID int64, sourceRef, reason string) (rec model.Restriction, released bool, err error) {
	if err := model.Positive(buyerID); err != nil {
		return rec, false, err
	}
	sourceRef, err = normalizeSourceRef(ctx, sourceRef)
	if err != nil {
		return rec, false, err
	}
	reason, err = auditreason.Required(reason, "Reason")
	if err != nil {
		return rec, false, err
	}
	if reason == model.ReleaseReasonAccountDeleted {
		return rec, false, apperr.ForUser(apperr.KindInvalidInput, text.BuyerRestrictionReleaseReasonReserved(uitext.LocaleFrom(ctx))).On("Reason")
	}
	err = s.deps.DB.InTx(ctx, func(ctx context.Context) error {
		rec, released = model.Restriction{}, false
		q := s.q(ctx)
		buyerRow, err := lockOpenBuyer(ctx, q, buyerID)
		if err != nil {
			return err
		}
		now := s.deps.Now().UTC()
		row, err := q.ReleaseRestriction(ctx, store.ReleaseRestrictionParams{BuyerID: buyerID, SourceRef: sourceRef, Now: now, ReleaseReason: &reason})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("buyer：記錄解除限制：%w", err)
		}
		rec, released = restrictionOf(row), true
		restricted, err := q.IsRestricted(ctx, buyerID)
		if err != nil {
			return fmt.Errorf("buyer：讀取是否受限：%w", err)
		}
		if restricted {
			return nil
		}
		return events.Publish(ctx, s.deps.Events, model.BuyerRestrictionLifted{
			EventID: uuid.NewV7(), OccurredAt: now, BuyerID: buyerID, AccountID: buyerRow.AccountID,
			RestrictionID: row.ID, Category: policy.Category(row.ReasonCategory),
		})
	})
	if err != nil {
		return model.Restriction{}, false, err
	}
	return rec, released, nil
}

func (s *Service) Require(ctx context.Context, buyerID int64) error {
	restricted, err := s.q(ctx).IsRestricted(ctx, buyerID)
	if err != nil {
		return fmt.Errorf("buyer：讀取買家 %d 是否受限：%w", buyerID, err)
	}
	if restricted {
		return model.RestrictedError()
	}
	return nil
}

func (s *Service) RequireAccount(ctx context.Context, accountID int64) error {
	restricted, err := s.AccountRestricted(ctx, accountID)
	if err != nil {
		return err
	}
	if restricted {
		return model.RestrictedError()
	}
	return nil
}

func (s *Service) AccountRestricted(ctx context.Context, accountID int64) (bool, error) {
	restricted, err := s.q(ctx).IsRestrictedByAccount(ctx, accountID)
	if err != nil {
		return false, fmt.Errorf("buyer：讀取帳號 %d 的買家是否受限：%w", accountID, err)
	}
	return restricted, nil
}

func lockOpenBuyer(ctx context.Context, q *store.Queries, buyerID int64) (store.BuyerBuyer, error) {
	buyerRow, err := q.LockBuyerForTransition(ctx, buyerID)
	if err != nil {
		return buyerRow, model.Error(ctx, err)
	}
	if buyerRow.Status == string(model.Closed) {
		return buyerRow, apperr.ForUser(apperr.KindNotFound, text.BuyerClosed(uitext.LocaleFrom(ctx)))
	}
	return buyerRow, nil
}

func newRow(ctx context.Context, in model.RestrictInput) (store.InsertRestrictionParams, error) {
	if !slices.Contains(policy.Values(), in.Category) {
		return store.InsertRestrictionParams{}, apperr.ForUser(apperr.KindInvalidInput, text.BuyerRestrictionCategoryInvalid(uitext.LocaleFrom(ctx), text.BuyerRestrictionCategoryInvalidArgs{Category: string(in.Category)})).On("Category")
	}
	reason, err := auditreason.Optional(in.Reason, "Reason")
	if err != nil {
		return store.InsertRestrictionParams{}, err
	}
	ref, err := normalizeSourceRef(ctx, in.SourceRef)
	if err != nil {
		return store.InsertRestrictionParams{}, err
	}
	return store.InsertRestrictionParams{BuyerID: in.BuyerID, ReasonCategory: string(in.Category), ReasonText: reason, SourceRef: ref}, nil
}

func normalizeSourceRef(ctx context.Context, raw string) (string, error) {
	ref := trimtext.Trim(raw)
	if ref == "" {
		return "", apperr.DeveloperOnly(apperr.KindInvalidInput, "a restriction needs a source reference").On("SourceRef")
	}
	if utf8.RuneCountInString(ref) > model.MaxSourceRefRunes {
		return "", apperr.ForUser(apperr.KindInvalidInput, text.BuyerRestrictionSourceRefTooLong(uitext.LocaleFrom(ctx), text.BuyerRestrictionSourceRefTooLongArgs{Max: model.MaxSourceRefRunes})).On("SourceRef")
	}
	return ref, nil
}

func restrictionOf(r store.BuyerRestriction) model.Restriction {
	out := model.Restriction{
		ID: r.ID, BuyerID: r.BuyerID, Category: policy.Category(r.ReasonCategory), Reason: r.ReasonText,
		SourceRef: r.SourceRef, RestrictedAt: r.RestrictedAt, ReleasedAt: r.ReleasedAt,
	}
	if r.ReleaseReason != nil {
		out.ReleaseReason = *r.ReleaseReason
	}
	return out
}
