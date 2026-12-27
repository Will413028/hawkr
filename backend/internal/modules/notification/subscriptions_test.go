package notification

import (
	"slices"
	"sort"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
)

var adjudicatedEvents = map[string][]string{
	"moderation.BuyerMeasureCreated":      {"buyer_measure_issued"},
	"moderation.BuyerMeasureRevised":      {"buyer_measure_revised"},
	"moderation.BuyerMeasureEnded":        {"buyer_measure_ended"},
	"moderation.EnforcementAppealDecided": {"enforcement_appeal_decided"},
	"social.CommentCreated":               {"comment_created"},
	"social.CommentReplied":               {"comment_replied_buyer", "comment_replied_store"},
	"social.CommentLiked":                 {"comment_liked_buyer", "comment_liked_store"},
	"social.PostLiked":                    {"post_liked"},
	"social.PostPublished":                {"post_published"},
	"buyer.SellerFollowed":                {"store_followed"},
	"catalog.RestockTargeted":             {"product_restocked"},
	"review.ReviewCreated":                {"review_created"},
	"im.MessageSent":                      {"chat_message_buyer", "chat_message_store"},
	"coupon.VoucherExpiring":              {"voucher_expiring"},
	"seller.StoreSuspended":               {"store_suspended"},
	"seller.StoreUnsuspended":             {"store_unsuspended"},
	"moderation.MeasureCreated":           {"store_content_taken_down", "store_measure_issued"},
	"moderation.MeasureRevised":           {"store_measure_revised"},
	"moderation.MeasureEnded":             {"store_measure_ended"},
	"moderation.MeasureRevoked":           {"store_measure_revoked"},
	"moderation.MeasureRequestDecided":    {"store_measure_request_decided"},
	"moderation.CaseInquiryCreated":       {"store_case_inquiry"},
	"seller.KYCApproved":                  {"kyc_approved"},
	"seller.KYCRejected":                  {"kyc_rejected"},
	"offboarding.StoreDeletionPending":    {"store_deletion_requested"},
	"seller.StoreClosed":                  {"store_closed"},
	"seller.StoreResumed":                 {"store_resumed"},
	"seller.StoreReopened":                {"store_resumed"},
	"moderation.StoreReportReceived":      {"report_received"},
	"moderation.ReportResolved":           {"seller_report_resolved"},
	"buyer.BuyerDeletionRequested":        {"buyer_deletion_requested"},
	"moderation.ReportReceived":           {"report_received", "store_report_received"},
	"moderation.CaseClosedEvent":          {"moderation_case_closed_buyers", "moderation_case_closed_stores"},
	"social.ContentHidden":                {"content_hidden"},
	"social.ContentRestored":              {"content_restored"},
	"review.ReviewHidden":                 {"content_hidden"},
	"review.ReviewRestored":               {"content_restored"},
	"im.MessageHidden":                    {"content_hidden"},
	"im.MessageRestored":                  {"content_restored"},
	"payment.PayoutAccountChanged":        {"payout_account_activated"},
	"payment.PayoutDeadlineApproaching":   {"payout_account_deadline"},
	"procurement.RfqPublished":            {"rfq_invited"},
	"delegation.SessionEnded":             {"delegation_session_ended"},
	"ordering.CheckoutPaid":               {"order_paid_buyer"},
	"ordering.OrderPaid":                  {"order_new_seller", "order_paid_buyer"},
	"ordering.OrderPlaced":                {"order_new_seller", "order_paid_buyer"},
	"ordering.OrderCancelled": {
		"order_cancelled_by_buyer_seller", "order_cancelled_by_delegate_seller", "order_cancelled_by_seller_buyer", "order_handling_overdue_buyer", "order_handling_overdue_seller", "order_store_closed_buyer", "order_payment_timeout_buyer", "order_store_suspended_buyer",
	},
	"ordering.OrderShipped":              {"order_shipped_buyer"},
	"ordering.OrderHandlingDueSoon":      {"order_handling_due_soon_seller"},
	"payment.TransferSucceeded":          {"transfer_succeeded_seller"},
	"ordering.ReturnRequestOpened":       {"return_requested_seller"},
	"ordering.NotReceivedOpened":         {"not_received_reported_seller"},
	"ordering.AfterSaleWithdrawn":        {"after_sale_withdrawn_seller"},
	"ordering.ReturnShipped":             {"return_shipped_seller"},
	"ordering.ReturnRequestApproved":     {"return_approved_buyer", "return_auto_approved_seller"},
	"ordering.ReturnRequestRejected":     {"return_rejected_buyer"},
	"ordering.ReturnReceiptConfirmed":    {"return_auto_refunded_seller", "return_refunded_buyer"},
	"ordering.ReturnRequestLapsed":       {"return_lapsed_buyer", "return_lapsed_seller"},
	"ordering.ReturnConfirmationDelayed": {"return_confirmation_delayed_buyer"},
	"ordering.NotReceivedReportApproved": {"not_received_approved_buyer", "not_received_auto_approved_seller"},
	"ordering.NotReceivedReportRejected": {"not_received_rejected_buyer"},
	"ordering.SellerRefundIssued":        {"order_refunded_by_delegate_seller", "seller_refund_buyer"},
}

var notNotifiedEvents = []string{
	"identity.AccountDeleted", "identity.AccountErasable", "buyer.BuyerDeleted", "buyer.BuyerErasable", "seller.StoreRetired",
	"buyer.FavoriteAdded", "buyer.FavoriteRemoved",
	"seller.MeasureRequestSubmitted", "seller.MeasureRequestClosed", "seller.KYCSubmitted", "seller.KYCCancelled",
	"ordering.OrderReceiptConfirmed", "ordering.OrderCompleted",
}

var erasureEvents = []string{"identity.AccountDeleted", "identity.AccountErasable", "buyer.BuyerErasable", "seller.StoreRetired", "identity.AccountSuspended"}

func subscribedTypes(subs []subscription) map[string][]string {
	out := map[string][]string{}
	for _, s := range subs {
		if s.erasure {
			continue
		}
		out[s.event] = append(out[s.event], s.types...)
	}
	for _, ts := range out {
		sort.Strings(ts)
	}
	return out
}

func TestEverySubscriptionMapsToRegisteredTypes(t *testing.T) {
	subs := (&Module{}).subscriptions()
	for _, s := range subs {
		if s.event == "" || s.register == nil {
			t.Errorf("訂閱 %+v 沒有事件或登記函式", s)
		}
		if s.erasure {
			if len(s.types) != 0 {
				t.Errorf("%s 的清除訂閱者不該登記型別：%v", s.event, s.types)
			}
			continue
		}
		if len(s.types) == 0 {
			t.Errorf("%s 的訂閱沒有對應任何通知型別，也不是清除訂閱者", s.event)
		}
		for _, name := range s.types {
			e, ok := registry.Lookup(name)
			if !ok {
				t.Errorf("%s 對應的型別 %q 不在註冊表", s.event, name)
				continue
			}
			if sp := e.Spec(); sp.Fanout || sp.Spawned {
				t.Errorf("%s 對應的型別 %q 是公告或 fan-out 子型別，不能由同步訂閱者登記", s.event, name)
			}
		}
	}
}

func TestEveryRegisteredTypeHasASubscriptionOrIsAnnouncementOrSpawned(t *testing.T) {
	subscribed := map[string]bool{}
	for _, s := range (&Module{}).subscriptions() {
		for _, name := range s.types {
			subscribed[name] = true
		}
	}
	for _, e := range registry.All() {
		sp := e.Spec()
		switch {
		case subscribed[sp.Name]:
		case sp.Fanout:
		case sp.Spawned:
			if !hasSubscribedParent(sp.Name, subscribed) {
				t.Errorf("fan-out 子型別 %q 的母意圖沒有任何訂閱者登記", sp.Name)
			}
		default:
			t.Errorf("型別 %q 沒有任何訂閱者登記它，也不是公告或 fan-out 子型別", sp.Name)
		}
	}
}

func hasSubscribedParent(child string, subscribed map[string]bool) bool {
	for _, e := range registry.All() {
		if sp := e.Spec(); sp.Broadcast && sp.Child == child && subscribed[sp.Name] {
			return true
		}
	}
	return false
}

func TestSubscriptionsMatchTheEventAdjudication(t *testing.T) {
	got := subscribedTypes((&Module{}).subscriptions())
	for event, want := range adjudicatedEvents {
		w := slices.Clone(want)
		sort.Strings(w)
		if !slices.Equal(got[event], w) {
			t.Errorf("事件 %s 登記的型別 = %v，裁決表是 %v", event, got[event], w)
		}
	}
	for event := range got {
		if _, ok := adjudicatedEvents[event]; !ok {
			t.Errorf("事件 %s 有通知訂閱，但裁決表沒有它", event)
		}
	}
	for _, event := range notNotifiedEvents {
		if len(got[event]) != 0 {
			t.Errorf("事件 %s 裁決為不做，卻登記了型別 %v", event, got[event])
		}
	}
}

func TestPerWriteDelegationNotificationIsNotRegistered(t *testing.T) {
	if _, ok := registry.Lookup("delegation_operation_completed"); ok {
		t.Fatal("逐筆代行寫入通知仍在通知型別註冊表")
	}
}

func TestErasureSubscriptionsCoverTheDeletionEvents(t *testing.T) {
	var got []string
	for _, s := range (&Module{}).subscriptions() {
		if s.erasure {
			got = append(got, s.event)
		}
	}
	for _, want := range erasureEvents {
		if !slices.Contains(got, want) {
			t.Errorf("沒有 %s 的清除訂閱者（有：%v）", want, got)
		}
	}
}
