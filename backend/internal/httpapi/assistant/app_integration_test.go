//go:build integration

package assistant

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/assistant/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	buses "github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestHandlerPathSendWatchResendAndLatest(t *testing.T) {
	d := pg.NewDB(t, httpapitest.Migrations()...)
	stack := httpapitest.New(t, d, buses.NewBus(), httpapitest.Options{Logger: slog.New(slog.DiscardHandler), LLM: llm.NewFakeModel(llm.NewFake().Reply("你好！"))})
	httpapitest.SeedBuyer(t, d, stack.Buyer, accountID, buyerID)
	httpapitest.SeedBuyer(t, d, stack.Buyer, idfixture.Offset(accountID, 1), idfixture.Offset(buyerID, 1))
	m := stack.Assistant
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	c, _ := setup(t, m, 30*time.Second)

	first, err := c.SendAssistantMessage(t.Context(), asAccount(connect.NewRequest(send(pb.AssistantTopic_ASSISTANT_TOPIC_CHAT, "嗨")), accountID))
	if err != nil {
		t.Fatal(err)
	}
	resend, err := c.SendAssistantMessage(t.Context(), asAccount(connect.NewRequest(send(pb.AssistantTopic_ASSISTANT_TOPIC_CHAT, "嗨")), accountID))
	if err != nil || resend.Msg.GetTurnId() != first.Msg.GetTurnId() || resend.Msg.GetSessionId() != first.Msg.GetSessionId() {
		t.Fatalf("重送 = %v, %v；要回放第一次的 %v", resend, err, first)
	}
	if _, err := c.SendAssistantMessage(t.Context(), asAccount(connect.NewRequest(send(pb.AssistantTopic_ASSISTANT_TOPIC_CHAT, "別的內容")), accountID)); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("同鍵不同內容 = %v，要 INVALID_ARGUMENT", err)
	}

	events, err := drain(t, c, &pb.WatchAssistantTurnRequest{TurnId: first.Msg.GetTurnId()}, accountID)
	if err != nil || len(events) < 2 {
		t.Fatalf("events = %v, %v", events, err)
	}
	var text string
	for _, ev := range events[:len(events)-1] {
		text += ev.GetText().GetText()
	}
	if last := events[len(events)-1]; text != "你好！" || last.GetFinished().GetSessionId() != first.Msg.GetSessionId() {
		t.Fatalf("text = %q，最後一筆 = %v", text, last)
	}
	rest, err := drain(t, c, &pb.WatchAssistantTurnRequest{TurnId: first.Msg.GetTurnId(), Cursor: events[len(events)-1].GetCursor()}, accountID)
	if err != nil || len(rest) != 0 {
		t.Fatalf("接續 = %v, %v", rest, err)
	}
	if _, err := drain(t, c, &pb.WatchAssistantTurnRequest{TurnId: first.Msg.GetTurnId(), Cursor: "9999"}, accountID); connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("cursor 超前 = %v", err)
	}

	hist, err := c.GetLatestAssistantSession(t.Context(), asAccount(connect.NewRequest(&pb.GetLatestAssistantSessionRequest{}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	h := hist.Msg
	if h.GetSessionId() != first.Msg.GetSessionId() || len(h.GetMessages()) != 2 || h.GetMessages()[0].GetText() != "嗨" || h.GetMessages()[1].GetText() != "你好！" {
		t.Fatalf("歷史 = %v（重送不得重複寫對話）", h)
	}

	var otherAccount = idfixture.Account(8)
	if _, err := drain(t, c, &pb.WatchAssistantTurnRequest{TurnId: first.Msg.GetTurnId()}, otherAccount); err == nil {
		t.Fatal("別的買家訂閱到了這一輪")
	}
}
