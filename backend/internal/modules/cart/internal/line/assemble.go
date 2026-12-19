package line

import (
	"context"
	"errors"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) assemble(ctx context.Context, lines []model.Line, selected []uuid.UUID) (model.Cart, error) {
	ids := make([]uuid.UUID, len(lines))
	for i, l := range lines {
		ids[i] = l.SkuID
	}
	snaps, err := s.d.Catalog.SkuCartInfo(ctx, ids)
	if err != nil {
		return model.Cart{}, err
	}
	chosen := make(map[uuid.UUID]bool, len(selected))
	for _, id := range selected {
		chosen[id] = true
	}
	var out model.Cart
	index := map[int64]int{}
	quoteLines := map[int64][]seller.ShippingQuoteLine{}
	for _, l := range lines {
		v := model.LineView{Line: l}
		snap, ok := snaps[l.SkuID]
		if !ok {
			return model.Cart{}, missingSku(l.SkuID)
		}
		if snap.Deleted {
			v.Purchase = catalog.Purchase{Status: catalog.PurchaseNotPurchasable}
		} else {
			v.Sku = &snap
			v.Purchase = snap.Purchase(l.Quantity)
		}
		v.MaxQuantity, v.MaxQuantityMessage = quantityLimit(uitext.LocaleFrom(ctx), v.Purchase)
		i, seen := index[snap.StoreID]
		if !seen {
			i = len(out.Groups)
			index[snap.StoreID] = i
			out.Groups = append(out.Groups, model.StoreGroup{StoreID: snap.StoreID, Currency: snap.Currency})
		}
		g := &out.Groups[i]
		g.Lines = append(g.Lines, v)
		out.TotalQuantity += l.Quantity
		if chosen[l.SkuID] && v.Purchase.Status == catalog.PurchaseOK {
			g.SelectedSubtotal += snap.Price * int64(l.Quantity)
			g.ShippingFee = &model.ShippingFeePreview{}
			quoteLines[snap.StoreID] = append(quoteLines[snap.StoreID], seller.ShippingQuoteLine{
				ProductID: snap.ProductID, ShippingProfileID: snap.ShippingProfileID, Quantity: l.Quantity, Subtotal: snap.Price * int64(l.Quantity),
			})
		}
	}
	for i := range out.Groups {
		g := &out.Groups[i]
		if g.ShippingFee == nil {
			continue
		}
		preview, err := s.preview(ctx, g.StoreID, quoteLines[g.StoreID])
		if err != nil {
			return model.Cart{}, err
		}
		g.ShippingFee = &preview
	}
	return out, nil
}

func quantityLimit(loc uitext.Locale, p catalog.Purchase) (int32, *uitext.Message) {
	if p.Status != catalog.PurchaseOK && p.Status != catalog.PurchaseInsufficientStock {
		return 0, nil
	}
	maxQuantity := min(p.Available, int32(model.MaxLineQuantity))
	if maxQuantity <= 0 {
		return 0, nil
	}
	if p.Status == catalog.PurchaseInsufficientStock {
		return maxQuantity, nil
	}
	var message uitext.Message
	if p.Available < model.MaxLineQuantity {
		message = text.CartInsufficientStock(loc, text.CartInsufficientStockArgs{Available: int(maxQuantity)})
	} else {
		message = text.CartQuantityLimitExceeded(loc, text.CartQuantityLimitExceededArgs{Max: int(maxQuantity)})
	}
	return maxQuantity, &message
}

func (s *Service) preview(ctx context.Context, storeID int64, lines []seller.ShippingQuoteLine) (model.ShippingFeePreview, error) {
	quote, err := s.d.Stores.QuoteStoreShippingFee(ctx, storeID, lines, postaladdr.Address{RegionCode: postaladdr.SellerRegion})
	if e := (*apperr.Error)(nil); errors.As(err, &e) && (e.Reason == apperr.ReasonShippingFeeNotConfigured || e.Reason == apperr.ReasonDestinationNotServed) {
		return model.ShippingFeePreview{}, nil
	}
	if err != nil {
		return model.ShippingFeePreview{}, err
	}
	return model.ShippingFeePreview{Configured: true, Fee: quote.Total}, nil
}
