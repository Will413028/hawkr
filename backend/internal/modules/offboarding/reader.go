package offboarding

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Reader struct{ d *db.DB }

func NewReader(d *db.DB) *Reader {
	if d == nil {
		panic("offboarding: NewReader missing dependency")
	}
	return &Reader{d: d}
}

func (r *Reader) AccountsWithOpenRequest(ctx context.Context, accountIDs []uuid.UUID) ([]uuid.UUID, error) {
	return request.AccountsWithOpenRequest(ctx, r.d, accountIDs)
}
