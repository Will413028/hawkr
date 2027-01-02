//go:build integration

package notification

import (
	"context"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type orderEnv struct {
	*fixture
	buyerAccount  ids.AccountID
	buyerID       ids.BuyerID
	sellerAccount ids.AccountID
	storeID       ids.StoreID
}

func setupOrders(t *testing.T) *orderEnv {
	t.Helper()
	f := setupGovernance(t, nil)
	e := &orderEnv{fixture: f}
	e.buyerAccount, e.buyerID = f.newBuyer(t)
	e.sellerAccount, e.storeID = f.storeOwner(t)
	return e
}

func (e *orderEnv) buyerRows(t *testing.T) []string  { return e.inboxTypes(t, e.buyerAccount) }
func (e *orderEnv) sellerRows(t *testing.T) []string { return e.inboxTypes(t, e.sellerAccount) }

func (e *orderEnv) intents(t *testing.T, typ string) int {
	t.Helper()
	return e.count(t, `SELECT count(*) FROM notification.intents WHERE type = $1`, typ)
}

func (e *orderEnv) cancelled(checkout *ids.CheckoutID, orderNo string, reason ordering.CancellationReason, group []string, suspension *uuid.UUID) ordering.OrderCancelled {
	return ordering.OrderCancelled{
		OrderID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: orderNo, CheckoutID: checkout, BuyerID: e.buyerID, StoreID: e.storeID,
		Role: ordering.RoleSystem, ReasonCode: reason, CancelledAt: governanceAt, GroupOrderNos: group, SuspensionEventID: suspension,
	}
}

func TestACheckoutGroupSendsTheBuyerOneConfirmationAndEachSellerOneNewOrder(t *testing.T) {
	e := setupOrders(t)
	checkout := ids.New[ids.CheckoutID](uuid.NewV7)
	group := ordering.CheckoutPaid{CheckoutID: checkout, BuyerID: e.buyerID, Currency: "TWD", OrderIDs: []ids.OrderID{ids.New[ids.OrderID](uuid.NewV7), ids.New[ids.OrderID](uuid.NewV7)}, OrderNos: []string{"OA", "OB"}, PaidAt: governanceAt}
	emit(t, e.fixture, group)
	emit(t, e.fixture, group)
	if got := e.buyerRows(t); !slices.Equal(got, []string{"order_paid_buyer"}) {
		t.Fatalf("買家收件匣 %v，預期一則成立通知", got)
	}
	if got := e.channels(t, e.buyerAccount); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("買家成立通知的渠道 %v，預期 EMAIL、PUSH", got)
	}
	if n := e.intents(t, "order_paid_buyer"); n != 1 {
		t.Fatalf("重送事件後有 %d 筆成立意圖，預期 1", n)
	}
	var link string
	if err := e.db.Pool().QueryRow(context.Background(), `SELECT params->>'checkout_id' FROM notification.inbox_items WHERE account_id = $1`, e.buyerAccount).Scan(&link); err != nil || link != checkout.String() {
		t.Fatalf("快照的 checkout_id = %q（%v）", link, err)
	}
	for _, no := range []string{"OA", "OB"} {
		emit(t, e.fixture, ordering.OrderPaid{OrderID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: no, CheckoutID: &checkout, BuyerID: e.buyerID, StoreID: e.storeID, Currency: "TWD", PayableAmount: 100, PaidAt: governanceAt})
	}
	if got := e.sellerRows(t); !slices.Equal(got, []string{"order_new_seller"}) {
		t.Fatalf("賣家收件匣 %v，兩張單的未讀應合併成一列", got)
	}
	if n := e.intents(t, "order_new_seller"); n != 2 {
		t.Fatalf("賣家新訂單意圖 %d 筆，預期每張訂單各一筆", n)
	}
	if got := e.buyerRows(t); !slices.Equal(got, []string{"order_paid_buyer"}) {
		t.Fatalf("有結帳群組的 OrderPaid 不該再通知買家：%v", got)
	}
}

func TestAQuoteOrderWithoutACheckoutNotifiesTheBuyerPerOrder(t *testing.T) {
	e := setupOrders(t)
	paid := ordering.OrderPaid{OrderID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "OQ1", BuyerID: e.buyerID, StoreID: e.storeID, Currency: "TWD", PayableAmount: 100, PaidAt: governanceAt}
	emit(t, e.fixture, paid)
	emit(t, e.fixture, paid)
	other := paid
	other.OrderID, other.OrderNo = ids.New[ids.OrderID](uuid.NewV7), "OQ2"
	emit(t, e.fixture, other)
	if n := e.intents(t, "order_paid_buyer"); n != 2 {
		t.Fatalf("QUOTE 單的成立意圖 %d 筆，預期兩張單各一筆（同單重送不重發）", n)
	}
}

func TestAZeroYuanOrderPlacedAsPaidNotifiesTheSellerButAPendingOneDoesNot(t *testing.T) {
	e := setupOrders(t)
	checkout := ids.New[ids.CheckoutID](uuid.NewV7)
	placed := ordering.OrderPlaced{OrderID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "OZ1", CheckoutID: &checkout, BuyerID: e.buyerID, StoreID: e.storeID, Status: ordering.StatusPendingPayment, Currency: "TWD", PayableAmount: 100, PlacedAt: governanceAt}
	emit(t, e.fixture, placed)
	if got := e.sellerRows(t); len(got) != 0 {
		t.Fatalf("待付款的單不通知賣家：%v", got)
	}
	placed.Status, placed.PayableAmount = ordering.StatusPaid, 0
	emit(t, e.fixture, placed)
	if got := e.sellerRows(t); !slices.Equal(got, []string{"order_new_seller"}) {
		t.Fatalf("0 元成立要通知賣家：%v", got)
	}
	if got := e.buyerRows(t); len(got) != 0 {
		t.Fatalf("有結帳群組的 0 元單由 CheckoutPaid 通知買家，OrderPlaced 不通知：%v", got)
	}
}

func TestPaymentTimeoutCancellationIsOneBuyerNoticePerGroupAndNeverReachesTheSeller(t *testing.T) {
	e := setupOrders(t)
	checkout := ids.New[ids.CheckoutID](uuid.NewV7)
	group := []string{"OA", "OB"}
	emit(t, e.fixture, e.cancelled(&checkout, "OA", ordering.CancelReasonPaymentTimeout, group, nil))
	emit(t, e.fixture, e.cancelled(&checkout, "OB", ordering.CancelReasonCheckoutGroupCancelled, group, nil))
	if got := e.buyerRows(t); !slices.Equal(got, []string{"order_payment_timeout_buyer"}) {
		t.Fatalf("買家收件匣 %v，整組逾時取消只該一則", got)
	}
	if got := e.channels(t, e.buyerAccount); !slices.Equal(got, []string{"PUSH"}) {
		t.Fatalf("逾時取消不寄信：%v", got)
	}
	if got := e.sellerRows(t); len(got) != 0 {
		t.Fatalf("賣家從沒接到這張單，不通知：%v", got)
	}
	other := ids.New[ids.CheckoutID](uuid.NewV7)
	emit(t, e.fixture, e.cancelled(&other, "OC", ordering.CancelReasonPaymentTimeout, []string{"OC"}, nil))
	quote := e.cancelled(nil, "OQ", ordering.CancelReasonPaymentTimeout, []string{"OQ"}, nil)
	emit(t, e.fixture, quote)
	emit(t, e.fixture, quote)
	if n := e.intents(t, "order_payment_timeout_buyer"); n != 3 {
		t.Fatalf("三組（兩個結帳群組、一張 QUOTE 單）應有 3 筆意圖，實際 %d", n)
	}
}

func TestStoreSuspensionCancellationIsOneNoticePerSuspensionAndBuyerAndNeverReachesTheSeller(t *testing.T) {
	e := setupOrders(t)
	suspension := uuid.NewV7()
	first, second := ids.New[ids.CheckoutID](uuid.NewV7), ids.New[ids.CheckoutID](uuid.NewV7)
	emit(t, e.fixture, e.cancelled(&first, "OA", ordering.CancelReasonStoreSuspended, []string{"OA", "OB"}, &suspension))
	emit(t, e.fixture, e.cancelled(&first, "OB", ordering.CancelReasonCheckoutGroupCancelled, []string{"OA", "OB"}, &suspension))
	emit(t, e.fixture, e.cancelled(&second, "OC", ordering.CancelReasonStoreSuspended, []string{"OC"}, &suspension))
	if got := e.buyerRows(t); !slices.Equal(got, []string{"order_store_suspended_buyer"}) {
		t.Fatalf("買家收件匣 %v，同一次停權只該一則", got)
	}
	if n := e.intents(t, "order_store_suspended_buyer"); n != 1 {
		t.Fatalf("意圖 %d 筆，預期 1", n)
	}
	if n := e.intents(t, "order_payment_timeout_buyer"); n != 0 {
		t.Fatalf("停權造成的群組取消不該走逾時通知：%d", n)
	}
	if got := e.channels(t, e.buyerAccount); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("停權取消的渠道 %v，預期 EMAIL、PUSH", got)
	}
	emit(t, e.fixture, e.cancelled(&second, "OC", ordering.CancelReasonStoreSuspended, []string{"OC"}, ptr(uuid.NewV7())))
	if n := e.intents(t, "order_store_suspended_buyer"); n != 2 {
		t.Fatalf("另一次停權應再一則，意圖 %d 筆", n)
	}
	if got := e.sellerRows(t); len(got) != 0 {
		t.Fatalf("停權本身由 seller 發處分通知，不重複通知賣家：%v", got)
	}
}

func ptr[T any](v T) *T { return &v }

func TestHandlingOverdueCancellationNotifiesBothSides(t *testing.T) {
	e := setupOrders(t)
	checkout := ids.New[ids.CheckoutID](uuid.NewV7)
	c := e.cancelled(&checkout, "OA", ordering.CancelReasonHandlingOverdue, []string{"OA"}, nil)
	emit(t, e.fixture, c)
	emit(t, e.fixture, c)
	if got := e.buyerRows(t); !slices.Equal(got, []string{"order_handling_overdue_buyer"}) {
		t.Fatalf("買家 %v", got)
	}
	if got := e.sellerRows(t); !slices.Equal(got, []string{"order_handling_overdue_seller"}) {
		t.Fatalf("賣家 %v", got)
	}
	if got := e.channels(t, e.buyerAccount); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("買家渠道 %v", got)
	}
	if got := e.channels(t, e.sellerAccount); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("賣家渠道 %v", got)
	}
}

func TestShipmentNotifiesOnlyTheBuyerAndReceiptAndCompletionNotifyNobody(t *testing.T) {
	e := setupOrders(t)
	checkout := ids.New[ids.CheckoutID](uuid.NewV7)
	order := ids.New[ids.OrderID](uuid.NewV7)
	shipped := ordering.OrderShipped{OrderID: order, OrderNo: "OA", CheckoutID: &checkout, BuyerID: e.buyerID, StoreID: e.storeID, Carrier: ordering.CarrierBlackCat, TrackingNo: "T1", ShippedAt: governanceAt, CompletionDueAt: governanceAt.Add(14 * 24 * time.Hour)}
	emit(t, e.fixture, shipped)
	emit(t, e.fixture, shipped)
	if got := e.buyerRows(t); !slices.Equal(got, []string{"order_shipped_buyer"}) {
		t.Fatalf("買家 %v", got)
	}
	if got := e.channels(t, e.buyerAccount); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("買家渠道 %v", got)
	}
	if got := e.sellerRows(t); len(got) != 0 {
		t.Fatalf("賣家自己操作的出貨不通知：%v", got)
	}
	emit(t, e.fixture, ordering.OrderReceiptConfirmed{OrderID: order, OrderNo: "OA", CheckoutID: &checkout, BuyerID: e.buyerID, StoreID: e.storeID, ConfirmedAt: governanceAt, CompletionDueAt: governanceAt.Add(7 * 24 * time.Hour)})
	emit(t, e.fixture, ordering.OrderCompleted{OrderID: order, OrderNo: "OA", CheckoutID: &checkout, BuyerID: e.buyerID, StoreID: e.storeID, Currency: "TWD", PayableAmount: 100, CompletedAt: governanceAt})
	if got := e.buyerRows(t); len(got) != 1 {
		t.Fatalf("確認收貨與完成不通知買家：%v", got)
	}
	if got := e.sellerRows(t); len(got) != 0 {
		t.Fatalf("確認收貨不通知賣家、完成不通知任何一方：%v", got)
	}
}

func TestHandlingDueSoonWarnsTheSellerThroughInboxAndPushOnly(t *testing.T) {
	e := setupOrders(t)
	due := ordering.OrderHandlingDueSoon{OrderID: ids.New[ids.OrderID](uuid.NewV7), OrderNo: "OA", StoreID: e.storeID, HandlingDueAt: governanceAt.Add(24 * time.Hour), WarnAt: governanceAt}
	emit(t, e.fixture, due)
	emit(t, e.fixture, due)
	if got := e.sellerRows(t); !slices.Equal(got, []string{"order_handling_due_soon_seller"}) {
		t.Fatalf("賣家 %v", got)
	}
	if got := e.channels(t, e.sellerAccount); !slices.Equal(got, []string{"PUSH"}) {
		t.Fatalf("預警渠道 %v，預期只有收件匣與推播", got)
	}
	if n := e.intents(t, "order_handling_due_soon_seller"); n != 1 {
		t.Fatalf("預警意圖 %d 筆，預期 1", n)
	}
}

func TestTransferSucceededNotifiesTheSellerAndMergesTheInboxRowPerDay(t *testing.T) {
	e := setupOrders(t)
	first := payment.TransferSucceeded{OccurredAt: governanceAt, TransferID: ids.New[ids.MovementID](uuid.NewV7), StoreID: e.storeID, OrderNo: "OA", Amount: 100, Currency: "TWD"}
	second := payment.TransferSucceeded{OccurredAt: governanceAt.Add(time.Hour), TransferID: ids.New[ids.MovementID](uuid.NewV7), StoreID: e.storeID, OrderNo: "OB", Amount: 50, Currency: "TWD"}
	emit(t, e.fixture, first)
	emit(t, e.fixture, first)
	emit(t, e.fixture, second)
	if n := e.intents(t, "transfer_succeeded_seller"); n != 2 {
		t.Fatalf("轉帳意圖 %d 筆，預期每筆轉帳各一筆（同筆重送不重發）", n)
	}
	if got := e.sellerRows(t); !slices.Equal(got, []string{"transfer_succeeded_seller"}) {
		t.Fatalf("同店同日的轉帳通知應合併成一列未讀：%v", got)
	}
	if got := e.channels(t, e.sellerAccount); !slices.Equal(got, []string{"EMAIL", "EMAIL", "PUSH", "PUSH"}) {
		t.Fatalf("轉帳渠道 %v，預期每筆轉帳各一封信與一則推播", got)
	}
	next := payment.TransferSucceeded{OccurredAt: governanceAt.Add(24 * time.Hour), TransferID: ids.New[ids.MovementID](uuid.NewV7), StoreID: e.storeID, OrderNo: "OC", Amount: 70, Currency: "TWD"}
	emit(t, e.fixture, next)
	if n := e.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND type = 'transfer_succeeded_seller'`, e.sellerAccount); n != 2 {
		t.Fatalf("隔天的轉帳應是另一列，現在 %d 列", n)
	}
}

func TestBuyerCancellationNotifiesTheSellerOnlyForAPaidOrder(t *testing.T) {
	e := setupOrders(t)
	checkout := ids.New[ids.CheckoutID](uuid.NewV7)
	pending := e.cancelled(&checkout, "OA", "", []string{"OA"}, nil)
	pending.Role = ordering.RoleBuyer
	emit(t, e.fixture, pending)
	if got := e.sellerRows(t); len(got) != 0 {
		t.Fatalf("待付款的單被買家取消不通知賣家：%v", got)
	}
	if got := e.buyerRows(t); len(got) != 0 {
		t.Fatalf("操作的一方不通知：%v", got)
	}
	paid := e.cancelled(&checkout, "OB", "", []string{"OB"}, nil)
	paid.Role, paid.Paid = ordering.RoleBuyer, true
	emit(t, e.fixture, paid)
	emit(t, e.fixture, paid)
	if got := e.sellerRows(t); !slices.Equal(got, []string{"order_cancelled_by_buyer_seller"}) {
		t.Fatalf("賣家收件匣 %v", got)
	}
	if got := e.buyerRows(t); len(got) != 0 {
		t.Fatalf("操作的一方不通知：%v", got)
	}
	if got := e.channels(t, e.sellerAccount); !slices.Equal(got, []string{"PUSH"}) {
		t.Fatalf("賣家渠道 %v", got)
	}
}

func TestSellerCancellationNotifiesOnlyTheBuyer(t *testing.T) {
	e := setupOrders(t)
	checkout := ids.New[ids.CheckoutID](uuid.NewV7)
	c := e.cancelled(&checkout, "OA", ordering.CancelReasonSellerCancelled, []string{"OA"}, nil)
	c.Role, c.Paid, c.Remark, c.RefundAmount = ordering.RoleSeller, true, "缺貨", 660
	emit(t, e.fixture, c)
	emit(t, e.fixture, c)
	if got := e.buyerRows(t); !slices.Equal(got, []string{"order_cancelled_by_seller_buyer"}) {
		t.Fatalf("買家收件匣 %v", got)
	}
	var amount string
	if err := e.db.Pool().QueryRow(context.Background(), `SELECT params->>'refund_amount' FROM notification.inbox_items WHERE account_id = $1`, e.buyerAccount).Scan(&amount); err != nil || amount != "660" {
		t.Fatalf("快照的 refund_amount = %q（%v）", amount, err)
	}
	if got := e.sellerRows(t); len(got) != 0 {
		t.Fatalf("操作的一方不通知：%v", got)
	}
	if got := e.channels(t, e.buyerAccount); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("買家渠道 %v", got)
	}
}

func TestADelegateCancellationTellsTheStoreOwnerOnceAndAnOwnerCancellationDoesNot(t *testing.T) {
	e := setupOrders(t)
	checkout := ids.New[ids.CheckoutID](uuid.NewV7)
	own := e.cancelled(&checkout, "OA", ordering.CancelReasonSellerCancelled, []string{"OA"}, nil)
	own.Role, own.Paid, own.Remark, own.RefundAmount = ordering.RoleSeller, true, "缺貨", 660
	emit(t, e.fixture, own)
	if got := e.sellerRows(t); len(got) != 0 {
		t.Fatalf("an owner cancellation notified the owner: %v", got)
	}
	delegated := e.cancelled(&checkout, "OB", ordering.CancelReasonSellerCancelled, []string{"OB"}, nil)
	delegated.Role, delegated.Paid, delegated.Remark, delegated.RefundAmount = ordering.RoleSeller, true, "缺貨", 660
	delegated.Actor = &delegatedactor.Actor{AdminID: idfixture.Admin(1), StoreID: e.storeID}
	emit(t, e.fixture, delegated)
	emit(t, e.fixture, delegated)
	if got := e.sellerRows(t); !slices.Equal(got, []string{"order_cancelled_by_delegate_seller"}) {
		t.Fatalf("store owner inbox = %v", got)
	}
	if got := e.channels(t, e.sellerAccount); !slices.Equal(got, []string{"EMAIL", "PUSH"}) {
		t.Fatalf("store owner channels = %v", got)
	}
}

func TestATerminationCancelTellsTheBuyerOncePerOrder(t *testing.T) {
	e := setupOrders(t)
	paid := e.cancelled(nil, "OP", ordering.CancelReasonStoreTerminated, []string{"OP"}, nil)
	paid.Paid, paid.RefundAmount = true, 100
	for range 2 {
		emit(t, e.fixture, paid)
	}
	rows, err := e.db.Pool().Query(context.Background(), `SELECT params->>'order_no' FROM notification.inbox_items WHERE account_id = $1 AND type = 'order_store_closed_buyer' ORDER BY 1`, e.buyerAccount)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if !slices.Equal(got, []string{"OP"}) {
		t.Fatalf("終止取消的通知 %v", got)
	}
}
