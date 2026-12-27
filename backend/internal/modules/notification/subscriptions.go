package notification

import (
	"context"
	"reflect"
	"strings"

	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

type subscription struct {
	event    string
	types    []string
	erasure  bool
	register func(*events.Bus)
}

func eventName[E any]() string {
	t := reflect.TypeFor[E]()
	const marker = "/internal/modules/"
	path := t.PkgPath()
	i := strings.Index(path, marker)
	if i < 0 {
		return t.String()
	}
	module, _, _ := strings.Cut(path[i+len(marker):], "/")
	return module + "." + t.Name()
}

func notify[E any](h func(context.Context, E) error, types ...string) subscription {
	return subscription{event: eventName[E](), types: types, register: func(b *events.Bus) { events.Subscribe(b, h) }}
}

func notifyNamed[E any](name string, h func(context.Context, E) error, types ...string) subscription {
	return subscription{event: eventName[E](), types: types, register: func(b *events.Bus) { events.SubscribeNamed(b, name, h) }}
}

func erase[E any](h func(context.Context, E) error) subscription {
	return subscription{event: eventName[E](), erasure: true, register: func(b *events.Bus) { events.Subscribe(b, h) }}
}

func (m *Module) subscriptions() []subscription {
	in := m.intake
	return []subscription{
		notify(m.OnSuspended, "account_suspended"),
		erase(m.PurgeTokensOnSuspended),
		notify(m.OnUnsuspended, "account_unsuspended"),
		notify(m.OnBuyerRestricted, "buyer_restricted"),
		notify(m.OnBuyerRestrictionLifted, "buyer_restriction_lifted"),

		notify(m.OnCommentCreated, "comment_created"),
		notify(m.OnCommentRepliedToBuyer, "comment_replied_buyer"),
		notify(m.OnCommentRepliedToStore, "comment_replied_store"),
		notify(m.OnCommentLikedBuyerAuthor, "comment_liked_buyer"),
		notify(m.OnCommentLikedStoreAuthor, "comment_liked_store"),
		notify(m.OnPostLiked, "post_liked"),
		notify(m.OnPostPublished, "post_published"),
		notify(m.OnSellerFollowed, "store_followed"),
		notify(m.OnRestockTargeted, "product_restocked"),
		notify(m.OnReviewCreated, "review_created"),
		notifyNamed(coupon.ExpiringHandler, m.OnVoucherExpiring, "voucher_expiring"),
		notify(m.OnMessageSentToBuyer, "chat_message_buyer"),
		notify(m.OnMessageSentToStore, "chat_message_store"),

		erase(m.OnAccountErasable),
		erase(m.PurgeTokensOnAccountDeleted),
		erase(m.OnBuyerErasable),
		erase(m.OnStoreRetired),

		notify(in.OnStoreSuspended, "store_suspended"),
		notify(in.OnStoreUnsuspended, "store_unsuspended"),
		notify(in.OnMeasureCreated, "store_content_taken_down", "store_measure_issued"),
		notify(in.OnMeasureRevised, "store_measure_revised"),
		notify(in.OnMeasureEnded, "store_measure_ended"),
		notify(in.OnMeasureRevoked, "store_measure_revoked"),
		notify(in.OnMeasureRequestDecided, "store_measure_request_decided"),
		notify(in.OnKYCApproved, "kyc_approved"),
		notify(in.OnKYCRejected, "kyc_rejected"),
		notify(in.OnCaseInquiryCreated, "store_case_inquiry"),
		notify(in.OnStoreClosed, "store_closed"),
		notify(in.OnAccountDeletionPending, "store_deletion_requested"),
		notify(in.OnStoreResumed, "store_resumed"),
		notify(in.OnStoreReopened, "store_resumed"),
		notify(in.OnSellerReportReceived, "report_received"),
		notify(in.OnSellerReportResolved, "seller_report_resolved"),
		notify(in.OnBuyerDeletionRequested, "buyer_deletion_requested"),
		notify(in.OnModerationReportReceived, "report_received", "store_report_received"),
		notify(in.OnCaseClosed, "moderation_case_closed_buyers", "moderation_case_closed_stores"),
		notify(in.OnContentHidden, "content_hidden"),
		notify(in.OnContentRestored, "content_restored"),
		notify(in.OnBuyerWarned, "author_warned"),
		notify(in.OnReviewHidden, "content_hidden"),
		notify(in.OnReviewRestored, "content_restored"),
		notify(in.OnMessageHidden, "content_hidden"),
		notify(in.OnMessageRestored, "content_restored"),
		notify(in.OnPayoutAccountChanged, "payout_account_activated"),
		notify(in.OnPayoutDeadlineApproaching, "payout_account_deadline"),
		notify(in.OnRfqPublished, "rfq_invited"),
		notify(in.OnDelegationSessionEnded, "delegation_session_ended"),

		notify(in.OnCheckoutPaid, "order_paid_buyer"),
		notify(in.OnOrderPaidBuyer, "order_paid_buyer"),
		notify(in.OnOrderPaidSeller, "order_new_seller"),
		notify(in.OnOrderPlacedBuyer, "order_paid_buyer"),
		notify(in.OnOrderPlacedSeller, "order_new_seller"),
		notify(in.OnOrderCancelledPaymentTimeout, "order_payment_timeout_buyer"),
		notify(in.OnOrderCancelledStoreSuspended, "order_store_suspended_buyer"),
		notify(in.OnOrderCancelledStoreTerminated, "order_store_closed_buyer"),
		notify(in.OnOrderCancelledHandlingOverdueBuyer, "order_handling_overdue_buyer"),
		notify(in.OnOrderCancelledHandlingOverdueSeller, "order_handling_overdue_seller"),
		notify(in.OnOrderCancelledByBuyer, "order_cancelled_by_buyer_seller"),
		notify(in.OnOrderCancelledBySeller, "order_cancelled_by_seller_buyer"),
		notify(in.OnOrderCancelledByDelegate, "order_cancelled_by_delegate_seller"),
		notify(in.OnSellerRefundIssuedByDelegate, "order_refunded_by_delegate_seller"),
		notify(in.OnOrderShipped, "order_shipped_buyer"),
		notify(in.OnOrderHandlingDueSoon, "order_handling_due_soon_seller"),
		notify(in.OnTransferSucceeded, "transfer_succeeded_seller"),
		notify(in.OnReturnRequestOpened, "return_requested_seller"),
		notify(in.OnNotReceivedOpened, "not_received_reported_seller"),
		notify(in.OnAfterSaleWithdrawn, "after_sale_withdrawn_seller"),
		notify(in.OnReturnShipped, "return_shipped_seller"),
		notify(in.OnReturnApprovedBuyer, "return_approved_buyer"),
		notify(in.OnReturnApprovedSeller, "return_auto_approved_seller"),
		notify(in.OnReturnRejected, "return_rejected_buyer"),
		notify(in.OnReturnRefundedBuyer, "return_refunded_buyer"),
		notify(in.OnReturnRefundedSeller, "return_auto_refunded_seller"),
		notify(in.OnReturnLapsedBuyer, "return_lapsed_buyer"),
		notify(in.OnReturnLapsedSeller, "return_lapsed_seller"),
		notify(in.OnReturnConfirmationDelayed, "return_confirmation_delayed_buyer"),
		notify(in.OnNotReceivedApprovedBuyer, "not_received_approved_buyer"),
		notify(in.OnNotReceivedApprovedSeller, "not_received_auto_approved_seller"),
		notify(in.OnNotReceivedRejected, "not_received_rejected_buyer"),
		notify(in.OnSellerRefundIssued, "seller_refund_buyer"),
	}
}

func (m *Module) Subscribe(bus *events.Bus) {
	events.SubscribeNamed(bus, ordering.SellerOrdersChangedSubscriber, m.OnSellerOrdersChanged)
	for _, s := range m.subscriptions() {
		s.register(bus)
	}
}
