package offboarding

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/offboarding/internal/request"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Reader struct{ d *db.DB }

func NewReader(d *db.DB) *Reader {
	if d == nil {
		panic("offboarding: NewReader missing dependency")
	}
	return &Reader{d: d}
}

func (r *Reader) AccountsWithOpenRequest(ctx context.Context, accountIDs []ids.AccountID) ([]ids.AccountID, error) {
	return request.AccountsWithOpenRequest(ctx, r.d, accountIDs)
}
