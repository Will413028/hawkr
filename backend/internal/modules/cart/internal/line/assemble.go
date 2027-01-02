package line

import (
	"context"
	"errors"

	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/cart/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (s *Service) assemble(ctx context.Context, buyerID ids.BuyerID, lines []model.Line, selected []ids.SkuID) (model.Cart, error) {
	skuIDs := make([]ids.SkuID, len(lines))
	for i, l := range lines {
		skuIDs[i] = l.SkuID
	}
	snaps, err := s.d.Catalog.SkuCartInfo(ctx, skuIDs)
	if err != nil {
		return model.Cart{}, err
	}
	dest, err := s.destination(ctx, buyerID)
	if err != nil {
		return model.Cart{}, err
	}
	chosen := make(map[ids.SkuID]bool, len(selected))
	for _, id := range selected {
		chosen[id] = true
	}
	stored, err := s.shippingSelections(ctx, buyerID)
	if err != nil {
		return model.Cart{}, err
	}
	out := model.Cart{ShippingDestination: dest}
	index := map[ids.StoreID]int{}
	quoteLines := map[ids.StoreID][]shipping.ShippingQuoteLine{}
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
			quoteLines[snap.StoreID] = append(quoteLines[snap.StoreID], shipping.ShippingQuoteLine{
				ProductID: snap.ProductID, ShippingProfileID: snap.ShippingProfileID, Quantity: l.Quantity, Subtotal: snap.Price * int64(l.Quantity),
			})
		}
	}
	for i := range out.Groups {
		g := &out.Groups[i]
		if g.ShippingFee == nil {
			continue
		}
		preview, err := s.preview(ctx, g.StoreID, quoteLines[g.StoreID], dest, stored)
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

func (s *Service) destination(ctx context.Context, buyerID ids.BuyerID) (*model.ShippingDestination, error) {
	addr, ok, err := s.d.Buyers.DefaultAddress(ctx, buyerID)
	if err != nil || !ok {
		return nil, err
	}
	return &model.ShippingDestination{RegionCode: addr.Postal.RegionCode, AdministrativeArea: addr.Postal.AdministrativeArea, Locality: addr.Postal.Locality}, nil
}

func (s *Service) shippingSelections(ctx context.Context, buyerID ids.BuyerID) (map[ids.StoreID]string, error) {
	rows, err := s.q(ctx).ListShippingSelections(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	out := make(map[ids.StoreID]string, len(rows))
	for _, r := range rows {
		if r.OptionID == nil {
			out[r.StoreID] = shipping.CombinedOptionHandle
		} else {
			out[r.StoreID] = r.OptionID.String()
		}
	}
	return out, nil
}

func (s *Service) preview(ctx context.Context, storeID ids.StoreID, lines []shipping.ShippingQuoteLine, dest *model.ShippingDestination, stored map[ids.StoreID]string) (model.ShippingFeePreview, error) {
	if dest == nil {
		return model.ShippingFeePreview{State: model.ShippingFeeAddressRequired}, nil
	}
	quote, err := s.d.Shipping.QuoteStoreShippingFee(ctx, storeID, lines, postaladdr.Address{RegionCode: dest.RegionCode, AdministrativeArea: dest.AdministrativeArea, Locality: dest.Locality})
	if e := (*apperr.Error)(nil); errors.As(err, &e) {
		switch e.Reason {
		case apperr.ReasonShippingFeeNotConfigured:
			return model.ShippingFeePreview{State: model.ShippingFeeNotConfigured}, nil
		case apperr.ReasonDestinationNotServed:
			return model.ShippingFeePreview{State: model.ShippingFeeNotServed}, nil
		}
	}
	if err != nil {
		return model.ShippingFeePreview{}, err
	}
	options := make([]model.ShippingOption, len(quote.Options))
	for i, o := range quote.Options {
		options[i] = model.ShippingOption{Handle: o.Handle, Name: o.Name, Fee: o.Fee}
	}
	if len(options) == 0 {
		return model.ShippingFeePreview{State: model.ShippingFeeNotServed}, nil
	}
	handle, has := stored[storeID]
	chosen, changed := choose(options, handle, has)
	return model.ShippingFeePreview{
		State: model.ShippingFeeAmount, Fee: options[chosen].Fee, Options: options, SelectedHandle: options[chosen].Handle, SelectionChanged: changed,
	}, nil
}

func choose(options []model.ShippingOption, stored string, hasStored bool) (int, bool) {
	cheapest := 0
	for i, o := range options {
		if o.Fee < options[cheapest].Fee {
			cheapest = i
		}
	}
	if !hasStored {
		return cheapest, false
	}
	for i, o := range options {
		if o.Handle == stored {
			return i, false
		}
	}
	return cheapest, true
}
