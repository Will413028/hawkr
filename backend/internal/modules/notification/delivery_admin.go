package notification

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/deliver"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/reach"
)

type ResendInput = reach.ResendInput

type ResendResult = reach.ResendResult

type UnreachedInput = reach.UnreachedInput

type UnreachedCursor = reach.Cursor

type UnreachedPage = reach.Page

type UnreachedNotification = reach.Notification

type UnreachedChannel = reach.Channel

const (
	ResendDefaultMaxCount = reach.DefaultMaxCount
	ResendMaxMaxCount     = reach.MaxMaxCount
	ResendMaxWindow       = reach.MaxResendWindow
	UnreachedDefaultDays  = reach.DefaultDays
	UnreachedMaxDays      = reach.MaxDays
)

func ResendableReasons() []string { return reach.Resendable() }

func DeliveryFailureReasons() []string { return deliver.Reasons() }

func (m *Module) ResendDeliveries(ctx context.Context, in ResendInput) (ResendResult, error) {
	return m.reach.Resend(ctx, in)
}

func (m *Module) ListUnreachedNotifications(ctx context.Context, in UnreachedInput) (UnreachedPage, error) {
	return m.reach.Unreached(ctx, in)
}
