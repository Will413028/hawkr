package request

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func AccountsWithOpenRequest(ctx context.Context, d *db.DB, accountIDs []uuid.UUID) ([]uuid.UUID, error) {
	return store.New(d.Conn(ctx)).AccountsWithOpenRequest(ctx, accountIDs)
}
