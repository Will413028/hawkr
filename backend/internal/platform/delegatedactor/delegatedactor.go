package delegatedactor

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

const AuditHandler = "delegation.audit"

type Actor struct {
	SessionID int64
	AdminID   int64

	StoreID int64

	RequestID    string
	Reason       string
	NotifySeller bool

	PayloadHash string

	ResourceVersionBefore *int64
	CorrelationID         string
	UserAgent             string
}

func Publish[E any](ctx context.Context, b *events.Bus, e E, actor *Actor) error {
	if actor != nil {
		return events.PublishRequired(ctx, b, e, AuditHandler)
	}
	return events.Publish(ctx, b, e)
}
