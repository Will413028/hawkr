package request

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func AccountsWithOpenRequest(ctx context.Context, d *db.DB, accountIDs []ids.AccountID) ([]ids.AccountID, error) {
	return store.New(d.Conn(ctx)).AccountsWithOpenRequest(ctx, ids.UUIDs(accountIDs))
}
