package fetch

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Rows struct{ DB *db.DB }

type Refusal struct {
	NotFound error
	Denied   error
}

func (r Rows) q(ctx context.Context) *store.Queries { return store.New(r.DB.Conn(ctx)) }

func (r Rows) flag(ctx context.Context, st reads.Stmt) (bool, error) {
	return reads.Flag(ctx, r.DB.Conn(ctx), st)
}

func (r Rows) found(ctx context.Context, st reads.Stmt) (bool, error) {
	rows, err := reads.Many[reads.StoreIDRow](ctx, r.DB.Conn(ctx), st)
	if err != nil {
		return false, err
	}
	return len(rows) > 0, nil
}
