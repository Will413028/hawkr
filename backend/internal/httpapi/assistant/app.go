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

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1/assistantv1connect"
	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	model "github.com/Will413028/hawkr/backend/internal/modules/assistant"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const WatchWindow = 100 * time.Second

type Module interface {
	SubmitTurn(ctx context.Context, in model.SubmitTurnInput) (model.TurnRef, error)
	WatchTurn(ctx context.Context, buyerID ids.BuyerID, turnID, cursor string) (iter.Seq2[model.TurnEvent, error], error)
	LatestSession(ctx context.Context, buyerID ids.BuyerID) (model.History, error)
	AbortTurn(buyerID ids.BuyerID, turnID string)
}

type App struct {
	m       Module
	callers rpc.Caller
	log     *slog.Logger
	window  time.Duration
}

var _ assistantv1connect.AssistantAppServiceHandler = (*App)(nil)

func NewApp(m Module, callers rpc.Caller, log *slog.Logger) *App {
	required.Deps("assistant.NewApp", map[string]bool{"Logger": log == nil})
	return &App{m: m, callers: callers, log: log, window: WatchWindow}
}

func (h *App) WithWatchWindow(d time.Duration) *App {
	h.window = d
	return h
}

var sendPaths = rpc.FieldPaths{"RequestID": "client_request_id"}

func (h *App) SendAssistantMessage(ctx context.Context, req *connect.Request[pb.SendAssistantMessageRequest]) (*connect.Response[pb.SendAssistantMessageResponse], error) {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return nil, err
	}
	msg := req.Msg
	topic, ok := topicFromProto(msg.GetTopic())
	if !ok {
		return nil, rpc.DeveloperFieldError("topic", "topic must be a valid topic")
	}
	if msg.GetMessage() == "" {
		return nil, rpc.UserFieldError("message", text.AssistantMessageRequired(uitext.LocaleFrom(ctx)))
	}
	if msg.GetClientRequestId() == "" {
		return nil, rpc.DeveloperFieldError("client_request_id", "client_request_id is required")
	}
	requestID, err := rpc.ParseRequestID(msg.GetClientRequestId())
	if err != nil {
		return nil, rpc.DeveloperFieldError("client_request_id", "client_request_id must be a UUIDv4")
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
		return nil, sendError(uitext.LocaleFrom(ctx), err)
	}
	return connect.NewResponse(&pb.SendAssistantMessageResponse{TurnId: ref.TurnID, SessionId: ref.SessionID}), nil
}

func sendError(l uitext.Locale, err error) error {
	switch {
	case errors.Is(err, model.ErrInvalidTopic):
		return rpc.DeveloperFieldError("topic", "topic must be a valid topic")
	case errors.Is(err, model.ErrMessageRequired):
		return rpc.UserFieldError("message", text.AssistantMessageRequired(l))
	case errors.Is(err, model.ErrIdempotencyMismatch):
		return rpc.WithFieldPaths(apperr.DeveloperOnly(apperr.KindInvalidInput, "the same client_request_id was sent with different content").On("RequestID"), sendPaths)
	case errors.Is(err, model.ErrSessionNotFound):
		return apperr.ForUser(apperr.KindNotFound, text.AssistantSessionNotFound(l))
	case errors.Is(err, model.ErrTurnInProgress):
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "a reply is still in progress in this conversation").WithReason(apperr.ReasonAssistantTurnInProgress)
	case errors.Is(err, model.ErrTooManyTurns), errors.Is(err, model.ErrRateLimited):
		var le *model.LimitError
		var retry time.Duration
		if errors.As(err, &le) {
			retry = le.RetryAfter
		}
		return apperr.ForUser(apperr.KindResourceExhausted, text.AssistantTooManyMessages(l)).WithRetryAfter(retry)
	case errors.Is(err, model.ErrShuttingDown):
		return apperr.ForUser(apperr.KindUnavailable, text.AssistantRestarting(l))
	}
	return err
}

func (h *App) WatchAssistantTurn(ctx context.Context, req *connect.Request[pb.WatchAssistantTurnRequest], stream *connect.ServerStream[pb.WatchAssistantTurnResponse]) error {
	buyerID, err := h.callers.Buyer(ctx)
	if err != nil {
		return err
	}
	if req.Msg.GetTurnId() == "" {
		return rpc.DeveloperFieldError("turn_id", "turn_id is required")
	}
	ctx, cancel := context.WithTimeout(ctx, h.window)
	defer cancel()
	events, err := h.m.WatchTurn(ctx, buyerID, req.Msg.GetTurnId(), req.Msg.GetCursor())
	if err != nil {
		switch {
		case errors.Is(err, model.ErrTurnNotFound):
			return apperr.ForUser(apperr.KindNotFound, text.AssistantTurnNotFound(uitext.LocaleFrom(ctx)))
		case errors.Is(err, model.ErrCursorAhead):
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the replay cursor is ahead of the turn").WithReason(apperr.ReasonReplayCursorAhead)
		}
		return err
	}
	for ev, err := range events {
		if err != nil {
			return err
		}
		out, err := eventToProto(ctx, ev)
		if err != nil {
			h.log.ErrorContext(ctx, "assistant.event_unconvertible", "turn_id", req.Msg.GetTurnId(), "error", err)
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
	buyerID, err := h.callers.Buyer(ctx)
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
		return rpc.CommonText(ctx, connect.CodeInternal).String()
	}
	return m.String()
}
