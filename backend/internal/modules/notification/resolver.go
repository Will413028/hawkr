package notification

import (
	"context"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/app"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type resolver struct {
	buyers    *buyer.Module
	stores    *seller.Module
	reporters caseReporters
}

type caseReporters interface {
	CaseReporters(ctx context.Context, caseID ids.CaseID, side moderation.ReporterSide, afterID uuid.UUID, size int32) (moderation.ReporterPage, error)
}

func newResolver(b *buyer.Module, s *seller.Module, reporters caseReporters) registry.Resolver {
	return resolver{buyers: b, stores: s, reporters: reporters}
}

func (r resolver) Retained() registry.Resolver { return retainedResolver{r} }

type retainedResolver struct{ resolver }

func (r retainedResolver) BuyerAccounts(ctx context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	out := make(map[ids.BuyerID]ids.AccountID, len(buyerIDs))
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

func (r retainedResolver) StoreAccounts(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
	out := make(map[ids.StoreID]ids.AccountID, len(storeIDs))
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

func (r resolver) BuyerAccounts(ctx context.Context, buyerIDs []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return r.buyers.ResolvePrincipals(ctx, buyerIDs)
}

func (r resolver) StoreAccounts(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) {
	out := make(map[ids.StoreID]ids.AccountID, len(storeIDs))
	for _, id := range slices.Compact(slices.SortedFunc(slices.Values(storeIDs), ids.StoreID.Compare)) {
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

func (r resolver) StoreSuspended(ctx context.Context, storeID ids.StoreID) (bool, error) {
	st, err := r.stores.Store(ctx, storeID)
	if err != nil {
		return false, err
	}
	return st.Suspended(), nil
}

func (r resolver) BuyersBlockedBetween(ctx context.Context, buyerA, buyerB ids.BuyerID) (bool, error) {
	return r.buyers.IsBlockedBetween(ctx, buyerA, buyerB)
}

func (r resolver) BuyerBlocksStore(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID) (bool, error) {
	return r.buyers.IsBlockingStore(ctx, buyerID, storeID)
}

func (r resolver) StoreBlocksBuyer(ctx context.Context, storeID ids.StoreID, buyerID ids.BuyerID) (bool, error) {
	return r.stores.StoreBlocksBuyer(ctx, storeID, buyerID)
}

func (r resolver) StoreFollowers(ctx context.Context, storeID ids.StoreID, afterBuyerID ids.BuyerID, limit int, followedBy time.Time) ([]registry.FollowerRef, error) {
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

func newStoreCodes(s *seller.Module) app.StoreCodes { return storeCodes{stores: s} }

func (c storeCodes) StoreCodes(ctx context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error) {
	matched := slices.Compact(slices.SortedFunc(slices.Values(storeIDs), ids.StoreID.Compare))
	out := make(map[ids.StoreID]int64, len(matched))
	for chunk := range slices.Chunk(matched, seller.MaxBatchSize) {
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

func (r resolver) CaseReporters(ctx context.Context, caseID ids.CaseID, audience model.Audience, afterID uuid.UUID, limit int) ([]registry.ReporterRef, error) {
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
			reporter := registry.BuyerPrincipal(it.BuyerID)
			if side == moderation.ReporterSideStore {
				reporter = registry.StorePrincipal(it.StoreID)
			}
			out = append(out, registry.ReporterRef{Principal: reporter, ReportID: it.ReportID, Mark: string(it.Mark)})
		}
		if page.Next == uuid.Nil() {
			break
		}
		after = page.Next
	}
	return out, nil
}
