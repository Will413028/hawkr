package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type ProviderAccountRepository struct {
	baseRepo
	keys *KeyRing
}

func NewProviderAccountRepository(pool *pgxpool.Pool, keys *KeyRing) *ProviderAccountRepository {
	return &ProviderAccountRepository{baseRepo: baseRepo{pool: pool}, keys: keys}
}

var _ domain.ProviderAccountRepository = (*ProviderAccountRepository)(nil)

func (r *ProviderAccountRepository) GetByID(ctx context.Context, id int64) (domain.ProviderAccount, error) {
	row, err := r.q(ctx).GetProviderAccountByID(ctx, id)
	if err != nil {
		return domain.ProviderAccount{}, notFound(err, bizcode.InvoiceProviderAccountNotFound)
	}
	return toProviderAccount(row), nil
}

func (r *ProviderAccountRepository) GetByIssuer(ctx context.Context, issuerID int64, provider string) (domain.ProviderAccount, error) {
	row, err := r.q(ctx).GetProviderAccountByIssuer(ctx, gen.GetProviderAccountByIssuerParams{
		IssuerID: issuerID,
		Provider: provider,
	})
	if err != nil {
		return domain.ProviderAccount{}, notFound(err, bizcode.InvoiceProviderAccountNotFound)
	}
	return toProviderAccount(row), nil
}

func (r *ProviderAccountRepository) ListActive(ctx context.Context) ([]domain.ProviderAccount, error) {
	rows, err := r.q(ctx).ListActiveProviderAccounts(ctx)
	if err != nil {
		return nil, err
	}
	return toProviderAccounts(rows), nil
}

func (r *ProviderAccountRepository) FetchDueHealthChecks(ctx context.Context, now, unavailableSinceFloor time.Time, limit int32) ([]domain.ProviderAccount, error) {
	rows, err := r.q(ctx).FetchDueHealthChecks(ctx, gen.FetchDueHealthChecksParams{
		Now:                   ts(now),
		UnavailableSinceFloor: tp(unavailableSinceFloor),
		RowLimit:              limit,
	})
	if err != nil {
		return nil, err
	}
	return toProviderAccounts(rows), nil
}

func (r *ProviderAccountRepository) ClaimHealthCheck(ctx context.Context, id int64, now, leaseUntil, unavailableSinceFloor time.Time) (bool, error) {
	rows, err := r.q(ctx).ClaimHealthCheck(ctx, gen.ClaimHealthCheckParams{
		LeaseUntil:            ts(leaseUntil),
		Now:                   ts(now),
		ID:                    id,
		ClaimableBefore:       ts(now),
		UnavailableSinceFloor: tp(unavailableSinceFloor),
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *ProviderAccountRepository) RecordHealthCheckResult(ctx context.Context, in domain.RecordHealthCheckResult) error {
	_, err := r.q(ctx).RecordHealthCheckResult(ctx, gen.RecordHealthCheckResultParams{
		Now:                 tp(in.CheckedAt),
		NextCheckAt:         ts(in.NextCheckAt),
		NextStatus:          in.NextStatus,
		StatusReason:        in.StatusReason,
		BreakerOpenedAt:     in.BreakerOpenedAt,
		BreakerProbeSuccess: in.BreakerProbeSuccess,
		ID:                  in.ID,
	})
	return err
}

func (r *ProviderAccountRepository) Create(ctx context.Context, in domain.NewProviderAccount) error {
	mat, err := r.keys.deriveCredential(in.ProviderTaxID, in.AppKey)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	rows, err := r.q(ctx).InsertProviderAccount(ctx, gen.InsertProviderAccountParams{
		ID:                    in.ID,
		IssuerID:              in.IssuerID,
		Provider:              in.Provider,
		ProviderTaxID:         in.ProviderTaxID,
		CredentialCiphertext:  mat.ciphertext,
		CredentialKeyVersion:  mat.keyVersion,
		CredentialFingerprint: mat.fingerprint,
		CredentialLast4:       mat.last4,
		Status:                in.Status,
		HealthCheckNextAt:     ts(in.HealthCheckNextAt),
		Now:                   ts(now),
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return biz(bizcode.InvoiceProviderCredentialTaken)
	}
	return nil
}

func (r *ProviderAccountRepository) StartCredentialRotation(ctx context.Context, in domain.StartCredentialRotation) error {
	mat, err := r.keys.deriveCredential(in.ProviderTaxID, in.AppKey)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	rows, err := r.q(ctx).StartProviderCredentialRotation(ctx, gen.StartProviderCredentialRotationParams{
		PendingCiphertext:  sp(mat.ciphertext),
		PendingFingerprint: sp(mat.fingerprint),
		PendingLast4:       sp(mat.last4),
		Now:                tp(now),
		ID:                 in.ID,
		ExpectedVersion:    in.ExpectedVersion,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return biz(bizcode.SellerTaxProfileVersionConflict)
	}
	return nil
}

func (r *ProviderAccountRepository) PromoteCredential(ctx context.Context, in domain.PromoteCredential) error {
	mat, err := r.keys.deriveCredential(in.ProviderTaxID, in.AppKey)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	rows, err := r.q(ctx).UpdateProviderAccountCredential(ctx, gen.UpdateProviderAccountCredentialParams{
		CredentialCiphertext:  mat.ciphertext,
		CredentialKeyVersion:  mat.keyVersion,
		CredentialFingerprint: mat.fingerprint,
		CredentialLast4:       mat.last4,
		NextStatus:            in.NextStatus,
		Now:                   ts(now),
		ID:                    in.ID,
		ExpectedVersion:       in.ExpectedVersion,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return biz(bizcode.SellerTaxProfileVersionConflict)
	}
	return nil
}

func (r *ProviderAccountRepository) UpdateStatus(ctx context.Context, in domain.UpdateProviderAccountStatus) error {
	now := time.Now().UTC()
	rows, err := r.q(ctx).UpdateProviderAccountStatus(ctx, gen.UpdateProviderAccountStatusParams{
		NextStatus:        in.NextStatus,
		StatusReason:      in.StatusReason,
		VerifiedAt:        in.VerifiedAt,
		HealthCheckNextAt: ts(in.HealthCheckNextAt),
		Now:               ts(now),
		ID:                in.ID,
		ExpectedVersion:   in.ExpectedVersion,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return biz(bizcode.SellerTaxProfileVersionConflict)
	}
	return nil
}

func (r *ProviderAccountRepository) MatchesCurrentCredential(ctx context.Context, id int64, providerTaxID, appKey string) (bool, error) {
	row, err := r.q(ctx).GetProviderAccountByID(ctx, id)
	if err != nil {
		return false, notFound(err, bizcode.InvoiceProviderAccountNotFound)
	}
	fp := credentialFingerprint(r.keys.LookupHMACKey, providerTaxID, normalizeAppKey(appKey))
	return fp == row.CredentialFingerprint, nil
}

func (r *ProviderAccountRepository) WithDecryptedCredential(ctx context.Context, id int64, fn func(providerTaxID, appKey string) error) error {
	row, err := r.q(ctx).GetProviderAccountByID(ctx, id)
	if err != nil {
		return notFound(err, bizcode.InvoiceProviderAccountNotFound)
	}
	appKey, err := r.keys.openCredential(row)
	if err != nil {
		return err
	}
	return fn(row.ProviderTaxID, appKey)
}

func (r *ProviderAccountRepository) ResubmitCredential(ctx context.Context, in domain.ResubmitProviderCredential) (bool, bool, error) {
	mat, err := r.keys.deriveCredential(in.ProviderTaxID, in.AppKey)
	if err != nil {
		return false, false, err
	}
	now := time.Now().UTC()
	rows, err := r.q(ctx).ResubmitProviderCredential(ctx, gen.ResubmitProviderCredentialParams{
		CredentialCiphertext:  mat.ciphertext,
		CredentialKeyVersion:  mat.keyVersion,
		CredentialFingerprint: mat.fingerprint,
		CredentialLast4:       mat.last4,
		ProviderTaxID:         in.ProviderTaxID,
		HealthCheckNextAt:     ts(in.HealthCheckNextAt),
		Now:                   ts(now),
		ID:                    in.ID,
		ExpectedVersion:       in.ExpectedVersion,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return false, true, nil
		}
		return false, false, err
	}
	return rows > 0, false, nil
}

func (r *ProviderAccountRepository) StartVerification(ctx context.Context, id, expectedVersion int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).StartProviderVerification(ctx, gen.StartProviderVerificationParams{
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *ProviderAccountRepository) LandVerification(ctx context.Context, in domain.LandProviderVerification) (bool, error) {
	rows, err := r.q(ctx).LandProviderVerification(ctx, gen.LandProviderVerificationParams{
		NextStatus:        in.NextStatus,
		StatusReason:      nilIfBlank(in.StatusReason),
		VerifiedAt:        in.VerifiedAt,
		BreakerOpenedAt:   in.BreakerOpenedAt,
		Now:               tp(in.Now),
		HealthCheckNextAt: ts(in.NextCheckAt),
		ID:                in.ID,
		ExpectedVersion:   in.ExpectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *ProviderAccountRepository) FailVerificationFromActive(ctx context.Context, in domain.LandProviderVerification) (bool, error) {
	rows, err := r.q(ctx).FailProviderVerificationFromActive(ctx, gen.FailProviderVerificationFromActiveParams{
		NextStatus:        in.NextStatus,
		StatusReason:      nilIfBlank(in.StatusReason),
		Now:               tp(in.Now),
		HealthCheckNextAt: ts(in.NextCheckAt),
		ID:                in.ID,
		ExpectedVersion:   in.ExpectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *ProviderAccountRepository) TouchHealthCheck(ctx context.Context, id, expectedVersion int64, now, nextCheckAt time.Time) (bool, error) {
	rows, err := r.q(ctx).TouchProviderHealthCheck(ctx, gen.TouchProviderHealthCheckParams{
		Now:               tp(now),
		HealthCheckNextAt: ts(nextCheckAt),
		ID:                id,
		ExpectedVersion:   expectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *ProviderAccountRepository) AbortCredentialRotation(ctx context.Context, id, expectedVersion int64, statusReason string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).AbortProviderCredentialRotation(ctx, gen.AbortProviderCredentialRotationParams{
		StatusReason:    nilIfBlank(statusReason),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *ProviderAccountRepository) SetAutomationCutover(ctx context.Context, id, expectedVersion int64, cutoverAt, now time.Time) (bool, error) {
	rows, err := r.q(ctx).SetProviderAutomationCutover(ctx, gen.SetProviderAutomationCutoverParams{
		CutoverAt:       tp(cutoverAt),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *ProviderAccountRepository) Suspend(ctx context.Context, id, expectedVersion int64, reason string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).SuspendProviderAccount(ctx, gen.SuspendProviderAccountParams{
		StatusReason:    nilIfBlank(reason),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}

func (r *ProviderAccountRepository) Revoke(ctx context.Context, id, expectedVersion int64, reason string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).RevokeProviderAccount(ctx, gen.RevokeProviderAccountParams{
		StatusReason:    nilIfBlank(reason),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	if err != nil {
		return false, err
	}
	return rows > 0, nil
}
