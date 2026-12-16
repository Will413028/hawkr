package adminaudit

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

//go:embed db/migrations/*.sql db/migrations/atlas.sum
var migrationFiles embed.FS

const Schema = "adminaudit"

func Migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "db/migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

const MaxDetailBytes = 2048

const detailCheckConstraint = "records_detail_check"

var ErrNoTransaction = errors.New("adminaudit: Record must run inside a transaction")

var targetTypePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

type Actor struct {
	AdminID int64
	Action  string
}

type Entry struct {
	Actor      Actor
	TargetType string
	TargetID   string
	Detail     map[string]any
}

type Record struct {
	ID         int64
	OccurredAt time.Time
	AdminID    int64
	Action     string
	TargetType string
	TargetID   string
	Detail     json.RawMessage
}

type Log struct {
	db  *db.DB
	now func() time.Time
}

func New(d *db.DB, now func() time.Time) *Log {
	if d == nil || now == nil {
		panic("adminaudit: missing dependency")
	}
	return &Log{db: d, now: now}
}

const insertSQL = `INSERT INTO adminaudit.records (occurred_at, admin_id, action, target_type, target_id, detail)
VALUES ($1, $2, $3, $4, $5, $6)`

func (l *Log) Record(ctx context.Context, e Entry) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return ErrNoTransaction
	}
	if err := e.validate(); err != nil {
		return err
	}
	detail := []byte("{}")
	if len(e.Detail) > 0 {
		var err error
		if detail, err = json.Marshal(e.Detail); err != nil {
			return apperr.InvalidInput("後台紀錄的 detail 不是有效的 JSON")
		}
	}
	_, err := l.db.Conn(ctx).Exec(ctx, insertSQL, l.now().UTC(), e.Actor.AdminID, e.Actor.Action, e.TargetType, e.TargetID, detail)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == detailCheckConstraint {
		return apperr.InvalidInput("後台紀錄的 detail 超過 %d 位元組", MaxDetailBytes)
	}
	return err
}

func (e Entry) validate() error {
	switch {
	case e.Actor.AdminID <= 0:
		return apperr.InvalidInput("後台紀錄需要管理員 ID")
	case e.Actor.Action == "" || len(e.Actor.Action) > 200:
		return apperr.InvalidInput("後台紀錄需要動作（1 到 200 位元組）")
	case !targetTypePattern.MatchString(e.TargetType):
		return apperr.InvalidInput("後台紀錄的對象種類不合")
	case e.TargetID == "" || len(e.TargetID) > 255:
		return apperr.InvalidInput("後台紀錄需要對象 ID（1 到 255 位元組）")
	}
	return nil
}

type Filter struct {
	AdminID    int64
	Action     string
	TargetType string
	TargetID   string
	Since      time.Time
	Until      time.Time

	Limit int
}

const (
	defaultLimit = 100
	maxLimit     = 1000
)

const listSQL = `SELECT id, occurred_at, admin_id, action, target_type, target_id, detail
FROM adminaudit.records
WHERE ($1::bigint = 0 OR admin_id = $1)
  AND ($2::text = '' OR action = $2)
  AND ($3::text = '' OR target_type = $3)
  AND ($4::text = '' OR target_id = $4)
  AND ($5::timestamptz IS NULL OR occurred_at >= $5)
  AND ($6::timestamptz IS NULL OR occurred_at < $6)
ORDER BY occurred_at DESC, id DESC
LIMIT $7`

func (l *Log) List(ctx context.Context, f Filter) ([]Record, error) {
	limit := f.Limit
	switch {
	case limit < 0:
		return nil, apperr.InvalidInput("limit 不得為負")
	case limit == 0:
		limit = defaultLimit
	case limit > maxLimit:
		return nil, apperr.InvalidInput("limit 不得超過 %d", maxLimit)
	}
	rows, err := l.db.Conn(ctx).Query(ctx, listSQL, f.AdminID, f.Action, f.TargetType, f.TargetID, nullTime(f.Since), nullTime(f.Until), limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Record, error) {
		var rec Record
		err := r.Scan(&rec.ID, &rec.OccurredAt, &rec.AdminID, &rec.Action, &rec.TargetType, &rec.TargetID, &rec.Detail)
		return rec, err
	})
	if err != nil {
		return nil, fmt.Errorf("adminaudit: list: %w", err)
	}
	return out, nil
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
