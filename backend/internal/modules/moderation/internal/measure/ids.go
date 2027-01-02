package measure

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func ActiveMeasureIDs(ctx context.Context, q *store.Queries, accountID ids.AccountID, now time.Time) ([]ids.MeasureID, error) {
	var account *ids.AccountID
	if !accountID.IsZero() {
		account = &accountID
	}
	idList, err := q.ActiveMeasureIDs(ctx, store.ActiveMeasureIDsParams{Now: now, AccountID: ids.UUIDPtr(account)})
	if idList == nil {
		idList = []uuid.UUID{}
	}
	return ids.FromSlice[ids.MeasureID](idList), err
}

func ScheduledMeasureIDs(ctx context.Context, q *store.Queries, accountID ids.AccountID, now time.Time) ([]ids.MeasureID, error) {
	var account *ids.AccountID
	if !accountID.IsZero() {
		account = &accountID
	}
	idList, err := q.ScheduledMeasureIDs(ctx, store.ScheduledMeasureIDsParams{Now: now, AccountID: ids.UUIDPtr(account)})
	if idList == nil {
		idList = []uuid.UUID{}
	}
	return ids.FromSlice[ids.MeasureID](idList), err
}
