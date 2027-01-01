package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Accounts interface {
	ShareLockAccount(ctx context.Context, id uuid.UUID) (deleted bool, err error)

	Account(ctx context.Context, id uuid.UUID) (identity.Account, error)

	SetPreferredLocale(ctx context.Context, id uuid.UUID, locale uitext.Locale) (bool, error)
}

type Registry interface {
	All() []registry.Entry
	Lookup(name string) (registry.Entry, bool)
}

type Signals interface {
	InboxChanged(ctx context.Context, accountID uuid.UUID, audience model.Audience, storeID int64, hint model.StateHint, itemID uuid.UUID) error
}

type Deps struct {
	DB       *db.DB
	Accounts Accounts
	Registry Registry
	Signals  Signals

	StoreCodes StoreCodes
	Now        func() time.Time
	Logger     *slog.Logger
}

type StoreCodes interface {
	StoreCodes(ctx context.Context, storeIDs []int64) (map[int64]int64, error)
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	required.Deps("app.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

type Recipient struct {
	AccountID uuid.UUID
	Audience  model.Audience
	StoreID   int64
}

func (r Recipient) validate() error {
	switch {
	case r.AccountID == uuid.Nil():
		return fmt.Errorf("收件人的帳號 %s 不合法", r.AccountID)
	case r.Audience == model.AudienceBuyer && r.StoreID == 0:
		return nil
	case r.Audience == model.AudienceStore && r.StoreID > 0:
		return nil
	}
	return fmt.Errorf("收件人的受眾 %q 與店家 %d 不合法", r.Audience, r.StoreID)
}

func (r Recipient) storeID() *int64 {
	if r.StoreID > 0 {
		return &r.StoreID
	}
	return nil
}

func notFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.InboxItemNotFound(uitext.LocaleFrom(ctx)))
}

func (s *Service) ValidateAudience(ctx context.Context, a model.Audience) error {
	if a != model.AudienceBuyer && a != model.AudienceStore {
		return apperr.ForUser(apperr.KindInvalidInput, text.AudienceInvalid(uitext.LocaleFrom(ctx))).On("Audience")
	}
	return nil
}

func (s *Service) inboxChanged(ctx context.Context, accountID uuid.UUID, audience string, storeID *int64) error {
	if s.d.Signals == nil {
		return nil
	}
	var sid int64
	if storeID != nil {
		sid = *storeID
	}
	return s.d.Signals.InboxChanged(ctx, accountID, model.Audience(audience), sid, model.StateHintNone, uuid.Nil())
}
