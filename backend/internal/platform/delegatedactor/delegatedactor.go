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

	AuditID ids.AdminAuditLogID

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
	if a.AuditID.IsZero() {
		return &c
	}
	source := a.AuditID.UUID()
	sum := sha256.Sum256(append(source[:len(source):len(source)], kind...))
	var derived uuid.UUID
	copy(derived[:], sum[:16])
	derived[6] = derived[6]&0x0f | 0x80
	derived[8] = derived[8]&0x3f | 0x80
	c.AuditID = ids.New[ids.AdminAuditLogID](func() uuid.UUID { return derived })
	return &c
}
