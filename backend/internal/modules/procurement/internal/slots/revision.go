package slots

import "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"

func FromRevision(r store.ProcurementRequestRevision) Set {
	s := Set{
		Item: r.Item, Quantity: r.Quantity, Unit: r.Unit, Spec: r.Spec, BudgetPerUnit: r.BudgetPerUnit, BudgetCurrency: r.Currency,
		DeliveryDate: r.DeliveryDate,
	}
	if len(r.ReferenceImageIds) > 0 {
		s.Images = r.ReferenceImageIds
	}
	if r.RegionCode != nil && r.AdministrativeArea != nil && r.Locality != nil {
		s.Destination = &Destination{RegionCode: *r.RegionCode, AdministrativeArea: *r.AdministrativeArea, Locality: *r.Locality}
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
