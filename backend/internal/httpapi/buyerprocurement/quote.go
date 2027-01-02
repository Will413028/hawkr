package buyerprocurement

import (
	"context"
	"strconv"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/postal"
	"github.com/Will413028/hawkr/backend/internal/httpapi/procurementwire"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	modordering "github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

var quotePaths = postal.Merge(rpc.FieldPaths{
	"page_size": "page_size", "page_token": "page_token", "seller_response_version": "seller_response_version",
	"expected_seller_response_version": "expected_seller_response_version", "expected_seller_facing_hash": "expected_seller_facing_hash",
	"client_request_id": "client_request_id",
	"receiver_name":     "receiver_name", "receiver_phone": "receiver_phone",
}, postal.Paths("destination", "destination"))

func sellerResponseVersion(path, raw string) (int32, error) {
	if raw == "" {
		return 0, rpc.DeveloperFieldError(path, path+" must not be empty")
	}
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil || v <= 0 {
		return 0, rpc.DeveloperFieldError(path, path+" must be a valid version")
	}
	return int32(v), nil
}

func (h *App) ListSellerResponses(ctx context.Context, req *connect.Request[pb.ListSellerResponsesRequest]) (*connect.Response[pb.ListSellerResponsesResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	publicationID, err := rpc.ParseEntityUUID[ids.RfqPublicationID]("publication_id", msg.GetPublicationId())
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListSellerResponses(ctx, procurement.ListSellerResponsesInput{
		BuyerID: buyerID, RequestID: requestID, PublicationID: publicationID, PageSize: msg.GetPageSize(), PageToken: msg.GetPageToken(),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, quotePaths)
	}
	ids := make([]ids.StoreID, len(page.Responses))
	for i, r := range page.Responses {
		ids[i] = r.StoreID
	}
	cards, err := h.storeCards(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := &pb.ListSellerResponsesResponse{NextPageToken: page.NextPageToken}
	for _, r := range page.Responses {
		v, err := sellerResponseToProto(r, cards[r.StoreID])
		if err != nil {
			return nil, err
		}
		out.SellerResponses = append(out.SellerResponses, v)
	}
	return connect.NewResponse(out), nil
}

func (h *App) PutShortlistEntry(ctx context.Context, req *connect.Request[pb.PutShortlistEntryRequest]) (*connect.Response[pb.PutShortlistEntryResponse], error) {
	buyerID, requestID, responseID, version, err := h.shortlistArgs(ctx, req.Msg.GetRequestId(), req.Msg.GetSellerResponseId(), req.Msg.GetSellerResponseVersion())
	if err != nil {
		return nil, err
	}
	e, err := h.m.PutShortlistEntry(ctx, buyerID, requestID, responseID, version)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, quotePaths)
	}
	return connect.NewResponse(&pb.PutShortlistEntryResponse{
		SellerResponseId: e.SellerResponseID.String(), SellerResponseVersion: strconv.Itoa(int(e.Version)), Present: e.Present,
	}), nil
}

func (h *App) DeleteShortlistEntry(ctx context.Context, req *connect.Request[pb.DeleteShortlistEntryRequest]) (*connect.Response[pb.DeleteShortlistEntryResponse], error) {
	buyerID, requestID, responseID, version, err := h.shortlistArgs(ctx, req.Msg.GetRequestId(), req.Msg.GetSellerResponseId(), req.Msg.GetSellerResponseVersion())
	if err != nil {
		return nil, err
	}
	e, err := h.m.DeleteShortlistEntry(ctx, buyerID, requestID, responseID, version)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, quotePaths)
	}
	return connect.NewResponse(&pb.DeleteShortlistEntryResponse{
		SellerResponseId: e.SellerResponseID.String(), SellerResponseVersion: strconv.Itoa(int(e.Version)), Present: e.Present,
	}), nil
}

func (h *App) shortlistArgs(ctx context.Context, rawRequest, rawResponse, rawVersion string) (buyerID ids.BuyerID, requestID ids.ProcurementRequestID, responseID ids.SellerResponseID, version int32, err error) {
	if buyerID, err = h.callers.Buyer(ctx); err != nil {
		return
	}
	if requestID, err = rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", rawRequest); err != nil {
		return
	}
	if responseID, err = rpc.ParseEntityUUID[ids.SellerResponseID]("seller_response_id", rawResponse); err != nil {
		return
	}
	version, err = sellerResponseVersion("seller_response_version", rawVersion)
	return
}

func (h *App) PreviewQuoteCheckout(ctx context.Context, req *connect.Request[pb.PreviewQuoteCheckoutRequest]) (*connect.Response[pb.PreviewQuoteCheckoutResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	responseID, err := rpc.ParseEntityUUID[ids.SellerResponseID]("seller_response_id", msg.GetSellerResponseId())
	if err != nil {
		return nil, err
	}
	version, err := sellerResponseVersion("expected_seller_response_version", msg.GetExpectedSellerResponseVersion())
	if err != nil {
		return nil, err
	}
	c, err := h.m.PreviewQuoteCheckout(ctx, procurement.PreviewQuoteCheckoutInput{
		BuyerID: buyerID, RequestID: requestID, ResponseID: responseID, ExpectedVersion: version,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, quotePaths)
	}
	cards, err := h.storeCards(ctx, []ids.StoreID{c.StoreID})
	if err != nil {
		return nil, err
	}
	acceptability, err := procurementwire.Enum[pb.QuoteAcceptability](pb.QuoteAcceptability_value, "QUOTE_ACCEPTABILITY_", "可否接受", c.Acceptability)
	if err != nil {
		return nil, err
	}
	amounts := rpc.NewAmounts(c.Currency)
	out := &pb.PreviewQuoteCheckoutResponse{
		Store: cards[c.StoreID], Item: c.Item, Spec: c.Spec, Quantity: c.Quantity, Unit: rpc.EnumToProto[commonpb.Unit](c.Unit),
		GoodsAmount: amounts.Of(c.GoodsAmount), ShippingAmount: amounts.Of(c.ShippingAmount), TotalAmount: amounts.Of(c.TotalAmount),
		HandlingDays: c.HandlingDays, ValidUntilTime: timestamppb.New(c.ValidUntil), DeliveryArea: procurementwire.DeliveryArea(c.DeliveryArea),
		Acceptability: acceptability, PaymentPublishableKey: h.publishableKey, SellerFacingPayloadHash: c.SellerFacingHash,
		SellerResponseVersion: strconv.Itoa(int(c.Version)),
		ReferenceImages:       procurementwire.ReferenceImages(c.ReferenceImages, h.images),
	}
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}

func (h *App) AcceptSellerQuote(ctx context.Context, req *connect.Request[pb.AcceptSellerQuoteRequest]) (*connect.Response[pb.AcceptSellerQuoteResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	responseID, err := rpc.ParseEntityUUID[ids.SellerResponseID]("seller_response_id", msg.GetSellerResponseId())
	if err != nil {
		return nil, err
	}
	version, err := sellerResponseVersion("expected_seller_response_version", msg.GetExpectedSellerResponseVersion())
	if err != nil {
		return nil, err
	}
	if msg.GetExpectedSellerFacingHash() == "" {
		return nil, rpc.DeveloperFieldError("expected_seller_facing_hash", "expected_seller_facing_hash must not be empty")
	}
	switch {
	case msg.GetReceiverName() == "":
		return nil, rpc.DeveloperFieldError("receiver_name", "receiver_name must not be empty")
	case msg.GetReceiverPhone() == "":
		return nil, rpc.DeveloperFieldError("receiver_phone", "receiver_phone must not be empty")
	case msg.GetDestination() == nil:
		return nil, rpc.DeveloperFieldError("destination", "destination is required")
	}
	a, err := h.m.AcceptSellerQuote(ctx, procurement.AcceptSellerQuoteInput{
		BuyerID: buyerID, RequestID: requestID, ClientRequestID: cid, ResponseID: responseID, ExpectedVersion: version,
		ExpectedSellerFacingHash: msg.GetExpectedSellerFacingHash(),
		Recipient:                modordering.ShippingRecipient{ReceiverName: msg.GetReceiverName(), ReceiverPhone: msg.GetReceiverPhone(), Destination: postal.FromProto(msg.GetDestination())},
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, quotePaths)
	}
	out := &pb.AcceptSellerQuoteResponse{
		BuyerAcceptanceId: a.ID.String(), SellerResponseId: a.SellerResponseID.String(), SellerResponseVersion: strconv.Itoa(int(a.Version)),
		AcceptTime: timestamppb.New(a.AcceptedAt), OrderNo: a.OrderNo, Replayed: a.Replayed,
	}
	amounts := rpc.NewAmounts(a.Currency)
	out.AcceptedDealPrice = amounts.Of(a.AcceptedDealPrice)
	if err := amounts.Err(); err != nil {
		return nil, err
	}
	if a.PaymentDeadline != nil {
		out.PaymentDeadline = timestamppb.New(*a.PaymentDeadline)
	}
	return connect.NewResponse(out), nil
}

func sellerResponseToProto(r procurement.SellerResponse, card *commonpb.StoreCard) (*pb.BuyerFacingSellerResponse, error) {
	status, err := procurementwire.Enum[pb.SellerResponseStatus](pb.SellerResponseStatus_value, "SELLER_RESPONSE_STATUS_", "回價狀態", r.Status)
	if err != nil {
		return nil, err
	}
	acceptability, err := procurementwire.Enum[pb.QuoteAcceptability](pb.QuoteAcceptability_value, "QUOTE_ACCEPTABILITY_", "可否接受", r.Acceptability)
	if err != nil {
		return nil, err
	}
	quote, err := procurementwire.SellerQuote(r.Quote)
	if err != nil {
		return nil, err
	}
	return &pb.BuyerFacingSellerResponse{
		SellerResponseId: r.ID.String(), SellerResponseVersion: strconv.Itoa(int(r.Version)), Status: status, PayloadHash: r.PayloadHash,
		SubmitTime: timestamppb.New(r.SubmittedAt), Store: card, Quote: quote, OutsideBuyerRequestedRange: r.OutsideBuyerRequestedRange,
		Shortlisted: r.Shortlisted, Acceptability: acceptability, Unit: rpc.EnumToProto[commonpb.Unit](r.Unit),
	}, nil
}
