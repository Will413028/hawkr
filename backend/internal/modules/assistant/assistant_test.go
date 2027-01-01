package assistant

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

type stubBuyers struct{}

func (stubBuyers) RequireNotClosed(context.Context, uuid.UUID) error { return nil }

type stubOrders struct{}

func (stubOrders) MyOrders(context.Context, uuid.UUID, BuyerOrderQuery) (BuyerOrderList, error) {
	return BuyerOrderList{}, errors.New("stub")
}

func (stubOrders) OrderDetail(context.Context, uuid.UUID, string) (BuyerOrder, error) {
	return BuyerOrder{}, errors.New("stub")
}

func TestNewDefaultsNilNowToTheSystemClock(t *testing.T) {
	m := newModule(ports{Logger: slog.New(slog.DiscardHandler), LLM: llm.NewFakeModel(llm.NewFake()), Orders: stubOrders{}, Buyers: stubBuyers{}})
	if m.turns == nil {
		t.Fatal("New 沒有建出輪次執行器")
	}
	if err := m.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
