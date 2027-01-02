package app

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Preference struct {
	Category   model.PrefCategory
	Channel    model.Channel
	Enabled    bool
	CanDisable bool
}

func (s *Service) Preferences(ctx context.Context, r Recipient) ([]Preference, error) {
	if err := r.validate(); err != nil {
		return nil, err
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).PreferenceOverridesForRecipient(ctx, store.PreferenceOverridesForRecipientParams{
		AccountID: r.AccountID, Audience: string(r.Audience),
	})
	if err != nil {
		return nil, fmt.Errorf("讀取偏好：%w", err)
	}
	override := make(map[[2]string]bool, len(rows))
	for _, o := range rows {
		override[[2]string{o.Category, o.Channel}] = o.Enabled
	}
	entries := s.d.Registry.All()
	var out []Preference
	for _, c := range model.CategoriesFor(r.Audience) {
		for _, ch := range model.Channels() {
			if !registry.Delivered(entries, r.Audience, c, ch) {
				continue
			}
			out = append(out, effective(r.Audience, c, ch, override))
		}
	}
	return out, nil
}

func effective(a model.Audience, c model.PrefCategory, ch model.Channel, override map[[2]string]bool) Preference {
	p := Preference{Category: c, Channel: ch, Enabled: true, CanDisable: model.Disableable(a, c, ch)}
	if p.CanDisable {
		if v, ok := override[[2]string{string(c), string(ch)}]; ok {
			p.Enabled = v
		} else {
			p.Enabled = model.DefaultEnabled(c, ch)
		}
	}
	return p
}

func (s *Service) requireAccount(ctx context.Context, accountID ids.AccountID) error {
	account, err := s.d.Accounts.Account(ctx, accountID)
	if err != nil {
		return fmt.Errorf("讀取帳號：%w", err)
	}
	if account.Deleted {
		return fmt.Errorf("帳號 %s 已刪除", accountID)
	}
	return nil
}

func (s *Service) UpdatePreference(ctx context.Context, r Recipient, c model.PrefCategory, ch model.Channel, enabled bool) (Preference, error) {
	if err := r.validate(); err != nil {
		return Preference{}, err
	}
	l := uitext.LocaleFrom(ctx)
	if !model.ValidCategoryFor(r.Audience, c) {
		return Preference{}, apperr.ForUser(apperr.KindInvalidInput, text.PreferenceNotAvailable(l)).On("Category")
	}
	if !registry.Delivered(s.d.Registry.All(), r.Audience, c, ch) {
		return Preference{}, apperr.ForUser(apperr.KindInvalidInput, text.PreferenceNotAvailable(l)).On("Channel")
	}
	if !model.Disableable(r.Audience, c, ch) {
		if !enabled {
			return Preference{}, apperr.ForUser(apperr.KindInvalidInput, text.PreferenceCannotDisable(l)).On("Enabled")
		}
		return Preference{Category: c, Channel: ch, Enabled: true}, nil
	}
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.requireAccount(ctx, r.AccountID); err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		if enabled == model.DefaultEnabled(c, ch) {
			return q.DeletePreferenceOverride(ctx, store.DeletePreferenceOverrideParams{
				AccountID: r.AccountID, Audience: string(r.Audience), Category: string(c), Channel: string(ch),
			})
		}
		return q.UpsertPreferenceOverride(ctx, store.UpsertPreferenceOverrideParams{
			AccountID: r.AccountID, Audience: string(r.Audience), Category: string(c), Channel: string(ch), Enabled: enabled, Now: s.d.Now(),
		})
	})
	if err != nil {
		return Preference{}, fmt.Errorf("寫入偏好：%w", err)
	}
	return Preference{Category: c, Channel: ch, Enabled: enabled, CanDisable: true}, nil
}
