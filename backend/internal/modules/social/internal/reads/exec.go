package reads

import (
	"context"
	"fmt"

	. "github.com/go-jet/jet/v2/postgres"
	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Stmt = Statement

func Many[R any](ctx context.Context, c db.DBTX, st Statement) ([]R, error) {
	q, args := st.Sql()
	rows, err := c.Query(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("reads：執行：%w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByName[R])
	if err != nil {
		return nil, fmt.Errorf("reads：掃描：%w", err)
	}
	return out, nil
}

func One[R any](ctx context.Context, c db.DBTX, st Statement) (R, error) {
	q, args := st.Sql()
	rows, err := c.Query(ctx, q, args...)
	if err != nil {
		var zero R
		return zero, fmt.Errorf("reads：執行：%w", err)
	}
	return pgx.CollectOneRow(rows, pgx.RowToStructByName[R])
}

func plain(cols ColumnList) ProjectionList {
	out := make(ProjectionList, len(cols))
	for i, c := range cols {
		out[i] = c.AS(c.Name())
	}
	return out
}

func project(parts ...ProjectionList) ProjectionList {
	var out ProjectionList
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func Flag(ctx context.Context, c db.DBTX, st Statement) (bool, error) {
	r, err := One[BoolRow](ctx, c, st)
	return r.Value, err
}
