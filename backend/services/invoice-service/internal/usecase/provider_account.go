package usecase

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Will413028/hawkr/go-pkg/codemeta"
	"github.com/Will413028/hawkr/go-pkg/database"
	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/client/amego"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"go.uber.org/zap"
)

const (
	providerHealthCheckInterval = 15 * time.Minute

	providerReasonMaxRunes = adminReasonMaxRunes

	providerAppKeyMaxRunes = 256

	providerReasonCredentialSubmitted = "SELLER_PROVIDER_CREDENTIAL_SUBMITTED"
	providerReasonVerifyStarted       = "PROVIDER_VERIFICATION_STARTED"
	providerReasonVerifyLanded        = "PROVIDER_VERIFICATION_RESULT"
	providerReasonCutoverSet          = "SELLER_PROVIDER_CUTOVER_SET"
	providerReasonRotationStarted     = "SELLER_PROVIDER_ROTATION_STARTED"
	providerReasonRotationLanded      = "SELLER_PROVIDER_ROTATION_RESULT"
	providerReasonAdminDeactivate     = "ADMIN_PROVIDER_DEACTIVATE"
	providerReasonAdminReactivate     = "ADMIN_PROVIDER_REACTIVATE"
	providerReasonAdminRevoke         = "ADMIN_PROVIDER_REVOKE"

	providerAuditActionHealthCheck = "INVOICE_PROVIDER_HEALTH_CHECK"
	providerAuditActionDeactivate  = "INVOICE_PROVIDER_DEACTIVATE"
	providerAuditActionReactivate  = "INVOICE_PROVIDER_REACTIVATE"
	providerAuditActionRevoke      = "INVOICE_PROVIDER_REVOKE"

	providerSubjectType  = "PROVIDER_ACCOUNT"
	providerResourceType = "PROVIDER_ACCOUNT"

	providerActorSeller = "SELLER"
	providerActorAdmin  = "ADMIN"

	providerAffectedScopeNotice = "只影響停用時點之後付款的訂單；較早付款的訂單維持原開票方式。"
)

var providerTaxIDPattern = regexp.MustCompile(`^[0-9]{8}$`)

var (
	ErrProviderUnsupported      = errors.New("invoice: provider must be AMEGO")
	ErrProviderTaxIDInvalid     = errors.New("invoice: seller_tax_id must be 8 digits")
	ErrProviderAppKeyRequired   = errors.New("invoice: app_key is required")
	ErrProviderAppKeyTooLong    = errors.New("invoice: app_key exceeds 256 characters")
	ErrProviderCutoverInvalid   = errors.New("invoice: cutover_at must be an ISO 8601 UTC timestamp")
	ErrProviderCutoverInPast    = errors.New("invoice: cutover_at must not be earlier than now")
	ErrProviderReasonRequired   = errors.New("invoice: reason is required")
	ErrProviderReasonTooLong    = errors.New("invoice: reason exceeds 500 characters")
	ErrProviderConfirmRequired  = errors.New("invoice: this action requires confirmed=true")
	ErrProviderConsentRequired  = errors.New("invoice: consent_version is required")
	ErrProviderConsentTooLong   = errors.New("invoice: consent_version exceeds 32 characters")
	errProviderVerifyStateDrift = errors.New(
		"invoice: provider account left CREDENTIAL_VERIFYING before the verification result could land")
)

type ProviderAccount struct {
	tx          database.TxManager
	issuers     domain.IssuerRepository
	profiles    domain.SellerTaxProfileRepository
	accounts    domain.ProviderAccountRepository
	ops         domain.OperationRepository
	adjustments domain.AdjustmentRepository
	audit       domain.AuditRepository
	cutovers    domain.ProviderCutoverRepository
	provider    ProviderClient

	newID func() int64
	now   func() time.Time
	log   *zap.Logger
}

func NewProviderAccount(
	tx database.TxManager,
	issuers domain.IssuerRepository,
	profiles domain.SellerTaxProfileRepository,
	accounts domain.ProviderAccountRepository,
	ops domain.OperationRepository,
	adjustments domain.AdjustmentRepository,
	audit domain.AuditRepository,
	cutovers domain.ProviderCutoverRepository,
	provider ProviderClient,
	newID func() int64,
	log *zap.Logger,
) *ProviderAccount {
	return &ProviderAccount{
		tx: tx, issuers: issuers, profiles: profiles, accounts: accounts, ops: ops,
		adjustments: adjustments, audit: audit, cutovers: cutovers, provider: provider, newID: newID,
		now: func() time.Time { return time.Now().UTC() },
		log: orNop(log),
	}
}

func (u *ProviderAccount) WithClock(now func() time.Time) *ProviderAccount {
	if now != nil {
		u.now = now
	}
	return u
}

type ProviderAdminActionResult struct {
	StoreID           int64
	Status            string
	OccurredAt        time.Time
	PendingOrderCount int64
	AuditLogID        int64
	AffectedScope     string
}

type PutProviderCredentialsInput struct {
	StoreID         int64
	Provider        string
	SellerTaxID     string
	AppKey          string
	ConsentVersion  string
	ExpectedVersion int64
	IdempotencyKey  string
}

func (u *ProviderAccount) PutCredentials(ctx context.Context, in PutProviderCredentialsInput) (ProviderAccountView, error) {
	if err := requireProviderAMEGO(in.Provider); err != nil {
		return ProviderAccountView{}, err
	}
	if !providerTaxIDPattern.MatchString(in.SellerTaxID) {
		return ProviderAccountView{}, ErrProviderTaxIDInvalid
	}
	if err := requireAppKey(in.AppKey); err != nil {
		return ProviderAccountView{}, err
	}
	if err := requireConsentVersion(in.ConsentVersion); err != nil {
		return ProviderAccountView{}, err
	}

	var out ProviderAccountView
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		issuer, err := u.sellerIssuer(ctx, in.StoreID)
		if err != nil {
			return err
		}
		profile, err := u.profiles.GetByIssuer(ctx, issuer.ID)
		if err != nil {
			if isBizCode(err, bizcode.SellerTaxProfileNotFound) {
				return providerBiz(bizcode.SellerTaxProfileStateInvalid)
			}
			return err
		}
		if profile.ReviewStatus != codemeta.SellerTaxReviewStatusApprovedInvoiceRequired.Value {
			return providerBiz(bizcode.SellerTaxProfileStateInvalid)
		}
		if profile.TaxID == nil || *profile.TaxID != in.SellerTaxID {
			return providerBiz(bizcode.InvoiceProviderTaxidMismatch)
		}

		now := u.now()
		account, err := u.accounts.GetByIssuer(ctx, issuer.ID, providerAMEGO)
		switch {
		case err == nil:
			if account.Version != in.ExpectedVersion {
				return providerVersionConflict()
			}
			ok, taken, rerr := u.accounts.ResubmitCredential(ctx, domain.ResubmitProviderCredential{
				ID:                account.ID,
				ProviderTaxID:     in.SellerTaxID,
				AppKey:            in.AppKey,
				HealthCheckNextAt: now,
				ExpectedVersion:   in.ExpectedVersion,
			})
			if rerr != nil {
				return rerr
			}
			if taken {
				return providerBiz(bizcode.InvoiceProviderCredentialTaken)
			}
			if !ok {
				return providerBiz(bizcode.InvoiceProviderStateInvalid)
			}
			if herr := u.appendHistory(ctx, account.ID, account.Status,
				codemeta.InvoiceProviderAccountStatusCredentialVerifying.Value,
				providerReasonCredentialSubmitted, "consentVersion="+in.ConsentVersion,
				providerActorSeller, in.StoreID, now); herr != nil {
				return herr
			}
		case isBizCode(err, bizcode.InvoiceProviderAccountNotFound):
			if in.ExpectedVersion != 0 {
				return providerVersionConflict()
			}
			id := u.newID()
			if cerr := u.accounts.Create(ctx, domain.NewProviderAccount{
				ID:                id,
				IssuerID:          issuer.ID,
				Provider:          providerAMEGO,
				ProviderTaxID:     in.SellerTaxID,
				AppKey:            in.AppKey,
				Status:            codemeta.InvoiceProviderAccountStatusCredentialVerifying.Value,
				HealthCheckNextAt: now,
			}); cerr != nil {
				return cerr
			}
			if herr := u.appendHistory(ctx, id, "",
				codemeta.InvoiceProviderAccountStatusCredentialVerifying.Value,
				providerReasonCredentialSubmitted, "consentVersion="+in.ConsentVersion,
				providerActorSeller, in.StoreID, now); herr != nil {
				return herr
			}
		default:
			return err
		}

		out, err = u.viewOf(ctx, in.StoreID, issuer)
		return err
	})
	if err != nil {
		return ProviderAccountView{}, err
	}
	return out, nil
}

type VerifyProviderAccountInput struct {
	StoreID         int64
	ExpectedVersion int64
	IdempotencyKey  string
}

func (u *ProviderAccount) Verify(ctx context.Context, in VerifyProviderAccountInput) (ProviderAccountView, error) {
	return u.verifyFlow(ctx, providerVerifyRequest{
		StoreID:         in.StoreID,
		ExpectedVersion: in.ExpectedVersion,
		ActorType:       providerActorSeller,
		ActorAccountID:  in.StoreID,
		AuditAction:     "",
	})
}

type AdminProviderHealthCheckInput struct {
	ActorAccountID int64
	StoreID        int64
	IdempotencyKey string
}

func (u *ProviderAccount) HealthCheckForAdmin(ctx context.Context, in AdminProviderHealthCheckInput) (ProviderAccountView, error) {
	return u.verifyFlow(ctx, providerVerifyRequest{
		StoreID:        in.StoreID,
		UseCurrent:     true,
		ActorType:      providerActorAdmin,
		ActorAccountID: in.ActorAccountID,
		AuditAction:    providerAuditActionHealthCheck,
		AuditReason:    "ADM 主動連線檢查",
		IdempotencyKey: in.IdempotencyKey,
	})
}

type AdminProviderActionInput struct {
	ActorAccountID  int64
	StoreID         int64
	Reason          string
	Confirmed       bool
	ExpectedVersion int64
	IdempotencyKey  string
}

func (u *ProviderAccount) ReactivateForAdmin(ctx context.Context, in AdminProviderActionInput) (ProviderAccountView, error) {
	if err := requireProviderReason(in.Reason); err != nil {
		return ProviderAccountView{}, err
	}
	if !in.Confirmed {
		return ProviderAccountView{}, ErrProviderConfirmRequired
	}
	return u.verifyFlow(ctx, providerVerifyRequest{
		StoreID:         in.StoreID,
		ExpectedVersion: in.ExpectedVersion,
		RequireStatus:   codemeta.InvoiceProviderAccountStatusSuspended.Value,
		ActorType:       providerActorAdmin,
		ActorAccountID:  in.ActorAccountID,
		AuditAction:     providerAuditActionReactivate,
		AuditReason:     in.Reason,
		HistoryReason:   providerReasonAdminReactivate,
		IdempotencyKey:  in.IdempotencyKey,
	})
}

type providerVerifyRequest struct {
	StoreID         int64
	ExpectedVersion int64
	UseCurrent      bool
	RequireStatus   string

	ActorType      string
	ActorAccountID int64

	AuditAction    string
	AuditReason    string
	HistoryReason  string
	IdempotencyKey string
}

func (u *ProviderAccount) verifyFlow(ctx context.Context, req providerVerifyRequest) (ProviderAccountView, error) {
	var (
		issuer   domain.Issuer
		account  domain.ProviderAccount
		fromLive bool
		version  int64
	)
	now := u.now()
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		issuer, account, err = u.loadAccount(ctx, req.StoreID)
		if err != nil {
			return err
		}
		version = account.Version
		if !req.UseCurrent && account.Version != req.ExpectedVersion {
			return providerVersionConflict()
		}
		if req.RequireStatus != "" && account.Status != req.RequireStatus {
			return providerBiz(bizcode.InvoiceProviderStateInvalid)
		}
		fromLive = providerIsLive(account.Status)
		if fromLive {
			return nil
		}
		ok, err := u.accounts.StartVerification(ctx, account.ID, version, now)
		if err != nil {
			return err
		}
		if !ok {
			return providerBiz(bizcode.InvoiceProviderStateInvalid)
		}
		version++
		return u.appendHistory(ctx, account.ID, account.Status,
			codemeta.InvoiceProviderAccountStatusCredentialVerifying.Value,
			firstNonEmpty(req.HistoryReason, providerReasonVerifyStarted), req.AuditReason,
			req.ActorType, req.ActorAccountID, now)
	})
	if err != nil {
		return ProviderAccountView{}, err
	}

	outcome := u.runVerification(ctx, account, issuer.ID)

	var view ProviderAccountView
	landedAt := u.now()
	err = u.tx.WithTx(ctx, func(ctx context.Context) error {
		if lerr := u.landVerification(ctx, account, version, fromLive, outcome, landedAt); lerr != nil {
			return lerr
		}
		if herr := u.appendHistory(ctx, account.ID, providerFromStatus(account.Status, fromLive),
			outcome.NextStatus, providerReasonVerifyLanded, outcome.Reason,
			req.ActorType, req.ActorAccountID, landedAt); herr != nil {
			return herr
		}
		if req.AuditAction != "" {
			if _, aerr := u.audit.AppendAdminAuditLog(ctx, domain.NewAdminAuditLogEntry{
				ActorAccountID: req.ActorAccountID,
				Action:         req.AuditAction,
				ResourceType:   providerResourceType,
				ResourceID:     account.ID,
				BeforeState:    jobAuditState(account.Status, nil),
				AfterState:     jobAuditState(outcome.NextStatus, map[string]string{"providerCode": outcome.ProviderCode}),
				ReasonCode:     req.AuditAction,
				ReasonDetail:   firstNonEmpty(req.AuditReason, "ADM 連線檢查"),
				RequestID:      nilIfEmpty(req.IdempotencyKey),
				Now:            landedAt,
			}); aerr != nil {
				return aerr
			}
		}
		var verr error
		view, verr = u.viewOf(ctx, req.StoreID, issuer)
		return verr
	})
	if err != nil {
		return ProviderAccountView{}, err
	}
	if outcome.BizCode != 0 {
		return view, providerBizWithMessage(outcome.BizCode, outcome.Reason)
	}
	return view, nil
}

func (u *ProviderAccount) landVerification(
	ctx context.Context, account domain.ProviderAccount, version int64,
	fromLive bool, outcome providerVerifyOutcome, now time.Time,
) error {
	next := now.Add(providerHealthCheckInterval)
	if fromLive {
		if outcome.CredentialFault {
			ok, err := u.accounts.FailVerificationFromActive(ctx, domain.LandProviderVerification{
				ID: account.ID, NextStatus: outcome.NextStatus, StatusReason: outcome.Reason,
				NextCheckAt: next, ExpectedVersion: version, Now: now,
			})
			if err != nil {
				return err
			}
			if !ok {
				return errProviderVerifyStateDrift
			}
			return nil
		}
		ok, err := u.accounts.TouchHealthCheck(ctx, account.ID, version, now, next)
		if err != nil {
			return err
		}
		if !ok {
			return errProviderVerifyStateDrift
		}
		return nil
	}

	verifiedAt := account.VerifiedAt
	if outcome.NextStatus == codemeta.InvoiceProviderAccountStatusActive.Value {
		verifiedAt = &now
	}

	var breakerOpenedAt *time.Time
	if outcome.NextStatus == codemeta.InvoiceProviderAccountStatusProviderUnavailable.Value {
		if account.BreakerOpenedAt != nil {
			breakerOpenedAt = account.BreakerOpenedAt
		} else {
			breakerOpenedAt = &now
		}
	}

	ok, err := u.accounts.LandVerification(ctx, domain.LandProviderVerification{
		ID: account.ID, NextStatus: outcome.NextStatus, StatusReason: outcome.Reason,
		VerifiedAt: verifiedAt, BreakerOpenedAt: breakerOpenedAt,
		NextCheckAt: next, ExpectedVersion: version, Now: now,
	})
	if err != nil {
		return err
	}
	if !ok {
		return errProviderVerifyStateDrift
	}
	return nil
}

func providerFromStatus(original string, fromLive bool) string {
	if fromLive {
		return original
	}
	return codemeta.InvoiceProviderAccountStatusCredentialVerifying.Value
}

func providerIsLive(status string) bool {
	switch status {
	case codemeta.InvoiceProviderAccountStatusActive.Value,
		codemeta.InvoiceProviderAccountStatusDegraded.Value:
		return true
	default:
		return false
	}
}

type ActivateProviderAccountInput struct {
	StoreID         int64
	CutoverAt       time.Time
	ExpectedVersion int64
	IdempotencyKey  string
}

func (u *ProviderAccount) Activate(ctx context.Context, in ActivateProviderAccountInput) (ProviderAccountView, error) {
	if in.CutoverAt.IsZero() {
		return ProviderAccountView{}, ErrProviderCutoverInvalid
	}
	now := u.now()
	if in.CutoverAt.Before(now) {
		return ProviderAccountView{}, ErrProviderCutoverInPast
	}

	var out ProviderAccountView
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		issuer, account, err := u.loadAccount(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if account.Version != in.ExpectedVersion {
			return providerVersionConflict()
		}
		ok, err := u.accounts.SetAutomationCutover(ctx, account.ID, in.ExpectedVersion, in.CutoverAt, now)
		if err != nil {
			return err
		}
		if !ok {
			return providerBiz(bizcode.InvoiceProviderStateInvalid)
		}
		if herr := u.appendHistory(ctx, account.ID, account.Status, account.Status,
			providerReasonCutoverSet, "cutoverAt="+in.CutoverAt.UTC().Format(time.RFC3339),
			providerActorSeller, in.StoreID, now); herr != nil {
			return herr
		}

		if _, cerr := u.cutovers.CloseOpen(ctx, account.ID, now); cerr != nil {
			return cerr
		}
		if _, cerr := u.cutovers.Create(ctx, domain.NewProviderCutover{
			ProviderAccountID:  account.ID,
			IssuerID:           account.IssuerID,
			AccountVersion:     in.ExpectedVersion + 1,
			CutoverAt:          in.CutoverAt,
			CreatedByAccountID: in.StoreID,
			Reason:             providerReasonCutoverSet,
			Now:                now,
		}); cerr != nil {
			return cerr
		}

		out, err = u.viewOf(ctx, in.StoreID, issuer)
		return err
	})
	if err != nil {
		return ProviderAccountView{}, err
	}
	return out, nil
}

type RotateProviderCredentialsInput struct {
	StoreID         int64
	AppKey          string
	ExpectedVersion int64
	IdempotencyKey  string
}

func (u *ProviderAccount) RotateCredentials(ctx context.Context, in RotateProviderCredentialsInput) (ProviderAccountView, error) {
	if err := requireAppKey(in.AppKey); err != nil {
		return ProviderAccountView{}, err
	}

	var (
		issuer  domain.Issuer
		account domain.ProviderAccount
		version int64
	)
	now := u.now()
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		var err error
		issuer, account, err = u.loadAccount(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if account.Version != in.ExpectedVersion {
			return providerVersionConflict()
		}
		same, err := u.accounts.MatchesCurrentCredential(ctx, account.ID, account.ProviderTaxID, in.AppKey)
		if err != nil {
			return err
		}
		if same {
			return providerBizWithMessage(bizcode.InvoiceProviderStateInvalid,
				"送出的 AppKey 與現行憑證相同，未進行輪替")
		}
		if rerr := u.accounts.StartCredentialRotation(ctx, domain.StartCredentialRotation{
			ID:              account.ID,
			ProviderTaxID:   account.ProviderTaxID,
			AppKey:          in.AppKey,
			ExpectedVersion: in.ExpectedVersion,
		}); rerr != nil {
			return rerr
		}
		version = in.ExpectedVersion + 1
		return u.appendHistory(ctx, account.ID, account.Status,
			codemeta.InvoiceProviderAccountStatusRotationPending.Value,
			providerReasonRotationStarted, "", providerActorSeller, in.StoreID, now)
	})
	if err != nil {
		return ProviderAccountView{}, err
	}

	outcome := u.verifyCredential(ctx, amego.Credential{
		IssuerID: issuer.ID, Invoice: account.ProviderTaxID, AppKey: in.AppKey,
	})

	var out ProviderAccountView
	landedAt := u.now()
	err = u.tx.WithTx(ctx, func(ctx context.Context) error {
		if outcome.BizCode == 0 {
			if perr := u.accounts.PromoteCredential(ctx, domain.PromoteCredential{
				ID:              account.ID,
				ProviderTaxID:   account.ProviderTaxID,
				AppKey:          in.AppKey,
				NextStatus:      codemeta.InvoiceProviderAccountStatusActive.Value,
				ExpectedVersion: version,
			}); perr != nil {
				return perr
			}
		} else {
			ok, aerr := u.accounts.AbortCredentialRotation(ctx, account.ID, version, outcome.Reason, landedAt)
			if aerr != nil {
				return aerr
			}
			if !ok {
				return errProviderVerifyStateDrift
			}
		}
		if herr := u.appendHistory(ctx, account.ID,
			codemeta.InvoiceProviderAccountStatusRotationPending.Value,
			codemeta.InvoiceProviderAccountStatusActive.Value,
			providerReasonRotationLanded, firstNonEmpty(outcome.Reason, "rotated"),
			providerActorSeller, in.StoreID, landedAt); herr != nil {
			return herr
		}
		var verr error
		out, verr = u.viewOf(ctx, in.StoreID, issuer)
		return verr
	})
	if err != nil {
		return ProviderAccountView{}, err
	}
	if outcome.BizCode != 0 {
		return out, providerBizWithMessage(outcome.BizCode, outcome.Reason)
	}
	return out, nil
}

func (u *ProviderAccount) DeactivateForAdmin(ctx context.Context, in AdminProviderActionInput) (ProviderAdminActionResult, error) {
	return u.adminLifecycle(ctx, in, providerLifecycleSpec{
		NextStatus:    codemeta.InvoiceProviderAccountStatusSuspended.Value,
		AuditAction:   providerAuditActionDeactivate,
		HistoryReason: providerReasonAdminDeactivate,
		apply: func(ctx context.Context, account domain.ProviderAccount, now time.Time) (bool, error) {
			return u.accounts.Suspend(ctx, account.ID, in.ExpectedVersion, in.Reason, now)
		},
		failOpen: func(domain.ProviderAccount) bool { return true },
	})
}

func (u *ProviderAccount) RevokeForAdmin(ctx context.Context, in AdminProviderActionInput) (ProviderAdminActionResult, error) {
	return u.adminLifecycle(ctx, in, providerLifecycleSpec{
		NextStatus:    codemeta.InvoiceProviderAccountStatusRevoked.Value,
		AuditAction:   providerAuditActionRevoke,
		HistoryReason: providerReasonAdminRevoke,
		apply: func(ctx context.Context, account domain.ProviderAccount, now time.Time) (bool, error) {
			return u.accounts.Revoke(ctx, account.ID, in.ExpectedVersion, in.Reason, now)
		},
		failOpen: func(a domain.ProviderAccount) bool {
			return a.Status != codemeta.InvoiceProviderAccountStatusSuspended.Value
		},
	})
}

type providerLifecycleSpec struct {
	NextStatus    string
	AuditAction   string
	HistoryReason string
	apply         func(ctx context.Context, account domain.ProviderAccount, now time.Time) (bool, error)
	failOpen      func(domain.ProviderAccount) bool
}

func (u *ProviderAccount) adminLifecycle(
	ctx context.Context, in AdminProviderActionInput, spec providerLifecycleSpec,
) (ProviderAdminActionResult, error) {
	if err := requireProviderReason(in.Reason); err != nil {
		return ProviderAdminActionResult{}, err
	}
	if !in.Confirmed {
		return ProviderAdminActionResult{}, ErrProviderConfirmRequired
	}

	var out ProviderAdminActionResult
	err := u.tx.WithTx(ctx, func(ctx context.Context) error {
		_, account, err := u.loadAccount(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if account.Version != in.ExpectedVersion {
			return providerVersionConflict()
		}
		now := u.now()

		pending, err := u.ops.CountOpenForIssuer(ctx, account.IssuerID)
		if err != nil {
			return err
		}

		ok, err := spec.apply(ctx, account, now)
		if err != nil {
			return err
		}
		if !ok {
			return providerBiz(bizcode.InvoiceProviderStateInvalid)
		}

		if spec.failOpen(account) {
			if _, ferr := u.ops.FailOpenForIssuer(ctx, domain.FailOpenOperationsForIssuer{
				IssuerID:         account.IssuerID,
				CancelReasonCode: codemeta.InvoiceCancelReasonProviderSuspendedByAdmin.Value,
				LastError:        spec.AuditAction + ": " + truncateRunes(in.Reason, providerReasonMaxRunes),
				Now:              now,
			}); ferr != nil {
				return ferr
			}
			n, aerr := u.adjustments.CancelUnsentForIssuer(ctx, account.IssuerID,
				codemeta.InvoiceCancelReasonProviderSuspendedByAdmin.Value, now)
			if aerr != nil {
				return aerr
			}
			if n > 0 {
				u.log.Info("invoice.provider_account.adjustments_cancelled",
					zap.Int64("issuer_id", account.IssuerID), zap.Int64("rows", n),
					zap.String("action", spec.AuditAction))
			}
		}

		if spec.NextStatus == codemeta.InvoiceProviderAccountStatusRevoked.Value {
			if _, cerr := u.cutovers.CloseOpen(ctx, account.ID, now); cerr != nil {
				return cerr
			}
		}

		if herr := u.appendHistory(ctx, account.ID, account.Status, spec.NextStatus,
			spec.HistoryReason, in.Reason, providerActorAdmin, in.ActorAccountID, now); herr != nil {
			return herr
		}

		auditID, err := u.audit.AppendAdminAuditLog(ctx, domain.NewAdminAuditLogEntry{
			ActorAccountID: in.ActorAccountID,
			Action:         spec.AuditAction,
			ResourceType:   providerResourceType,
			ResourceID:     account.ID,
			BeforeState:    jobAuditState(account.Status, nil),
			AfterState: jobAuditState(spec.NextStatus, map[string]string{
				"pendingOrderCount": strconv.FormatInt(pending, 10),
			}),
			ReasonCode:   spec.AuditAction,
			ReasonDetail: in.Reason,
			RequestID:    nilIfEmpty(in.IdempotencyKey),
			Now:          now,
		})
		if err != nil {
			return err
		}

		out = ProviderAdminActionResult{
			StoreID:           in.StoreID,
			Status:            spec.NextStatus,
			OccurredAt:        now,
			PendingOrderCount: pending,
			AuditLogID:        auditID,
			AffectedScope:     providerAffectedScopeNotice,
		}
		return nil
	})
	if err != nil {
		return ProviderAdminActionResult{}, err
	}
	return out, nil
}

type providerVerifyOutcome struct {
	NextStatus      string
	Reason          string
	BizCode         int32
	ProviderCode    string
	CredentialFault bool
}

func (u *ProviderAccount) runVerification(ctx context.Context, account domain.ProviderAccount, issuerID int64) providerVerifyOutcome {
	var outcome providerVerifyOutcome
	err := u.accounts.WithDecryptedCredential(ctx, account.ID, func(taxID, appKey string) error {
		outcome = u.verifyCredential(ctx, amego.Credential{IssuerID: issuerID, Invoice: taxID, AppKey: appKey})
		return nil
	})
	if err != nil {
		u.logger().Error("invoice.provider.credential_open.failed", zap.Error(err))
		return providerVerifyOutcome{
			NextStatus: account.Status,
			Reason:     "憑證解密失敗，請聯絡平台",
			BizCode:    bizcode.InvoiceProviderUnavailable,
		}
	}
	return outcome
}

func (u *ProviderAccount) verifyCredential(ctx context.Context, cred amego.Credential) providerVerifyOutcome {
	if _, err := u.provider.QueryCompanyNames(ctx, cred, []string{cred.Invoice}); err != nil {
		return providerOutcomeFromError(err)
	}
	year, period := domain.AmegoPeriod(u.now())
	tracks, err := u.provider.ListTracks(ctx, cred, year, period)
	if err != nil {
		return providerOutcomeFromError(err)
	}
	if !providerHasUsableTrack(tracks) {
		return providerVerifyOutcome{
			NextStatus:      codemeta.InvoiceProviderAccountStatusProviderRejected.Value,
			Reason:          "本期沒有可用的發票字軌，請先於光貿後台完成字軌配號",
			BizCode:         bizcode.InvoiceProviderCredentialInvalid,
			CredentialFault: true,
		}
	}
	return providerVerifyOutcome{NextStatus: codemeta.InvoiceProviderAccountStatusActive.Value}
}

func providerHasUsableTrack(tracks []amego.Track) bool {
	for _, t := range tracks {
		if t.TrackAPICode != "" {
			return true
		}
		if providerHasUsableTrack(t.Data) {
			return true
		}
	}
	return false
}

func providerOutcomeFromError(err error) providerVerifyOutcome {
	var apiErr *amego.APIError
	if !errors.As(err, &apiErr) {
		return providerVerifyOutcome{
			NextStatus: codemeta.InvoiceProviderAccountStatusProviderUnavailable.Value,
			Reason:     "無法連線至電子發票服務商，請稍後再試",
			BizCode:    bizcode.InvoiceProviderUnavailable,
		}
	}
	switch apiErr.Code {
	case "12", "16":
		return providerVerifyOutcome{
			NextStatus:      codemeta.InvoiceProviderAccountStatusInvalidCredential.Value,
			Reason:          "憑證格式或內容錯誤，請確認統一編號與 AppKey",
			BizCode:         bizcode.InvoiceProviderCredentialInvalid,
			ProviderCode:    apiErr.Code,
			CredentialFault: true,
		}
	case "13", "19", "22":
		return providerVerifyOutcome{
			NextStatus:      codemeta.InvoiceProviderAccountStatusProviderRejected.Value,
			Reason:          "光貿帳號尚未開通或已停權，請先於光貿後台完成開通",
			BizCode:         bizcode.InvoiceProviderCredentialInvalid,
			ProviderCode:    apiErr.Code,
			CredentialFault: true,
		}
	case amego.CodeEnvGuard:
		return providerVerifyOutcome{
			NextStatus:   codemeta.InvoiceProviderAccountStatusProviderUnavailable.Value,
			Reason:       "本環境未開放對外開立發票，無法驗證憑證",
			BizCode:      bizcode.InvoiceProviderUnavailable,
			ProviderCode: apiErr.Code,
		}
	default:
		if apiErr.Class == amego.ClassManual || apiErr.Class == amego.ClassPermanent {
			return providerVerifyOutcome{
				NextStatus:   codemeta.InvoiceProviderAccountStatusProviderRejected.Value,
				Reason:       providerManualReason(apiErr),
				BizCode:      bizcode.InvoiceProviderCredentialInvalid,
				ProviderCode: apiErr.Code,
			}
		}
		return providerVerifyOutcome{
			NextStatus:   codemeta.InvoiceProviderAccountStatusProviderUnavailable.Value,
			Reason:       "電子發票服務商暫時無法連線，請稍後再試（請勿更改 AppKey）",
			BizCode:      bizcode.InvoiceProviderUnavailable,
			ProviderCode: apiErr.Code,
		}
	}
}

const providerManualReasonMaxRunes = 120

func providerManualReason(apiErr *amego.APIError) string {
	msg := strings.TrimSpace(apiErr.Msg)
	if r := []rune(msg); len(r) > providerManualReasonMaxRunes {
		msg = string(r[:providerManualReasonMaxRunes]) + "…"
	}
	if msg == "" {
		return fmt.Sprintf("電子發票服務商回報錯誤（代碼 %s）。重試不會改善，請聯繫光貿或平台客服", apiErr.Code)
	}
	return fmt.Sprintf("電子發票服務商回報：%s（代碼 %s）。重試不會改善，請依訊息處理或聯繫光貿", msg, apiErr.Code)
}

func (u *ProviderAccount) loadAccount(ctx context.Context, storeID int64) (domain.Issuer, domain.ProviderAccount, error) {
	issuer, err := u.sellerIssuer(ctx, storeID)
	if err != nil {
		return domain.Issuer{}, domain.ProviderAccount{}, err
	}
	account, err := u.accounts.GetByIssuer(ctx, issuer.ID, providerAMEGO)
	if err != nil {
		return domain.Issuer{}, domain.ProviderAccount{}, err
	}
	return issuer, account, nil
}

func (u *ProviderAccount) sellerIssuer(ctx context.Context, storeID int64) (domain.Issuer, error) {
	issuer, err := u.issuers.GetByRef(ctx, codemeta.InvoiceIssuerTypeSeller.Value, storeID)
	if err == nil {
		return issuer, nil
	}
	if isBizCode(err, bizcode.InvoiceProviderAccountNotFound) {
		return domain.Issuer{}, providerBiz(bizcode.InvoiceProviderAccountNotFound)
	}
	return domain.Issuer{}, err
}

func (u *ProviderAccount) viewOf(ctx context.Context, storeID int64, issuer domain.Issuer) (ProviderAccountView, error) {
	account, err := u.accounts.GetByIssuer(ctx, issuer.ID, providerAMEGO)
	if err != nil {
		return ProviderAccountView{}, err
	}
	view := ProviderAccountView{StoreID: storeID, Account: account}
	if profile, perr := u.profiles.GetByIssuer(ctx, issuer.ID); perr == nil {
		view.Profile, view.HasProfile = profile, true
	} else if !isBizCode(perr, bizcode.SellerTaxProfileNotFound) {
		return ProviderAccountView{}, perr
	}
	return view, nil
}

func (u *ProviderAccount) appendHistory(
	ctx context.Context, accountID int64, from, to, reasonCode, reasonDetail, actorType string,
	actorAccountID int64, now time.Time,
) error {
	return u.audit.AppendStatusHistory(ctx, domain.NewStatusHistoryEntry{
		SubjectType:    providerSubjectType,
		SubjectID:      accountID,
		FromStatus:     nilIfEmpty(from),
		ToStatus:       to,
		ReasonCode:     nilIfEmpty(reasonCode),
		ReasonDetail:   nilIfEmpty(truncateRunes(reasonDetail, providerReasonMaxRunes)),
		ActorType:      actorType,
		ActorAccountID: &actorAccountID,
		Now:            now,
	})
}

func (u *ProviderAccount) logger() *zap.Logger {
	if u.log == nil {
		return zap.NewNop()
	}
	return u.log
}

func requireProviderAMEGO(provider string) error {
	if provider == "" || provider == providerAMEGO {
		return nil
	}
	return ErrProviderUnsupported
}

func requireAppKey(appKey string) error {
	if isBlank(appKey) {
		return ErrProviderAppKeyRequired
	}
	if utf8.RuneCountInString(appKey) > providerAppKeyMaxRunes {
		return ErrProviderAppKeyTooLong
	}
	return nil
}

func requireConsentVersion(v string) error {
	if isBlank(v) {
		return ErrProviderConsentRequired
	}
	if utf8.RuneCountInString(v) > taxAttestationVersionMax {
		return ErrProviderConsentTooLong
	}
	return nil
}

func requireProviderReason(reason string) error {
	if isBlank(reason) {
		return ErrProviderReasonRequired
	}
	if utf8.RuneCountInString(reason) > providerReasonMaxRunes {
		return ErrProviderReasonTooLong
	}
	return nil
}

func providerBiz(code int32) error {
	return pkgerrors.NewBusiness(code, bizcode.Message(code))
}

func providerBizWithMessage(code int32, msg string) error {
	return pkgerrors.NewBusiness(code, firstNonEmpty(msg, bizcode.Message(code)))
}

func providerVersionConflict() error {
	return pkgerrors.NewBusiness(bizcode.SellerTaxProfileVersionConflict,
		bizcode.Message(bizcode.SellerTaxProfileVersionConflict))
}
