package handler

type CreateBuyerInvoiceProfileRequest struct {
	CarrierType string `json:"carrierType"`
	Value       string `json:"value"`
	BuyerTaxId  string `json:"buyerTaxId"`
	BuyerName   string `json:"buyerName"`
	Label       string `json:"label"`
	SetDefault  bool   `json:"setDefault"`
}

type UpdateBuyerInvoiceProfileRequest struct {
	Value      string `json:"value"`
	BuyerTaxId string `json:"buyerTaxId"`
	BuyerName  string `json:"buyerName"`
	Label      string `json:"label"`
}

type CreateInvoiceCorrectionRequest struct {
	ExpectedSnapshotVersion string           `json:"expectedSnapshotVersion"`
	NewInvoice              InvoiceInputSpec `json:"newInvoice"`
	Reason                  string           `json:"reason"`
}

type CreateInvoiceComplaintRequest struct {
	ReasonCode  string `json:"reasonCode"`
	Description string `json:"description"`
}

type SaveSellerTaxProfileDraftRequest struct {
	TaxIdentity          SellerTaxIdentity `json:"taxIdentity"`
	EvidenceObjectKeys   []string          `json:"evidenceObjectKeys"`
	ExpectedVersion      string            `json:"expectedVersion"`
	EvidenceStagedTokens []string          `json:"evidenceStagedTokens"`
}

type SubmitSellerTaxProfileRequest struct {
	ExpectedVersion string `json:"expectedVersion"`

	AcceptedTerms bool `json:"acceptedTerms"`
}

type RequestSellerTaxExtensionRequest struct {
	Reason          string `json:"reason"`
	ExpectedVersion string `json:"expectedVersion"`
}

type AcceptSelfIssueAttestationRequest struct {
	TermsVersion string `json:"termsVersion"`
	Accepted     bool   `json:"accepted"`
}

type PutSellerProviderCredentialsRequest struct {
	Provider        string `json:"provider"`
	SellerTaxId     string `json:"sellerTaxId"`
	AppKey          string `json:"appKey"`
	ConsentVersion  string `json:"consentVersion"`
	ExpectedVersion string `json:"expectedVersion"`
}

type VerifySellerProviderAccountRequest struct {
	ExpectedVersion string `json:"expectedVersion"`
}

type ActivateSellerProviderAccountRequest struct {
	CutoverAt       string `json:"cutoverAt"`
	ExpectedVersion string `json:"expectedVersion"`
}

type RotateSellerProviderCredentialsRequest struct {
	AppKey          string `json:"appKey"`
	ExpectedVersion string `json:"expectedVersion"`
}

type ConfirmSellerReceiptAuthorizationRequest struct {
	ConsentVersion  string `json:"consentVersion"`
	Authorized      bool   `json:"authorized"`
	ExpectedVersion string `json:"expectedVersion"`
}

type RespondSellerInvoiceComplaintRequest struct {
	Action          string `json:"action"`
	Note            string `json:"note"`
	ExpectedVersion string `json:"expectedVersion"`
}

type DecideTaxReviewForAdminRequest struct {
	Decision           string `json:"decision"`
	Reason             string `json:"reason"`
	ApprovalValidUntil string `json:"approvalValidUntil"`
	Confirmed          bool   `json:"confirmed" binding:"required"`
	ExpectedVersion    string `json:"expectedVersion"`

	ApprovalBasisKey     string `json:"approvalBasisKey"`
	ApprovalBasisAssetId string `json:"approvalBasisAssetId"`
}

type DecideTaxExtensionForAdminRequest struct {
	Decision        string `json:"decision"`
	ExtendDays      string `json:"extendDays"`
	Reason          string `json:"reason"`
	ExpectedVersion string `json:"expectedVersion"`
}

type DeactivateProviderAccountForAdminRequest struct {
	Reason          string `json:"reason"`
	Confirmed       bool   `json:"confirmed"`
	ExpectedVersion string `json:"expectedVersion"`
}

type ResendInvoiceNotificationForAdminRequest struct {
	Reason string `json:"reason"`
}

type RetryInvoiceJobForAdminRequest struct {
	Reason          string `json:"reason"`
	ExpectedVersion string `json:"expectedVersion"`
	FundingDecision string `json:"fundingDecision"`
}

type ResumeInvoiceDocumentForAdminRequest struct {
	Reason          string `json:"reason"`
	ExpectedVersion string `json:"expectedVersion"`
	FundingDecision string `json:"fundingDecision"`
}

type CancelInvoiceJobForAdminRequest struct {
	ReasonCode                   string `json:"reasonCode"`
	ReasonDetail                 string `json:"reasonDetail"`
	AllowManualAfterCancellation bool   `json:"allowManualAfterCancellation"`
	ExpectedVersion              string `json:"expectedVersion"`
}

type RequestManualUnlockForAdminRequest struct {
	ProviderCheckEvidence string `json:"providerCheckEvidence"`
	ProviderCheckedAt     string `json:"providerCheckedAt"`
	Reason                string `json:"reason"`
	ExpectedVersion       string `json:"expectedVersion"`

	CancelEvidenceKind      string `json:"cancelEvidenceKind"`
	CancelEvidenceObjectKey string `json:"cancelEvidenceObjectKey"`

	CancelEvidenceStagedToken string `json:"cancelEvidenceStagedToken"`
}

type ApproveManualUnlockForAdminRequest struct {
	Approved        bool   `json:"approved"`
	Reason          string `json:"reason"`
	ExpectedVersion string `json:"expectedVersion"`
}

type ReportManualResultForAdminRequest struct {
	InvoiceNo       string `json:"invoiceNo"`
	InvoiceDate     string `json:"invoiceDate"`
	TotalAmount     string `json:"totalAmount"`
	Note            string `json:"note"`
	ExpectedVersion string `json:"expectedVersion"`
}

type CreateManualIssuanceForAdminRequest struct {
	Issuer       IssuanceIssuer    `json:"issuer"`
	Recipient    IssuanceRecipient `json:"recipient"`
	Source       IssuanceSource    `json:"source"`
	DocumentKind string            `json:"documentKind"`
	Reason       string            `json:"reason"`
	Confirmed    bool              `json:"confirmed" binding:"required"`
}

type ActOnInvoiceComplaintForAdminRequest struct {
	Action          string `json:"action"`
	Reason          string `json:"reason"`
	Confirmed       bool   `json:"confirmed" binding:"required"`
	ExpectedVersion string `json:"expectedVersion"`
}

type ReportExternalIssuanceRequest struct {
	InvoiceNumber     string   `json:"invoiceNumber"`
	InvoiceDate       string   `json:"invoiceDate"`
	EvidenceAssetKeys []string `json:"evidenceAssetKeys"`
	Note              string   `json:"note"`
	ExpectedVersion   string   `json:"expectedVersion"`
}

type RejectInvoiceComplaintResponseRequest struct {
	Reason          string `json:"reason" binding:"required"`
	ExpectedVersion string `json:"expectedVersion"`
}

type WithdrawInvoiceComplaintRequest struct {
	ExpectedVersion string `json:"expectedVersion"`
}

type ReopenInvoiceComplaintRequest struct {
	Reason          string `json:"reason"`
	ExpectedVersion string `json:"expectedVersion"`
}

type ReactivateProviderAccountForAdminRequest struct {
	Reason          string `json:"reason"`
	Confirmed       bool   `json:"confirmed"`
	ExpectedVersion string `json:"expectedVersion"`
}

type RevokeProviderAccountForAdminRequest struct {
	Reason          string `json:"reason"`
	Confirmed       bool   `json:"confirmed"`
	ExpectedVersion string `json:"expectedVersion"`
}
