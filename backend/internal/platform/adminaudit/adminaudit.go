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
	"uuid"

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
	AdminID uuid.UUID
	Action  string
}

type Entry struct {
	Actor      Actor
	TargetType string
	TargetID   string
	Detail     map[string]any
}

type Record struct {
	ID         uuid.UUID
	OccurredAt time.Time
	AdminID    uuid.UUID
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
			return apperr.DeveloperOnly(apperr.KindInvalidInput, "admin audit detail is not valid JSON")
		}
	}
	_, err := l.db.Conn(ctx).Exec(ctx, insertSQL, l.now().UTC(), e.Actor.AdminID, e.Actor.Action, e.TargetType, e.TargetID, detail)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == detailCheckConstraint {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("admin audit detail is larger than %d bytes", MaxDetailBytes))
	}
	return err
}

func (e Entry) validate() error {
	switch {
	case e.Actor.AdminID == uuid.Nil():
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "admin audit entry needs an admin ID")
	case e.Actor.Action == "" || len(e.Actor.Action) > 200:
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "admin audit entry needs an action of 1 to 200 bytes")
	case !targetTypePattern.MatchString(e.TargetType):
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "admin audit entry has an invalid target type")
	case e.TargetID == "" || len(e.TargetID) > 255:
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "admin audit entry needs a target ID of 1 to 255 bytes")
	}
	return nil
}

type Filter struct {
	AdminID    uuid.UUID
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
WHERE ($1::uuid IS NULL OR admin_id = $1)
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
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, "limit must not be negative")
	case limit == 0:
		limit = defaultLimit
	case limit > maxLimit:
		return nil, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("limit must not exceed %d", maxLimit))
	}
	rows, err := l.db.Conn(ctx).Query(ctx, listSQL, nullID(f.AdminID), f.Action, f.TargetType, f.TargetID, nullTime(f.Since), nullTime(f.Until), limit)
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

func nullID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil() {
		return nil
	}
	return &id
}

func nullTime(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
