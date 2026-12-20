package model

type Status string

const (
	StatusPendingPayment Status = "PENDING_PAYMENT"
	StatusPaid           Status = "PAID"
	StatusShipped        Status = "SHIPPED"
	StatusCompleted      Status = "COMPLETED"
	StatusCancelled      Status = "CANCELLED"
)

type SourceKind string

const (
	SourceCatalog SourceKind = "CATALOG"
	SourceQuote   SourceKind = "QUOTE"
)

type RateKind string

const (
	RateFlat    RateKind = "FLAT"
	RatePerItem RateKind = "PER_ITEM"
)

type CancellationRole string

const (
	RoleBuyer  CancellationRole = "BUYER"
	RoleSeller CancellationRole = "SELLER"
	RoleSystem CancellationRole = "SYSTEM"
)

type ReturnStatus string

const (
	ReturnRequested   ReturnStatus = "REQUESTED"
	ReturnApproved    ReturnStatus = "APPROVED"
	ReturnShippedBack ReturnStatus = "SHIPPED_BACK"
	ReturnReceived    ReturnStatus = "RECEIVED"
	ReturnRejected    ReturnStatus = "REJECTED"
	ReturnWithdrawn   ReturnStatus = "WITHDRAWN"
	ReturnLapsed      ReturnStatus = "LAPSED"
)

type ReturnReasonCode string

const (
	ReturnReasonDefective      ReturnReasonCode = "DEFECTIVE"
	ReturnReasonWrongItem      ReturnReasonCode = "WRONG_ITEM"
	ReturnReasonNotAsDescribed ReturnReasonCode = "NOT_AS_DESCRIBED"
	ReturnReasonChangeOfMind   ReturnReasonCode = "CHANGE_OF_MIND"
	ReturnReasonOther          ReturnReasonCode = "OTHER"
)

type NotReceivedStatus string

const (
	NotReceivedReported  NotReceivedStatus = "REPORTED"
	NotReceivedApproved  NotReceivedStatus = "APPROVED"
	NotReceivedRejected  NotReceivedStatus = "REJECTED"
	NotReceivedWithdrawn NotReceivedStatus = "WITHDRAWN"
)

type EvidenceRole string

const (
	EvidenceBuyerClaim       EvidenceRole = "BUYER_CLAIM"
	EvidenceSellerInspection EvidenceRole = "SELLER_INSPECTION"
)
