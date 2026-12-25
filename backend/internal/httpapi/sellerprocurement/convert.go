package sellerprocurement

import (
	"context"
	"strconv"
	"strings"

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

func quoteAmountsFromProto(ctx context.Context, q *pb.SellerQuote, prefix string) (currency string, goods, shipping, total int64, err error) {
	fields := []struct {
		path string
		m    *moneypb.Money
		dst  *int64
	}{
		{prefix + ".goods_amount", q.GetGoodsAmount(), &goods}, {prefix + ".shipping_amount", q.GetShippingAmount(), &shipping},
		{prefix + ".total_amount", q.GetTotalAmount(), &total},
	}
	for _, f := range fields {
		c, minor, err := rpc.ParseOptionalMoney(ctx, f.path, f.m)
		if err != nil {
			return "", 0, 0, 0, err
		}
		if minor == nil {
			continue
		}
		if currency != "" && c != currency {
			return "", 0, 0, 0, rpc.DeveloperFieldError(f.path, f.path+" must use the same currency as the other amounts in the quote")
		}
		currency, *f.dst = c, *minor
	}
	return currency, goods, shipping, total, nil
}

func quoteInputFromProto(ctx context.Context, q *pb.SellerQuote, prefix string) (procurement.SellerQuoteInput, error) {
	currency, goods, shipping, total, err := quoteAmountsFromProto(ctx, q, prefix)
	if err != nil {
		return procurement.SellerQuoteInput{}, err
	}
	promised, err := rpc.ParseDate(ctx, prefix+".promised_delivery_date", q.GetPromisedDeliveryDate())
	if err != nil {
		return procurement.SellerQuoteInput{}, err
	}
	return procurement.SellerQuoteInput{
		ResponseType:    codeOf(q.GetResponseType().String(), "SELLER_RESPONSE_TYPE_", q.GetResponseType() == pb.SellerResponseType_SELLER_RESPONSE_TYPE_UNSPECIFIED),
		SpecNote:        q.GetSpecNote(),
		OfferedQuantity: q.GetOfferedQuantity(),
		Currency:        currency, GoodsAmount: goods, ShippingAmount: shipping,
		TotalAmount: total, HandlingDays: q.HandlingDays, PromisedDeliveryDate: promised, ValidDays: q.GetValidDays(),
		TermsNote: q.GetTermsNote(), DeviationDisclosure: q.GetDeviationDisclosure(),
	}, nil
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
	out := &pb.SellerPublicationListItem{Publication: summaryToProto(it.Summary), SellerFacingPayload: payload}
	out.Acceptance = acceptanceToProto(it.Acceptance)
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

func acceptanceToProto(a *procurement.SellerAcceptance) *pb.SellerAcceptance {
	if a == nil {
		return nil
	}
	return &pb.SellerAcceptance{OrderNo: a.OrderNo, SellerResponseVersion: versionString(a.Version)}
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
	out.Acceptance = acceptanceToProto(d.Acceptance)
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
