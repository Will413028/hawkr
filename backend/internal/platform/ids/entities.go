package ids

type (
	accountEntity                 struct{}
	adminAuditLogEntity           struct{}
	adminEntity                   struct{}
	adminRoleEventEntity          struct{}
	afterSaleCaseEntity           struct{}
	afterSaleEvidenceEntity       struct{}
	agentInterruptEntity          struct{}
	agentRunEntity                struct{}
	agreementAcceptanceEntity     struct{}
	announcementEntity            struct{}
	assetEntity                   struct{}
	auditRecordEntity             struct{}
	authorityOrderEntity          struct{}
	bankEntryEntity               struct{}
	bannerEntity                  struct{}
	buyerEntity                   struct{}
	campaignEntity                struct{}
	cancellationEntity            struct{}
	candidateEntity               struct{}
	candidateSetEntity            struct{}
	caseEntity                    struct{}
	caseInquiryEntity             struct{}
	categoryEntity                struct{}
	chatConversationEntity        struct{}
	chatMessageEntity             struct{}
	checkoutEntity                struct{}
	collectionEntity              struct{}
	commentEntity                 struct{}
	couponRedemptionLogEntity     struct{}
	customerTagEntity             struct{}
	delegationAuditLogEntity      struct{}
	delegationAuthorizationEntity struct{}
	delegationSessionEntity       struct{}
	deletionRequestEntity         struct{}
	deliveryEntity                struct{}
	disputeEntity                 struct{}
	earningsEntryEntity           struct{}
	evidenceAccessEntity          struct{}
	evidenceSnapshotEntity        struct{}
	externalPayoutEntity          struct{}
	forumEntryEntity              struct{}
	governanceNoteEntity          struct{}
	imageClearanceEntity          struct{}
	imageStyleEntity              struct{}
	inboxItemEntity               struct{}
	kycApplicationEntity          struct{}
	kycDocumentAccessEntity       struct{}
	kycReviewEntity               struct{}
	kycReviewIssueEntity          struct{}
	matchCorrectionEntity         struct{}
	matchEventEntity              struct{}
	matchReviewEntity             struct{}
	measureEntity                 struct{}
	measureRequestEntity          struct{}
	movementEntity                struct{}
	notReceivedReportEntity       struct{}
	notificationIntentEntity      struct{}
	orderEntity                   struct{}
	orderItemEntity               struct{}
	orderShippingProfileEntity    struct{}
	paymentAttemptEntity          struct{}
	paymentEntity                 struct{}
	paymentOrderEntity            struct{}
	postEntity                    struct{}
	postScheduleEntity            struct{}
	procurementConversationEntity struct{}
	procurementRequestEntity      struct{}
	productEntity                 struct{}
	prospectEntity                struct{}
	publicationApprovalEntity     struct{}
	publicationInviteEntity       struct{}
	quoteAcceptanceEntity         struct{}
	referenceImageEntity          struct{}
	refundAttemptEntity           struct{}
	refundClosureEntity           struct{}
	refundDuplicateEntity         struct{}
	refundEntity                  struct{}
	registrationCheckEntity       struct{}
	reportEntity                  struct{}
	requestAttemptEntity          struct{}
	requestRevisionEntity         struct{}
	restrictionEntity             struct{}
	returnRequestEntity           struct{}
	reviewEntity                  struct{}
	rfqPublicationEntity          struct{}
	sellerRefundEntity            struct{}
	sellerResponseEntity          struct{}
	sellerResponseVersionEntity   struct{}
	sessionEntity                 struct{}
	shipmentEntity                struct{}
	shippingAddressEntity         struct{}
	shippingOptionEntity          struct{}
	shippingProfileEntity         struct{}
	shippingZoneEntity            struct{}
	shortlistEntryEntity          struct{}
	skuEntity                     struct{}
	snapshotImageAccessEntity     struct{}
	stockOperationEntity          struct{}
	storeEntity                   struct{}
	suspensionEntity              struct{}
	turnEntity                    struct{}
	uploadEntity                  struct{}
	violationEntity               struct{}
	voucherEntity                 struct{}
)

type (
	AccountID                 = ID[accountEntity]
	AdminAuditLogID           = ID[adminAuditLogEntity]
	AdminID                   = ID[adminEntity]
	AdminRoleEventID          = ID[adminRoleEventEntity]
	AfterSaleCaseID           = ID[afterSaleCaseEntity]
	AfterSaleEvidenceID       = ID[afterSaleEvidenceEntity]
	AgentInterruptID          = ID[agentInterruptEntity]
	AgentRunID                = ID[agentRunEntity]
	AgreementAcceptanceID     = ID[agreementAcceptanceEntity]
	AnnouncementID            = ID[announcementEntity]
	AssetID                   = ID[assetEntity]
	AuditRecordID             = ID[auditRecordEntity]
	AuthorityOrderID          = ID[authorityOrderEntity]
	BankEntryID               = ID[bankEntryEntity]
	BannerID                  = ID[bannerEntity]
	BuyerID                   = ID[buyerEntity]
	CampaignID                = ID[campaignEntity]
	CancellationID            = ID[cancellationEntity]
	CandidateID               = ID[candidateEntity]
	CandidateSetID            = ID[candidateSetEntity]
	CaseID                    = ID[caseEntity]
	CaseInquiryID             = ID[caseInquiryEntity]
	CategoryID                = ID[categoryEntity]
	ChatConversationID        = ID[chatConversationEntity]
	ChatMessageID             = ID[chatMessageEntity]
	CheckoutID                = ID[checkoutEntity]
	CollectionID              = ID[collectionEntity]
	CommentID                 = ID[commentEntity]
	CouponRedemptionLogID     = ID[couponRedemptionLogEntity]
	CustomerTagID             = ID[customerTagEntity]
	DelegationAuditLogID      = ID[delegationAuditLogEntity]
	DelegationAuthorizationID = ID[delegationAuthorizationEntity]
	DelegationSessionID       = ID[delegationSessionEntity]
	DeletionRequestID         = ID[deletionRequestEntity]
	DeliveryID                = ID[deliveryEntity]
	DisputeID                 = ID[disputeEntity]
	EarningsEntryID           = ID[earningsEntryEntity]
	EvidenceAccessID          = ID[evidenceAccessEntity]
	EvidenceSnapshotID        = ID[evidenceSnapshotEntity]
	ExternalPayoutID          = ID[externalPayoutEntity]
	ForumEntryID              = ID[forumEntryEntity]
	GovernanceNoteID          = ID[governanceNoteEntity]
	ImageClearanceID          = ID[imageClearanceEntity]
	ImageStyleID              = ID[imageStyleEntity]
	InboxItemID               = ID[inboxItemEntity]
	KycApplicationID          = ID[kycApplicationEntity]
	KycDocumentAccessID       = ID[kycDocumentAccessEntity]
	KycReviewID               = ID[kycReviewEntity]
	KycReviewIssueID          = ID[kycReviewIssueEntity]
	MatchCorrectionID         = ID[matchCorrectionEntity]
	MatchEventID              = ID[matchEventEntity]
	MatchReviewID             = ID[matchReviewEntity]
	MeasureID                 = ID[measureEntity]
	MeasureRequestID          = ID[measureRequestEntity]
	MovementID                = ID[movementEntity]
	NotReceivedReportID       = ID[notReceivedReportEntity]
	NotificationIntentID      = ID[notificationIntentEntity]
	OrderID                   = ID[orderEntity]
	OrderItemID               = ID[orderItemEntity]
	OrderShippingProfileID    = ID[orderShippingProfileEntity]
	PaymentAttemptID          = ID[paymentAttemptEntity]
	PaymentID                 = ID[paymentEntity]
	PaymentOrderID            = ID[paymentOrderEntity]
	PostID                    = ID[postEntity]
	PostScheduleID            = ID[postScheduleEntity]
	ProcurementConversationID = ID[procurementConversationEntity]
	ProcurementRequestID      = ID[procurementRequestEntity]
	ProductID                 = ID[productEntity]
	ProspectID                = ID[prospectEntity]
	PublicationApprovalID     = ID[publicationApprovalEntity]
	PublicationInviteID       = ID[publicationInviteEntity]
	QuoteAcceptanceID         = ID[quoteAcceptanceEntity]
	ReferenceImageID          = ID[referenceImageEntity]
	RefundAttemptID           = ID[refundAttemptEntity]
	RefundClosureID           = ID[refundClosureEntity]
	RefundDuplicateID         = ID[refundDuplicateEntity]
	RefundID                  = ID[refundEntity]
	RegistrationCheckID       = ID[registrationCheckEntity]
	ReportID                  = ID[reportEntity]
	RequestAttemptID          = ID[requestAttemptEntity]
	RequestRevisionID         = ID[requestRevisionEntity]
	RestrictionID             = ID[restrictionEntity]
	ReturnRequestID           = ID[returnRequestEntity]
	ReviewID                  = ID[reviewEntity]
	RfqPublicationID          = ID[rfqPublicationEntity]
	SellerRefundID            = ID[sellerRefundEntity]
	SellerResponseID          = ID[sellerResponseEntity]
	SellerResponseVersionID   = ID[sellerResponseVersionEntity]
	SessionID                 = ID[sessionEntity]
	ShipmentID                = ID[shipmentEntity]
	ShippingAddressID         = ID[shippingAddressEntity]
	ShippingOptionID          = ID[shippingOptionEntity]
	ShippingProfileID         = ID[shippingProfileEntity]
	ShippingZoneID            = ID[shippingZoneEntity]
	ShortlistEntryID          = ID[shortlistEntryEntity]
	SkuID                     = ID[skuEntity]
	SnapshotImageAccessID     = ID[snapshotImageAccessEntity]
	StockOperationID          = ID[stockOperationEntity]
	StoreID                   = ID[storeEntity]
	SuspensionID              = ID[suspensionEntity]
	TurnID                    = ID[turnEntity]
	UploadID                  = ID[uploadEntity]
	ViolationID               = ID[violationEntity]
	VoucherID                 = ID[voucherEntity]
)
