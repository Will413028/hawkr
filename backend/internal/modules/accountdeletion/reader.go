package accountdeletion

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion/internal/request"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Reader struct{ d *db.DB }

func NewReader(d *db.DB) *Reader {
	if d == nil {
		panic("accountdeletion: NewReader missing dependency")
	}
	return &Reader{d: d}
}

func (r *Reader) AccountsWithOpenRequest(ctx context.Context, accountIDs []int64) ([]int64, error) {
	return request.AccountsWithOpenRequest(ctx, r.d, accountIDs)
}
