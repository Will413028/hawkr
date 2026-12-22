package slots

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
)

func Load(ctx context.Context, q *store.Queries, buyerID int64, r store.ProcurementRequestRevision) (Set, error) {
	s := FromRevision(r)
	if s.Destination == nil {
		return s, nil
	}
	erased, err := q.IsShipToErased(ctx, store.IsShipToErasedParams{ID: s.Destination.ShipToID, RequestID: r.RequestID, BuyerID: &buyerID})
	if err != nil {
		return Set{}, fmt.Errorf("slots：讀取收件資料狀態：%w", err)
	}
	if erased {
		s.Destination = nil
	}
	return s, nil
}

func FromRevision(r store.ProcurementRequestRevision) Set {
	s := Set{
		Item: r.Item, Quantity: r.Quantity, Unit: r.Unit, Packaging: r.Packaging, BudgetPerUnit: r.BudgetPerUnit, BudgetCurrency: r.Currency,
		DeliveryDate: r.DeliveryDate, ExactMatchRequired: r.ExactMatchRequired,
	}
	if r.ShipToID != nil && r.RegionCode != nil && r.AdministrativeArea != nil && r.Locality != nil {
		s.Destination = &Destination{RegionCode: *r.RegionCode, AdministrativeArea: *r.AdministrativeArea, Locality: *r.Locality, ShipToID: *r.ShipToID}
	}
	if r.ItemResolutionKind != nil && r.ItemResolutionLabel != nil {
		res := Resolution{Kind: ItemResolutionKind(*r.ItemResolutionKind), Label: *r.ItemResolutionLabel}
		if r.ItemResolutionCategoryID != nil {
			res.CategoryID = *r.ItemResolutionCategoryID
		}
		s.Resolution = &res
	}
	return s
}
