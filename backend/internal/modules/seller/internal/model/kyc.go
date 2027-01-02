package model

import (
	"errors"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/phone"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type KYCStatus string

const (
	KYCStatusDraft KYCStatus = "DRAFT"

	KYCStatusSubmitted KYCStatus = "SUBMITTED"

	KYCStatusApproved KYCStatus = "APPROVED"

	KYCStatusRejected KYCStatus = "REJECTED"

	KYCStatusCancelled KYCStatus = "CANCELLED"
)

func KYCStatusValues() []KYCStatus {
	return []KYCStatus{KYCStatusDraft, KYCStatusSubmitted, KYCStatusApproved, KYCStatusRejected, KYCStatusCancelled}
}

type KYCSellerType string

const (
	KYCIndividual KYCSellerType = "INDIVIDUAL"

	KYCCompany KYCSellerType = "COMPANY"
)

func KYCSellerTypeValues() []KYCSellerType { return []KYCSellerType{KYCIndividual, KYCCompany} }

const MaxCompanyDocuments = 10

type ReviewAction string

const (
	ReviewSubmit ReviewAction = "SUBMIT"

	ReviewApprove ReviewAction = "APPROVE"

	ReviewReject ReviewAction = "REJECT"

	ReviewCancel ReviewAction = "CANCEL"
)

func ReviewActionValues() []ReviewAction {
	return []ReviewAction{ReviewSubmit, ReviewApprove, ReviewReject, ReviewCancel}
}

type SanctionIdentityKind string

const (
	IdentityTaxID SanctionIdentityKind = "TAX_ID"

	IdentityBankAccount SanctionIdentityKind = "BANK_ACCOUNT"
)

func SanctionIdentityKindValues() []SanctionIdentityKind {
	return []SanctionIdentityKind{IdentityTaxID, IdentityBankAccount}
}

type KYCDocument struct {
	Position  int
	AssetID   string
	ObjectKey string
}

type KYCDocumentRef struct {
	AssetID     string
	StagedToken string
}

type KYCIssueCode string

const (
	IssueUnreadable KYCIssueCode = "UNREADABLE"

	IssueMismatch KYCIssueCode = "MISMATCH"

	IssueExpired KYCIssueCode = "EXPIRED"

	IssueMissing KYCIssueCode = "MISSING"

	IssueInvalid KYCIssueCode = "INVALID"

	IssueOther KYCIssueCode = "OTHER"
)

func KYCIssueCodeValues() []KYCIssueCode {
	return []KYCIssueCode{IssueUnreadable, IssueMismatch, IssueExpired, IssueMissing, IssueInvalid, IssueOther}
}

const MaxKYCIssueMessage = 500

type KYCIssue struct {
	Field           string
	DocumentAssetID string
	Code            KYCIssueCode
	Message         string
}

const CompanyDocumentsField = "business.company_documents"

func IsDocumentField(field string) bool { return field == CompanyDocumentsField }

func IssueAssetRequired(code KYCIssueCode) bool {
	switch code {
	case IssueUnreadable, IssueExpired, IssueMismatch, IssueInvalid:
		return true
	case IssueMissing, IssueOther:
		return false
	}
	return false
}

func IssueAssetForbidden(code KYCIssueCode) bool { return code == IssueMissing }

func IssuableFields(t KYCSellerType) []string {
	var out []string
	for _, f := range KYCFieldNames() {
		if FieldAppliesTo(f, t) {
			out = append(out, f)
		}
	}
	return out
}

func KYCDocumentFieldNames() []string { return []string{CompanyDocumentsField} }

type KYCRejection struct {
	Reason    string
	Issues    []KYCIssue
	DecidedAt time.Time
}

type KYCApplication struct {
	ID         uuid.UUID
	StoreID    ids.StoreID
	AccountID  ids.AccountID
	Status     KYCStatus
	Version    int64
	SellerType KYCSellerType

	StoreName           *string
	ProductType         *string
	WebsiteURL          *string
	CompanyName, TaxID  *string
	CompanyRegisterDate *string
	CompanyAddress      *postaladdr.Address
	CompanyPhone        *string

	MissingFields []string

	MissingStoreFields []string

	Documents []KYCDocument

	LastRejection *KYCRejection

	OutstandingIssues      []KYCIssue
	SubmittedAt, DecidedAt *time.Time
	CreatedAt, UpdatedAt   time.Time

	DecideDeadline *Deadline
}

type KYCReview struct {
	ID              uuid.UUID
	Action          ReviewAction
	ReviewerAdminID *ids.AdminID
	Reason          *string

	Issues       []KYCIssue
	InternalNote *string
	DecidedAt    time.Time

	RegistrationCheckSeq       int64
	RegistrationCheckQueriedAt *time.Time
}

type KYCDocumentAccess struct {
	ID         uuid.UUID
	AdminID    ids.AdminID
	Position   int
	AssetID    string
	AccessedAt time.Time
}

type KYCAuditCursor struct {
	At time.Time
	ID uuid.UUID
}

func (c KYCAuditCursor) Valid() bool { return c.ID != uuid.Nil() && !c.At.IsZero() }

type KYCAuditListInput struct {
	ApplicationID uuid.UUID
	PageSize      int32
	After         *KYCAuditCursor
}

type KYCDocumentAccessPage struct {
	Items []KYCDocumentAccess
	Next  *KYCAuditCursor
}

type KYCAdminApplication struct {
	KYCApplication
	Reviews []KYCReview

	IssuableFields []string

	RegistrationCheck        *RegistrationCheck
	PendingRegistrationCheck *RegistrationCheck

	ApproveUnavailable, RejectUnavailable, RequeryUnavailable []StoreActionUnavailableReason
}

func (a KYCAdminApplication) RegistrationCheckSeq() int64 {
	if a.RegistrationCheck == nil {
		return 0
	}
	return a.RegistrationCheck.Seq
}

type RequeryKYCRegistrationInput struct {
	ApplicationID uuid.UUID
	AdminID       ids.AdminID
}

type ReadKYCDocumentInput struct {
	AdminID       ids.AdminID
	ApplicationID uuid.UUID
	Position      int
}

type ReadOwnKYCDocumentInput struct {
	AccountID ids.AccountID
	Position  int
}

type FileContent struct {
	Body        io.ReadCloser
	ContentType string
}

var ErrFileMissing = errors.New("seller：機敏檔在 media 找不到")

type KYCDraftInput struct {
	AccountID                               ids.AccountID
	ExpectedVersion                         int64
	SellerType                              *KYCSellerType
	ProductType                             *string
	WebsiteURL                              *string
	CompanyName, TaxID, CompanyRegisterDate *string
	CompanyAddress                          *postaladdr.Address
	CompanyPhone                            *string

	CompanyDocuments *[]KYCDocumentRef
}

type SubmitKYCInput struct {
	AccountID       ids.AccountID
	ExpectedVersion int64

	AcceptedAgreements  []AgreementAcceptance
	ClientIP, UserAgent string
}

type CancelKYCInput struct {
	AccountID       ids.AccountID
	ExpectedVersion int64
	Reason          string
}

type ApproveKYCInput struct {
	ApplicationID                     uuid.UUID
	ExpectedVersion, ExpectedCheckSeq int64
	AdminID                           ids.AdminID
	Comment                           string
}

type RejectKYCInput struct {
	ApplicationID                     uuid.UUID
	ExpectedVersion, ExpectedCheckSeq int64
	AdminID                           ids.AdminID
	Reason                            string
	Issues                            []KYCIssue
	InternalNote                      string
}

type KYCCursor struct {
	SubmittedAt   time.Time
	ApplicationID uuid.UUID
}

func (c KYCCursor) Valid() bool { return c.ApplicationID != uuid.Nil() && !c.SubmittedAt.IsZero() }

type KYCListInput struct {
	Status   *KYCStatus
	Query    string
	PageSize int32
	After    *KYCCursor
}

func (in KYCListInput) OldestFirst() bool {
	return in.Status != nil && *in.Status == KYCStatusSubmitted
}

type KYCPage struct {
	Items []KYCApplication
	Next  *KYCCursor
}

type KYCSubmitted struct {
	OccurredAt    time.Time
	EventID       uuid.UUID
	ApplicationID uuid.UUID
	StoreID       ids.StoreID
	AccountID     ids.AccountID
}

type KYCApproved struct {
	OccurredAt    time.Time
	EventID       uuid.UUID
	ApplicationID uuid.UUID
	StoreID       ids.StoreID
	AccountID     ids.AccountID
}

type KYCRejected struct {
	OccurredAt    time.Time
	EventID       uuid.UUID
	ApplicationID uuid.UUID
	StoreID       ids.StoreID
	AccountID     ids.AccountID
	Reason        string
}

type KYCCancelled struct {
	OccurredAt    time.Time
	EventID       uuid.UUID
	ApplicationID uuid.UUID
	StoreID       ids.StoreID
	AccountID     ids.AccountID
}

var (
	taxIDRe  = regexp.MustCompile(`^[0-9]{8}$`)
	mobileRe = regexp.MustCompile(`^09[0-9]{8}$`)
)

func NormalizeTaxID(raw string) (string, bool) {
	id := strings.Join(strings.Fields(raw), "")
	if !taxIDRe.MatchString(id) {
		return id, false
	}
	weights := [8]int{1, 2, 1, 2, 1, 2, 4, 1}
	sum := 0
	for i, c := range id {
		p := int(c-'0') * weights[i]
		sum += p/10 + p%10
	}
	return id, sum%5 == 0 || (id[6] == '7' && (sum+1)%5 == 0)
}

func IdentityInput(kind SanctionIdentityKind, value string) []byte {
	if kind == IdentityTaxID {
		return []byte("kyc:ubn:v1|" + value)
	}
	panic("seller: unknown identity kind " + string(kind))
}

func BankFingerprintInput(provider, fingerprint string) []byte {
	return []byte("provider:bankfp:v1|" + provider + ":" + fingerprint)
}

func ParseDate(raw string, now time.Time) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(raw))
	if err != nil || d.Year() < 1900 {
		return time.Time{}, false
	}
	return d, !d.After(twtime.Day(now))
}

func FormatDate(d time.Time) string { return d.Format(time.DateOnly) }

func NormalizeMobile(raw string) (string, bool) {
	p := phone.NormalizeToLocal(raw)
	return p, mobileRe.MatchString(p)
}

func KYCFieldNames() []string {
	return []string{
		"product_type", "website_url",
		"business.company_name", "business.tax_id", "business.company_register_date",
		"business.company_address", "business.company_phone",
		CompanyDocumentsField,
	}
}

func FieldAppliesTo(field string, t KYCSellerType) bool {
	switch {
	case strings.HasPrefix(field, "individual."):
		return t == KYCIndividual
	case strings.HasPrefix(field, "business."):
		return t == KYCCompany
	}
	return true
}

func ErrIdentityNotEligible(l uitext.Locale) error {
	return apperr.ForUser(apperr.KindFailedPrecondition, text.KycIdentityNotEligible(l))
}

func NormalizeWebsiteURL(raw string) (string, bool) { return websiteURL(strings.TrimSpace(raw)) }

func NormalizeLandline(raw string) (string, bool) {
	p := phone.NormalizeToLocal(raw)
	return p, phone.Valid(p)
}

func (KYCApplication) LogValue() slog.Value { return slog.StringValue("***") }

func (KYCAdminApplication) LogValue() slog.Value { return slog.StringValue("***") }

func (KYCDraftInput) LogValue() slog.Value { return slog.StringValue("***") }
