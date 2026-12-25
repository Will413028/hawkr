package seller

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/gcis"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/kyc"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
)

var ErrFileMissing = model.ErrFileMissing

type KYCStatus = model.KYCStatus

type KYCSellerType = model.KYCSellerType

type KYCDocument = model.KYCDocument

type KYCDocumentRef = model.KYCDocumentRef

type KYCApplication = model.KYCApplication

type KYCRejection = model.KYCRejection

type KYCIssue = model.KYCIssue

type KYCIssueCode = model.KYCIssueCode

type KYCAdminApplication = model.KYCAdminApplication

type KYCReview = model.KYCReview

type ReviewAction = model.ReviewAction

type KYCAuditCursor = model.KYCAuditCursor

type KYCAuditListInput = model.KYCAuditListInput

type KYCDocumentAccessPage = model.KYCDocumentAccessPage

type KYCDocumentAccess = model.KYCDocumentAccess

type ReadOwnKYCDocumentInput = model.ReadOwnKYCDocumentInput

type ReadKYCDocumentInput = model.ReadKYCDocumentInput

type KYCDraftInput = model.KYCDraftInput

type SubmitKYCInput = model.SubmitKYCInput

type CancelKYCInput = model.CancelKYCInput

type Registry = kyc.Supplier

func NewRegistry(client *gcis.Client) *Registry {
	if client == nil {
		return nil
	}
	return kyc.SupplierOf(client)
}

type (
	Registration                = model.Registration
	RegistrationCheck           = model.RegistrationCheck
	RegistrationOutcome         = model.RegistrationOutcome
	RegistrationStatus          = model.RegistrationStatus
	RequeryKYCRegistrationInput = model.RequeryKYCRegistrationInput
)

const (
	RegistrationPending     = model.RegistrationPending
	RegistrationFound       = model.RegistrationFound
	RegistrationNotFound    = model.RegistrationNotFound
	RegistrationUnavailable = model.RegistrationUnavailable
	RegistrationCancelled   = model.RegistrationCancelled
)

const (
	RegistrationStatusActive            = model.RegistrationStatusActive
	RegistrationStatusOrderedToDissolve = model.RegistrationStatusOrderedToDissolve
	RegistrationStatusTerminated        = model.RegistrationStatusTerminated
	RegistrationStatusUnknown           = model.RegistrationStatusUnknown
)

func RegistrationOutcomeValues() []RegistrationOutcome { return model.RegistrationOutcomeValues() }

func RegistrationStatusValues() []RegistrationStatus { return model.RegistrationStatusValues() }

type ApproveKYCInput = model.ApproveKYCInput

type RejectKYCInput = model.RejectKYCInput

type KYCCursor = model.KYCCursor

type KYCListInput = model.KYCListInput

type KYCPage = model.KYCPage

const (
	KYCStatusDraft     = model.KYCStatusDraft
	KYCStatusSubmitted = model.KYCStatusSubmitted
	KYCStatusApproved  = model.KYCStatusApproved
	KYCStatusRejected  = model.KYCStatusRejected
	KYCStatusCancelled = model.KYCStatusCancelled
	KYCIndividual      = model.KYCIndividual
	KYCCompany         = model.KYCCompany

	IssueUnreadable = model.IssueUnreadable
	IssueMismatch   = model.IssueMismatch
	IssueExpired    = model.IssueExpired
	IssueMissing    = model.IssueMissing
	IssueInvalid    = model.IssueInvalid
	IssueOther      = model.IssueOther

	ReviewSubmit  = model.ReviewSubmit
	ReviewApprove = model.ReviewApprove
	ReviewReject  = model.ReviewReject
	ReviewCancel  = model.ReviewCancel
)

func KYCIssueCodeValues() []KYCIssueCode { return model.KYCIssueCodeValues() }

func ReviewActionValues() []ReviewAction { return model.ReviewActionValues() }

func NormalizeTaxID(raw string) (string, bool) { return model.NormalizeTaxID(raw) }

func KYCStatusValues() []KYCStatus { return model.KYCStatusValues() }

func KYCSellerTypeValues() []KYCSellerType { return model.KYCSellerTypeValues() }

func KYCDocumentFieldNames() []string { return model.KYCDocumentFieldNames() }

func KYCFieldNames() []string { return model.KYCFieldNames() }

const CompanyDocumentsField = model.CompanyDocumentsField

func IssuableFields(t KYCSellerType) []string { return model.IssuableFields(t) }

func StoreFieldNames() []string { return model.StoreFieldNames() }

func (m *Module) SaveKYCDraft(ctx context.Context, in KYCDraftInput) (KYCApplication, error) {
	return m.kyc.SaveDraft(ctx, in)
}

func (m *Module) SubmitKYC(ctx context.Context, in SubmitKYCInput) (KYCApplication, error) {
	return m.kyc.Submit(ctx, in)
}

func (m *Module) CancelKYC(ctx context.Context, in CancelKYCInput) (KYCApplication, error) {
	return m.kyc.Cancel(ctx, in)
}

func (m *Module) MyKYC(ctx context.Context, accountID int64) (KYCApplication, error) {
	return m.kyc.Mine(ctx, accountID)
}

func (m *Module) AdminKYCApplications(ctx context.Context, in KYCListInput) (KYCPage, error) {
	return m.kyc.AdminList(ctx, in)
}

func (m *Module) StoreKYC(ctx context.Context, storeID int64) (application KYCApplication, ok bool, err error) {
	return m.kyc.ForStore(ctx, storeID)
}

type CertHolderMatch = model.CertHolderMatch

func (m *Module) MatchCertificateHolder(ctx context.Context, storeID int64, holderName string) (CertHolderMatch, error) {
	return m.kyc.MatchCertHolder(ctx, storeID, holderName)
}

func (m *Module) AdminKYCApplication(ctx context.Context, applicationID uuid.UUID) (KYCAdminApplication, error) {
	return m.kyc.AdminGet(ctx, applicationID)
}

func (m *Module) ReadKYCDocument(ctx context.Context, in ReadKYCDocumentInput) (FileContent, error) {
	return m.kyc.ReadDocument(ctx, in)
}

func (m *Module) ReadOwnKYCDocument(ctx context.Context, in ReadOwnKYCDocumentInput) (FileContent, error) {
	return m.kyc.ReadOwnDocument(ctx, in)
}

func (m *Module) ListKYCDocumentAccesses(ctx context.Context, in KYCAuditListInput) (KYCDocumentAccessPage, error) {
	return m.kyc.ListDocumentAccesses(ctx, in)
}

func (m *Module) ApproveKYC(ctx context.Context, in ApproveKYCInput) (KYCAdminApplication, error) {
	return m.kyc.Approve(ctx, in)
}

func (m *Module) RequeryKYCRegistration(ctx context.Context, in RequeryKYCRegistrationInput) (RegistrationCheck, error) {
	return m.kyc.RequeryRegistration(ctx, in)
}

func (m *Module) SweepKYCRegistryChecks(ctx context.Context) (expired int64, resynced int, err error) {
	return m.kyc.SweepRegistryChecks(ctx)
}

func (m *Module) LookupBusinessRegistration(ctx context.Context, taxID string) (Registration, bool, error) {
	return m.kyc.LookupRegistration(ctx, taxID)
}

type KYCRegistryCheckArgs = kyc.RegistryCheckArgs

func (m *Module) RunKYCRegistryCheck(ctx context.Context, checkID uuid.UUID, finalAttempt bool) error {
	return m.kyc.RunRegistryCheck(ctx, checkID, finalAttempt)
}

func (m *Module) RejectKYC(ctx context.Context, in RejectKYCInput) (KYCAdminApplication, error) {
	return m.kyc.Reject(ctx, in)
}

func (m *Module) RehashKYCIdentities(ctx context.Context) (int, error) {
	return m.kyc.RehashIdentities(ctx)
}

func (m *Module) CheckKYCKeys(ctx context.Context) error {
	return m.kyc.CheckKeys(ctx)
}
