package slots

import "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"

func FromRevision(r store.ProcurementRequestRevision) Set {
	s := Set{
		Item: r.Item, Quantity: r.Quantity, Unit: r.Unit, Packaging: r.Packaging, BudgetPerUnit: r.BudgetPerUnit, BudgetCurrency: r.Currency,
		DeliveryCity: r.DeliveryCity, DeliveryDate: r.DeliveryDate, ExactMatchRequired: r.ExactMatchRequired,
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
