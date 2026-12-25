package charge

import (
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
)

func TestSellerDisputeShowsOnlyWhatConcernsTheOrder(t *testing.T) {
	manual, debit := "MANUAL", int64(50)
	type shown struct {
		outcome  model.DisputeOutcome
		amount   int64
		absorbed bool
	}
	for _, c := range []struct {
		name string
		row  store.SellerOrderDisputesRow
		want *shown
	}{
		{"open and allocated", store.SellerOrderDisputesRow{Outcome: "OPEN", Allocated: true, Deduction: 30}, &shown{model.DisputeOutcomeOpen, 30, false}},
		{"open without an allocation", store.SellerOrderDisputesRow{Outcome: "OPEN"}, &shown{model.DisputeOutcomeOpen, -1, false}},
		{"open waiting for assignment", store.SellerOrderDisputesRow{Outcome: "OPEN", Allocation: &manual, SettlementDebited: &debit}, &shown{model.DisputeOutcomeOpen, -1, false}},
		{"open with an unreadable debit", store.SellerOrderDisputesRow{Outcome: "OPEN", Allocated: true, Deduction: 30, AwaitingRecord: true}, &shown{model.DisputeOutcomeOpen, -1, false}},
		{"won", store.SellerOrderDisputesRow{Outcome: "WON", Allocated: true}, &shown{model.DisputeOutcomeWon, -1, false}},
		{"lost and allocated", store.SellerOrderDisputesRow{Outcome: "LOST", Allocated: true, Deduction: 30}, &shown{model.DisputeOutcomeLost, 30, false}},
		{"lost waiting for the debit record", store.SellerOrderDisputesRow{Outcome: "LOST", AwaitingRecord: true}, &shown{model.DisputeOutcomeLost, -1, false}},
		{"lost waiting for assignment", store.SellerOrderDisputesRow{Outcome: "LOST", Allocation: &manual, SettlementDebited: &debit}, &shown{model.DisputeOutcomeLost, -1, false}},
		{"lost with nothing taken", store.SellerOrderDisputesRow{Outcome: "LOST", SettlementDebited: new(int64)}, nil},
		{"lost with the whole share already recovered", store.SellerOrderDisputesRow{Outcome: "LOST", Allocated: true}, nil},
		{"lost and assigned to another order", store.SellerOrderDisputesRow{Outcome: "LOST", Allocation: &manual, AssignedElsewhere: true}, nil},
		{"open and assigned to another order", store.SellerOrderDisputesRow{Outcome: "OPEN", Allocation: &manual, AssignedElsewhere: true}, nil},
		{"absorbed", store.SellerOrderDisputesRow{Outcome: "LOST", Absorbed: true}, &shown{model.DisputeOutcomeLost, -1, true}},
		{"inquiry closed", store.SellerOrderDisputesRow{Outcome: "CLOSED", Allocated: true, Deduction: 30}, nil},
		{"prevented", store.SellerOrderDisputesRow{Outcome: "CLOSED"}, nil},
		{"inquiry closed with nothing taken", store.SellerOrderDisputesRow{Outcome: "CLOSED", SettlementDebited: new(int64)}, nil},
		{"inquiry closed after money was taken", store.SellerOrderDisputesRow{Outcome: "LOST", SettlementDebited: &debit, Allocated: true, Deduction: 30}, &shown{model.DisputeOutcomeLost, 30, false}},
		{"prevented after money was taken", store.SellerOrderDisputesRow{Outcome: "LOST", SettlementDebited: &debit, Allocated: true, Deduction: 30}, &shown{model.DisputeOutcomeLost, 30, false}},
	} {
		got, ok := sellerDispute(c.row)
		if c.want == nil {
			if ok {
				t.Errorf("%s：不該顯示，得到 %+v", c.name, got)
			}
			continue
		}
		amount := int64(-1)
		if got.Amount != nil {
			amount = *got.Amount
		}
		if !ok || got.Outcome != c.want.outcome || amount != c.want.amount || got.PlatformAbsorbed != c.want.absorbed {
			t.Errorf("%s：got %+v shown=%v，預期 %+v", c.name, got, ok, *c.want)
		}
	}
}
