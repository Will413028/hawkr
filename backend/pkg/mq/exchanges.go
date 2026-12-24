package mq

const (
	ExchangePayment      = "hawkr.payment"
	ExchangeMarketing    = "hawkr.marketing"
	ExchangeDelayed      = "hawkr.delayed"
	ExchangeReview       = "hawkr.review"
	ExchangeGovernance   = "hawkr.governance"
	ExchangeBuyer        = "hawkr.buyer"
	ExchangeSeller       = "hawkr.seller"
	ExchangeSellerEvents = "seller.events"
	ExchangeAftersales   = "aftersales.events"
)

const (
	RoutingKeyPaymentSuccess = "payment.success"
	RoutingKeyPaymentFailed  = "payment.failed"
	RoutingKeyPaymentExpired = "payment.expired"

	RoutingKeyReviewCreated = "review.created"
	RoutingKeyReviewHidden  = "review.hidden"

	RoutingKeyBuyerDeleted = "buyer.deleted"

	RoutingKeyRefundCompleted = "refund.completed"
	RoutingKeyPayoutCompleted = "payout.completed"

	RoutingKeyAccountDeleted = "account.deleted"

	RoutingKeySellerOnboarded   = "seller.onboarded"
	RoutingKeySellerSuspended   = "seller.suspended"
	RoutingKeySellerUnsuspended = "seller.unsuspended"

	RoutingKeyProcurementRfqPublicationInviteCreated = "procurement.rfq_publication_invite.created"

	RoutingKeyProcurementRfqPublicationInviteExternalCreated = "procurement.rfq_publication_invite.external_created"
)

const (
	RoutingKeyAftersalesRefundCompleted = "aftersales.refund.completed"
)
