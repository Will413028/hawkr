//go:build integration

package refusal_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const assistantApp = "assistant.v1.AssistantAppService"

func assistantCases() map[string]caseSetup {
	return map[string]caseSetup{
		key(assistantApp, "SendAssistantMessage", "session_id"): sendAssistantMessageCase,
		key(assistantApp, "WatchAssistantTurn", "turn_id"):      watchAssistantTurnCase,
	}
}

func (w *world) say(who actor, sessionID, message string) (proto.Message, error) {
	return reply(w.assistant.SendAssistantMessage(context.Background(), as(who, &pb.SendAssistantMessageRequest{
		Topic: pb.AssistantTopic_ASSISTANT_TOPIC_ORDERS, SessionId: sessionID, Message: message, ClientRequestId: newUUID(),
	})))
}

func (w *world) watchTurn(who actor, turnID string) (proto.Message, error) {
	stream, err := w.assistant.WatchAssistantTurn(context.Background(), as(who, &pb.WatchAssistantTurnRequest{TurnId: turnID}))
	if err != nil {
		return nil, err
	}
	defer func() { _ = stream.Close() }()
	last := &pb.WatchAssistantTurnResponse{}
	for stream.Receive() {
		last = stream.Msg()
	}
	return last, stream.Err()
}

func (w *world) finishedTurn(t *testing.T, who actor, message string) *pb.SendAssistantMessageResponse {
	t.Helper()
	sent, err := w.say(who, "", message)
	if err != nil {
		t.Fatalf("甲送出訊息：%v", err)
	}
	turn := sent.(*pb.SendAssistantMessageResponse)
	if _, err := w.watchTurn(who, turn.GetTurnId()); err != nil {
		t.Fatalf("等甲的回覆結束：%v", err)
	}
	return turn
}

func (w *world) sessionsOf(buyerID ids.BuyerID) func(t *testing.T) string {
	id := buyerID.String()
	return w.snapshot(
		from("assistant.sessions WHERE user_id = $1", id),
		from("assistant.events WHERE user_id = $1", id),
	)
}

func sendAssistantMessageCase(t *testing.T, w *world) probe {
	a, b := w.customer(t), w.merchant(t)
	secret := "甲的訂單" + nonce()
	turn := w.finishedTurn(t, a, secret)
	return probe{
		target: turn.GetSessionId(), absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return w.say(b, sent, "接著問") },
		owner: func(t *testing.T) {
			if _, err := w.say(a, turn.GetSessionId(), "接著問"); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.sessionsOf(a.buyer),
		secrets:  []string{secret},
	}
}

func watchAssistantTurnCase(t *testing.T, w *world) probe {
	a, b := w.customer(t), w.merchant(t)
	secret := "甲的訂單" + nonce()
	turn := w.finishedTurn(t, a, secret)
	return probe{
		target: turn.GetTurnId(), absent: newUUID(),
		as: func(_ *testing.T, sent string) (proto.Message, error) { return w.watchTurn(b, sent) },
		owner: func(t *testing.T) {
			if _, err := w.watchTurn(a, turn.GetTurnId()); err != nil {
				t.Fatalf("甲自己的呼叫要成功：%v", err)
			}
		},
		snapshot: w.sessionsOf(a.buyer),
		secrets:  []string{secret},
	}
}
