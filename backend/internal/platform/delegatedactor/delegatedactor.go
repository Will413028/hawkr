package delegatedactor

import (
	"context"
	"crypto/sha256"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const AuditHandler = "delegation.audit"

type Actor struct {
	SessionID ids.DelegationSessionID
	AdminID   ids.AdminID

	StoreID ids.StoreID

	RequestID string

	AuditID uuid.UUID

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

func (a *Actor) ForEvent(kind string) *Actor {
	if a == nil {
		return nil
	}
	c := *a
	if a.AuditID == (uuid.UUID{}) {
		return &c
	}
	sum := sha256.Sum256(append(a.AuditID[:len(a.AuditID):len(a.AuditID)], kind...))
	copy(c.AuditID[:], sum[:16])
	c.AuditID[6] = c.AuditID[6]&0x0f | 0x80
	c.AuditID[8] = c.AuditID[8]&0x3f | 0x80
	return &c
}
