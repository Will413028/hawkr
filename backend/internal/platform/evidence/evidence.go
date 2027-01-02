package evidence

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

const BatchSize = 100

type Row struct {
	ID      uuid.UUID
	Content []byte
	Buyers  []ids.BuyerID
	Stores  []ids.StoreID
}

func ImageIDs(assetIDs ...ids.AssetID) []ids.AssetID {
	out := make([]ids.AssetID, 0, len(assetIDs))
	for _, id := range assetIDs {
		if !id.IsZero() && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

type Claim func(ctx context.Context, now time.Time, after uuid.UUID, limit int32) ([]Row, error)

type Media interface {
	MarkDeleted(context.Context, []ids.AssetID) error
}

type Registrar[O ~string, H any] interface {
	CheckPlacement(context.Context, O, uuid.UUID, H) error
	Place(context.Context, O, uuid.UUID, H) error
}

type Holds[O ~string, H any] struct {
	Registry Registrar[O, H]
	Owner    O
	Lock     func(context.Context, uuid.UUID) error
}

func (h Holds[O, H]) Place(ctx context.Context, id uuid.UUID, holder H) error {
	if h.Lock == nil {
		return errors.New("evidence: hold placement needs a snapshot lock")
	}
	if err := h.Registry.CheckPlacement(ctx, h.Owner, id, holder); err != nil {
		return err
	}
	err := h.Lock(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.DeveloperOnly(apperr.KindNotFound, "evidence snapshot not found")
	}
	if err != nil {
		return fmt.Errorf("evidence: verify snapshot: %w", err)
	}
	return h.Registry.Place(ctx, h.Owner, id, holder)
}

type SnapshotHolds[O ~string] interface {
	UnheldForClearing(context.Context, O, []uuid.UUID, time.Time) ([]uuid.UUID, error)
	ReleaseSnapshots(context.Context, O, []uuid.UUID) error
}

type Retention[O ~string] struct {
	DB        *db.DB
	Registry  SnapshotHolds[O]
	Owner     O
	Media     Media
	Now       func() time.Time
	SecureIDs func([]byte) ([]ids.AssetID, error)
	Delete    func(context.Context, uuid.UUID) error
	Gate      retention.Gate
	Policy    retention.Policy[Row]
}

func (r Retention[O]) Sweep(ctx context.Context, claim Claim) (int64, error) {
	return r.sweep(ctx, claim, r.DB.InTx)
}

func (r Retention[O]) SweepInTx(ctx context.Context, claim Claim) (int64, error) {
	return r.sweep(ctx, claim, func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) })
}

func (r Retention[O]) sweep(ctx context.Context, claim Claim, run func(context.Context, func(context.Context) error) error) (int64, error) {
	var total int64
	var after uuid.UUID
	for {
		var scanned, deleted int
		var next uuid.UUID
		err := run(ctx, func(ctx context.Context) error {
			var err error
			next = after
			scanned, deleted, err = r.batch(ctx, claim, &next)
			return err
		})
		if err != nil {
			return total, err
		}
		after = next
		total += int64(deleted)
		if scanned < BatchSize {
			return total, nil
		}
	}
}

func BuyersOf(row Row) []ids.BuyerID { return row.Buyers }

func StoresOf(row Row) []ids.StoreID { return row.Stores }

func Parties[I comparable](in ...I) []I {
	var zero I
	return slices.DeleteFunc(in, func(id I) bool { return id == zero })
}

func (r Retention[O]) batch(ctx context.Context, claim Claim, after *uuid.UUID) (int, int, error) {
	now := r.Now().UTC()
	rows, err := claim(ctx, now, *after, BatchSize)
	if err != nil {
		return 0, 0, err
	}
	if len(rows) == 0 {
		return 0, 0, nil
	}
	*after = rows[len(rows)-1].ID
	idList := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		idList[i] = row.ID
	}
	unheld, err := r.Registry.UnheldForClearing(ctx, r.Owner, idList, now)
	if err != nil {
		return 0, 0, err
	}
	free := make(map[uuid.UUID]struct{}, len(unheld))
	for _, id := range unheld {
		free[id] = struct{}{}
	}
	candidates := make([]Row, 0, len(rows))
	for _, row := range rows {
		if _, ok := free[row.ID]; ok {
			candidates = append(candidates, row)
		}
	}
	releasable, _, err := r.Policy.Split(ctx, r.Gate, candidates)
	if err != nil {
		return 0, 0, err
	}
	eligible := make([]Row, 0, len(unheld))
	var copies []ids.AssetID
	for _, row := range releasable {
		secure, err := r.SecureIDs(row.Content)
		if err != nil {
			return 0, 0, err
		}
		for _, id := range secure {
			if !id.IsZero() && !slices.Contains(copies, id) {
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
	deleted := make([]uuid.UUID, 0, len(eligible))
	for _, row := range eligible {
		if err := r.Delete(ctx, row.ID); err != nil {
			return 0, 0, err
		}
		deleted = append(deleted, row.ID)
	}
	if len(deleted) > 0 {
		if err := r.Registry.ReleaseSnapshots(ctx, r.Owner, deleted); err != nil {
			return 0, 0, err
		}
	}
	return len(rows), len(deleted), nil
}
