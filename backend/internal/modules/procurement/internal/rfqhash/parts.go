package rfqhash

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

type AudienceInput struct {
	SchemaVersion string
	StoreIDs      []int64
}

func Audience(in AudienceInput) (string, error) {
	switch in.SchemaVersion {
	case SchemaV1:
		ids := in.StoreIDs
		if ids == nil {
			ids = []int64{}
		}
		return sum(audienceV1{SchemaVersion: in.SchemaVersion, StoreIDs: ids})
	default:
		return "", errVersion(in.SchemaVersion)
	}
}

type audienceV1 struct {
	SchemaVersion string  `json:"schemaVersion"`
	StoreIDs      []int64 `json:"storeIds"`
}

type SellerFacingInput struct {
	SchemaVersion    string
	Item             string
	ItemLabel        string
	Quantity         *int32
	Unit             *string
	Packaging        *string
	DeliveryCity     string
	DeliveryDate     *string
	ResponseDeadline *string
	BuyerNote        string
	Range            SellerRange
}

type SellerRange struct {
	BasisQuantity    int32
	BasisUnit        string
	Currency         string
	LowerBoundAmount int64
	UpperBoundAmount int64
}

func SellerFacing(in SellerFacingInput) (string, error) {
	switch in.SchemaVersion {
	case SchemaV1:
		return sum(sellerV1{
			SchemaVersion: in.SchemaVersion, Item: in.Item, ItemLabel: in.ItemLabel, Quantity: in.Quantity, Unit: in.Unit, Packaging: in.Packaging,
			DeliveryCity: in.DeliveryCity, DeliveryDate: in.DeliveryDate, ResponseDeadline: in.ResponseDeadline, BuyerNote: in.BuyerNote,
			Range: sellerRangeV1(in.Range),
		})
	default:
		return "", errVersion(in.SchemaVersion)
	}
}

type sellerV1 struct {
	SchemaVersion    string        `json:"schemaVersion"`
	Item             string        `json:"item"`
	ItemLabel        string        `json:"itemLabel"`
	Quantity         *int32        `json:"quantity"`
	Unit             *string       `json:"unit"`
	Packaging        *string       `json:"packaging"`
	DeliveryCity     string        `json:"deliveryCity"`
	DeliveryDate     *string       `json:"deliveryDate"`
	ResponseDeadline *string       `json:"responseDeadline"`
	BuyerNote        string        `json:"buyerNote"`
	Range            sellerRangeV1 `json:"buyerRequestedRange"`
}

type sellerRangeV1 struct {
	BasisQuantity    int32  `json:"basisQuantity"`
	BasisUnit        string `json:"basisUnit"`
	Currency         string `json:"currency"`
	LowerBoundAmount int64  `json:"lowerBoundAmount"`
	UpperBoundAmount int64  `json:"upperBoundAmount"`
}

func errVersion(v string) error { return fmt.Errorf("rfqhash：不認得的 schema_version %q", v) }

func sum(pre any) (string, error) {
	b, err := json.Marshal(pre)
	if err != nil {
		return "", fmt.Errorf("rfqhash：序列化：%w", err)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
