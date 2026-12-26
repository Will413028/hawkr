package measure

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
)

func ActiveMeasureIDs(ctx context.Context, q *store.Queries, accountID int64, now time.Time) ([]uuid.UUID, error) {
	var account *int64
	if accountID != 0 {
		account = &accountID
	}
	ids, err := q.ActiveMeasureIDs(ctx, store.ActiveMeasureIDsParams{Now: now, AccountID: account})
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}

func ScheduledMeasureIDs(ctx context.Context, q *store.Queries, accountID int64, now time.Time) ([]uuid.UUID, error) {
	var account *int64
	if accountID != 0 {
		account = &accountID
	}
	ids, err := q.ScheduledMeasureIDs(ctx, store.ScheduledMeasureIDsParams{Now: now, AccountID: account})
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return ids, err
}
