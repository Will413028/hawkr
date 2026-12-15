package evidence

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

const BatchSize = 100

type Row struct {
	ID      uuid.UUID
	Content []byte
}

type Claim func(ctx context.Context, now time.Time, after uuid.UUID, limit int32) ([]Row, error)

type Media interface {
	MarkDeleted(context.Context, []uuid.UUID) error
}

type Holds struct {
	Registry *preservation.Registry
	Owner    preservation.Owner
	Lock     func(context.Context, uuid.UUID) error
}

func (h Holds) Place(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	if h.Lock == nil {
		return errors.New("evidence: hold placement needs a snapshot lock")
	}
	return h.Registry.Place(ctx, h.Owner, id, holder, func(ctx context.Context, id uuid.UUID) (bool, error) {
		err := h.Lock(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return err == nil, err
	})
}

func (h Holds) PlaceLocked(ctx context.Context, id uuid.UUID, holder preservation.Holder) error {
	return h.Registry.Place(ctx, h.Owner, id, holder, func(context.Context, uuid.UUID) (bool, error) { return true, nil })
}

type Retention struct {
	DB        *db.DB
	Registry  *preservation.Registry
	Owner     preservation.Owner
	Media     Media
	Now       func() time.Time
	SecureIDs func([]byte) ([]uuid.UUID, error)
	Delete    func(context.Context, uuid.UUID) error
}

func (r Retention) Sweep(ctx context.Context, claim Claim) (int64, error) {
	var total int64
	var after uuid.UUID
	for {
		var scanned, deleted int
		err := r.DB.InTx(ctx, func(ctx context.Context) error {
			var err error
			scanned, deleted, err = r.batch(ctx, claim, &after)
			return err
		})
		if err != nil {
			return total, err
		}
		total += int64(deleted)
		if scanned < BatchSize {
			return total, nil
		}
	}
}

func (r Retention) SweepInTx(ctx context.Context, claim Claim) (int64, error) {
	var total int64
	var after uuid.UUID
	for {
		scanned, deleted, err := r.batch(ctx, claim, &after)
		if err != nil {
			return total, err
		}
		total += int64(deleted)
		if scanned < BatchSize {
			return total, nil
		}
	}
}

func (r Retention) batch(ctx context.Context, claim Claim, after *uuid.UUID) (int, int, error) {
	now := r.Now().UTC()
	rows, err := claim(ctx, now, *after, BatchSize)
	if err != nil {
		return 0, 0, err
	}
	if len(rows) == 0 {
		return 0, 0, nil
	}
	*after = rows[len(rows)-1].ID
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	unheld, err := r.Registry.Unheld(ctx, r.Owner, ids, now)
	if err != nil {
		return 0, 0, err
	}
	free := make(map[uuid.UUID]struct{}, len(unheld))
	for _, id := range unheld {
		free[id] = struct{}{}
	}
	eligible := make([]Row, 0, len(unheld))
	var copies []uuid.UUID
	for _, row := range rows {
		if _, ok := free[row.ID]; !ok {
			continue
		}
		secure, err := r.SecureIDs(row.Content)
		if err != nil {
			return 0, 0, err
		}
		for _, id := range secure {
			if id != uuid.Nil() && !slices.Contains(copies, id) {
				copies = append(copies, id)
			}
		}
		eligible = append(eligible, row)
	}
	if len(copies) > 0 {
		if r.Media == nil {
			return 0, 0, fmt.Errorf("%s: evidence media is unavailable", r.Owner)
		}
		if err := r.Media.MarkDeleted(ctx, copies); err != nil {
			return 0, 0, err
		}
	}
	for _, row := range eligible {
		if err := r.Delete(ctx, row.ID); err != nil {
			return 0, 0, err
		}
	}
	return len(rows), len(eligible), nil
}
