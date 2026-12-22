package procurementwire

import (
	"fmt"
	"time"

	"google.golang.org/genproto/googleapis/type/date"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
)

func Enum[E ~int32](values map[string]int32, prefix, kind, code string) (E, error) {
	v, ok := values[prefix+code]
	if !ok || v == 0 {
		return 0, fmt.Errorf("procurementwire：%s %q 沒有對應的列舉", kind, code)
	}
	return E(v), nil
}

func Date(t *time.Time) *date.Date {
	if t == nil {
		return nil
	}
	return &date.Date{Year: int32(t.Year()), Month: int32(t.Month()), Day: int32(t.Day())} //nolint:gosec // time.Time 的日曆欄位在 Date 的範圍內
}

func DeliveryArea(a procurement.DeliveryArea) *pb.DeliveryArea {
	if a == (procurement.DeliveryArea{}) {
		return nil
	}
	return &pb.DeliveryArea{RegionCode: a.RegionCode, AdministrativeArea: a.AdministrativeArea, Locality: a.Locality}
}

func unitOf(code *string) *commonpb.Unit {
	if code == nil {
		return nil
	}
	return rpc.OptionalUnit(*code)
}

func SellerFacing(p procurement.SellerFacing, publicationVersion string) (*pb.SellerFacingRfq, error) {
	amounts := rpc.NewAmounts(p.Currency)
	out := &pb.SellerFacingRfq{
		Item: p.Item, ItemLabel: p.ItemLabel, Quantity: p.Quantity, Unit: unitOf(p.Unit), Spec: p.Spec, ExactMatchRequired: p.ExactMatchRequired, DeliveryArea: DeliveryArea(p.DeliveryArea),
		DeliveryDate: Date(p.DeliveryDate), ResponseDeadline: Date(&p.ResponseDate), BuyerNote: p.BuyerNote,
		BuyerRequestedRange: &pb.SellerFacingRequestedRange{
			LowerBoundAmount: amounts.Of(p.LowerBoundAmount), UpperBoundAmount: amounts.Of(p.UpperBoundAmount),
		},
		PublicationVersion: publicationVersion,
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func SellerQuote(q procurement.SellerQuote) (*pb.SellerQuote, error) {
	typ, err := Enum[pb.SellerResponseType](pb.SellerResponseType_value, "SELLER_RESPONSE_TYPE_", "回價方式", q.ResponseType)
	if err != nil {
		return nil, err
	}
	tax, err := Enum[pb.TaxInclusionBasis](pb.TaxInclusionBasis_value, "TAX_INCLUSION_BASIS_", "稅別", q.TaxInclusionBasis)
	if err != nil {
		return nil, err
	}
	amounts := rpc.NewAmounts(q.Currency)
	out := &pb.SellerQuote{
		ResponseType: typ, SpecNote: q.SpecNote,
		OfferedQuantity: q.OfferedQuantity, GoodsAmount: amounts.Of(q.GoodsAmount), ShippingAmount: amounts.Of(q.ShippingAmount), TaxAmount: amounts.Of(q.TaxAmount), TaxInclusionBasis: tax,
		TotalAmount: amounts.Of(q.TotalAmount), HandlingDays: &q.HandlingDays, ValidUntilTime: timestamppb.New(q.ValidUntil), TermsNote: q.TermsNote, DeviationDisclosure: q.DeviationDisclosure,
	}
	if q.PromisedDelivery != nil {
		out.PromisedDeliveryTime = timestamppb.New(*q.PromisedDelivery)
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func ReferenceImages(refs []procurement.ReferenceImage, images rpc.Images) []*pb.ReferenceImage {
	var out []*pb.ReferenceImage
	for _, ref := range refs {
		out = append(out, &pb.ReferenceImage{ReferenceImageId: ref.ID.String(), Image: images.Image(ref.ObjectKey)})
	}
	return out
}
