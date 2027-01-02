//go:build integration

package notification

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (e *orderEnv) afterSaleRows(t *testing.T, account ids.AccountID, id uuid.UUID) []string {
	t.Helper()
	rows, err := e.db.Pool().Query(context.Background(), `SELECT type FROM notification.inbox_items WHERE account_id = $1 AND params->>'after_sale_id' = $2 ORDER BY type`, account, id.String())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *orderEnv) afterSaleFacts(auto bool) ordering.AfterSaleFacts {
	due := governanceAt.Add(72 * time.Hour)
	return ordering.AfterSaleFacts{
		AfterSaleID: uuid.NewV7(), OrderID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "OA", BuyerID: e.buyerID, StoreID: e.storeID,
		Currency: "TWD", Amount: 1200, Reason: "理由", DueAt: &due, At: governanceAt, Auto: auto,
	}
}

func TestEveryAfterSaleEventReachesItsRecipientsOnce(t *testing.T) {
	e := setupOrders(t)
	cases := []struct {
		name          string
		auto          bool
		publish       func(ordering.AfterSaleFacts)
		buyer, seller []string
	}{
		{"return opened", false, func(f ordering.AfterSaleFacts) { emit(t, e.fixture, ordering.ReturnRequestOpened{AfterSaleFacts: f}) }, nil, []string{"return_requested_seller"}},
		{"not received opened", false, func(f ordering.AfterSaleFacts) { emit(t, e.fixture, ordering.NotReceivedOpened{AfterSaleFacts: f}) }, nil, []string{"not_received_reported_seller"}},
		{"withdrawn", false, func(f ordering.AfterSaleFacts) {
			emit(t, e.fixture, ordering.AfterSaleWithdrawn{AfterSaleFacts: f, Type: ordering.AfterSaleReturn})
		}, nil, []string{"after_sale_withdrawn_seller"}},
		{"shipped back", false, func(f ordering.AfterSaleFacts) { emit(t, e.fixture, ordering.ReturnShipped{AfterSaleFacts: f}) }, nil, []string{"return_shipped_seller"}},
		{"approved", false, func(f ordering.AfterSaleFacts) { emit(t, e.fixture, ordering.ReturnRequestApproved{AfterSaleFacts: f}) }, []string{"return_approved_buyer"}, nil},
		{"auto approved", true, func(f ordering.AfterSaleFacts) { emit(t, e.fixture, ordering.ReturnRequestApproved{AfterSaleFacts: f}) }, []string{"return_approved_buyer"}, []string{"return_auto_approved_seller"}},
		{"rejected", false, func(f ordering.AfterSaleFacts) { emit(t, e.fixture, ordering.ReturnRequestRejected{AfterSaleFacts: f}) }, []string{"return_rejected_buyer"}, nil},
		{"received", false, func(f ordering.AfterSaleFacts) {
			emit(t, e.fixture, ordering.ReturnReceiptConfirmed{AfterSaleFacts: f, ShippedBack: true})
		}, []string{"return_refunded_buyer"}, nil},
		{"auto received", true, func(f ordering.AfterSaleFacts) {
			emit(t, e.fixture, ordering.ReturnReceiptConfirmed{AfterSaleFacts: f, ShippedBack: true})
		}, []string{"return_refunded_buyer"}, []string{"return_auto_refunded_seller"}},
		{"lapsed", true, func(f ordering.AfterSaleFacts) { emit(t, e.fixture, ordering.ReturnRequestLapsed{AfterSaleFacts: f}) }, []string{"return_lapsed_buyer"}, []string{"return_lapsed_seller"}},
		{"confirmation delayed", false, func(f ordering.AfterSaleFacts) {
			emit(t, e.fixture, ordering.ReturnConfirmationDelayed{AfterSaleFacts: f})
		}, []string{"return_confirmation_delayed_buyer"}, nil},
		{"not received approved", false, func(f ordering.AfterSaleFacts) {
			emit(t, e.fixture, ordering.NotReceivedReportApproved{AfterSaleFacts: f})
		}, []string{"not_received_approved_buyer"}, nil},
		{"not received auto approved", true, func(f ordering.AfterSaleFacts) {
			emit(t, e.fixture, ordering.NotReceivedReportApproved{AfterSaleFacts: f})
		}, []string{"not_received_approved_buyer"}, []string{"not_received_auto_approved_seller"}},
		{"not received rejected", false, func(f ordering.AfterSaleFacts) {
			emit(t, e.fixture, ordering.NotReceivedReportRejected{AfterSaleFacts: f})
		}, []string{"not_received_rejected_buyer"}, nil},
		{"seller refund", false, func(f ordering.AfterSaleFacts) { emit(t, e.fixture, ordering.SellerRefundIssued{AfterSaleFacts: f}) }, []string{"seller_refund_buyer"}, nil},
	}
	for _, c := range cases {
		facts := e.afterSaleFacts(c.auto)
		c.publish(facts)
		c.publish(facts)
		if got := e.afterSaleRows(t, e.buyerAccount, facts.AfterSaleID); !slices.Equal(got, c.buyer) {
			t.Errorf("%s buyer = %v, want %v", c.name, got, c.buyer)
		}
		if got := e.afterSaleRows(t, e.sellerAccount, facts.AfterSaleID); !slices.Equal(got, c.seller) {
			t.Errorf("%s seller = %v, want %v", c.name, got, c.seller)
		}
		if n := e.count(t, `SELECT count(*) FROM notification.intents WHERE params->>'after_sale_id' = $1`, facts.AfterSaleID.String()); n != len(c.buyer)+len(c.seller) {
			t.Errorf("%s intents = %d after a replay, want %d", c.name, n, len(c.buyer)+len(c.seller))
		}
		wantAuto := 0
		if c.auto {
			wantAuto = len(c.buyer) + len(c.seller)
		}
		if n := e.count(t, `SELECT count(*) FROM notification.inbox_items WHERE params->>'after_sale_id' = $1 AND params->>'auto' = 'true'`, facts.AfterSaleID.String()); n != wantAuto {
			t.Errorf("%s automatic rows = %d, want %d", c.name, n, wantAuto)
		}
	}
}

func TestReturnApprovalTellsTheBuyerAboutTheReturnLabel(t *testing.T) {
	e := setupOrders(t)
	facts := e.afterSaleFacts(false)
	emit(t, e.fixture, ordering.ReturnRequestApproved{AfterSaleFacts: facts, HasReturnLabel: true})
	if n := e.count(t, `SELECT count(*) FROM notification.inbox_items WHERE params->>'after_sale_id' = $1 AND params->>'has_return_label' = 'true'`, facts.AfterSaleID.String()); n != 1 {
		t.Fatalf("labelled rows = %d", n)
	}
}

func TestAfterSaleNoticesUseTheAgreedChannels(t *testing.T) {
	e := setupOrders(t)
	emit(t, e.fixture, ordering.ReturnRequestOpened{AfterSaleFacts: e.afterSaleFacts(false)})
	if got := e.channels(t, e.sellerAccount); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("request channels = %v", got)
	}
	emit(t, e.fixture, ordering.ReturnConfirmationDelayed{AfterSaleFacts: e.afterSaleFacts(false)})
	if got := e.channels(t, e.buyerAccount); !slices.Equal(got, []string{"PUSH"}) {
		t.Fatalf("delay channels = %v", got)
	}
}
