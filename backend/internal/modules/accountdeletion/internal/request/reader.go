package request

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func AccountsWithOpenRequest(ctx context.Context, d *db.DB, accountIDs []int64) ([]int64, error) {
	return store.New(d.Conn(ctx)).AccountsWithOpenRequest(ctx, accountIDs)
}
