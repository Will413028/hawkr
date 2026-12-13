package assistant

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1alpha1/assistantv1alpha1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const WatchWindow = 100 * time.Second

type Module interface {
	SubmitTurn(ctx context.Context, in model.SubmitTurnInput) (model.TurnRef, error)
	WatchTurn(ctx context.Context, buyerID int64, turnID, cursor string) (iter.Seq2[model.TurnEvent, error], error)
	LatestSession(ctx context.Context, buyerID int64) (model.History, error)
	AbortTurn(buyerID int64, turnID string)
}

type App struct {
	m      Module
	buyers rpc.BuyerLookup
	log    *slog.Logger
	window time.Duration
}

var _ assistantv1alpha1connect.AssistantAppServiceHandler = (*App)(nil)

func NewApp(m Module, buyers rpc.BuyerLookup, log *slog.Logger) *App {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &App{m: m, buyers: buyers, log: log, window: WatchWindow}
}

func (h *App) WithWatchWindow(d time.Duration) *App {
	h.window = d
	return h
}

func (h *App) caller(ctx context.Context) (int64, error) {
	return rpc.AccountBuyerID(ctx, h.buyers)
}

var sendPaths = rpc.FieldPaths{"RequestID": "client_request_id"}

func (h *App) SendAssistantMessage(ctx context.Context, req *connect.Request[pb.SendAssistantMessageRequest]) (*connect.Response[pb.SendAssistantMessageResponse], error) {
	buyerID, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	topic, ok := topicFromProto(msg.GetTopic())
	if !ok {
		return nil, rpc.RequiredField("topic", "topic 必須是有效的主題")
	}
	if msg.GetMessage() == "" {
		return nil, rpc.RequiredField("message", "message 不能是空的")
	}
	if msg.GetClientRequestId() == "" {
		return nil, rpc.RequiredField("client_request_id", "client_request_id 不能是空的")
	}
	requestID, err := rpc.ParseRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, rpc.RequiredField("client_request_id", "client_request_id 必須是 UUIDv4")
	}
	ref, err := h.m.SubmitTurn(ctx, model.SubmitTurnInput{
		BuyerID:   buyerID,
		Topic:     topic,
		SessionID: msg.GetSessionId(),
		Message:   msg.GetMessage(),
		ImageURL:  msg.GetImageUrl(),
		RequestID: requestID.String(),
	})
	if err != nil {
		return nil, sendError(err)
	}
	return connect.NewResponse(&pb.SendAssistantMessageResponse{TurnId: ref.TurnID, SessionId: ref.SessionID}), nil
}

func sendError(err error) error {
	switch {
	case errors.Is(err, model.ErrInvalidTopic):
		return rpc.RequiredField("topic", "topic 必須是有效的主題")
	case errors.Is(err, model.ErrMessageRequired):
		return rpc.RequiredField("message", "message 不能是空的")
	case errors.Is(err, model.ErrIdempotencyMismatch):
		return rpc.WithFieldPaths(apperr.InvalidInputOn([]string{"RequestID"}, "同一個 client_request_id 不能帶不同的內容"), sendPaths)
	case errors.Is(err, model.ErrSessionNotFound):
		return apperr.NotFound("找不到這個對話")
	case errors.Is(err, model.ErrTurnInProgress):
		return apperr.FailedPrecondition("a reply is still in progress in this conversation").WithReason(apperr.ReasonAssistantTurnInProgress)
	case errors.Is(err, model.ErrTooManyTurns), errors.Is(err, model.ErrRateLimited):
		var le *model.LimitError
		var retry time.Duration
		if errors.As(err, &le) {
			retry = le.RetryAfter
		}
		return apperr.ResourceExhausted(retry, "送出得太頻繁，請稍後再試")
	case errors.Is(err, model.ErrShuttingDown):
		return apperr.Unavailable("服務正在重新啟動，請稍後再試")
	}
	return err
}

func (h *App) WatchAssistantTurn(ctx context.Context, req *connect.Request[pb.WatchAssistantTurnRequest], stream *connect.ServerStream[pb.WatchAssistantTurnResponse]) error {
	buyerID, err := h.caller(ctx)
	if err != nil {
		return err
	}
	if req.Msg.GetTurnId() == "" {
		return rpc.RequiredField("turn_id", "turn_id 不能是空的")
	}
	ctx, cancel := context.WithTimeout(ctx, h.window)
	defer cancel()
	events, err := h.m.WatchTurn(ctx, buyerID, req.Msg.GetTurnId(), req.Msg.GetCursor())
	if err != nil {
		switch {
		case errors.Is(err, model.ErrTurnNotFound):
			return apperr.NotFound("找不到這一輪回覆，請重新送出")
		case errors.Is(err, model.ErrCursorAhead):
			return apperr.FailedPrecondition("the replay cursor is ahead of the turn").WithReason(apperr.ReasonReplayCursorAhead)
		}
		return err
	}
	for ev, err := range events {
		if err != nil {
			return err
		}
		out, err := eventToProto(ctx, ev)
		if err != nil {
			h.log.ErrorContext(ctx, "assistant：事件無法轉成回應，以失敗結束這條串流", "turn_id", req.Msg.GetTurnId(), "error", err)
			out = &pb.WatchAssistantTurnResponse{Cursor: ev.Cursor, Event: &pb.WatchAssistantTurnResponse_Error{Error: &pb.AssistantStreamError{
				Reason:           commonpb.ErrorReason_ASSISTANT_TURN_FAILED,
				LocalizedMessage: turnFailedText(ctx),
			}}}
			h.m.AbortTurn(buyerID, req.Msg.GetTurnId())
			return stream.Send(out)
		}
		if err := stream.Send(out); err != nil {
			return err
		}
	}
	return nil
}

func eventToProto(ctx context.Context, ev model.TurnEvent) (*pb.WatchAssistantTurnResponse, error) {
	out := &pb.WatchAssistantTurnResponse{Cursor: ev.Cursor}
	switch ev.Kind {
	case model.EventText:
		out.Event = &pb.WatchAssistantTurnResponse_Text{Text: &pb.AssistantTextDelta{Text: ev.Text}}
	case model.EventToolResult:
		tool, ok := toolToProto(ev.Tool)
		if !ok {
			return nil, fmt.Errorf("assistant：事件的 tool %d 沒有對應的 AssistantTool", ev.Tool)
		}
		out.Event = &pb.WatchAssistantTurnResponse_ToolResult{ToolResult: &pb.AssistantToolResult{Tool: tool, Succeeded: ev.ToolSucceeded}}
	case model.EventFinished:
		out.Event = &pb.WatchAssistantTurnResponse_Finished{Finished: &pb.AssistantFinished{SessionId: ev.SessionID}}
	case model.EventError:
		out.Event = &pb.WatchAssistantTurnResponse_Error{Error: &pb.AssistantStreamError{
			Reason:           commonpb.ErrorReason_ASSISTANT_TURN_FAILED,
			LocalizedMessage: turnFailedText(ctx),
		}}
	default:
		return nil, fmt.Errorf("assistant：不認得的事件種類 %d", ev.Kind)
	}
	return out, nil
}

func (h *App) GetLatestAssistantSession(ctx context.Context, _ *connect.Request[pb.GetLatestAssistantSessionRequest]) (*connect.Response[pb.GetLatestAssistantSessionResponse], error) {
	buyerID, err := h.caller(ctx)
	if err != nil {
		return nil, err
	}
	hist, err := h.m.LatestSession(ctx, buyerID)
	if err != nil {
		return nil, err
	}
	out := &pb.GetLatestAssistantSessionResponse{SessionId: hist.SessionID}
	for _, m := range hist.Messages {
		role := pb.AssistantMessageRole_ASSISTANT_MESSAGE_ROLE_ASSISTANT
		if m.Role == model.RoleUser {
			role = pb.AssistantMessageRole_ASSISTANT_MESSAGE_ROLE_USER
		}
		out.Messages = append(out.Messages, &pb.AssistantMessage{Role: role, Text: m.Text, CreateTime: timestamppb.New(m.Time)})
	}
	return connect.NewResponse(out), nil
}

func topicFromProto(t pb.AssistantTopic) (model.Topic, bool) {
	switch t {
	case pb.AssistantTopic_ASSISTANT_TOPIC_ORDERS:
		return model.TopicOrders, true
	case pb.AssistantTopic_ASSISTANT_TOPIC_TRACKING:
		return model.TopicTracking, true
	case pb.AssistantTopic_ASSISTANT_TOPIC_RETURN_POLICY:
		return model.TopicReturnPolicy, true
	case pb.AssistantTopic_ASSISTANT_TOPIC_CHAT:
		return model.TopicChat, true
	case pb.AssistantTopic_ASSISTANT_TOPIC_UNSPECIFIED:
	}
	return 0, false
}

func toolToProto(t model.Tool) (pb.AssistantTool, bool) {
	switch t {
	case model.ToolGetMyOrders:
		return pb.AssistantTool_ASSISTANT_TOOL_GET_MY_ORDERS, true
	case model.ToolGetBuyerOrderDetail:
		return pb.AssistantTool_ASSISTANT_TOOL_GET_BUYER_ORDER_DETAIL, true
	case model.ToolTrackMyPackage:
		return pb.AssistantTool_ASSISTANT_TOOL_TRACK_MY_PACKAGE, true
	case model.ToolCount:
	}
	return pb.AssistantTool_ASSISTANT_TOOL_UNSPECIFIED, false
}

func turnFailedText(ctx context.Context) string {
	m, ok := rpc.ReasonSentence(uitext.LocaleFrom(ctx), apperr.ReasonAssistantTurnFailed.String())
	if !ok {
		return rpc.CommonText(ctx, connect.CodeInternal).Text
	}
	return m.Text
}
