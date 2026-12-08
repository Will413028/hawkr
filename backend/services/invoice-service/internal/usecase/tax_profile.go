package usecase

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/database"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	pkgmq "github.com/Will413028/hawkr/go-pkg/mq"
	"github.com/Will413028/hawkr/go-pkg/timeutil"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/eventwire"
	"go.uber.org/zap"
)

const (
	taxSubmitWindow         = 60 * 24 * time.Hour
	taxReapplyCooldown      = 7 * 24 * time.Hour
	taxApprovalValidity     = 365 * 24 * time.Hour
	taxExtensionDefaultDays = 30
	taxExtensionMaxDays     = 365

	taxEvidenceMax           = 10
	taxReasonMaxRunes        = 500
	taxAttestationVersionMax = 32

	SelfIssueTermsVersion = "2026-10-25"
	taxLegalNameMax       = 120
	taxEntityTypeMax      = 32
	taxResponsibleNameMax = 60
	taxAddressPartMax     = 32

	taxIssuerPlaceholderPrefix = "store-"
)

const (
	taxSubjectType  = "TAX_PROFILE"
	taxResourceType = "SELLER_TAX_PROFILE"

	taxActorSeller = "SELLER"
	taxActorAdmin  = "ADMIN"

	taxReasonCreated            = "SELLER_TAX_DRAFT_CREATED"
	taxReasonReapply            = "SELLER_TAX_REAPPLY"
	taxReasonSubmitted          = "SELLER_TAX_SUBMITTED"
	taxReasonAttested           = "SELLER_TAX_SELF_ISSUE_ATTESTED"
	taxReasonExtensionRequested = "SELLER_TAX_EXTENSION_REQUESTED"
	taxReasonExtensionApproved  = "ADMIN_TAX_EXTENSION_APPROVED"
	taxReasonAdminDecision      = "ADMIN_TAX_DECISION"

	taxAuditActionDecision  = "INVOICE_TAX_REVIEW_DECIDE"
	taxAuditActionExtension = "INVOICE_TAX_EXTENSION_DECIDE"

	outboxAggregateTaxProfile = "TAX_PROFILE"
)

const (
	taxExtensionApprove = "APPROVE"
	taxExtensionReject  = "REJECT"
)

var (
	ErrTaxEvidenceRequired    = errors.New("請至少上傳一份稅籍證明文件")
	ErrTaxEvidenceTooMany     = errors.New("invoice: tax evidence exceeds 10 items")
	ErrTaxEvidenceNotOwned    = errors.New("invoice: retained evidence key does not belong to this seller")
	ErrTaxIdentityIncomplete  = errors.New("invoice: tax identity is incomplete")
	ErrTaxReasonRequired      = errors.New("invoice: reason is required")
	ErrTaxReasonTooLong       = errors.New("invoice: reason exceeds 500 characters")
	ErrTaxTermsVersionInvalid = errors.New("invoice: terms_version is required and must be at most 32 characters")

	ErrTaxTermsVersionStale = errors.New("invoice: terms_version is not the current version; reload the terms page")
	ErrTaxTermsNotAccepted  = errors.New("invoice: accepted must be true")
	ErrTaxDecisionUnknown   = errors.New("invoice: decision is outside the defined value set")
	ErrTaxConfirmRequired   = errors.New("invoice: this decision requires confirmed=true")
	ErrTaxExtendDaysInvalid = errors.New("invoice: extend_days must be between 1 and 365")
	ErrTaxValidUntilInvalid = errors.New("invoice: approval_valid_until must be in the future")

	ErrTaxApprovalBasisIncomplete   = errors.New("invoice: approval_basis_key and approval_basis_asset_id must be given together")
	ErrTaxApprovalBasisNotExempt    = errors.New("invoice: approval_basis is only accepted with APPROVE_INVOICE_EXEMPT")
	ErrTaxApprovalBasisNotOwned     = errors.New("invoice: approval_basis_key must be one of the seller's own uploaded tax documents")
	ErrTaxApprovalBasisAssetInvalid = errors.New("invoice: approval_basis_asset_id must be a positive integer")
	ErrTaxLegalNameTooLong          = errors.New("invoice: legal_name exceeds 120 characters")

	ErrTaxIDInvalid = errors.New("統一編號必須是 8 位數字")

	ErrTaxEntityTypeInvalid      = errors.New("組織型態不在可選範圍內")
	ErrTaxResponsibleNameTooLong = errors.New("負責人姓名不得超過 60 字")
	ErrTaxAddressPartTooLong     = errors.New("縣市與行政區各不得超過 32 字")
)

type TaxEvidenceStore interface {
	FinalizeEvidence(ctx context.Context, stagedTokens []string, taxProfileID int64) (objectKeys, assetIDs []string, err error)

	ReleaseEvidence(ctx context.Context, taxProfileID int64, keepAssetIDs []string) error
}

type TaxProfile struct {
	tx       database.TxManager
	issuers  domain.IssuerRepository
	profiles domain.SellerTaxProfileRepository
	audit    domain.AuditRepository
	outbox   domain.OutboxRepository
	evidence TaxEvidenceStore

	newID func() int64
	now   func() time.Time
	log   *zap.Logger
}

func NewTaxProfile(
	tx database.TxManager,
	issuers domain.IssuerRepository,
	profiles domain.SellerTaxProfileRepository,
	audit domain.AuditRepository,
	outbox domain.OutboxRepository,
	evidence TaxEvidenceStore,
	newID func() int64,
	log *zap.Logger,
) *TaxProfile {
	return &TaxProfile{
		tx: tx, issuers: issuers, profiles: profiles, audit: audit, outbox: outbox,
		evidence: evidence, newID: newID,
		now: func() time.Time { return time.Now().UTC() },
		log: orNop(log),
	}
}

func (u *TaxProfile) WithClock(now func() time.Time) *TaxProfile {
	if now != nil {
		u.now = now
	}
	return u
}

type SaveTaxDraftInput struct {
	StoreID              int64
	ExpectedVersion      int64
	EntityType           string
	TaxID                string
	LegalName            string
	ResponsibleName      string
	AddressCity          string
	AddressDistrict      string
	AddressDetail        string
	ClaimedStatus        string
	EvidenceObjectKeys   []string
	EvidenceStagedTokens []string

	SavedByAccountID int64
}

func (u *TaxProfile) SaveDraft(ctx context.Context, in SaveTaxDraftInput) (SellerTaxProfileView, error) {
	if utf8.RuneCountInString(in.LegalName) > taxLegalNameMax {
		return SellerTaxProfileView{}, ErrTaxLegalNameTooLong
	}
	if in.TaxID != "" && !domain.IsBusinessTaxID(in.TaxID) {
		return SellerTaxProfileView{}, ErrTaxIDInvalid
	}
	for _, f := range []struct {
		value string
		max   int
		err   error
	}{
		{in.EntityType, taxEntityTypeMax, ErrTaxEntityTypeInvalid},
		{in.ResponsibleName, taxResponsibleNameMax, ErrTaxResponsibleNameTooLong},
		{in.AddressCity, taxAddressPartMax, ErrTaxAddressPartTooLong},
		{in.AddressDistrict, taxAddressPartMax, ErrTaxAddressPartTooLong},
	} {
		if utf8.RuneCountInString(f.value) > f.max {
			return SellerTaxProfileView{}, f.err
		}
	}
	if in.EntityType != "" {
		if _, ok := codemeta.SellerTaxEntityTypeFromValue(in.EntityType); !ok {
			return SellerTaxProfileView{}, ErrTaxEntityTypeInvalid
		}
	}
	if len(in.EvidenceObjectKeys)+len(in.EvidenceStagedTokens) > taxEvidenceMax {
		return SellerTaxProfileView{}, ErrTaxEvidenceTooMany
	}

	issuer, profile, err := u.ensureProfile(ctx, in.StoreID, in.LegalName, in.SavedByAccountID)
	if err != nil {
		return SellerTaxProfileView{}, err
	}

	current := profile.EvidenceKeys()
	if !isSubset(in.EvidenceObjectKeys, current) {
		return SellerTaxProfileView{}, ErrTaxEvidenceNotOwned
	}

	newKeys, assetIDs, err := u.evidence.FinalizeEvidence(ctx, in.EvidenceStagedTokens, profile.ID)
	if err != nil {
		return SellerTaxProfileView{}, err
	}
	merged := dedupeStrings(append(append([]string{}, in.EvidenceObjectKeys...), newKeys...))
	if len(merged) > taxEvidenceMax {
		return SellerTaxProfileView{}, ErrTaxEvidenceTooMany
	}

	var out SellerTaxProfileView
	err = u.tx.WithTx(ctx, func(ctx context.Context) error {
		fresh, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			return err
		}
		if fresh.Version != in.ExpectedVersion {
			return taxBiz(bizcode.SellerTaxProfileVersionConflict)
		}
		now := u.now()

		if fresh.ReviewStatus == codemeta.SellerTaxReviewStatusRejected.Value ||
			fresh.ReviewStatus == codemeta.SellerTaxReviewStatusExpired.Value {
			ok, err := u.profiles.ResetToDraft(ctx, fresh.ID, now)
			if err != nil {
				return err
			}
			if !ok {
				return taxBiz(bizcode.SellerTaxProfileStateInvalid)
			}
			if err := u.appendHistory(ctx, fresh.ID, &fresh.ReviewStatus,
				codemeta.SellerTaxReviewStatusDraft.Value, taxReasonReapply, "",
				taxActorSeller, actorAccountIDPtr(in.SavedByAccountID), now); err != nil {
				return err
			}
			if fresh, err = u.profiles.GetByIssuer(ctx, issuer.ID); err != nil {
				return err
			}
		}

		if fresh.ReviewStatus != codemeta.SellerTaxReviewStatusDraft.Value {
			return taxBiz(bizcode.SellerTaxProfileStateInvalid)
		}

		ok, err := u.profiles.UpdateDraft(ctx, domain.UpdateSellerTaxDraft{
			ID:                 fresh.ID,
			ExpectedVersion:    fresh.Version,
			ClaimedObligation:  normalizeObligation(in.ClaimedStatus),
			EntityTaxType:      in.EntityType,
			LegalName:          in.LegalName,
			TaxID:              in.TaxID,
			ResponsiblePerson:  in.ResponsibleName,
			BusinessAddress:    joinAddress(in.AddressCity, in.AddressDistrict, in.AddressDetail),
			AddressCity:        strings.TrimSpace(in.AddressCity),
			AddressDistrict:    strings.TrimSpace(in.AddressDistrict),
			DefaultTaxCategory: fresh.DefaultTaxCategory,
			EvidenceObjectKeys: merged,
			ReviewNote:         derefString(fresh.ReviewNote),
			Now:                now,
		})
		if err != nil {
			return err
		}
		if !ok {
			return taxBiz(bizcode.SellerTaxProfileStateInvalid)
		}

		if in.LegalName != "" {
			if _, err := u.issuers.UpdateDisplayName(ctx, issuer.ID, in.LegalName, now); err != nil {
				return err
			}
		}

		updated, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			return err
		}
		out = SellerTaxProfileView{StoreID: in.StoreID, Issuer: issuer, Profile: updated}
		return nil
	})
	if err != nil {
		return SellerTaxProfileView{}, err
	}

	if len(assetIDs) > 0 {
		if err := u.evidence.ReleaseEvidence(ctx, profile.ID, assetIDs); err != nil {
			u.logger().Warn("invoice.tax_profile.release_evidence.failed",
				zap.Int64("tax_profile_id", profile.ID), zap.Error(err))
		}
	}
	return out, nil
}

func (u *TaxProfile) ensureProfile(
	ctx context.Context, storeID int64, legalName string, actorAccountID int64,
) (domain.Issuer, domain.SellerTaxProfile, error) {
	var issuer domain.Issuer
	var profile domain.SellerTaxProfile
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		now := u.now()

		var err error
		issuer, err = u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID)
		switch {
		case err == nil:
		case isBizCode(err, bizcode.InvoiceProviderAccountNotFound):
			displayName := legalName
			if displayName == "" {
				displayName = taxIssuerPlaceholderPrefix + strconv.FormatInt(storeID, 10)
			}
			created, inserted, cerr := u.issuers.Create(ctx, domain.NewIssuer{
				ID:          u.newID(),
				IssuerType:  codemeta.InvoiceIssuerTypeSeller.Value,
				IssuerRefID: storeID,
				DisplayName: displayName,
				Now:         now,
			})
			if cerr != nil {
				return cerr
			}
			if !inserted {
				if created, cerr = u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID); cerr != nil {
					return cerr
				}
			}
			issuer = created
		default:
			return err
		}

		profile, err = u.profiles.GetByIssuer(ctx, issuer.ID)
		switch {
		case err == nil:
			return nil
		case isBizCode(err, bizcode.SellerTaxProfileNotFound):
			created, inserted, cerr := u.profiles.Create(ctx, u.newID(), issuer.ID, now)
			if cerr != nil {
				return cerr
			}
			if !inserted {
				if created, cerr = u.profiles.GetByIssuer(ctx, issuer.ID); cerr != nil {
					return cerr
				}
				profile = created
				return nil
			}
			profile = created
			return u.appendHistory(ctx, profile.ID, nil,
				codemeta.SellerTaxReviewStatusDraft.Value, taxReasonCreated, "",
				taxActorSeller, actorAccountIDPtr(actorAccountID), now)
		default:
			return err
		}
	})
	return issuer, profile, err
}

type SubmitTaxProfileInput struct {
	StoreID         int64
	ExpectedVersion int64

	AcceptedTerms bool

	AcceptedByAccountID int64
}

type SubmitTaxProfileResult struct {
	View            SellerTaxProfileView
	CooldownBlocked bool
}

func (u *TaxProfile) Submit(ctx context.Context, in SubmitTaxProfileInput) (SubmitTaxProfileResult, error) {
	if !in.AcceptedTerms {
		return SubmitTaxProfileResult{}, taxBiz(bizcode.SellerSelfIssueTermsNotAccepted)
	}
	var out SubmitTaxProfileResult
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		issuer, profile, err := u.loadForSeller(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if profile.Version != in.ExpectedVersion {
			return taxBiz(bizcode.SellerTaxProfileVersionConflict)
		}
		now := u.now()

		if profile.ReviewStatus == codemeta.SellerTaxReviewStatusRejected.Value ||
			profile.ReviewStatus == codemeta.SellerTaxReviewStatusExpired.Value {
			ok, err := u.profiles.ResetToDraft(ctx, profile.ID, now)
			if err != nil {
				return err
			}
			if !ok {
				out = SubmitTaxProfileResult{
					View:            SellerTaxProfileView{StoreID: in.StoreID, Issuer: issuer, Profile: profile},
					CooldownBlocked: true,
				}
				return nil
			}
			if err := u.appendHistory(ctx, profile.ID, &profile.ReviewStatus,
				codemeta.SellerTaxReviewStatusDraft.Value, taxReasonReapply, "",
				taxActorSeller, actorAccountIDPtr(in.AcceptedByAccountID), now); err != nil {
				return err
			}
			if profile, err = u.profiles.GetByIssuer(ctx, issuer.ID); err != nil {
				return err
			}
		}

		if profile.ReviewStatus != codemeta.SellerTaxReviewStatusDraft.Value {
			return taxBiz(bizcode.SellerTaxProfileStateInvalid)
		}
		if err := validateTaxIdentity(profile); err != nil {
			return err
		}
		if len(profile.EvidenceKeys()) == 0 {
			return ErrTaxEvidenceRequired
		}

		ok, err := u.profiles.Submit(ctx, profile.ID, profile.Version,
			SelfIssueTermsVersion, in.AcceptedByAccountID, now.Add(taxSubmitWindow), now)
		if err != nil {
			return err
		}
		if !ok {
			return taxBiz(bizcode.SellerTaxProfileStateInvalid)
		}
		if err := u.appendHistory(ctx, profile.ID, &profile.ReviewStatus,
			codemeta.SellerTaxReviewStatusSubmitted.Value, taxReasonSubmitted, SelfIssueTermsVersion,
			taxActorSeller, actorAccountIDPtr(in.AcceptedByAccountID), now); err != nil {
			return err
		}
		updated, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			return err
		}
		out = SubmitTaxProfileResult{View: SellerTaxProfileView{StoreID: in.StoreID, Issuer: issuer, Profile: updated}}
		return nil
	})
	if err != nil {
		return SubmitTaxProfileResult{}, err
	}
	return out, nil
}

type RequestTaxExtensionInput struct {
	StoreID         int64
	ExpectedVersion int64
	Reason          string

	RequestedByAccountID int64
}

func (u *TaxProfile) RequestExtension(ctx context.Context, in RequestTaxExtensionInput) (SellerTaxProfileView, error) {
	if err := requireReason(in.Reason); err != nil {
		return SellerTaxProfileView{}, err
	}
	var out SellerTaxProfileView
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		issuer, profile, err := u.loadForSeller(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if profile.Version != in.ExpectedVersion {
			return taxBiz(bizcode.SellerTaxProfileVersionConflict)
		}
		if profile.ReviewStatus != codemeta.SellerTaxReviewStatusSelfIssuePending.Value {
			return taxBiz(bizcode.SellerTaxProfileStateInvalid)
		}
		if profile.ExtensionCount != 0 {
			return taxBiz(bizcode.SellerTaxExtensionAlreadyUsed)
		}
		now := u.now()
		if err := u.appendHistory(ctx, profile.ID, &profile.ReviewStatus,
			profile.ReviewStatus, taxReasonExtensionRequested, in.Reason,
			taxActorSeller, actorAccountIDPtr(in.RequestedByAccountID), now); err != nil {
			return err
		}
		out = SellerTaxProfileView{StoreID: in.StoreID, Issuer: issuer, Profile: profile}
		return nil
	})
	if err != nil {
		return SellerTaxProfileView{}, err
	}
	return out, nil
}

type AcceptAttestationInput struct {
	StoreID             int64
	AcceptedByAccountID int64
	TermsVersion        string
	Accepted            bool
}

func (u *TaxProfile) AcceptAttestation(ctx context.Context, in AcceptAttestationInput) (SellerTaxProfileView, error) {
	if !in.Accepted {
		return SellerTaxProfileView{}, ErrTaxTermsNotAccepted
	}
	v := strings.TrimSpace(in.TermsVersion)
	if v == "" || utf8.RuneCountInString(v) > taxAttestationVersionMax {
		return SellerTaxProfileView{}, ErrTaxTermsVersionInvalid
	}
	if v != SelfIssueTermsVersion {
		return SellerTaxProfileView{}, ErrTaxTermsVersionStale
	}
	var out SellerTaxProfileView
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		issuer, profile, err := u.loadForSeller(ctx, in.StoreID)
		if err != nil {
			return err
		}
		now := u.now()
		ok, err := u.profiles.Attest(ctx, profile.ID, profile.Version, v, in.AcceptedByAccountID, now)
		if err != nil {
			return err
		}
		if !ok {
			return taxBiz(bizcode.SellerTaxProfileStateInvalid)
		}
		if err := u.appendHistory(ctx, profile.ID, &profile.ReviewStatus,
			codemeta.SellerTaxReviewStatusSelfIssuePending.Value, taxReasonAttested, v,
			taxActorSeller, actorAccountIDPtr(in.AcceptedByAccountID), now); err != nil {
			return err
		}
		updated, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			return err
		}
		out = SellerTaxProfileView{StoreID: in.StoreID, Issuer: issuer, Profile: updated}
		return nil
	})
	if err != nil {
		return SellerTaxProfileView{}, err
	}
	return out, nil
}

type TaxDecisionInput struct {
	ActorAccountID     int64
	StoreID            int64
	Decision           string
	Reason             string
	ApprovalValidUntil *time.Time
	Confirmed          bool
	ExpectedVersion    int64

	ApprovalBasisKey     string
	ApprovalBasisAssetID string
}

type TaxDecisionResult struct {
	StoreID            int64
	ReviewStatus       string
	Version            int64
	AuditLogID         int64
	RevokedEffectiveAt *time.Time
}

var taxDecisionAllowedFrom = map[string][]string{
	codemeta.SellerTaxReviewDecisionApproveInvoiceRequired.Value: {
		codemeta.SellerTaxReviewStatusUnderReview.Value,
		codemeta.SellerTaxReviewStatusSelfIssuePending.Value,
	},
	codemeta.SellerTaxReviewDecisionApproveInvoiceExempt.Value: {
		codemeta.SellerTaxReviewStatusUnderReview.Value,
		codemeta.SellerTaxReviewStatusSelfIssuePending.Value,
	},
	codemeta.SellerTaxReviewDecisionReject.Value: {
		codemeta.SellerTaxReviewStatusUnderReview.Value,
		codemeta.SellerTaxReviewStatusSelfIssuePending.Value,
	},
	codemeta.SellerTaxReviewDecisionRequestSupplement.Value: {
		codemeta.SellerTaxReviewStatusUnderReview.Value,
	},
	codemeta.SellerTaxReviewDecisionKeepUnderReview.Value: {
		codemeta.SellerTaxReviewStatusUnderReview.Value,
	},
	codemeta.SellerTaxReviewDecisionRevoke.Value: {
		codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value,
		codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value,
	},
	codemeta.SellerTaxReviewDecisionReopenReview.Value: {
		codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value,
		codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value,
		codemeta.SellerTaxReviewStatusRevoked.Value,
		codemeta.SellerTaxReviewStatusExpired.Value,
	},
}

var taxDecisionNeedsConfirm = map[string]bool{
	codemeta.SellerTaxReviewDecisionApproveInvoiceExempt.Value: true,
	codemeta.SellerTaxReviewDecisionRevoke.Value:               true,
}

func (u *TaxProfile) Decide(ctx context.Context, in TaxDecisionInput) (TaxDecisionResult, error) {
	allowed, known := taxDecisionAllowedFrom[in.Decision]
	if !known {
		return TaxDecisionResult{}, ErrTaxDecisionUnknown
	}
	if err := requireReason(in.Reason); err != nil {
		return TaxDecisionResult{}, err
	}
	if taxDecisionNeedsConfirm[in.Decision] && !in.Confirmed {
		return TaxDecisionResult{}, ErrTaxConfirmRequired
	}

	var out TaxDecisionResult
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		issuer, profile, err := u.loadForSeller(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if profile.Version != in.ExpectedVersion {
			return taxBiz(bizcode.SellerTaxProfileVersionConflict)
		}
		if !containsString(allowed, profile.ReviewStatus) {
			return taxBiz(bizcode.InvoiceTaxDecisionInvalid)
		}
		now := u.now()

		nextStatus, revokedAt, err := u.applyDecision(ctx, in, profile, now)
		if err != nil {
			return err
		}

		if err := u.appendHistory(ctx, profile.ID, &profile.ReviewStatus, nextStatus,
			taxReasonAdminDecision, in.Decision+": "+in.Reason,
			taxActorAdmin, &in.ActorAccountID, now); err != nil {
			return err
		}

		before, after := taxAuditStates(profile.ReviewStatus, nextStatus)
		auditID, err := u.audit.AppendAdminAuditLog(ctx, domain.NewAdminAuditLogEntry{
			ActorAccountID: in.ActorAccountID,
			Action:         taxAuditActionDecision,
			ResourceType:   taxResourceType,
			ResourceID:     profile.ID,
			BeforeState:    before,
			AfterState:     after,
			ReasonCode:     in.Decision,
			ReasonDetail:   in.Reason,
			Now:            now,
		})
		if err != nil {
			return err
		}

		updated, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			return err
		}
		if nextStatus != profile.ReviewStatus {
			if err := u.emitStatusChanged(ctx, issuer, profile, nextStatus, now); err != nil {
				return err
			}
		}
		out = TaxDecisionResult{
			StoreID: in.StoreID, ReviewStatus: updated.ReviewStatus,
			Version: updated.Version, AuditLogID: auditID, RevokedEffectiveAt: revokedAt,
		}
		return nil
	})
	if err != nil {
		return TaxDecisionResult{}, err
	}
	return out, nil
}

func (u *TaxProfile) applyDecision(
	ctx context.Context, in TaxDecisionInput, profile domain.SellerTaxProfile, now time.Time,
) (string, *time.Time, error) {
	switch in.Decision {
	case codemeta.SellerTaxReviewDecisionApproveInvoiceRequired.Value,
		codemeta.SellerTaxReviewDecisionApproveInvoiceExempt.Value:
		next := codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value
		if in.Decision == codemeta.SellerTaxReviewDecisionApproveInvoiceExempt.Value {
			next = codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value
		}
		if next == codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value &&
			(derefString(profile.TaxID) == "" || derefString(profile.LegalName) == "") {
			return "", nil, taxBiz(bizcode.InvoiceTaxApprovalIdentityIncomplete)
		}
		if next == codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value &&
			derefString(profile.TaxID) != "" {
			return "", nil, taxBiz(bizcode.InvoiceTaxDecisionInvalid)
		}
		if next == codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value &&
			profile.ReceiptAuthorizedAt == nil {
			return "", nil, taxBiz(bizcode.InvoiceTaxApprovalReceiptAuthMissing)
		}
		validUntil := now.Add(taxApprovalValidity)
		if in.ApprovalValidUntil != nil {
			if !in.ApprovalValidUntil.After(now) {
				return "", nil, ErrTaxValidUntilInvalid
			}
			validUntil = *in.ApprovalValidUntil
		}
		basisKey, basisAssetID, err := resolveReceiptApprovalBasis(in, profile, next)
		if err != nil {
			return "", nil, err
		}
		ok, err := u.profiles.Approve(ctx, domain.ApproveSellerTaxProfile{
			ID:                   profile.ID,
			ExpectedVersion:      profile.Version,
			NextStatus:           next,
			ApprovalValidUntil:   validUntil,
			ApprovalBasisKey:     basisKey,
			ApprovalBasisAssetID: basisAssetID,
			Now:                  now,
		})
		return next, nil, taxCASResult(ok, err, next)

	case codemeta.SellerTaxReviewDecisionRequestSupplement.Value:
		next := codemeta.SellerTaxReviewStatusSupplementRequired.Value
		ok, err := u.profiles.RequestSupplement(ctx, profile.ID, profile.Version, in.Reason, now)
		return next, nil, taxCASResult(ok, err, next)

	case codemeta.SellerTaxReviewDecisionKeepUnderReview.Value:
		next := codemeta.SellerTaxReviewStatusUnderReview.Value
		ok, err := u.profiles.KeepUnderReview(ctx, profile.ID, profile.Version, in.Reason, now)
		return next, nil, taxCASResult(ok, err, next)

	case codemeta.SellerTaxReviewDecisionReject.Value:
		next := codemeta.SellerTaxReviewStatusRejected.Value
		ok, err := u.profiles.Reject(ctx, profile.ID, profile.Version, in.Reason, now.Add(taxReapplyCooldown), now)
		return next, nil, taxCASResult(ok, err, next)

	case codemeta.SellerTaxReviewDecisionRevoke.Value:
		next := codemeta.SellerTaxReviewStatusRevoked.Value
		ok, err := u.profiles.Revoke(ctx, profile.ID, profile.Version, in.Reason, now)
		if e := taxCASResult(ok, err, next); e != nil {
			return "", nil, e
		}
		effective := now
		return next, &effective, nil

	case codemeta.SellerTaxReviewDecisionReopenReview.Value:
		next := codemeta.SellerTaxReviewStatusUnderReview.Value
		ok, err := u.profiles.ReopenReview(ctx, profile.ID, profile.Version, in.Reason, now)
		return next, nil, taxCASResult(ok, err, next)
	}
	return "", nil, ErrTaxDecisionUnknown
}

type TaxExtensionDecisionInput struct {
	ActorAccountID  int64
	StoreID         int64
	Decision        string
	ExtendDays      int
	Reason          string
	ExpectedVersion int64
}

func (u *TaxProfile) DecideExtension(ctx context.Context, in TaxExtensionDecisionInput) (TaxDecisionResult, error) {
	if in.Decision != taxExtensionApprove && in.Decision != taxExtensionReject {
		return TaxDecisionResult{}, ErrTaxDecisionUnknown
	}
	if err := requireReason(in.Reason); err != nil {
		return TaxDecisionResult{}, err
	}
	days := in.ExtendDays
	if days == 0 {
		days = taxExtensionDefaultDays
	}
	if in.Decision == taxExtensionApprove && (days < 1 || days > taxExtensionMaxDays) {
		return TaxDecisionResult{}, ErrTaxExtendDaysInvalid
	}

	var out TaxDecisionResult
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		issuer, profile, err := u.loadForSeller(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if profile.Version != in.ExpectedVersion {
			return taxBiz(bizcode.SellerTaxProfileVersionConflict)
		}
		now := u.now()

		if in.Decision == taxExtensionApprove {
			if profile.ReviewStatus != codemeta.SellerTaxReviewStatusSelfIssuePending.Value {
				return taxBiz(bizcode.SellerTaxProfileStateInvalid)
			}
			if profile.ExtensionCount != 0 {
				return taxBiz(bizcode.SellerTaxExtensionAlreadyUsed)
			}
			if profile.PendingValidUntil == nil {
				return taxBiz(bizcode.SellerTaxProfileStateInvalid)
			}
			newDeadline := profile.PendingValidUntil.AddDate(0, 0, days)
			ok, err := u.profiles.ExtendPending(ctx, profile.ID, profile.Version, newDeadline, in.Reason, now)
			if err != nil {
				return err
			}
			if !ok {
				return taxBiz(bizcode.SellerTaxExtensionAlreadyUsed)
			}
			if err := u.appendHistory(ctx, profile.ID, &profile.ReviewStatus, profile.ReviewStatus,
				taxReasonExtensionApproved,
				"EXTEND(+"+strconv.Itoa(days)+"d): "+in.Reason,
				taxActorAdmin, &in.ActorAccountID, now); err != nil {
				return err
			}
		}

		before, after := taxExtensionAuditStates(profile, in.Decision, days)
		auditID, err := u.audit.AppendAdminAuditLog(ctx, domain.NewAdminAuditLogEntry{
			ActorAccountID: in.ActorAccountID,
			Action:         taxAuditActionExtension,
			ResourceType:   taxResourceType,
			ResourceID:     profile.ID,
			BeforeState:    before,
			AfterState:     after,
			ReasonCode:     taxExtensionReasonCode(in.Decision),
			ReasonDetail:   in.Reason,
			Now:            now,
		})
		if err != nil {
			return err
		}
		updated, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			return err
		}
		out = TaxDecisionResult{
			StoreID: in.StoreID, ReviewStatus: updated.ReviewStatus,
			Version: updated.Version, AuditLogID: auditID,
		}
		return nil
	})
	if err != nil {
		return TaxDecisionResult{}, err
	}
	return out, nil
}

func (u *TaxProfile) loadForSeller(ctx context.Context, storeID int64) (domain.Issuer, domain.SellerTaxProfile, error) {
	issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID)
	if err != nil {
		if isBizCode(err, bizcode.InvoiceProviderAccountNotFound) {
			return domain.Issuer{}, domain.SellerTaxProfile{}, taxBiz(bizcode.SellerTaxProfileNotFound)
		}
		return domain.Issuer{}, domain.SellerTaxProfile{}, err
	}
	profile, err := u.profiles.GetByIssuer(ctx, issuer.ID)
	if err != nil {
		return domain.Issuer{}, domain.SellerTaxProfile{}, err
	}
	return issuer, profile, nil
}

func actorAccountIDPtr(accountID int64) *int64 {
	if accountID <= 0 {
		return nil
	}
	return &accountID
}

func (u *TaxProfile) appendHistory(
	ctx context.Context, subjectID int64, from *string, to, reasonCode, reasonDetail, actorType string,
	actorAccountID *int64, now time.Time,
) error {
	var fromCopy *string
	if from != nil {
		v := *from
		fromCopy = &v
	}
	var detail *string
	if reasonDetail != "" {
		detail = &reasonDetail
	}
	code := reasonCode
	return u.audit.AppendStatusHistory(ctx, domain.NewStatusHistoryEntry{
		SubjectType:    taxSubjectType,
		SubjectID:      subjectID,
		FromStatus:     fromCopy,
		ToStatus:       to,
		ReasonCode:     &code,
		ReasonDetail:   detail,
		ActorType:      actorType,
		ActorAccountID: actorAccountID,
		Now:            now,
	})
}

type taxStatusChangedEvent struct {
	NotificationRefID string            `json:"notification_ref_id"`
	StoreID           eventwire.StoreID `json:"store_id"`
	TaxProfileID      string            `json:"tax_profile_id"`
	FromStatus        string            `json:"from_status"`
	ToStatus          string            `json:"to_status"`
	OccurredAt        string            `json:"occurred_at"`
}

func (u *TaxProfile) emitStatusChanged(
	ctx context.Context, issuer domain.Issuer, profile domain.SellerTaxProfile, next string, now time.Time,
) error {
	payload, err := json.Marshal(taxStatusChangedEvent{
		NotificationRefID: "INVSTP:" + strconv.FormatInt(profile.ID, 10) + ":" + next,
		StoreID:           eventwire.StoreIDOf(issuer),
		TaxProfileID:      strconv.FormatInt(profile.ID, 10),
		FromStatus:        profile.ReviewStatus,
		ToStatus:          next,
		OccurredAt:        timeutil.FormatISO8601(now),
	})
	if err != nil {
		return err
	}
	_, err = u.outbox.Insert(ctx, domain.NewOutboxEvent{
		AggregateType: outboxAggregateTaxProfile,
		AggregateID:   profile.ID,
		EventType:     string(pkgmq.EventTypeInvoiceSellerTaxProfileStatusChange),
		Exchange:      pkgmq.ExchangeInvoice,
		RoutingKey:    pkgmq.RoutingKeyInvoiceSellerTaxProfileStatusChange,
		Payload:       payload,
		NextAttemptAt: now,
		Now:           now,
	})
	return err
}

func (u *TaxProfile) logger() *zap.Logger {
	if u.log == nil {
		return zap.NewNop()
	}
	return u.log
}

func taxCASResult(ok bool, err error, _ string) error {
	if err != nil {
		return err
	}
	if !ok {
		return taxBiz(bizcode.InvoiceTaxDecisionInvalid)
	}
	return nil
}

func taxBiz(code int32) error {
	return pkgerrors.NewBusiness(code, bizcode.Message(code))
}

func requireReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return ErrTaxReasonRequired
	}
	if utf8.RuneCountInString(reason) > taxReasonMaxRunes {
		return ErrTaxReasonTooLong
	}
	return nil
}

func validateTaxIdentity(p domain.SellerTaxProfile) error {
	if derefString(p.EntityTaxType) == "" ||
		derefString(p.LegalName) == "" ||
		derefString(p.ResponsiblePerson) == "" ||
		derefString(p.BusinessAddress) == "" {
		return ErrTaxIdentityIncomplete
	}
	if p.ClaimedObligation == codemeta.SellerTaxObligationRequired.Value && derefString(p.TaxID) == "" {
		return ErrTaxIdentityIncomplete
	}
	if p.ClaimedObligation == codemeta.SellerTaxObligationUnknown.Value {
		return ErrTaxIdentityIncomplete
	}
	return nil
}

func normalizeObligation(v string) string {
	if _, ok := codemeta.SellerTaxObligationFromValue(v); ok {
		return v
	}
	return codemeta.SellerTaxObligationUnknown.Value
}

func joinAddress(city, district, detail string) string {
	parts := make([]string, 0, 3)
	for _, p := range []string{city, district, detail} {
		if s := strings.TrimSpace(p); s != "" {
			parts = append(parts, s)
		}
	}
	joined := strings.Join(parts, "")
	if len([]rune(joined)) > 255 {
		joined = string([]rune(joined)[:255])
	}
	return joined
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func isSubset(sub, super []string) bool {
	set := make(map[string]struct{}, len(super))
	for _, v := range super {
		set[v] = struct{}{}
	}
	for _, v := range sub {
		if _, ok := set[v]; !ok {
			return false
		}
	}
	return true
}

func taxAuditStates(from, to string) (json.RawMessage, json.RawMessage) {
	before, _ := json.Marshal(map[string]string{"reviewStatus": from})
	after, _ := json.Marshal(map[string]string{"reviewStatus": to})
	return before, after
}

func taxExtensionAuditStates(p domain.SellerTaxProfile, decision string, days int) (json.RawMessage, json.RawMessage) {
	beforeMap := map[string]string{
		"reviewStatus":   p.ReviewStatus,
		"extensionCount": strconv.Itoa(int(p.ExtensionCount)),
	}
	if p.PendingValidUntil != nil {
		beforeMap["deadlineAt"] = timeutil.FormatISO8601(*p.PendingValidUntil)
	}
	afterMap := map[string]string{"decision": decision}
	if decision == taxExtensionApprove && p.PendingValidUntil != nil {
		afterMap["extensionCount"] = "1"
		afterMap["deadlineAt"] = timeutil.FormatISO8601(p.PendingValidUntil.AddDate(0, 0, days))
	}
	before, _ := json.Marshal(beforeMap)
	after, _ := json.Marshal(afterMap)
	return before, after
}

func taxExtensionReasonCode(decision string) string {
	if decision == taxExtensionApprove {
		return codemeta.SellerTaxReviewDecisionExtend.Value
	}
	return taxExtensionReject
}

func resolveReceiptApprovalBasis(
	in TaxDecisionInput, profile domain.SellerTaxProfile, nextStatus string,
) (*string, *int64, error) {
	key, assetID := strings.TrimSpace(in.ApprovalBasisKey), strings.TrimSpace(in.ApprovalBasisAssetID)
	if key == "" && assetID == "" {
		return nil, nil, nil
	}
	if key == "" || assetID == "" {
		return nil, nil, ErrTaxApprovalBasisIncomplete
	}
	if nextStatus != codemeta.SellerTaxReviewStatusApprovedInvoiceExempt.Value {
		return nil, nil, ErrTaxApprovalBasisNotExempt
	}
	if !containsEvidenceKey(profile.EvidenceObjectKeys, key) {
		return nil, nil, ErrTaxApprovalBasisNotOwned
	}
	id, err := strconv.ParseInt(assetID, 10, 64)
	if err != nil || id <= 0 {
		return nil, nil, ErrTaxApprovalBasisAssetInvalid
	}
	return &key, &id, nil
}
