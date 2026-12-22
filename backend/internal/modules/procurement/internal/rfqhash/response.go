package rfqhash

import "time"

type SellerResponseInput struct {
	SchemaVersion       string
	ResponseType        string
	SpecNote            string
	OfferedQuantity     int32
	Currency            string
	GoodsAmount         int64
	ShippingAmount      int64
	TaxAmount           int64
	TaxInclusionBasis   string
	TotalAmount         int64
	HandlingDays        int32
	PromisedDelivery    *time.Time
	ValidUntil          time.Time
	TermsNote           string
	DeviationDisclosure string
}

func SellerResponse(in SellerResponseInput) (string, error) {
	switch in.SchemaVersion {
	case SchemaV3:
		return sum(responseV3{
			SchemaVersion: in.SchemaVersion, ResponseType: in.ResponseType, SpecNote: in.SpecNote,
			OfferedQuantity: in.OfferedQuantity, Currency: in.Currency, GoodsAmount: in.GoodsAmount, ShippingAmount: in.ShippingAmount, TaxAmount: in.TaxAmount,
			TaxInclusionBasis: in.TaxInclusionBasis, TotalAmount: in.TotalAmount, HandlingDays: in.HandlingDays, PromisedDelivery: instant(in.PromisedDelivery),
			ValidUntil: in.ValidUntil.UTC().Format(time.RFC3339Nano), TermsNote: in.TermsNote, DeviationDisclosure: in.DeviationDisclosure,
		})
	default:
		return "", errVersion(in.SchemaVersion)
	}
}

func instant(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339Nano)
	return &s
}

type responseV3 struct {
	SchemaVersion       string  `json:"schemaVersion"`
	ResponseType        string  `json:"responseType"`
	SpecNote            string  `json:"specNote"`
	OfferedQuantity     int32   `json:"offeredQuantity"`
	Currency            string  `json:"currency"`
	GoodsAmount         int64   `json:"goodsAmount"`
	ShippingAmount      int64   `json:"shippingAmount"`
	TaxAmount           int64   `json:"taxAmount"`
	TaxInclusionBasis   string  `json:"taxInclusionBasis"`
	TotalAmount         int64   `json:"totalAmount"`
	HandlingDays        int32   `json:"handlingDays"`
	PromisedDelivery    *string `json:"promisedDelivery"`
	ValidUntil          string  `json:"validUntil"`
	TermsNote           string  `json:"termsNote"`
	DeviationDisclosure string  `json:"deviationDisclosure"`
}
