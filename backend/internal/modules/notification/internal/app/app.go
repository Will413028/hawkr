package app

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Accounts interface {
	ShareLockAccount(ctx context.Context, id ids.AccountID) (deleted bool, err error)

	Account(ctx context.Context, id ids.AccountID) (identity.Account, error)

	SetPreferredLocale(ctx context.Context, id ids.AccountID, locale uitext.Locale) (bool, error)
}

type Registry interface {
	All() []registry.Entry
	Lookup(name string) (registry.Entry, bool)
}

type Signals interface {
	InboxChanged(ctx context.Context, accountID ids.AccountID, audience model.Audience, storeID ids.StoreID, hint model.StateHint, itemID ids.InboxItemID) error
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
	StoreCodes(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error)
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	required.Deps("app.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

type Recipient struct {
	AccountID ids.AccountID
	Audience  model.Audience
	StoreID   ids.StoreID
}

func (r Recipient) validate() error {
	switch {
	case r.AccountID.IsZero():
		return fmt.Errorf("收件人的帳號 %s 不合法", r.AccountID)
	case r.Audience == model.AudienceBuyer && r.StoreID.IsZero():
		return nil
	case r.Audience == model.AudienceStore && !r.StoreID.IsZero():
		return nil
	}
	return fmt.Errorf("收件人的受眾 %q 與店家 %s 不合法", r.Audience, r.StoreID)
}

func (r Recipient) storeID() *ids.StoreID {
	if !r.StoreID.IsZero() {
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

func (s *Service) inboxChanged(ctx context.Context, accountID ids.AccountID, audience string, storeID *ids.StoreID) error {
	if s.d.Signals == nil {
		return nil
	}
	var sid ids.StoreID
	if storeID != nil {
		sid = *storeID
	}
	return s.d.Signals.InboxChanged(ctx, accountID, model.Audience(audience), sid, model.StateHintNone, ids.InboxItemID{})
}
