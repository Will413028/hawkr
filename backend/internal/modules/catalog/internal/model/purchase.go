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
	switch {
	case !s.Active:
		return Purchase{Status: PurchaseNotPurchasable}
	case s.StockQty <= 0:
		return Purchase{Status: PurchaseOutOfStock}
	case s.StockQty < quantity:
		return Purchase{Status: PurchaseInsufficientStock, Available: s.StockQty}
	default:
		return Purchase{Status: PurchaseOK, Available: s.StockQty}
	}
}
