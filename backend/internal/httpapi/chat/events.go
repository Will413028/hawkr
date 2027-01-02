package chat

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/durationpb"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/chat/v1"
	httptext "github.com/Will413028/hawkr/backend/internal/httpapi/internal/text"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Subscription interface {
	Next(ctx context.Context) (im.Event, error)
	Revalidate(ctx context.Context, p im.Party) error
	Close()
}

type Streams interface {
	Subscribe(ctx context.Context, p im.Party, cursors map[uuid.UUID]int64) (Subscription, error)
}

type moduleStreams struct{ m *im.Module }

func ModuleStreams(m *im.Module) Streams { return moduleStreams{m} }

func (s moduleStreams) Subscribe(ctx context.Context, p im.Party, cursors map[uuid.UUID]int64) (Subscription, error) {
	sub, err := s.m.Subscribe(ctx, p, cursors)
	if err != nil {
		return nil, err
	}
	return sub, nil
}

type Reauthenticator interface {
	Authenticate(ctx context.Context, token string) (identity.Authenticated, error)
}

type writeDeadlineKey struct{}

func WithStreamWriter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		set := func(t time.Time) error { return rc.SetWriteDeadline(t) }
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), writeDeadlineKey{}, set)))
	})
}

func StreamWriteDeadline(ctx context.Context) func(time.Time) error {
	set, _ := ctx.Value(writeDeadlineKey{}).(func(time.Time) error)
	return set
}

func classifyEnd(l uitext.Locale) func(error) (error, bool) {
	return func(err error) (error, bool) {
		return streamEnd(l, err)
	}
}

func streamEnd(l uitext.Locale, err error) (error, bool) {
	var ended *im.Ended
	if !errors.As(err, &ended) {
		return nil, false
	}
	switch ended.Reason {
	case im.EndLostEligibility:
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the store is closed and can no longer receive chat events").WithReason(apperr.ReasonStoreClosed), true
	case im.EndShutdown:
	}
	return rpc.PlannedEnd(apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, httptext.CommonServerRestarting(l)), err)), true
}

func parseCursors(raw map[string]int64) (map[uuid.UUID]int64, error) {
	out := make(map[uuid.UUID]int64, len(raw))
	for k, v := range raw {
		id, err := uuid.Parse(k)
		if err != nil {
			return nil, rpc.DeveloperFieldError("cursors", "the keys of cursors must be valid conversation IDs")
		}
		out[id] = v
	}
	return out, nil
}

func (h *App) toEvent(ev im.Event, info streamInfo) (*pb.ChatEvent, error) {
	switch ev.Kind {
	case im.EventReady:
		return &pb.ChatEvent{Event: &pb.ChatEvent_Ready{Ready: &pb.Ready{
			UnreadCount: ev.Unread, HeartbeatInterval: durationpb.New(info.HeartbeatEvery), MaxLifetime: durationpb.New(info.MaxLifetime),
		}}}, nil
	case im.EventMessage:
		m, err := h.toMessage(ev.Message)
		if err != nil {
			return nil, err
		}
		return &pb.ChatEvent{Event: &pb.ChatEvent_Message{Message: &pb.MessageEvent{Message: m, Updated: ev.Updated}}}, nil
	case im.EventUnread:
		return &pb.ChatEvent{Event: &pb.ChatEvent_Unread{Unread: &pb.UnreadChanged{UnreadCount: ev.Unread}}}, nil
	case im.EventPeerRead:
		return &pb.ChatEvent{Event: &pb.ChatEvent_PeerRead{PeerRead: &pb.PeerRead{ConversationId: ev.ConversationID.String(), PeerReadSeq: ev.PeerReadSeq}}}, nil
	case im.EventResync:
		r := &pb.Resync{}
		if ev.All {
			r.Scope = &pb.Resync_All{All: true}
		} else {
			r.Scope = &pb.Resync_ConversationId{ConversationId: ev.ConversationID.String()}
		}
		return &pb.ChatEvent{Event: &pb.ChatEvent_Resync{Resync: r}}, nil
	}
	return nil, fmt.Errorf("httpapi/chat：不認得的事件種類 %d", ev.Kind)
}

const guardTimeout = 10 * time.Second

func (h *App) guard(header http.Header, accountID ids.AccountID, kind im.PartyKind, sub Subscription, reparty func(context.Context, ids.AccountID) (im.Party, error), same func(im.Party) bool) func(context.Context) error {
	return func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, guardTimeout)
		defer cancel()
		token, _ := rpc.CredentialFromHeader(header)
		if token == "" {
			return apperr.ForUser(apperr.KindUnauthenticated, httptext.CommonSignInRequired(uitext.LocaleFrom(ctx)))
		}
		a, err := h.auth.Authenticate(ctx, token)
		if err != nil {
			return err
		}
		if a.Principal.Kind != identity.PrincipalAccount || a.Principal.AccountID != accountID {
			return apperr.ForUser(apperr.KindUnauthenticated, httptext.CommonSignInRequired(uitext.LocaleFrom(ctx)))
		}
		p, err := reparty(ctx, accountID)
		switch {
		case err == nil && same(p):
			return sub.Revalidate(ctx, p)
		case err == nil, apperr.KindOf(err) == apperr.KindNotFound:
			if kind == im.PartyStore {
				return &im.Ended{Reason: im.EndLostEligibility}
			}
			return apperr.ForUser(apperr.KindUnauthenticated, httptext.CommonSignInRequired(uitext.LocaleFrom(ctx)))
		}
		return err
	}
}

func (h *App) serveStream(ctx context.Context, header http.Header, rawCursors map[string]int64, out func(*pb.ChatEvent) error,
	party func(context.Context) (im.Party, error), reparty func(context.Context, ids.AccountID) (im.Party, error)) error {
	cursors, err := parseCursors(rawCursors)
	if err != nil {
		return err
	}
	setDeadline := StreamWriteDeadline(ctx)
	if setDeadline == nil {
		return errors.New("httpapi/chat：請求沒有經過 WithStreamWriter，串流拿不到寫入期限的設定")
	}
	acct, err := h.caller.Account(ctx)
	if err != nil {
		return err
	}
	p, err := party(ctx)
	if err != nil {
		return err
	}
	sub, err := h.streams.Subscribe(ctx, p, cursors)
	if err != nil {
		if end, ok := streamEnd(uitext.LocaleFrom(ctx), err); ok {
			return end
		}
		return h.failure(err, rpc.FieldPaths{"Cursors": "cursors"})
	}
	same := func(q im.Party) bool { return q.Kind == p.Kind && q.ID() == p.ID() }
	return runStream(ctx, streamSpec[im.Event]{
		Config: h.stream, Clock: h.clock, Jitter: h.jitter,
		Next: sub.Next, Close: sub.Close, Classify: classifyEnd(uitext.LocaleFrom(ctx)),
		Guard:            h.guard(header, acct.AccountID, p.Kind, sub, reparty, same),
		SetWriteDeadline: setDeadline,
		Write: func(ev im.Event, info streamInfo) error {
			f, err := h.toEvent(ev, info)
			if err != nil {
				return err
			}
			return out(f)
		},
		Heartbeat: func() error {
			return out(&pb.ChatEvent{Event: &pb.ChatEvent_Heartbeat{Heartbeat: &pb.Heartbeat{}}})
		},
	})
}

func (h *App) StreamEvents(ctx context.Context, req *connect.Request[pb.StreamEventsRequest], st *connect.ServerStream[pb.StreamEventsResponse]) error {
	return h.serveStream(ctx, req.Header(), req.Msg.GetCursors(),
		func(f *pb.ChatEvent) error { return st.Send(&pb.StreamEventsResponse{Event: f}) },
		h.buyerParty, h.buyerPartyOf)
}

func (h *App) StreamStoreEvents(ctx context.Context, req *connect.Request[pb.StreamStoreEventsRequest], st *connect.ServerStream[pb.StreamStoreEventsResponse]) error {
	return h.serveStream(ctx, req.Header(), req.Msg.GetCursors(),
		func(f *pb.ChatEvent) error { return st.Send(&pb.StreamStoreEventsResponse{Event: f}) },
		h.storeParty, h.storePartyOf)
}
