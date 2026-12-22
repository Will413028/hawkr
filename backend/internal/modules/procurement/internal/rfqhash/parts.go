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
	case SchemaV2:
		ids := in.StoreIDs
		if ids == nil {
			ids = []int64{}
		}
		return sum(audienceV2{SchemaVersion: in.SchemaVersion, StoreIDs: ids})
	default:
		return "", errVersion(in.SchemaVersion)
	}
}

type audienceV2 struct {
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
	DeliveryArea     DeliveryArea
	DeliveryDate     *string
	ResponseDeadline *string
	BuyerNote        string
	Range            SellerRange
}

type DeliveryArea struct {
	RegionCode         string
	AdministrativeArea string
	Locality           string
}

type deliveryAreaV2 struct {
	RegionCode         string `json:"regionCode"`
	AdministrativeArea string `json:"administrativeArea"`
	Locality           string `json:"locality"`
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
	case SchemaV2:
		return sum(sellerV2{
			SchemaVersion: in.SchemaVersion, Item: in.Item, ItemLabel: in.ItemLabel, Quantity: in.Quantity, Unit: in.Unit, Packaging: in.Packaging,
			DeliveryArea: deliveryAreaV2(in.DeliveryArea), DeliveryDate: in.DeliveryDate, ResponseDeadline: in.ResponseDeadline, BuyerNote: in.BuyerNote,
			Range: sellerRangeV2(in.Range),
		})
	default:
		return "", errVersion(in.SchemaVersion)
	}
}

type sellerV2 struct {
	SchemaVersion    string         `json:"schemaVersion"`
	Item             string         `json:"item"`
	ItemLabel        string         `json:"itemLabel"`
	Quantity         *int32         `json:"quantity"`
	Unit             *string        `json:"unit"`
	Packaging        *string        `json:"packaging"`
	DeliveryArea     deliveryAreaV2 `json:"deliveryArea"`
	DeliveryDate     *string        `json:"deliveryDate"`
	ResponseDeadline *string        `json:"responseDeadline"`
	BuyerNote        string         `json:"buyerNote"`
	Range            sellerRangeV2  `json:"buyerRequestedRange"`
}

type sellerRangeV2 struct {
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
