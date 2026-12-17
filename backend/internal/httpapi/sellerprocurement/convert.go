package sellerprocurement

import (
	"errors"
	"strconv"
	"strings"
	"time"

	moneypb "google.golang.org/genproto/googleapis/type/money"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/procurementwire"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
)

func versionString(v int32) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatInt(int64(v), 10)
}

func codeOf(name, prefix string, zero bool) string {
	if zero {
		return ""
	}
	return strings.TrimPrefix(name, prefix)
}

func timeOf(path string, ts *timestamppb.Timestamp) (*time.Time, error) {
	if ts == nil {
		return nil, nil
	}
	if err := ts.CheckValid(); err != nil {
		return nil, rpc.RequiredField(path, path+" 不是合法的時間")
	}
	t := ts.AsTime()
	return &t, nil
}

func quoteAmountsFromProto(q *pb.SellerQuote, prefix string) (currency string, goods, shipping, tax, total int64, err error) {
	fields := []struct {
		path string
		m    *moneypb.Money
		dst  *int64
	}{
		{prefix + ".goods_amount", q.GetGoodsAmount(), &goods}, {prefix + ".shipping_amount", q.GetShippingAmount(), &shipping},
		{prefix + ".tax_amount", q.GetTaxAmount(), &tax}, {prefix + ".total_amount", q.GetTotalAmount(), &total},
	}
	for _, f := range fields {
		c, minor, err := rpc.ParseOptionalMoney(f.path, f.m)
		if err != nil {
			return "", 0, 0, 0, 0, err
		}
		if minor == nil {
			continue
		}
		if currency != "" && c != currency {
			return "", 0, 0, 0, 0, rpc.MoneyFieldError(f.path, f.path+" 的幣別必須與同一份報價的其他金額相同")
		}
		currency, *f.dst = c, *minor
	}
	return currency, goods, shipping, tax, total, nil
}

func quoteInputFromProto(q *pb.SellerQuote, prefix string) (procurement.SellerQuoteInput, error) {
	currency, goods, shipping, tax, total, err := quoteAmountsFromProto(q, prefix)
	if err != nil {
		return procurement.SellerQuoteInput{}, err
	}
	promised, err := timeOf(prefix+".promised_delivery_time", q.GetPromisedDeliveryTime())
	if err != nil {
		return procurement.SellerQuoteInput{}, err
	}
	validUntil, err := timeOf(prefix+".valid_until_time", q.GetValidUntilTime())
	if err != nil {
		return procurement.SellerQuoteInput{}, err
	}
	return procurement.SellerQuoteInput{
		ResponseType:      codeOf(q.GetResponseType().String(), "SELLER_RESPONSE_TYPE_", q.GetResponseType() == pb.SellerResponseType_SELLER_RESPONSE_TYPE_UNSPECIFIED),
		SpecNote:          q.GetSpecNote(),
		UnitBasisQuantity: q.GetUnitBasis().GetQuantity(), UnitBasisUnit: q.GetUnitBasis().GetUnit(),
		OfferedQuantity: q.GetOfferedQuantity(), OfferedQuantityUnit: q.GetOfferedQuantityUnit(), ConversionBasis: q.GetConversionBasis(),
		Currency: currency, GoodsAmount: goods, ShippingAmount: shipping, TaxAmount: tax,
		TaxInclusionBasis: codeOf(q.GetTaxInclusionBasis().String(), "TAX_INCLUSION_BASIS_", q.GetTaxInclusionBasis() == pb.TaxInclusionBasis_TAX_INCLUSION_BASIS_UNSPECIFIED),
		TotalAmount:       total, LeadTimeDays: q.LeadTimeDays, PromisedDelivery: promised, ValidUntil: validUntil,
		TermsNote: q.GetTermsNote(), DeviationDisclosure: q.GetDeviationDisclosure(),
	}, nil
}

func quoteInputToProto(q procurement.SellerQuoteInput) (*pb.SellerQuote, error) {
	out := &pb.SellerQuote{
		SpecNote: q.SpecNote, OfferedQuantity: q.OfferedQuantity, OfferedQuantityUnit: q.OfferedQuantityUnit, ConversionBasis: q.ConversionBasis,
		LeadTimeDays: q.LeadTimeDays, TermsNote: q.TermsNote, DeviationDisclosure: q.DeviationDisclosure,
	}
	if q.Currency != "" {
		amounts := rpc.NewAmounts(q.Currency)
		out.GoodsAmount, out.ShippingAmount, out.TaxAmount, out.TotalAmount = amounts.Of(q.GoodsAmount), amounts.Of(q.ShippingAmount), amounts.Of(q.TaxAmount), amounts.Of(q.TotalAmount)
		if err := amounts.Err(); err != nil {
			return nil, err
		}
	} else if q.GoodsAmount != 0 || q.ShippingAmount != 0 || q.TaxAmount != 0 || q.TotalAmount != 0 {
		return nil, errors.New("seller quote draft has amounts without a currency")
	}
	if q.UnitBasisQuantity != "" || q.UnitBasisUnit != "" {
		out.UnitBasis = &pb.UnitBasis{Quantity: q.UnitBasisQuantity, Unit: q.UnitBasisUnit}
	}
	var err error
	if q.ResponseType != "" {
		if out.ResponseType, err = procurementwire.Enum[pb.SellerResponseType](pb.SellerResponseType_value, "SELLER_RESPONSE_TYPE_", "回價方式", q.ResponseType); err != nil {
			return nil, err
		}
	}
	if q.TaxInclusionBasis != "" {
		if out.TaxInclusionBasis, err = procurementwire.Enum[pb.TaxInclusionBasis](pb.TaxInclusionBasis_value, "TAX_INCLUSION_BASIS_", "稅別", q.TaxInclusionBasis); err != nil {
			return nil, err
		}
	}
	if q.PromisedDelivery != nil {
		out.PromisedDeliveryTime = timestamppb.New(*q.PromisedDelivery)
	}
	if q.ValidUntil != nil {
		out.ValidUntilTime = timestamppb.New(*q.ValidUntil)
	}
	return out, nil
}

func summaryToProto(s procurement.SellerPublicationSummary) *pb.SellerPublicationSummary {
	return &pb.SellerPublicationSummary{
		PublicationId: s.PublicationID.String(), PublicationVersion: versionString(s.Version), SellerFacingPayloadHash: s.SellerFacingHash,
		PublishTime: timestamppb.New(s.PublishedAt),
	}
}

func itemToProto(it procurement.SellerPublicationItem) (*pb.SellerPublicationListItem, error) {
	payload, err := procurementwire.SellerFacing(it.Payload, versionString(it.Summary.Version))
	if err != nil {
		return nil, err
	}
	out := &pb.SellerPublicationListItem{Publication: summaryToProto(it.Summary), SellerFacingPayload: payload, HasDraft: it.HasDraft}
	if out.WriteClosedReason, err = writeClosedReasonToProto(it.WriteClosedReason); err != nil {
		return nil, err
	}
	if it.LatestResponseStatus != nil {
		status, err := procurementwire.Enum[pb.SellerResponseStatus](pb.SellerResponseStatus_value, "SELLER_RESPONSE_STATUS_", "回價狀態", *it.LatestResponseStatus)
		if err != nil {
			return nil, err
		}
		out.LatestResponseStatus = &status
	}
	return out, nil
}

func draftToProto(d *procurement.SellerDraft) (*pb.SellerResponseDraft, error) {
	if d == nil {
		return nil, nil
	}
	q, err := quoteInputToProto(d.Quote)
	if err != nil {
		return nil, err
	}
	return &pb.SellerResponseDraft{DraftVersion: versionString(d.Version), UpdateTime: timestamppb.New(d.UpdatedAt), Draft: q}, nil
}

func versionToProto(v procurement.SellerResponseVersion) (*pb.SellerResponseVersion, error) {
	status, err := procurementwire.Enum[pb.SellerResponseStatus](pb.SellerResponseStatus_value, "SELLER_RESPONSE_STATUS_", "回價狀態", v.Status)
	if err != nil {
		return nil, err
	}
	q, err := procurementwire.SellerQuote(v.Quote)
	if err != nil {
		return nil, err
	}
	return &pb.SellerResponseVersion{
		SellerResponseId: v.ResponseID.String(), SellerResponseVersion: versionString(v.Version), PublicationId: v.PublicationID.String(), Status: status,
		PayloadHash: v.PayloadHash, SubmitTime: timestamppb.New(v.SubmittedAt), SupersededByVersion: versionString(v.SupersededByVersion),
		OutsideBuyerRequestedRange: v.OutsideRange, Quote: q, Replayed: v.Replayed,
	}, nil
}

func detailToProto(d procurement.SellerPublicationDetail) (*pb.GetSellerPublicationResponse, error) {
	payload, err := procurementwire.SellerFacing(d.Payload, versionString(d.Summary.Version))
	if err != nil {
		return nil, err
	}
	out := &pb.GetSellerPublicationResponse{Publication: summaryToProto(d.Summary), SellerFacingPayload: payload}
	if out.WriteClosedReason, err = writeClosedReasonToProto(d.WriteClosedReason); err != nil {
		return nil, err
	}
	if d.Draft != nil {
		if out.Draft, err = draftToProto(d.Draft); err != nil {
			return nil, err
		}
	}
	if d.Latest != nil {
		if out.LatestResponse, err = versionToProto(*d.Latest); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func writeClosedReasonToProto(code string) (pb.WriteClosedReason, error) {
	if code == "" {
		return pb.WriteClosedReason_WRITE_CLOSED_REASON_UNSPECIFIED, nil
	}
	return procurementwire.Enum[pb.WriteClosedReason](pb.WriteClosedReason_value, "WRITE_CLOSED_REASON_", "停止寫入原因", code)
}

func closureToProto(c procurement.SellerResponseClosure) (*pb.SellerResponseClosure, error) {
	reason, err := writeClosedReasonToProto(c.WriteClosedReason)
	if err != nil {
		return nil, err
	}
	out := &pb.SellerResponseClosure{
		SellerResponseId: c.ResponseID.String(), PublicationId: c.PublicationID.String(), LatestVersion: versionString(c.LatestVersion),
		WithdrawnVersion: versionString(c.WithdrawnVersion), WriteClosedReason: reason,
	}
	if c.WriteClosedAt != nil {
		out.WriteClosedTime = timestamppb.New(*c.WriteClosedAt)
	}
	return out, nil
}
