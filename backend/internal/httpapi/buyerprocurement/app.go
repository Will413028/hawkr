package buyerprocurement

import (
	"context"
	"fmt"
	"iter"
	"log/slog"

	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1/procurementv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/requestid"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Module interface {
	SubmitTurn(ctx context.Context, in procurement.SubmitTurnInput) (procurement.TurnSubmitted, error)
	WatchRun(ctx context.Context, buyerID ids.BuyerID, runID ids.AgentRunID, cursor string) (iter.Seq2[procurement.RunEvent, error], error)
	CancelRun(ctx context.Context, buyerID ids.BuyerID, runID ids.AgentRunID) (procurement.CancelRunOutcome, error)
	ResumeRun(ctx context.Context, in procurement.ResumeRunInput) (procurement.ResumeRunResult, error)
	StartCandidateSearch(ctx context.Context, in procurement.StartCandidateSearchInput) (procurement.CandidateSearchStarted, error)
	ToggleSelection(ctx context.Context, in procurement.ToggleSelectionInput) error
	SubmitAnswer(ctx context.Context, in procurement.SubmitAnswerInput) ([]byte, error)
	Rewind(ctx context.Context, in procurement.RewindInput) ([]byte, error)
	GetRuntimeSnapshot(ctx context.Context, buyerID ids.BuyerID, conversationID ids.ProcurementConversationID) (procurement.RuntimeSnapshot, error)
	GetSnapshot(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID) (procurement.RequestSnapshot, error)
	GetConversationMessages(ctx context.Context, buyerID ids.BuyerID, conversationID ids.ProcurementConversationID) (procurement.ConversationMessages, error)
	ListConversations(ctx context.Context, buyerID ids.BuyerID, pageSize int32, pageToken string) (procurement.ConversationPage, error)
	RenameConversation(ctx context.Context, buyerID ids.BuyerID, conversationID ids.ProcurementConversationID, title string) error
	DeleteConversation(ctx context.Context, buyerID ids.BuyerID, conversationID ids.ProcurementConversationID) error
	GetCandidateSearch(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, runID ids.AgentRunID, locale uitext.Locale) (procurement.CandidateSearch, error)
	PreviewRfqPrice(ctx context.Context, in procurement.PreviewRfqPriceInput) (procurement.PriceQuote, error)
	PreviewRfqPublication(ctx context.Context, in procurement.PreviewRfqPublicationInput) (procurement.PublicationPreview, error)
	ExecuteRfqPublication(ctx context.Context, in procurement.ExecuteRfqPublicationInput) (procurement.Publication, error)
	ListSellerResponses(ctx context.Context, in procurement.ListSellerResponsesInput) (procurement.SellerResponsePage, error)
	PutShortlistEntry(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, sellerResponseID ids.SellerResponseID, version int32) (procurement.ShortlistEntry, error)
	DeleteShortlistEntry(ctx context.Context, buyerID ids.BuyerID, requestID ids.ProcurementRequestID, sellerResponseID ids.SellerResponseID, version int32) (procurement.ShortlistEntry, error)
	PreviewQuoteCheckout(ctx context.Context, in procurement.PreviewQuoteCheckoutInput) (procurement.QuoteCheckout, error)
	AcceptSellerQuote(ctx context.Context, in procurement.AcceptSellerQuoteInput) (procurement.QuoteAcceptance, error)
	ReferenceImages(ctx context.Context, buyerID ids.BuyerID, ids []ids.ReferenceImageID) ([]procurement.ReferenceImage, error)
}

type StoreCards interface {
	StoreCards(ctx context.Context, storeIDs []ids.StoreID) ([]seller.StoreCard, error)
}

type App struct {
	m       Module
	callers rpc.Caller
	cards   StoreCards
	images  rpc.Images
	log     *slog.Logger

	publishableKey string
}

var _ procurementv1connect.BuyerProcurementAppServiceHandler = (*App)(nil)

func NewApp(m Module, callers rpc.Caller, cards StoreCards, images rpc.Images, publishableKey string, log *slog.Logger) *App {
	required.Deps("buyerprocurement.NewApp", map[string]bool{"Logger": log == nil})
	return &App{m: m, callers: callers, cards: cards, images: images, publishableKey: publishableKey, log: log}
}

var (
	submitPaths = rpc.FieldPaths{"Message": "message", "RequestID": "request_id", "client_request_id": "client_request_id"}
	searchPaths = rpc.FieldPaths{"client_request_id": "client_request_id"}
	resumePaths = rpc.FieldPaths{
		"OptionID": "clarification.option_id", "FreeText": "clarification.free_text", "client_request_id": "client_request_id",
	}
	watchPaths  = rpc.FieldPaths{"cursor": "cursor"}
	answerPaths = rpc.FieldPaths{
		"SlotKey": "slot_key", "OptionID": "option_id", "FreeText": "free_text", "UnitOptionID": "unit_option_id", "Skip": "skip", "DeliveryArea": "delivery_area",
		"DeliveryArea.region_code": "delivery_area.region_code", "DeliveryArea.administrative_area": "delivery_area.administrative_area",
		"DeliveryArea.locality": "delivery_area.locality",
		"client_request_id":     "client_request_id",
		"reference_images":      "reference_images", "reference_images.images": "reference_images.images",
		"reference_images.images[]":                    "reference_images.images[]",
		"reference_images.images[].reference_image_id": "reference_images.images[].reference_image_id",
		"reference_images.images[].staged_token":       "reference_images.images[].staged_token",
	}
	rewindPaths = rpc.FieldPaths{"SlotKey": "slot_key", "client_request_id": "client_request_id"}
)

func clientRequestID(raw string) (uuid.UUID, error) {
	if raw == "" {
		return uuid.UUID{}, rpc.DeveloperFieldError("client_request_id", "client_request_id must not be empty")
	}
	id, err := uuid.Parse(raw)
	if err != nil || len(raw) != 36 || !requestid.IsV4(id) {
		return uuid.UUID{}, rpc.DeveloperFieldError("client_request_id", "client_request_id must be a UUIDv4")
	}
	return id, nil
}

func (h *App) SubmitTurn(ctx context.Context, req *connect.Request[pb.SubmitTurnRequest]) (*connect.Response[pb.SubmitTurnResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	var requestID *ids.ProcurementRequestID
	if raw := msg.GetRequestId(); raw != "" {
		id, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", raw)
		if err != nil {
			return nil, err
		}
		requestID = &id
	}
	if msg.GetMessage() == "" {
		return nil, rpc.DeveloperFieldError("message", "message must not be empty")
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	out, err := h.m.SubmitTurn(ctx, procurement.SubmitTurnInput{
		BuyerID: buyerID, RequestID: requestID, Message: msg.GetMessage(), ClientRequestID: cid, Locale: uitext.LocaleFrom(ctx),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, submitPaths)
	}
	return connect.NewResponse(&pb.SubmitTurnResponse{
		RequestId: out.RequestID.String(), ConversationId: out.ConversationID.String(), RunId: out.RunID.String(),
	}), nil
}

func (h *App) WatchRun(ctx context.Context, req *connect.Request[pb.WatchRunRequest], stream *connect.ServerStream[pb.WatchRunResponse]) error {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return err
	}
	runID, err := rpc.ParseEntityUUID[ids.AgentRunID]("run_id", req.Msg.GetRunId())
	if err != nil {
		return err
	}
	events, err := h.m.WatchRun(ctx, buyerID, runID, req.Msg.GetCursor())
	if err != nil {
		return rpc.WithFieldPaths(err, watchPaths)
	}
	for e, err := range events {
		if err == nil {
			err = h.sendEvent(ctx, buyerID, runID, e, stream)
		}
		if err != nil {
			return rpc.WithFieldPaths(err, watchPaths)
		}
	}
	return nil
}

func (h *App) sendEvent(ctx context.Context, buyerID ids.BuyerID, runID ids.AgentRunID, e procurement.RunEvent, stream *connect.ServerStream[pb.WatchRunResponse]) error {
	out, err := eventToProto(e)
	if err != nil {
		h.log.ErrorContext(ctx, "procurement.event_unconvertible", "run_id", runID, "cursor", e.Cursor, "error", err)
		return err
	}
	if err := h.fillReferenceImages(ctx, buyerID, out.GetTurnResult().GetSlots()); err != nil {
		return err
	}
	return stream.Send(out)
}

func eventToProto(e procurement.RunEvent) (*pb.WatchRunResponse, error) {
	out := &pb.WatchRunResponse{}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(e.Payload, out); err != nil {
		return nil, fmt.Errorf("buyerprocurement：事件 payload 不是合法的 WatchRunResponse：%w", err)
	}
	if out.GetEvent() == nil {
		return nil, fmt.Errorf("buyerprocurement：事件 payload 沒有事件內容")
	}
	out.Cursor = e.Cursor
	out.EventTime = timestamppb.New(e.OccurredAt)
	return out, nil
}

func (h *App) CancelRun(ctx context.Context, req *connect.Request[pb.CancelRunRequest]) (*connect.Response[pb.CancelRunResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	runID, err := rpc.ParseEntityUUID[ids.AgentRunID]("run_id", req.Msg.GetRunId())
	if err != nil {
		return nil, err
	}
	out, err := h.m.CancelRun(ctx, buyerID, runID)
	if err != nil {
		return nil, err
	}
	status, err := runStatusToProto(out.Status)
	if err != nil {
		return nil, err
	}
	disposition, err := dispositionToProto(out.Disposition)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.CancelRunResponse{RunId: runID.String(), RunStatus: status, CancelDisposition: disposition}), nil
}

func (h *App) ResumeRun(ctx context.Context, req *connect.Request[pb.ResumeRunRequest]) (*connect.Response[pb.ResumeRunResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	interruptID, err := rpc.ParseEntityUUID[ids.AgentInterruptID]("interrupt_id", msg.GetInterruptId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	answer := msg.GetClarification()
	if answer == nil {
		return nil, rpc.DeveloperFieldError("clarification", "answering this interrupt requires a non-empty clarification")
	}
	out, err := h.m.ResumeRun(ctx, procurement.ResumeRunInput{
		BuyerID: buyerID, InterruptID: interruptID, ClientRequestID: cid,
		OptionID: answer.GetOptionId(), FreeText: answer.GetFreeText(), Locale: uitext.LocaleFrom(ctx),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, resumePaths)
	}
	status, err := runStatusToProto(out.Status)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ResumeRunResponse{RunId: out.RunID.String(), RunStatus: status}), nil
}

func (h *App) StartCandidateSearch(ctx context.Context, req *connect.Request[pb.StartCandidateSearchRequest]) (*connect.Response[pb.StartCandidateSearchResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", req.Msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(req.Msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	out, err := h.m.StartCandidateSearch(ctx, procurement.StartCandidateSearchInput{BuyerID: buyerID, RequestID: requestID, ClientRequestID: cid})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, searchPaths)
	}
	status, err := runStatusToProto(out.Status)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.StartCandidateSearchResponse{
		RequestId: requestID.String(), RunId: out.RunID.String(), Status: status, CandidateSetId: out.CandidateSetID.String(),
	}), nil
}

func (h *App) ToggleSelection(ctx context.Context, req *connect.Request[pb.ToggleSelectionRequest]) (*connect.Response[pb.ToggleSelectionResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	setID, err := rpc.ParseEntityUUID[ids.CandidateSetID]("candidate_set_id", msg.GetCandidateSetId())
	if err != nil {
		return nil, err
	}
	candidateID, err := rpc.ParseEntityUUID[ids.CandidateID]("candidate_id", msg.GetCandidateId())
	if err != nil {
		return nil, err
	}
	if err := h.m.ToggleSelection(ctx, procurement.ToggleSelectionInput{
		BuyerID: buyerID, RequestID: requestID, CandidateSetID: setID, CandidateID: candidateID, Selected: msg.GetSelected(),
	}); err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.ToggleSelectionResponse{
		RequestId: requestID.String(), CandidateSetId: setID.String(), CandidateId: candidateID.String(), Selected: msg.GetSelected(),
	}), nil
}

func (h *App) SubmitAnswer(ctx context.Context, req *connect.Request[pb.SubmitAnswerRequest]) (*connect.Response[pb.SubmitAnswerResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	slot, err := slotKeyFromProto(msg.GetSlotKey())
	if err != nil {
		return nil, err
	}
	expected, err := rpc.ParseEntityUUID[ids.RequestRevisionID]("expected_revision_id", msg.GetExpectedRevisionId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	var area *procurement.DeliveryArea
	if a := msg.GetDeliveryArea(); a != nil {
		area = &procurement.DeliveryArea{RegionCode: a.GetRegionCode(), AdministrativeArea: a.GetAdministrativeArea(), Locality: a.GetLocality()}
	}
	images, err := referenceImageInputs(msg.GetReferenceImages())
	if err != nil {
		return nil, err
	}
	account, err := h.callers.Account(ctx)
	if err != nil {
		return nil, err
	}
	raw, err := h.m.SubmitAnswer(ctx, procurement.SubmitAnswerInput{
		BuyerID: buyerID, RequestID: requestID, Slot: slot, OptionID: msg.GetOptionId(), FreeText: msg.GetFreeText(),
		UnitOptionID: msg.GetUnitOptionId(), Skip: msg.GetSkip(), DeliveryArea: area, ExpectedRevisionID: expected, ClientRequestID: cid, Locale: uitext.LocaleFrom(ctx),
		ReferenceImages: images, UploaderID: account.AccountID,
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, answerPaths)
	}
	result, err := h.turnResult(ctx, buyerID, raw)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.SubmitAnswerResponse{Result: result}), nil
}

func (h *App) Rewind(ctx context.Context, req *connect.Request[pb.RewindRequest]) (*connect.Response[pb.RewindResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	requestID, err := rpc.ParseEntityUUID[ids.ProcurementRequestID]("request_id", msg.GetRequestId())
	if err != nil {
		return nil, err
	}
	slot, err := slotKeyFromProto(msg.GetSlotKey())
	if err != nil {
		return nil, err
	}
	expected, err := rpc.ParseEntityUUID[ids.RequestRevisionID]("expected_revision_id", msg.GetExpectedRevisionId())
	if err != nil {
		return nil, err
	}
	cid, err := clientRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, err
	}
	raw, err := h.m.Rewind(ctx, procurement.RewindInput{
		BuyerID: buyerID, RequestID: requestID, Slot: slot, ExpectedRevisionID: expected, ClientRequestID: cid, Locale: uitext.LocaleFrom(ctx),
	})
	if err != nil {
		return nil, rpc.WithFieldPaths(err, rewindPaths)
	}
	result, err := h.turnResult(ctx, buyerID, raw)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&pb.RewindResponse{Result: result}), nil
}

func turnResultToProto(raw []byte) (*pb.TurnResult, error) {
	out := &pb.TurnResult{}
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(raw, out); err != nil {
		return nil, fmt.Errorf("buyerprocurement：存下的 turn_result 不是合法的 TurnResult：%w", err)
	}
	return out, nil
}

func (h *App) GetRuntimeSnapshot(ctx context.Context, req *connect.Request[pb.GetRuntimeSnapshotRequest]) (*connect.Response[pb.GetRuntimeSnapshotResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	conversationID, err := rpc.ParseEntityUUID[ids.ProcurementConversationID]("conversation_id", req.Msg.GetConversationId())
	if err != nil {
		return nil, err
	}
	snap, err := h.m.GetRuntimeSnapshot(ctx, buyerID, conversationID)
	if err != nil {
		return nil, err
	}
	out, err := snapshotToProto(snap)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(out), nil
}
