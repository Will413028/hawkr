package candidate

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type OpenStores interface {
	OpenStoreIDs(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]struct{}, error)
}

const (
	MaxStores = 20
	MaxPages  = 5
)

type Query struct {
	CategoryID uuid.UUID
	Keyword    string
}

type Hit struct {
	ProductID ids.ProductID
	StoreID   ids.StoreID
}

type Cursor string

type Page struct {
	Hits []Hit
	Next Cursor
}

type Searcher interface {
	Page(ctx context.Context, q Query, after Cursor) (Page, error)
}

type BlockedStores interface {
	StoreIDsBlockingBuyer(ctx context.Context, buyerID ids.BuyerID, storeIDs []ids.StoreID) (map[ids.StoreID]struct{}, error)
}

func Search(ctx context.Context, s Searcher, open OpenStores, blocks BlockedStores, buyerID ids.BuyerID, q Query) ([]Hit, error) {
	seen := make(map[ids.StoreID]struct{})
	var out []Hit
	var after Cursor
	for page := 1; page <= MaxPages; page++ {
		pg, err := s.Page(ctx, q, after)
		if err != nil {
			return nil, fmt.Errorf("candidate：搜尋第 %d 頁：%w", page, err)
		}
		var fresh []Hit
		for _, h := range pg.Hits {
			if _, dup := seen[h.StoreID]; dup {
				continue
			}
			seen[h.StoreID] = struct{}{}
			fresh = append(fresh, h)
		}
		kept, err := KeepOpen(ctx, open, fresh)
		if err != nil {
			return nil, err
		}
		if kept, err = dropBlocking(ctx, blocks, buyerID, kept); err != nil {
			return nil, err
		}
		out = append(out, kept...)
		if len(out) >= MaxStores {
			return out[:MaxStores], nil
		}
		if pg.Next == "" {
			break
		}
		after = pg.Next
	}
	return out, nil
}

func dropBlocking(ctx context.Context, blocks BlockedStores, buyerID ids.BuyerID, hits []Hit) ([]Hit, error) {
	if len(hits) == 0 {
		return nil, nil
	}
	ids := make([]ids.StoreID, len(hits))
	for i, h := range hits {
		ids[i] = h.StoreID
	}
	blocked, err := blocks.StoreIDsBlockingBuyer(ctx, buyerID, ids)
	if err != nil {
		return nil, fmt.Errorf("candidate：確認店家有沒有封鎖買家：%w", err)
	}
	out := make([]Hit, 0, len(hits))
	for _, h := range hits {
		if _, isBlocked := blocked[h.StoreID]; !isBlocked {
			out = append(out, h)
		}
	}
	return out, nil
}

func KeepOpen(ctx context.Context, open OpenStores, found []Hit) ([]Hit, error) {
	if len(found) == 0 {
		return nil, nil
	}
	seen := make(map[ids.StoreID]struct{}, len(found))
	unique := make([]Hit, 0, len(found))
	ids := make([]ids.StoreID, 0, len(found))
	for _, f := range found {
		if _, dup := seen[f.StoreID]; dup {
			continue
		}
		seen[f.StoreID] = struct{}{}
		unique = append(unique, f)
		ids = append(ids, f.StoreID)
	}
	ok, err := open.OpenStoreIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("candidate：確認店家是否營業中：%w", err)
	}
	out := make([]Hit, 0, len(unique))
	for _, f := range unique {
		if _, isOpen := ok[f.StoreID]; isOpen {
			out = append(out, f)
		}
	}
	return out, nil
}
