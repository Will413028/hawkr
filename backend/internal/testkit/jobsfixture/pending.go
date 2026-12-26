//go:build integration

package jobsfixture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func Take(ctx context.Context, d *db.DB, kind string) (int, error) {
	rows, err := d.Conn(ctx).Query(ctx, `DELETE FROM `+jobs.Schema+`.river_job WHERE kind = $1 RETURNING id`, kind)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	return len(ids), err
}
