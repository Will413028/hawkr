package rfqhash

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type AudienceInput struct {
	SchemaVersion string
	StoreIDs      []ids.StoreID
}

func Audience(in AudienceInput) (string, error) {
	switch in.SchemaVersion {
	case SchemaV3:
		storeIDs := in.StoreIDs
		if storeIDs == nil {
			storeIDs = []ids.StoreID{}
		}
		return sum(audienceV3{SchemaVersion: in.SchemaVersion, StoreIDs: storeIDs})
	default:
		return "", errVersion(in.SchemaVersion)
	}
}

type audienceV3 struct {
	SchemaVersion string        `json:"schemaVersion"`
	StoreIDs      []ids.StoreID `json:"storeIds"`
}

type SellerFacingInput struct {
	SchemaVersion      string
	Item               string
	ItemLabel          string
	Spec               string
	ReferenceImageIDs  []ids.ReferenceImageID
	Quantity           *int32
	Unit               *string
	DeliveryArea       DeliveryArea
	DeliveryDate       *string
	ResponseDeadline   *string
	BuyerNote          string
	ExactMatchRequired bool
	Range              SellerRange
}

type DeliveryArea struct {
	RegionCode         string
	AdministrativeArea string
	Locality           string
}

type deliveryAreaV3 struct {
	RegionCode         string `json:"regionCode"`
	AdministrativeArea string `json:"administrativeArea"`
	Locality           string `json:"locality"`
}

type SellerRange struct {
	Currency         string
	LowerBoundAmount int64
	UpperBoundAmount int64
}

func SellerFacing(in SellerFacingInput) (string, error) {
	switch in.SchemaVersion {
	case SchemaV3:
		return sum(sellerV3{
			SchemaVersion: in.SchemaVersion, Item: in.Item, ItemLabel: in.ItemLabel, Spec: in.Spec, ReferenceImageIDs: in.ReferenceImageIDs, Quantity: in.Quantity, Unit: in.Unit,
			DeliveryArea: deliveryAreaV3(in.DeliveryArea), DeliveryDate: in.DeliveryDate, ResponseDeadline: in.ResponseDeadline, BuyerNote: in.BuyerNote,
			ExactMatchRequired: in.ExactMatchRequired, Range: sellerRangeV3(in.Range),
		})
	default:
		return "", errVersion(in.SchemaVersion)
	}
}

type sellerV3 struct {
	SchemaVersion      string                 `json:"schemaVersion"`
	Item               string                 `json:"item"`
	ItemLabel          string                 `json:"itemLabel"`
	Spec               string                 `json:"spec"`
	ReferenceImageIDs  []ids.ReferenceImageID `json:"referenceImageIds,omitempty"`
	Quantity           *int32                 `json:"quantity"`
	Unit               *string                `json:"unit"`
	DeliveryArea       deliveryAreaV3         `json:"deliveryArea"`
	DeliveryDate       *string                `json:"deliveryDate"`
	ResponseDeadline   *string                `json:"responseDeadline"`
	BuyerNote          string                 `json:"buyerNote"`
	ExactMatchRequired bool                   `json:"exactMatchRequired"`
	Range              sellerRangeV3          `json:"buyerRequestedRange"`
}

type sellerRangeV3 struct {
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
