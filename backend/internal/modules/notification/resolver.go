package notification

import (
	"context"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

type Resolver = registry.Resolver

type resolver struct {
	buyers    *buyer.Module
	stores    *seller.Module
	reporters CaseReporters
}

type CaseReporters interface {
	CaseReporters(ctx context.Context, caseID uuid.UUID, side moderation.ReporterSide, afterID int64, size int32) (moderation.ReporterPage, error)
}

func NewResolver(b *buyer.Module, s *seller.Module, reporters CaseReporters) Resolver {
	if b == nil || s == nil || reporters == nil {
		panic("notification.NewResolver：buyer、seller 與 reporters 都必填")
	}
	return resolver{buyers: b, stores: s, reporters: reporters}
}

func (r resolver) Retained() registry.Resolver { return retainedResolver{r} }

type retainedResolver struct{ resolver }

func (r retainedResolver) BuyerAccounts(ctx context.Context, buyerIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(buyerIDs))
	for _, id := range buyerIDs {
		account, err := r.buyers.AccountIDByBuyerID(ctx, id)
		if apperr.KindOf(err) == apperr.KindNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[id] = account
	}
	return out, nil
}

func (r retainedResolver) StoreAccounts(ctx context.Context, storeIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(storeIDs))
	for _, id := range storeIDs {
		st, err := r.stores.Store(ctx, id)
		if apperr.KindOf(err) == apperr.KindNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[id] = st.AccountID
	}
	return out, nil
}

func (r resolver) BuyerAccounts(ctx context.Context, buyerIDs []int64) (map[int64]int64, error) {
	return r.buyers.ResolvePrincipals(ctx, buyerIDs)
}

func (r resolver) StoreAccounts(ctx context.Context, storeIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(storeIDs))
	for _, id := range slices.Compact(slices.Sorted(slices.Values(storeIDs))) {
		st, err := r.stores.Store(ctx, id)
		if apperr.KindOf(err) == apperr.KindNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		if st.Status == seller.Closed {
			continue
		}
		out[id] = st.AccountID
	}
	return out, nil
}

func (r resolver) StoreSuspended(ctx context.Context, storeID int64) (bool, error) {
	st, err := r.stores.Store(ctx, storeID)
	if err != nil {
		return false, err
	}
	return st.Suspended(), nil
}

func (r resolver) BuyersBlockedBetween(ctx context.Context, buyerA, buyerB int64) (bool, error) {
	return r.buyers.IsBlockedBetween(ctx, buyerA, buyerB)
}

func (r resolver) BuyerBlocksStore(ctx context.Context, buyerID, storeID int64) (bool, error) {
	return r.buyers.IsBlockingStore(ctx, buyerID, storeID)
}

func (r resolver) StoreBlocksBuyer(ctx context.Context, storeID, buyerID int64) (bool, error) {
	return r.stores.StoreBlocksBuyer(ctx, storeID, buyerID)
}

func (r resolver) StoreFollowers(ctx context.Context, storeID, afterBuyerID int64, limit int, followedBy time.Time) ([]registry.FollowerRef, error) {
	rows, err := r.buyers.ListLiveFollowerAccounts(ctx, storeID, afterBuyerID, limit, followedBy)
	if err != nil {
		return nil, err
	}
	out := make([]registry.FollowerRef, len(rows))
	for i, f := range rows {
		out[i] = registry.FollowerRef{BuyerID: f.BuyerID, AccountID: f.AccountID}
	}
	return out, nil
}

type storeCodes struct{ stores *seller.Module }

func NewStoreCodes(s *seller.Module) StoreCodes { return storeCodes{stores: s} }

func (c storeCodes) StoreCodes(ctx context.Context, storeIDs []int64) (map[int64]int64, error) {
	ids := slices.Compact(slices.Sorted(slices.Values(storeIDs)))
	out := make(map[int64]int64, len(ids))
	for chunk := range slices.Chunk(ids, seller.MaxBatchSize) {
		cards, err := c.stores.StoreCards(ctx, chunk)
		if err != nil {
			return nil, err
		}
		for _, card := range cards {
			out[card.StoreID] = card.StoreCode
		}
	}
	return out, nil
}

func (r resolver) CaseReporters(ctx context.Context, caseID uuid.UUID, audience model.Audience, afterID int64, limit int) ([]registry.ReporterRef, error) {
	side := moderation.ReporterSideBuyer
	if audience == model.AudienceStore {
		side = moderation.ReporterSideStore
	}
	var out []registry.ReporterRef
	for after := afterID; len(out) < limit; {
		page, err := r.reporters.CaseReporters(ctx, caseID, side, after, int32(min(limit-len(out), int(moderation.MyReportsMaxPageSize)))) //nolint:gosec // 上限是 moderation 的每頁上限
		if err != nil {
			return nil, err
		}
		for _, it := range page.Items {
			id := it.BuyerID
			if side == moderation.ReporterSideStore {
				id = it.StoreID
			}
			out = append(out, registry.ReporterRef{ID: id, ReportID: it.ReportID})
		}
		if page.Next == 0 {
			break
		}
		after = page.Next
	}
	return out, nil
}
