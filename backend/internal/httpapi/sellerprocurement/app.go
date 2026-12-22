package sellerprocurement

import (
	"context"
	"fmt"
	"log/slog"

	"connectrpc.com/connect"
	"uuid"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1alpha1/procurementv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/procurementwire"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/requestid"
)

type Module interface {
	ListSellerPublications(ctx context.Context, storeID int64, pageSize int32, pageToken string) (procurement.SellerPublicationPage, error)
	GetSellerPublication(ctx context.Context, storeID int64, publicationID uuid.UUID) (procurement.SellerPublicationDetail, error)
	UpsertSellerResponseDraft(ctx context.Context, storeID int64, publicationID uuid.UUID, expectedDraftVersion string, draft procurement.SellerQuoteInput) (procurement.SellerDraft, error)
	SubmitSellerResponse(ctx context.Context, in procurement.SubmitSellerResponseInput) (procurement.SellerResponseVersion, error)
	WithdrawSellerResponse(ctx context.Context, storeID int64, publicationID, sellerResponseID uuid.UUID, expectedVersion, reasonCode string) (procurement.SellerResponseClosure, error)
	DeclineRfqPublication(ctx context.Context, storeID int64, publicationID uuid.UUID, reasonCode string) (procurement.SellerResponseClosure, error)
}

type Stores interface {
	CurrentStore(ctx context.Context, accountID int64) (seller.Store, error)
}

type App struct {
	m      Module
	stores Stores
	images rpc.Images
	log    *slog.Logger
}

var _ procurementv1alpha1connect.SellerProcurementAppServiceHandler = (*App)(nil)

func NewApp(m Module, stores Stores, images rpc.Images, log *slog.Logger) (*App, error) {
	app, err := newApp(declarations, m, stores, log)
	if err != nil {
		return nil, err
	}
	app.images = images
	return app, nil
}

func newApp(table map[string]seller.Capability, m Module, stores Stores, log *slog.Logger) (*App, error) {
	switch {
	case log == nil:
		return nil, fmt.Errorf("httpapi/sellerprocurement：需要 logger")
	case m == nil:
		return nil, fmt.Errorf("httpapi/sellerprocurement：需要 Module")
	case stores == nil:
		return nil, fmt.Errorf("httpapi/sellerprocurement：需要 Stores")
	}
	if err := checkDeclarations(table, serviceDescriptor()); err != nil {
		return nil, err
	}
	return &App{m: m, stores: stores, log: log}, nil
}

func (h *App) storeID(ctx context.Context) (int64, error) {
	p, err := rpc.RequireAccount(ctx)
	if err != nil {
		return 0, err
	}
	st, err := h.stores.CurrentStore(ctx, p.ID)
	if err != nil {
		return 0, err
	}
	return st.StoreID, nil
}

func paths(quotePrefix string) rpc.FieldPaths {
	p := rpc.FieldPaths{
		"PageSize": "page_size", "page_token": "page_token", "expected_draft_version": "expected_draft_version",
		"expected_publication_version": "expected_publication_version", "expected_seller_facing_payload_hash": "expected_seller_facing_payload_hash",
		"expected_seller_response_version": "expected_seller_response_version", "client_request_id": "client_request_id", "reason_code": "reason_code",
	}
	if quotePrefix == "" {
		return p
	}
	p["Draft"] = quotePrefix
	for field, path := range map[string]string{
		"ResponseType": "response_type", "SpecNote": "spec_note",
		"OfferedQuantity": "offered_quantity",
		"Currency":        "total_amount", "GoodsAmount": "goods_amount", "ShippingAmount": "shipping_amount", "TaxAmount": "tax_amount", "TaxInclusionBasis": "tax_inclusion_basis",
		"TotalAmount": "total_amount", "HandlingDays": "handling_days", "PromisedDelivery": "promised_delivery_time", "ValidUntil": "valid_until_time",
		"TermsNote": "terms_note", "DeviationDisclosure": "deviation_disclosure",
	} {
		p[field] = quotePrefix + "." + path
	}
	return p
}

var (
	listPaths     = paths("")
	draftPaths    = paths("draft")
	submitPaths   = paths("quote")
	withdrawPaths = paths("")
	declinePaths  = paths("")
)

func clientRequestID(raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.UUID{}, rpc.RequiredField("client_request_id", "client_request_id 不能是空的")
	}
	id, err := uuid.Parse(raw)
	if err != nil || len(raw) != 36 || !requestid.IsV4(id) {
		return uuid.UUID{}, rpc.RequiredField("client_request_id", "client_request_id 必須是 UUIDv4")
	}
	return id, nil
}

func (h *App) ListSellerPublications(ctx context.Context, req *connect.Request[pb.ListSellerPublicationsRequest]) (*connect.Response[pb.ListSellerPublicationsResponse], error) {
	storeID, err := h.storeID(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.m.ListSellerPublications(ctx, storeID, req.Msg.GetPageSize(), req.Msg.GetPageToken())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, listPaths)
	}
	out := &pb.ListSellerPublicationsResponse{NextPageToken: page.NextPageToken}
	for _, it := range page.Items {
		item, err := itemToProto(it)
		if err != nil {
			return nil, err
		}
		item.SellerFacingPayload.ReferenceImages = procurementwire.ReferenceImages(it.Payload.ReferenceImages, h.images)
		out.Publications = append(out.Publications, item)
	}
	return connect.NewResponse(out), nil
}

func (h *App) GetSellerPublication(ctx context.Context, req *connect.Request[pb.GetSellerPublicationRequest]) (*connect.Response[pb.GetSellerPublicationResponse], error) {
	publicationID, err := rpc.ParseUUID("publication_id", req.Msg.GetPublicationId())
	if err != nil {
		return nil, err
	}
	storeID, err := h.storeID(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.m.GetSellerPublication(ctx, storeID, publicationID)
	if err != nil {
		return nil, err
	}
	out, err := detailToProto(d)
	if err != nil {
		return nil, err
	}
	out.SellerFacingPayload.ReferenceImages = procurementwire.ReferenceImages(d.Payload.ReferenceImages, h.images)
	return connect.NewResponse(out), nil
}

func (h *App) UpsertSellerResponseDraft(ctx context.Context, req *connect.Request[pb.UpsertSellerResponseDraftRequest]) (*connect.Response[pb.UpsertSellerResponseDraftResponse], error) {
	msg := req.Msg
	publicationID, err := rpc.ParseUUID("publication_id", msg.GetPublicationId())
	if err != nil {
		return nil, err
	}
	if msg.GetDraft() == nil {
		return nil, rpc.RequiredField("draft", "draft 不能是空的")
	}
	draft, err := quoteInputFromProto(msg.GetDraft(), "draft")
	if err != nil {
		return nil, err
	}
	storeID, err := h.storeID(ctx)
	if err != nil {
		return nil, err
	}
	d, err := h.m.UpsertSellerResponseDraft(ctx, storeID, publicationID, msg.GetExpectedDraftVersion(), draft)
	if err != nil {
		return nil, rpc.WithFieldPaths(err, draftPaths)
	}
	pd, err := draftToProto(&d)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.UpsertSellerResponseDraftResponse{Draft: pd}), nil
}

func (h *App) SubmitSellerResponse(ctx context.Context, req *connect.Request[pb.SubmitSellerResponseRequest]) (*connect.Response[pb.SubmitSellerResponseResponse], error) {
	msg := req.Msg
	publicationID, err := rpc.ParseUUID("publication_id", msg.GetPublicationId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	if msg.GetQuote() == nil {
		return nil, rpc.RequiredField("quote", "quote 不能是空的")
	}
	quote, err := quoteInputFromProto(msg.GetQuote(), "quote")
	if err != nil {
		return nil, err
	}
	storeID, err := h.storeID(ctx)
	if err != nil {
		return nil, err
	}
	v, err := h.m.SubmitSellerResponse(ctx, procurement.SubmitSellerResponseInput{
		StoreID: storeID, PublicationID: publicationID, ClientRequestID: cid,
		ExpectedPublicationVersion: msg.GetExpectedPublicationVersion(), ExpectedSellerFacingHash: msg.GetExpectedSellerFacingPayloadHash(),
		ExpectedResponseVersion: msg.GetExpectedSellerResponseVersion(), Quote: quote,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, submitPaths)
	}
	pv, err := versionToProto(v)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SubmitSellerResponseResponse{SellerResponse: pv}), nil
}

func (h *App) WithdrawSellerResponse(ctx context.Context, req *connect.Request[pb.WithdrawSellerResponseRequest]) (*connect.Response[pb.WithdrawSellerResponseResponse], error) {
	msg := req.Msg
	publicationID, err := rpc.ParseUUID("publication_id", msg.GetPublicationId())
	if err != nil {
		return nil, err
	}
	responseID, err := rpc.ParseUUID("seller_response_id", msg.GetSellerResponseId())
	if err != nil {
		return nil, err
	}
	storeID, err := h.storeID(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.m.WithdrawSellerResponse(ctx, storeID, publicationID, responseID, msg.GetExpectedSellerResponseVersion(), msg.GetReasonCode())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, withdrawPaths)
	}
	closure, err := closureToProto(c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.WithdrawSellerResponseResponse{Closure: closure}), nil
}

func (h *App) DeclineRfqPublication(ctx context.Context, req *connect.Request[pb.DeclineRfqPublicationRequest]) (*connect.Response[pb.DeclineRfqPublicationResponse], error) {
	msg := req.Msg
	publicationID, err := rpc.ParseUUID("publication_id", msg.GetPublicationId())
	if err != nil {
		return nil, err
	}
	storeID, err := h.storeID(ctx)
	if err != nil {
		return nil, err
	}
	c, err := h.m.DeclineRfqPublication(ctx, storeID, publicationID, msg.GetReasonCode())
	if err != nil {
		return nil, rpc.WithFieldPaths(err, declinePaths)
	}
	closure, err := closureToProto(c)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.DeclineRfqPublicationResponse{Closure: closure}), nil
}
