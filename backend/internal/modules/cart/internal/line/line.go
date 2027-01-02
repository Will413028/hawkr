package line

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Catalog interface {
	SkuCartInfo(ctx context.Context, skuIDs []ids.SkuID) (map[ids.SkuID]catalog.SkuSnapshot, error)
}

type Stores interface {
	StoreIDsByAccount(ctx context.Context, accountID ids.AccountID) ([]ids.StoreID, error)
}

type Shipping interface {
	QuoteStoreShippingFee(ctx context.Context, storeID ids.StoreID, lines []shipping.ShippingQuoteLine, dest postaladdr.Address) (shipping.ShippingQuote, error)
}

type Buyers interface {
	DefaultAddress(ctx context.Context, buyerID ids.BuyerID) (buyer.Address, bool, error)
	AccountIDByBuyerID(ctx context.Context, buyerID ids.BuyerID) (ids.AccountID, error)
	RequireNotClosed(ctx context.Context, buyerID ids.BuyerID) error
}

type Deps struct {
	DB            *db.DB
	Catalog       Catalog
	Stores        Stores
	Shipping      Shipping
	Buyers        Buyers
	BuyerAccounts func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error)
	Jobs          jobs.Enqueuer
	Now           func() time.Time
	Preservation  *preservation.Module
}

type Service struct {
	d    Deps
	gate retention.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: retention.NewBuyerGate(d.Preservation, d.BuyerAccounts)}
}

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) Get(ctx context.Context, buyerID ids.BuyerID, selected []ids.SkuID) (model.Cart, error) {
	selected = distinct(selected)
	if len(selected) > model.MaxGetCartRequestSelectedSkuIds {
		return model.Cart{}, apperr.ForUser(apperr.KindInvalidInput, text.CartSkuIdsInvalid(uitext.LocaleFrom(ctx), text.CartSkuIdsInvalidArgs{Max: model.MaxGetCartRequestSelectedSkuIds})).On("selected_sku_ids")
	}
	rows, err := s.q(ctx).ListLines(ctx, buyerID)
	if err != nil {
		return model.Cart{}, err
	}
	lines := make([]model.Line, len(rows))
	for i, r := range rows {
		lines[i] = model.Line{SkuID: r.SkuID, Quantity: r.Quantity, AddedAt: r.CreatedAt}
	}
	return s.assemble(ctx, buyerID, lines, selected)
}

func (s *Service) Add(ctx context.Context, owner model.Owner, skuID ids.SkuID, quantity int32) error {
	if err := checkQuantity(ctx, quantity); err != nil {
		return err
	}
	snap, err := s.sku(ctx, skuID)
	if err != nil {
		return err
	}
	if !snap.Public {
		_, err := s.q(ctx).LineQuantity(ctx, store.LineQuantityParams{BuyerID: owner.BuyerID, SkuID: skuID})
		if errors.Is(err, pgx.ErrNoRows) {
			return skuNotFound(ctx)
		}
		if err != nil {
			return err
		}
	}
	if err := s.checkNotOwnStore(ctx, owner.AccountID, snap.StoreID); err != nil {
		return err
	}
	now := s.d.Now().UTC()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.d.Buyers.RequireNotClosed(ctx, owner.BuyerID); err != nil {
			return err
		}
		if err := q.OpenCart(ctx, store.OpenCartParams{BuyerID: owner.BuyerID, Now: now}); err != nil {
			return err
		}
		existing, err := q.LineQuantity(ctx, store.LineQuantityParams{BuyerID: owner.BuyerID, SkuID: skuID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			count, err := q.CountLines(ctx, owner.BuyerID)
			if err != nil {
				return err
			}
			if count >= model.MaxLines {
				return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the cart already holds the maximum number of lines").WithReason(apperr.ReasonCartLineLimitReached).WithMetadata("max", strconv.Itoa(model.MaxLines))
			}
		case err != nil:
			return err
		}
		total := existing + quantity
		if total > model.MaxLineQuantity {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.CartQuantityLimitExceeded(uitext.LocaleFrom(ctx), text.CartQuantityLimitExceededArgs{Max: model.MaxLineQuantity}))
		}
		if err := purchaseError(snap.Purchase(total)); err != nil {
			return err
		}
		return q.UpsertLine(ctx, store.UpsertLineParams{BuyerID: owner.BuyerID, SkuID: skuID, Quantity: total, Now: now})
	})
}

func (s *Service) SetQuantity(ctx context.Context, owner model.Owner, skuID ids.SkuID, quantity int32) error {
	if err := checkQuantity(ctx, quantity); err != nil {
		return err
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.d.Buyers.RequireNotClosed(ctx, owner.BuyerID); err != nil {
			return err
		}
		locked, err := q.LockCart(ctx, owner.BuyerID)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return lineNotFound(ctx)
		}
		if _, err := q.LineQuantity(ctx, store.LineQuantityParams{BuyerID: owner.BuyerID, SkuID: skuID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return lineNotFound(ctx)
			}
			return err
		}
		snaps, err := s.d.Catalog.SkuCartInfo(ctx, []ids.SkuID{skuID})
		if err != nil {
			return err
		}
		snap, ok := snaps[skuID]
		if !ok {
			return missingSku(skuID)
		}
		if err := s.checkNotOwnStore(ctx, owner.AccountID, snap.StoreID); err != nil {
			return err
		}
		if err := purchaseError(snap.Purchase(quantity)); err != nil {
			return err
		}
		if _, err := q.UpdateLineQuantity(ctx, store.UpdateLineQuantityParams{BuyerID: owner.BuyerID, SkuID: skuID, Quantity: quantity}); err != nil {
			return err
		}
		return q.TouchCart(ctx, store.TouchCartParams{BuyerID: owner.BuyerID, Now: s.d.Now().UTC()})
	})
}

func parseHandle(ctx context.Context, handle string) (*ids.ShippingOptionID, error) {
	if handle == shipping.CombinedOptionHandle {
		return nil, nil
	}
	id, err := ids.Parse[ids.ShippingOptionID](handle)
	if err != nil || id.IsZero() || id.String() != handle {
		return nil, apperr.ForUser(apperr.KindInvalidInput, text.CartShippingOptionInvalid(uitext.LocaleFrom(ctx))).On("option_handle")
	}
	return &id, nil
}

func (s *Service) SetShippingSelection(ctx context.Context, buyerID ids.BuyerID, storeID ids.StoreID, handle string, selected []ids.SkuID) error {
	optionID, err := parseHandle(ctx, handle)
	if err != nil {
		return err
	}
	current, err := s.Get(ctx, buyerID, selected)
	if err != nil {
		return err
	}
	l := uitext.LocaleFrom(ctx)
	var group *model.StoreGroup
	for i := range current.Groups {
		if current.Groups[i].StoreID == storeID {
			group = &current.Groups[i]
		}
	}
	if group == nil {
		return apperr.ForUser(apperr.KindNotFound, text.CartShippingStoreNotInCart(l))
	}
	if p := group.ShippingFee; p != nil && len(p.Options) > 0 && !slices.ContainsFunc(p.Options, func(o model.ShippingOption) bool { return o.Handle == handle }) {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.CartShippingOptionUnavailable(l))
	}
	now := s.d.Now().UTC()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		if err := s.d.Buyers.RequireNotClosed(ctx, buyerID); err != nil {
			return err
		}
		locked, err := q.LockCart(ctx, buyerID)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			return apperr.ForUser(apperr.KindNotFound, text.CartShippingStoreNotInCart(l))
		}
		if err := q.UpsertShippingSelection(ctx, store.UpsertShippingSelectionParams{BuyerID: buyerID, StoreID: storeID, OptionID: optionID, Now: now}); err != nil {
			return err
		}
		return q.TouchCart(ctx, store.TouchCartParams{BuyerID: buyerID, Now: now})
	})
}

func (s *Service) Remove(ctx context.Context, buyerID ids.BuyerID, skuIDs []ids.SkuID) error {
	skuIDs = distinct(skuIDs)
	if len(skuIDs) == 0 || len(skuIDs) > model.MaxRemoveCartItemsRequestSkuIds {
		return apperr.ForUser(apperr.KindInvalidInput, text.CartSkuIdsInvalid(uitext.LocaleFrom(ctx), text.CartSkuIdsInvalidArgs{Max: model.MaxRemoveCartItemsRequestSkuIds})).On("sku_ids")
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Buyers.RequireNotClosed(ctx, buyerID); err != nil {
			return err
		}
		return s.deleteLocked(ctx, buyerID, skuIDs)
	})
}

func (s *Service) deleteLocked(ctx context.Context, buyerID ids.BuyerID, skuIDs []ids.SkuID) error {
	q := s.q(ctx)
	locked, err := q.LockCart(ctx, buyerID)
	if err != nil || len(locked) == 0 {
		return err
	}
	n, err := q.DeleteLines(ctx, store.DeleteLinesParams{BuyerID: buyerID, SkuIds: ids.UUIDs(skuIDs)})
	if err != nil || n == 0 {
		return err
	}
	return q.TouchCart(ctx, store.TouchCartParams{BuyerID: buyerID, Now: s.d.Now().UTC()})
}

func distinct[I comparable](values []I) []I {
	seen := make(map[I]bool, len(values))
	out := make([]I, 0, len(values))
	for _, id := range values {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func (s *Service) RemovePurchased(ctx context.Context, buyerID ids.BuyerID, purchased []model.Purchased) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errNoCallerTx
	}
	totals := map[ids.SkuID]int32{}
	var skuIDs []ids.SkuID
	for _, p := range purchased {
		if p.Quantity < 1 {
			return errPurchasedQuantity
		}
		if _, seen := totals[p.SkuID]; !seen {
			skuIDs = append(skuIDs, p.SkuID)
		}
		totals[p.SkuID] += p.Quantity
	}
	if len(skuIDs) == 0 {
		return nil
	}
	quantities := make([]int32, len(skuIDs))
	for i, id := range skuIDs {
		quantities[i] = totals[id]
	}
	q := s.q(ctx)
	locked, err := q.LockCart(ctx, buyerID)
	if err != nil || len(locked) == 0 {
		return err
	}
	deleted, err := q.DeletePurchasedLines(ctx, store.DeletePurchasedLinesParams{BuyerID: buyerID, SkuIds: ids.UUIDs(skuIDs), Quantities: quantities})
	if err != nil {
		return err
	}
	decremented, err := q.DecrementPurchasedLines(ctx, store.DecrementPurchasedLinesParams{BuyerID: buyerID, SkuIds: ids.UUIDs(skuIDs), Quantities: quantities})
	if err != nil || deleted+decremented == 0 {
		return err
	}
	return q.TouchCart(ctx, store.TouchCartParams{BuyerID: buyerID, Now: s.d.Now().UTC()})
}

func missingSku(id ids.SkuID) error {
	return fmt.Errorf("cart：購物車的規格 %s 在 catalog 不存在", id)
}

var (
	errNoCallerTx        = errors.New("cart：移除已購買的件數要在呼叫方的 transaction 內")
	errPurchasedQuantity = errors.New("cart：已購買的件數要是正整數")
)

func (s *Service) sku(ctx context.Context, skuID ids.SkuID) (catalog.SkuSnapshot, error) {
	snaps, err := s.d.Catalog.SkuCartInfo(ctx, []ids.SkuID{skuID})
	if err != nil {
		return catalog.SkuSnapshot{}, err
	}
	snap, ok := snaps[skuID]
	if !ok {
		return catalog.SkuSnapshot{}, skuNotFound(ctx)
	}
	return snap, nil
}

func skuNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.CartSkuNotFound(uitext.LocaleFrom(ctx)))
}

func (s *Service) checkNotOwnStore(ctx context.Context, accountID ids.AccountID, storeID ids.StoreID) error {
	own, err := s.d.Stores.StoreIDsByAccount(ctx, accountID)
	if err != nil {
		return err
	}
	if slices.Contains(own, storeID) {
		return apperr.ForUser(apperr.KindFailedPrecondition, text.CartOwnStoreItem(uitext.LocaleFrom(ctx)))
	}
	return nil
}

func checkQuantity(ctx context.Context, quantity int32) error {
	if quantity < 1 || quantity > model.MaxLineQuantity {
		return apperr.ForUser(apperr.KindInvalidInput, text.CartQuantityInvalid(uitext.LocaleFrom(ctx), text.CartQuantityInvalidArgs{Max: model.MaxLineQuantity})).On("quantity")
	}
	return nil
}

func lineNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.CartLineNotFound(uitext.LocaleFrom(ctx)))
}

func purchaseError(p catalog.Purchase) error {
	switch p.Status {
	case catalog.PurchaseOK:
		return nil
	case catalog.PurchaseOutOfStock:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the sku is out of stock").WithReason(apperr.ReasonOutOfStock)
	case catalog.PurchaseInsufficientStock:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the requested quantity exceeds the available stock").WithReason(apperr.ReasonInsufficientStock).WithMetadata("availableQuantity", strconv.Itoa(int(p.Available)))
	case catalog.PurchaseNotPurchasable:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
	}
	return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the product is not purchasable").WithReason(apperr.ReasonProductNotPurchasable)
}
