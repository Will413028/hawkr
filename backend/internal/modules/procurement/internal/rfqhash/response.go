package rfqhash

import "time"

type SellerResponseInput struct {
	SchemaVersion        string
	ResponseType         string
	SpecNote             string
	OfferedQuantity      int32
	Currency             string
	GoodsAmount          int64
	ShippingAmount       int64
	TotalAmount          int64
	HandlingDays         int32
	PromisedDeliveryDate *time.Time
	ValidUntil           time.Time
	TermsNote            string
	DeviationDisclosure  string
}

func SellerResponse(in SellerResponseInput) (string, error) {
	switch in.SchemaVersion {
	case ResponseSchemaV4:
		return sum(responseV4{
			SchemaVersion: in.SchemaVersion, ResponseType: in.ResponseType, SpecNote: in.SpecNote,
			OfferedQuantity: in.OfferedQuantity, Currency: in.Currency, GoodsAmount: in.GoodsAmount, ShippingAmount: in.ShippingAmount,
			TotalAmount: in.TotalAmount, HandlingDays: in.HandlingDays, PromisedDeliveryDate: calendarDay(in.PromisedDeliveryDate),
			ValidUntil: in.ValidUntil.UTC().Format(time.RFC3339Nano), TermsNote: in.TermsNote, DeviationDisclosure: in.DeviationDisclosure,
		})
	default:
		return "", errVersion(in.SchemaVersion)
	}
}

func calendarDay(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.DateOnly)
	return &s
}

type responseV4 struct {
	SchemaVersion        string  `json:"schemaVersion"`
	ResponseType         string  `json:"responseType"`
	SpecNote             string  `json:"specNote"`
	OfferedQuantity      int32   `json:"offeredQuantity"`
	Currency             string  `json:"currency"`
	GoodsAmount          int64   `json:"goodsAmount"`
	ShippingAmount       int64   `json:"shippingAmount"`
	TotalAmount          int64   `json:"totalAmount"`
	HandlingDays         int32   `json:"handlingDays"`
	PromisedDeliveryDate *string `json:"promisedDeliveryDate"`
	ValidUntil           string  `json:"validUntil"`
	TermsNote            string  `json:"termsNote"`
	DeviationDisclosure  string  `json:"deviationDisclosure"`
}
