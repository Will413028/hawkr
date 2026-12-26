//go:build integration

package jobsfixture

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func Args(ctx context.Context, d *db.DB, kind string) ([][]byte, error) {
	rows, err := d.Conn(ctx).Query(ctx, `SELECT args FROM `+jobs.Schema+`.river_job WHERE kind = $1 ORDER BY id`, kind)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[[]byte])
}

func Count(ctx context.Context, d *db.DB) (int, error) {
	var n int
	err := d.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM `+jobs.Schema+`.river_job`).Scan(&n)
	return n, err
}

func Clear(ctx context.Context, d *db.DB) error {
	_, err := d.Conn(ctx).Exec(ctx, `DELETE FROM `+jobs.Schema+`.river_job`)
	return err
}

func Complete(ctx context.Context, d *db.DB, kind string) error {
	_, err := d.Conn(ctx).Exec(ctx, `UPDATE `+jobs.Schema+`.river_job SET state = 'completed', finalized_at = now() WHERE kind = $1`, kind)
	return err
}
