package stock

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/restock"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const (
	kindDeduct  = "DEDUCT"
	kindRestore = "RESTORE"
	kindAdjust  = "ADJUST"
	kindSet     = "SET"
	maxKeyRunes = 200
)

type Deps struct {
	DB    *db.DB
	NewID func() uuid.UUID
	Now   func() time.Time

	Restock *restock.Service
	Written func(ctx context.Context, storeID int64, productID uuid.UUID, set bool, actor *delegatedactor.Actor) error
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) Deduct(ctx context.Context, key string, items []model.StockItem) error {
	items, err := normalize(key, items)
	if err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		opID := s.d.NewID()
		n, err := q.InsertStockOperation(ctx, store.InsertStockOperationParams{ID: opID, IdempotencyKey: key, Kind: kindDeduct, Now: now})
		if err != nil {
			return err
		}
		if n == 0 {
			return s.replay(ctx, q, key, kindDeduct, nil, items)
		}
		for _, it := range items {
			affected, err := q.DeductSkuStock(ctx, store.DeductSkuStockParams{ID: it.SkuID, Quantity: it.Quantity, At: now})
			if err != nil {
				return err
			}
			if affected == 0 {
				return s.whyNotDeducted(ctx, q, it.SkuID, now)
			}
			if err := q.InsertStockMovement(ctx, store.InsertStockMovementParams{OperationID: opID, SkuID: it.SkuID, Delta: -it.Quantity}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) Adjust(ctx context.Context, storeID int64, key string, skuID uuid.UUID, delta int32, actor *delegatedactor.Actor) error {
	if err := checkKey(key); err != nil {
		return err
	}
	if storeID <= 0 || delta == 0 || skuID == uuid.Nil() {
		return model.ErrInvalidStockInput
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		opID := s.d.NewID()
		hash := idempotency.Hash(kindAdjust, skuID.String(), strconv.Itoa(int(delta)))
		n, err := q.InsertStockOperation(ctx, store.InsertStockOperationParams{ID: opID, IdempotencyKey: key, Kind: kindAdjust, StoreID: &storeID, RequestHash: hash, Now: now})
		if err != nil {
			return err
		}
		if n == 0 {
			return s.replayOwn(ctx, q, storeID, key, skuID, kindAdjust, hash, actor)
		}
		affected, err := q.AdjustOwnSkuStock(ctx, store.AdjustOwnSkuStockParams{ID: skuID, StoreID: storeID, Delta: delta, Now: now})
		if err != nil {
			return err
		}
		if affected == 0 {
			if _, err := q.GetOwnLiveSku(ctx, store.GetOwnLiveSkuParams{ID: skuID, StoreID: storeID}); errors.Is(err, pgx.ErrNoRows) {
				return model.ErrSkuNotFound
			} else if err != nil {
				return err
			}
			if delta < 0 {
				return &model.InsufficientStockError{SkuID: skuID}
			}
			return model.ErrInvalidStockInput
		}
		if err := q.InsertStockMovement(ctx, store.InsertStockMovementParams{OperationID: opID, SkuID: skuID, Delta: delta}); err != nil {
			return err
		}
		if err := s.d.Restock.StockIncreased(ctx, skuID, delta); err != nil {
			return err
		}
		return s.written(ctx, q, storeID, skuID, false, actor)
	})
}

func (s *Service) SetQuantity(ctx context.Context, storeID int64, key string, skuID uuid.UUID, quantity, expected int32, actor *delegatedactor.Actor) error {
	if err := checkKey(key); err != nil {
		return err
	}
	if storeID <= 0 || skuID == uuid.Nil() || quantity < 0 || expected < 0 {
		return model.ErrInvalidStockInput
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		opID := s.d.NewID()
		hash := idempotency.Hash(kindSet, skuID.String(), strconv.Itoa(int(quantity)), strconv.Itoa(int(expected)))
		n, err := q.InsertStockOperation(ctx, store.InsertStockOperationParams{ID: opID, IdempotencyKey: key, Kind: kindSet, StoreID: &storeID, RequestHash: hash, Now: now})
		if err != nil {
			return err
		}
		if n == 0 {
			return s.replayOwn(ctx, q, storeID, key, skuID, kindSet, hash, actor)
		}
		affected, err := q.SetOwnSkuStock(ctx, store.SetOwnSkuStockParams{ID: skuID, StoreID: storeID, Quantity: quantity, Expected: expected, Now: now})
		if err != nil {
			return err
		}
		if affected == 0 {
			cur, err := q.GetOwnLiveSku(ctx, store.GetOwnLiveSkuParams{ID: skuID, StoreID: storeID})
			if errors.Is(err, pgx.ErrNoRows) {
				return model.ErrSkuNotFound
			}
			if err != nil {
				return err
			}
			return &model.StockMismatchError{SkuID: skuID, Current: cur.StockQty}
		}
		if delta := quantity - expected; delta != 0 {
			if err := q.InsertStockMovement(ctx, store.InsertStockMovementParams{OperationID: opID, SkuID: skuID, Delta: delta}); err != nil {
				return err
			}
		}
		if expected == 0 {
			if err := s.d.Restock.StockIncreased(ctx, skuID, quantity); err != nil {
				return err
			}
		}
		return s.written(ctx, q, storeID, skuID, true, actor)
	})
}

func (s *Service) written(ctx context.Context, q *store.Queries, storeID int64, skuID uuid.UUID, set bool, actor *delegatedactor.Actor) error {
	if actor == nil {
		return nil
	}
	sku, err := q.GetOwnLiveSku(ctx, store.GetOwnLiveSkuParams{ID: skuID, StoreID: storeID})
	if err != nil {
		return err
	}
	return s.d.Written(ctx, storeID, sku.ProductID, set, actor)
}

func (s *Service) replayOwn(ctx context.Context, q *store.Queries, storeID int64, key string, skuID uuid.UUID, kind string, hash []byte, actor *delegatedactor.Actor) error {
	own, err := q.SkuInStore(ctx, store.SkuInStoreParams{ID: skuID, StoreID: storeID})
	if err != nil {
		return err
	}
	if !own {
		return model.ErrSkuNotFound
	}
	op, err := q.GetStoreStockOperationByKey(ctx, store.GetStoreStockOperationByKeyParams{StoreID: storeID, IdempotencyKey: key})
	if err != nil {
		return err
	}
	if op.Kind != kind || !bytes.Equal(op.RequestHash, hash) {
		return model.ErrIdempotencyKeyReused
	}
	if actor != nil {
		return model.ErrStockReplayed
	}
	return nil
}

func (s *Service) Restore(ctx context.Context, key, deductKey string, items []model.StockItem) error {
	if err := checkKey(key); err != nil {
		return err
	}
	if err := checkKey(deductKey); err != nil {
		return err
	}
	if len(items) > 0 {
		var err error
		if items, err = normalize(key, items); err != nil {
			return err
		}
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		deduct, err := q.GetStockOperationByKey(ctx, deductKey)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && deduct.Kind != kindDeduct) {
			return model.ErrDeductionNotFound
		}
		if err != nil {
			return err
		}
		if _, err := q.LockStockOperation(ctx, deduct.ID); err != nil {
			return err
		}
		opID := s.d.NewID()
		n, err := q.InsertStockOperation(ctx, store.InsertStockOperationParams{ID: opID, IdempotencyKey: key, Kind: kindRestore, DeductOperationID: &deduct.ID, Now: now})
		if err != nil {
			return err
		}
		if n == 0 {
			return s.replay(ctx, q, key, kindRestore, &deduct.ID, items)
		}
		want, err := s.restorable(ctx, q, deduct.ID)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			for _, sku := range sortedSkus(want) {
				if want[sku] > 0 {
					items = append(items, model.StockItem{SkuID: sku, Quantity: want[sku]})
				}
			}
			if len(items) == 0 {
				return model.ErrRestoreExceedsDeduction
			}
		}
		for _, it := range items {
			if it.Quantity > want[it.SkuID] {
				return model.ErrRestoreExceedsDeduction
			}
			if _, err := q.RestoreSkuStock(ctx, store.RestoreSkuStockParams{ID: it.SkuID, Quantity: it.Quantity, Now: now}); err != nil {
				return err
			}
			if err := q.InsertStockMovement(ctx, store.InsertStockMovementParams{OperationID: opID, SkuID: it.SkuID, Delta: it.Quantity}); err != nil {
				return err
			}
			if err := s.d.Restock.StockIncreased(ctx, it.SkuID, it.Quantity); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) restorable(ctx context.Context, q *store.Queries, deductID uuid.UUID) (map[uuid.UUID]int32, error) {
	moves, err := q.ListStockMovements(ctx, deductID)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]int32, len(moves))
	for _, m := range moves {
		out[m.SkuID] = -m.Delta
	}
	restored, err := q.SumRestoredBySku(ctx, &deductID)
	if err != nil {
		return nil, err
	}
	for _, r := range restored {
		out[r.SkuID] -= r.Restored
	}
	return out, nil
}

func (s *Service) replay(ctx context.Context, q *store.Queries, key, kind string, deductID *uuid.UUID, items []model.StockItem) error {
	op, err := q.GetStockOperationByKey(ctx, key)
	if err != nil {
		return err
	}
	if op.Kind != kind || (deductID == nil) != (op.DeductOperationID == nil) || (deductID != nil && *deductID != *op.DeductOperationID) {
		return model.ErrIdempotencyKeyReused
	}
	if len(items) == 0 {
		return nil
	}
	moves, err := q.ListStockMovements(ctx, op.ID)
	if err != nil {
		return err
	}
	if len(moves) != len(items) {
		return model.ErrIdempotencyKeyReused
	}
	for i, m := range moves {
		delta := items[i].Quantity
		if kind == kindDeduct {
			delta = -delta
		}
		if m.SkuID != items[i].SkuID || m.Delta != delta {
			return model.ErrIdempotencyKeyReused
		}
	}
	return nil
}

func (s *Service) whyNotDeducted(ctx context.Context, q *store.Queries, sku uuid.UUID, now time.Time) error {
	state, err := q.GetLiveSkuStock(ctx, store.GetLiveSkuStockParams{At: now, ID: sku})
	if errors.Is(err, pgx.ErrNoRows) {
		return model.ErrSkuNotFound
	}
	if err != nil {
		return err
	}
	if !state.ProductVisible {
		return model.ErrProductNotPurchasable
	}
	return &model.InsufficientStockError{SkuID: sku}
}

func checkKey(key string) error {
	if n := utf8.RuneCountInString(key); n < 1 || n > maxKeyRunes || trimtext.Trim(key) != key {
		return model.ErrInvalidStockInput
	}
	return nil
}

func normalize(key string, items []model.StockItem) ([]model.StockItem, error) {
	if err := checkKey(key); err != nil {
		return nil, err
	}
	if len(items) == 0 || len(items) > model.MaxStockItems {
		return nil, model.ErrInvalidStockInput
	}
	out := slices.Clone(items)
	slices.SortFunc(out, func(a, b model.StockItem) int { return bytes.Compare(a.SkuID[:], b.SkuID[:]) })
	for i, it := range out {
		if it.Quantity <= 0 || (i > 0 && out[i-1].SkuID == it.SkuID) {
			return nil, model.ErrInvalidStockInput
		}
	}
	return out, nil
}

func sortedSkus(m map[uuid.UUID]int32) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return out
}
