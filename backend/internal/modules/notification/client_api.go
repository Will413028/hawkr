package notification

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/app"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Accounts interface {
	app.Accounts
	Account(ctx context.Context, id int64) (identity.Account, error)
}

type (
	Audience = model.Audience

	Category = model.PrefCategory

	Channel = model.Channel

	Presentation = model.Presentation

	Recipient = app.Recipient

	InboxItem = app.Item

	InboxPage = app.Page

	InboxCursor = app.Cursor

	Preference = app.Preference

	DeviceApp = app.App
)

const (
	AudienceBuyer = model.AudienceBuyer
	AudienceStore = model.AudienceStore

	DeviceAppBuyer  = app.AppBuyer
	DeviceAppSeller = app.AppSeller

	MaxBatchDelete = app.MaxBatchDelete
	MaxTokenLen    = app.MaxTokenLen
)

func Categories() []Category        { return model.Categories() }
func Channels() []Channel           { return model.Channels() }
func Presentations() []Presentation { return model.Presentations() }

func (m *Module) ListInbox(ctx context.Context, r Recipient, category *Category, l uitext.Locale, after *InboxCursor, size int32) (InboxPage, error) {
	return m.app.ListInbox(ctx, r, category, l, after, size)
}

func (m *Module) UnreadCount(ctx context.Context, r Recipient) (int64, error) {
	return m.app.UnreadCount(ctx, r)
}

func (m *Module) MarkInboxItemRead(ctx context.Context, accountID int64, id uuid.UUID) error {
	return m.app.MarkRead(ctx, accountID, id)
}

func (m *Module) MarkAllInboxItemsRead(ctx context.Context, r Recipient) (int64, error) {
	return m.app.MarkAllRead(ctx, r)
}

func (m *Module) BatchDeleteInboxItems(ctx context.Context, accountID int64, ids []uuid.UUID) error {
	return m.app.BatchDelete(ctx, accountID, ids)
}

func (m *Module) NotificationPreferences(ctx context.Context, r Recipient) ([]Preference, error) {
	return m.app.Preferences(ctx, r)
}

func (m *Module) UpdateNotificationPreference(ctx context.Context, r Recipient, c Category, ch Channel, enabled bool) (Preference, error) {
	return m.app.UpdatePreference(ctx, r, c, ch, enabled)
}

func (m *Module) RegisterDeviceToken(ctx context.Context, accountID int64, deviceApp DeviceApp, token string) error {
	return m.app.RegisterDeviceToken(ctx, accountID, deviceApp, token)
}

func (m *Module) DeleteDeviceToken(ctx context.Context, accountID int64, token string) error {
	return m.app.DeleteDeviceToken(ctx, accountID, token)
}

func (m *Module) ValidateAudience(ctx context.Context, a Audience) error {
	return m.app.ValidateAudience(ctx, a)
}
