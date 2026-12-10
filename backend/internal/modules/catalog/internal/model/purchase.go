package model

type PurchaseStatus int

const (
	PurchaseOK PurchaseStatus = iota + 1
	PurchaseNotPurchasable
	PurchaseOutOfStock
	PurchaseInsufficientStock
)

type Purchase struct {
	Status    PurchaseStatus
	Available int32
}

func (s SkuSnapshot) Purchase(quantity int32) Purchase {
	availability := AvailabilityOf(s.Status, s.StockQty > 0)
	if !s.Active {
		return Purchase{Status: PurchaseNotPurchasable}
	}
	switch availability {
	case AvailabilityInStock:
		if s.StockQty < quantity {
			return Purchase{Status: PurchaseInsufficientStock, Available: s.StockQty}
		}
		return Purchase{Status: PurchaseOK, Available: s.StockQty}
	case AvailabilityOutOfStock:
		return Purchase{Status: PurchaseOutOfStock}
	case AvailabilityDiscontinued:
		return Purchase{Status: PurchaseNotPurchasable}
	default:
		return Purchase{Status: PurchaseNotPurchasable}
	}
}
