package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	pkgerrors "github.com/Will413028/hawkr/go-pkg/errors"
	"github.com/Will413028/hawkr/go-pkg/errors/bizcode"
	"github.com/Will413028/hawkr/invoice-service/internal/domain"
	"github.com/Will413028/hawkr/invoice-service/internal/repository/postgres/gen"
)

type IssuerRepository struct {
	baseRepo
}

func NewIssuerRepository(pool *pgxpool.Pool) *IssuerRepository {
	return &IssuerRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.IssuerRepository = (*IssuerRepository)(nil)

func (r *IssuerRepository) GetByID(ctx context.Context, id int64) (domain.Issuer, error) {
	row, err := r.q(ctx).GetInvoiceIssuerByID(ctx, id)
	if err != nil {
		return domain.Issuer{}, notFound(err, bizcode.InvoiceProviderAccountNotFound)
	}
	return toIssuer(row), nil
}

func (r *IssuerRepository) GetByRef(ctx context.Context, issuerType string, issuerRefID int64) (domain.Issuer, error) {
	row, err := r.q(ctx).GetInvoiceIssuerByRef(ctx, gen.GetInvoiceIssuerByRefParams{
		IssuerType:  issuerType,
		IssuerRefID: issuerRefID,
	})
	if err != nil {
		return domain.Issuer{}, notFound(err, bizcode.InvoiceProviderAccountNotFound)
	}
	return toIssuer(row), nil
}

func (r *IssuerRepository) Create(ctx context.Context, in domain.NewIssuer) (domain.Issuer, bool, error) {
	row, err := r.q(ctx).InsertInvoiceIssuer(ctx, gen.InsertInvoiceIssuerParams{
		ID:          in.ID,
		IssuerType:  in.IssuerType,
		IssuerRefID: in.IssuerRefID,
		DisplayName: in.DisplayName,
		Now:         ts(in.Now),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Issuer{}, false, nil
		}
		return domain.Issuer{}, false, err
	}
	return toIssuer(row), true, nil
}

func (r *IssuerRepository) UpdateDisplayName(ctx context.Context, id int64, displayName string, now time.Time) (bool, error) {
	rows, err := r.q(ctx).UpdateInvoiceIssuerDisplayName(ctx, gen.UpdateInvoiceIssuerDisplayNameParams{
		DisplayName: displayName,
		Now:         ts(now),
		ID:          id,
	})
	return rows > 0, err
}

type SellerTaxProfileRepository struct {
	baseRepo
}

func NewSellerTaxProfileRepository(pool *pgxpool.Pool) *SellerTaxProfileRepository {
	return &SellerTaxProfileRepository{baseRepo: baseRepo{pool: pool}}
}

var _ domain.SellerTaxProfileRepository = (*SellerTaxProfileRepository)(nil)

func (r *SellerTaxProfileRepository) GetByID(ctx context.Context, id int64) (domain.SellerTaxProfile, error) {
	row, err := r.q(ctx).GetSellerTaxProfileByID(ctx, id)
	if err != nil {
		return domain.SellerTaxProfile{}, notFound(err, bizcode.SellerTaxProfileNotFound)
	}
	return toSellerTaxProfile(row), nil
}

func (r *SellerTaxProfileRepository) GetByIssuer(ctx context.Context, issuerID int64) (domain.SellerTaxProfile, error) {
	row, err := r.q(ctx).GetSellerTaxProfileByIssuer(ctx, issuerID)
	if err != nil {
		return domain.SellerTaxProfile{}, notFound(err, bizcode.SellerTaxProfileNotFound)
	}
	return toSellerTaxProfile(row), nil
}

func (r *SellerTaxProfileRepository) CountApprovalRecheckDue(ctx context.Context, now time.Time) (int64, error) {
	return r.q(ctx).CountApprovalRecheckDue(ctx, tp(now))
}

func (r *SellerTaxProfileRepository) ExpirePending(ctx context.Context, now, cooldownUntil time.Time, limit int32) ([]domain.SellerTaxProfile, error) {
	rows, err := r.q(ctx).ExpirePendingTaxProfiles(ctx, gen.ExpirePendingTaxProfilesParams{
		CooldownUntil: tp(cooldownUntil),
		Now:           ts(now),
		RowLimit:      limit,
	})
	if err != nil {
		return nil, err
	}
	return toSellerTaxProfiles(rows), nil
}

func (r *SellerTaxProfileRepository) ConfirmReceiptAuthorization(
	ctx context.Context, in domain.ConfirmReceiptAuthorization,
) (bool, error) {
	rows, err := r.q(ctx).ConfirmSellerReceiptAuthorization(ctx, gen.ConfirmSellerReceiptAuthorizationParams{
		AuthorizedAt:    in.AuthorizedAt,
		ConsentVersion:  in.ConsentVersion,
		Now:             ts(in.Now),
		ID:              in.ID,
		ExpectedVersion: in.ExpectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) Create(
	ctx context.Context, id, issuerID int64, now time.Time,
) (domain.SellerTaxProfile, bool, error) {
	row, err := r.q(ctx).InsertSellerTaxProfile(ctx, gen.InsertSellerTaxProfileParams{
		ID:       id,
		IssuerID: issuerID,
		Now:      ts(now),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SellerTaxProfile{}, false, nil
		}
		return domain.SellerTaxProfile{}, false, err
	}
	return toSellerTaxProfile(row), true, nil
}

func (r *SellerTaxProfileRepository) ResetToDraft(ctx context.Context, id int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).ResetSellerTaxProfileToDraft(ctx, gen.ResetSellerTaxProfileToDraftParams{
		Now: ts(now),
		ID:  id,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) UpdateDraft(ctx context.Context, in domain.UpdateSellerTaxDraft) (bool, error) {
	keys, err := json.Marshal(in.EvidenceObjectKeys)
	if err != nil {
		return false, err
	}
	rows, err := r.q(ctx).UpdateSellerTaxProfileDraft(ctx, gen.UpdateSellerTaxProfileDraftParams{
		ClaimedObligation:  in.ClaimedObligation,
		EntityTaxType:      snp(in.EntityTaxType),
		LegalName:          snp(in.LegalName),
		TaxID:              snp(in.TaxID),
		ResponsiblePerson:  snp(in.ResponsiblePerson),
		BusinessAddress:    snp(in.BusinessAddress),
		AddressCity:        snp(in.AddressCity),
		AddressDistrict:    snp(in.AddressDistrict),
		DefaultTaxCategory: in.DefaultTaxCategory,
		EvidenceObjectKeys: keys,
		ReviewNote:         snp(in.ReviewNote),
		Now:                ts(in.Now),
		ID:                 in.ID,
		ExpectedVersion:    in.ExpectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) Submit(
	ctx context.Context, id, expectedVersion int64, attestationVersion string, attestedBy int64,
	pendingValidUntil, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).SubmitSellerTaxProfile(ctx, gen.SubmitSellerTaxProfileParams{
		Now:                 tp(now),
		PendingValidUntil:   tp(pendingValidUntil),
		AttestationVersion:  &attestationVersion,
		AttestedByAccountID: nzp(attestedBy),
		ID:                  id,
		ExpectedVersion:     expectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) Attest(
	ctx context.Context, id, expectedVersion int64, attestationVersion string, attestedBy int64, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).AttestSellerSelfIssue(ctx, gen.AttestSellerSelfIssueParams{
		AttestationVersion:  snp(attestationVersion),
		AttestedByAccountID: nzp(attestedBy),
		Now:                 tp(now),
		ID:                  id,
		ExpectedVersion:     expectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) RequestSupplement(
	ctx context.Context, id, expectedVersion int64, note string, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).RequestSellerTaxProfileSupplement(ctx, gen.RequestSellerTaxProfileSupplementParams{
		ReviewNote:      snp(note),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) Approve(
	ctx context.Context, in domain.ApproveSellerTaxProfile,
) (bool, error) {
	rows, err := r.q(ctx).ApproveSellerTaxProfile(ctx, gen.ApproveSellerTaxProfileParams{
		NextStatus:           in.NextStatus,
		Now:                  tp(in.Now),
		ApprovalValidUntil:   tp(in.ApprovalValidUntil),
		ApprovalBasisKey:     in.ApprovalBasisKey,
		ApprovalBasisAssetID: in.ApprovalBasisAssetID,
		ID:                   in.ID,
		ExpectedVersion:      in.ExpectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) Reject(
	ctx context.Context, id, expectedVersion int64, note string, cooldownUntil, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).RejectSellerTaxProfile(ctx, gen.RejectSellerTaxProfileParams{
		CooldownUntil:   tp(cooldownUntil),
		ReviewNote:      snp(note),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) ExtendPending(
	ctx context.Context, id, expectedVersion int64, pendingValidUntil time.Time, note string, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).ExtendSellerTaxProfilePending(ctx, gen.ExtendSellerTaxProfilePendingParams{
		PendingValidUntil: tp(pendingValidUntil),
		ReviewNote:        snp(note),
		Now:               ts(now),
		ID:                id,
		ExpectedVersion:   expectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) ReopenReview(
	ctx context.Context, id, expectedVersion int64, recheckReason string, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).AdminReopenSellerTaxProfileReview(ctx, gen.AdminReopenSellerTaxProfileReviewParams{
		RecheckReason:   snp(recheckReason),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) Revoke(
	ctx context.Context, id, expectedVersion int64, note string, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).RevokeSellerTaxProfile(ctx, gen.RevokeSellerTaxProfileParams{
		ReviewNote:      snp(note),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) KeepUnderReview(
	ctx context.Context, id, expectedVersion int64, note string, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).KeepSellerTaxProfileUnderReview(ctx, gen.KeepSellerTaxProfileUnderReviewParams{
		ReviewNote:      snp(note),
		Now:             ts(now),
		ID:              id,
		ExpectedVersion: expectedVersion,
	})
	return rows > 0, err
}

type BuyerPreferenceRepository struct {
	baseRepo
	keys *KeyRing
}

func NewBuyerPreferenceRepository(pool *pgxpool.Pool, keys *KeyRing) *BuyerPreferenceRepository {
	return &BuyerPreferenceRepository{baseRepo: baseRepo{pool: pool}, keys: keys}
}

var _ domain.BuyerPreferenceRepository = (*BuyerPreferenceRepository)(nil)

func (r *BuyerPreferenceRepository) GetByID(ctx context.Context, id, buyerID int64) (domain.BuyerPreference, error) {
	row, err := r.q(ctx).GetBuyerInvoicePreferenceByID(ctx, gen.GetBuyerInvoicePreferenceByIDParams{
		ID:      id,
		BuyerID: buyerID,
	})
	if err != nil {
		return domain.BuyerPreference{}, notFound(err, bizcode.InvoiceProfileNotFound)
	}
	return toBuyerPreference(row), nil
}

func (r *BuyerPreferenceRepository) GetDefault(ctx context.Context, buyerID int64) (domain.BuyerPreference, bool, error) {
	row, err := r.q(ctx).GetDefaultBuyerInvoicePreference(ctx, buyerID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.BuyerPreference{}, false, nil
		}
		return domain.BuyerPreference{}, false, err
	}
	return toBuyerPreference(row), true, nil
}

func (r *BuyerPreferenceRepository) WithDecryptedCarrierValue(
	ctx context.Context, id, buyerID int64, fn func(carrierType, carrierValue string) error,
) error {
	row, err := r.q(ctx).GetBuyerInvoicePreferenceByID(ctx, gen.GetBuyerInvoicePreferenceByIDParams{
		ID:      id,
		BuyerID: buyerID,
	})
	if err != nil {
		return notFound(err, bizcode.InvoiceProfileNotFound)
	}
	if row.CarrierValueCiphertext == nil || row.CarrierType == nil {
		return pkgerrors.NewBusiness(bizcode.InvoiceProfileNotFound, "此常用發票資料不是載具型，沒有載具顯碼")
	}
	plain, err := r.keys.decryptOptional(row.CarrierValueCiphertext)
	if err != nil {
		return err
	}
	return fn(*row.CarrierType, plain)
}

func (r *BuyerPreferenceRepository) ListByBuyer(ctx context.Context, buyerID int64, limit int32) ([]domain.BuyerPreference, error) {
	rows, err := r.q(ctx).ListBuyerInvoicePreferences(ctx, gen.ListBuyerInvoicePreferencesParams{
		BuyerID:  buyerID,
		RowLimit: limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.BuyerPreference, 0, len(rows))
	for _, row := range rows {
		out = append(out, toBuyerPreference(row))
	}
	return out, nil
}

func (r *BuyerPreferenceRepository) Create(
	ctx context.Context, in domain.NewBuyerPreference, now time.Time,
) (domain.BuyerPreference, bool, error) {
	ciphertext, err := r.keys.encryptOptional(in.CarrierValue)
	if err != nil {
		return domain.BuyerPreference{}, false, err
	}
	row, err := r.q(ctx).InsertBuyerInvoicePreference(ctx, gen.InsertBuyerInvoicePreferenceParams{
		ID:                     in.ID,
		BuyerID:                in.BuyerID,
		PreferenceKind:         in.PreferenceKind,
		CarrierType:            snp(in.CarrierType),
		CarrierValueCiphertext: ciphertext,
		CarrierValueHash:       r.keys.hashOptional(in.CarrierValue),
		CarrierValueMask:       snp(in.CarrierMask),
		TaxID:                  snp(in.TaxID),
		TaxTitle:               snp(in.TaxTitle),
		DonationCode:           snp(in.DonationCode),
		Label:                  snp(in.Label),
		IsDefault:              in.IsDefault,
		Now:                    ts(now),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.BuyerPreference{}, false, nil
		}
		return domain.BuyerPreference{}, false, err
	}
	return toBuyerPreference(row), true, nil
}

func (r *BuyerPreferenceRepository) ClearDefault(ctx context.Context, buyerID int64, now time.Time) (int64, error) {
	return r.q(ctx).ClearDefaultBuyerInvoicePreferences(ctx, gen.ClearDefaultBuyerInvoicePreferencesParams{
		Now:     ts(now),
		BuyerID: buyerID,
	})
}

func (r *BuyerPreferenceRepository) SetDefault(ctx context.Context, id, buyerID int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).SetDefaultBuyerInvoicePreference(ctx, gen.SetDefaultBuyerInvoicePreferenceParams{
		Now:     ts(now),
		ID:      id,
		BuyerID: buyerID,
	})
	return rows > 0, err
}

func (r *BuyerPreferenceRepository) Supersede(
	ctx context.Context, id, buyerID, supersededByID int64, now time.Time,
) (bool, error) {
	rows, err := r.q(ctx).SupersedeBuyerInvoicePreference(ctx, gen.SupersedeBuyerInvoicePreferenceParams{
		Now:            tp(now),
		SupersededByID: &supersededByID,
		ID:             id,
		BuyerID:        buyerID,
	})
	return rows > 0, err
}

func (r *BuyerPreferenceRepository) SoftDelete(ctx context.Context, id, buyerID int64, now time.Time) (bool, error) {
	rows, err := r.q(ctx).SoftDeleteBuyerInvoicePreference(ctx, gen.SoftDeleteBuyerInvoicePreferenceParams{
		Now:     tp(now),
		ID:      id,
		BuyerID: buyerID,
	})
	return rows > 0, err
}

func (r *SellerTaxProfileRepository) BumpPendingOrderCounters(ctx context.Context, id, orderAmount int64, now time.Time) error {
	_, err := r.q(ctx).BumpSellerTaxProfilePendingOrderCounters(ctx, gen.BumpSellerTaxProfilePendingOrderCountersParams{
		OrderAmount: orderAmount,
		Now:         ts(now),
		ID:          id,
	})
	return err
}
