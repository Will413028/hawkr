//go:build integration

package assistant

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"google.golang.org/adk/v2/session"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type noOrders struct{}

func (noOrders) MyOrders(context.Context, ids.BuyerID, BuyerOrderQuery) (BuyerOrderList, error) {
	return BuyerOrderList{}, nil
}

func (noOrders) OrderDetail(context.Context, ids.BuyerID, string) (BuyerOrder, error) {
	return BuyerOrder{}, errors.New("no orders")
}

func TestSubmitTurnPersistsTheConversation(t *testing.T) {
	d := newDB(t)
	m := newModule(ports{Logger: slog.New(slog.DiscardHandler), DB: d, LLM: llm.NewFakeModel(llm.NewFake().Reply("你好！")), Orders: noOrders{}, Buyers: stubBuyers{}, Now: time.Now})
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	var buyerID = idfixture.Buyer(4242)
	ref, err := m.SubmitTurn(context.Background(), SubmitTurnInput{BuyerID: buyerID, Topic: TopicChat, Message: "嗨"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	seq, err := m.WatchTurn(ctx, buyerID, ref.TurnID, "")
	if err != nil {
		t.Fatal(err)
	}
	var text string
	var last TurnEvent
	for ev, err := range seq {
		if err != nil {
			t.Fatal(err)
		}
		text += ev.Text
		last = ev
	}
	if text != "你好！" || last.Kind != EventFinished || last.SessionID != ref.SessionID {
		t.Fatalf("事件：text=%q last=%+v", text, last)
	}

	got, err := m.sessions.Get(ctx, &session.GetRequest{AppName: "hawkr_ai", UserID: buyerID.String(), SessionID: ref.SessionID})
	if err != nil {
		t.Fatal(err)
	}
	if n := got.Session.Events().Len(); n != 2 {
		t.Fatalf("對話裡有 %d 個 event，要 2（使用者、助理）", n)
	}
	if v, err := got.Session.State().Get("buyer_id"); err != nil || v != buyerID.String() {
		t.Fatalf("session state buyer_id = %v, %v", v, err)
	}
}

func TestSubmitTurnRefusesAnOuterTransaction(t *testing.T) {
	d := newDB(t)
	m := newModule(ports{Logger: slog.New(slog.DiscardHandler), DB: d, LLM: llm.NewFakeModel(llm.NewFake().Reply("x")), Orders: noOrders{}, Buyers: stubBuyers{}, Now: time.Now})
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	err := d.InTx(context.Background(), func(ctx context.Context) error {
		_, err := m.SubmitTurn(ctx, SubmitTurnInput{BuyerID: idfixture.Buyer(1), Topic: TopicChat, Message: "嗨"})
		return err
	})
	if !errors.Is(err, ErrOuterTx) {
		t.Fatalf("transaction 內送出 = %v，要 ErrOuterTx", err)
	}
}
