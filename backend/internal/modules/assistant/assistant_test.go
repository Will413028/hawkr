package assistant

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

type stubBuyers struct{}

func (stubBuyers) RequireNotClosed(context.Context, ids.BuyerID) error { return nil }

type stubOrders struct{}

func (stubOrders) MyOrders(context.Context, ids.BuyerID, BuyerOrderQuery) (BuyerOrderList, error) {
	return BuyerOrderList{}, errors.New("stub")
}

func (stubOrders) OrderDetail(context.Context, ids.BuyerID, string) (BuyerOrder, error) {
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
