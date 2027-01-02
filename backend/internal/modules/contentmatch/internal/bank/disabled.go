package bank

import (
	"context"
	"errors"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) HitScope(ctx context.Context, entryID uuid.UUID, fallback []ids.AccountID) ([]ids.AccountID, error) {
	row, err := s.queries(ctx).BankEntryByID(ctx, entryID)
	var accounts []ids.AccountID
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		accounts = slices.Clone(fallback)
	case err != nil:
		return nil, err
	default:
		accounts = append([]ids.AccountID{row.OwnerAccountID}, row.LinkedAccountIds...)
	}
	slices.SortFunc(accounts, ids.AccountID.Compare)
	return slices.Compact(accounts), nil
}

func sample(row store.EnabledEntriesOfAccountsRow) model.Sample {
	return model.Sample{
		ID: row.ID, MeasureID: row.MeasureID, ContentKind: contentkind.Kind(row.ContentKind), ContentID: row.ContentID,
		OwnerAccountID: row.OwnerAccountID, Fingerprint: fingerprint(row.PdqHash), SnapshotID: row.SnapshotID, AssetID: row.AssetID,
	}
}

func (s *Service) EnabledSamplesOfAccounts(ctx context.Context, accountIDs []ids.AccountID) ([]model.Sample, error) {
	rows, err := s.queries(ctx).EnabledEntriesOfAccounts(ctx, ids.UUIDs(accountIDs))
	if err != nil {
		return nil, err
	}
	samples := make([]model.Sample, len(rows))
	for i, row := range rows {
		samples[i] = sample(row)
	}
	return samples, nil
}

func (s *Service) SamplesDisabledBy(ctx context.Context, correctionID uuid.UUID) ([]model.Sample, error) {
	rows, err := s.queries(ctx).EntriesDisabledByCorrection(ctx, correctionID)
	if err != nil {
		return nil, err
	}
	samples := make([]model.Sample, len(rows))
	for i, row := range rows {
		samples[i] = sample(store.EnabledEntriesOfAccountsRow(row))
	}
	return samples, nil
}

func (s *Service) SampleIDsOfMeasures(ctx context.Context, measureIDs []uuid.UUID) ([]uuid.UUID, error) {
	return s.queries(ctx).EntryIDsOfMeasures(ctx, measureIDs)
}

func (s *Service) DisableSamples(ctx context.Context, ids []uuid.UUID, correctionID uuid.UUID) (int64, error) {
	if err := requireWrite(ctx); err != nil {
		return 0, err
	}
	return s.queries(ctx).DisableBankEntries(ctx, store.DisableBankEntriesParams{At: s.now().UTC(), CorrectionID: correctionID, Ids: ids})
}

func (s *Service) EnableSamples(ctx context.Context, correctionID uuid.UUID) ([]uuid.UUID, error) {
	if err := requireWrite(ctx); err != nil {
		return nil, err
	}
	measureIDs, err := s.queries(ctx).EnableBankEntries(ctx, correctionID)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(measureIDs, uuid.UUID.Compare)
	return slices.Compact(measureIDs), nil
}

func (s *Service) RecordClearance(ctx context.Context, in model.Clearance) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	if in.ID == uuid.Nil() || len(in.AccountIDs) == 0 || in.AdminID.IsZero() {
		return errors.New("contentmatch: invalid image clearance")
	}
	return s.queries(ctx).InsertImageClearance(ctx, store.InsertImageClearanceParams{
		ID: in.ID, PdqHash: in.Basis[:], AccountIds: in.AccountIDs, AdminID: in.AdminID, CreatedAt: s.now().UTC(),
	})
}

func (s *Service) WithdrawClearance(ctx context.Context, id uuid.UUID, adminID ids.AdminID) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	_, err := s.queries(ctx).WithdrawImageClearance(ctx, store.WithdrawImageClearanceParams{At: s.now().UTC(), AdminID: adminID.UUID(), ID: id})
	return err
}

func (s *Service) PriorClearances(ctx context.Context, accountID ids.AccountID) ([]model.PriorClearance, error) {
	rows, err := s.queries(ctx).ImageClearancesOfAccount(ctx, accountID.UUID())
	if err != nil {
		return nil, err
	}
	out := make([]model.PriorClearance, len(rows))
	for i, row := range rows {
		out[i] = model.PriorClearance{Basis: fingerprint(row.PdqHash), CreatedAt: row.CreatedAt}
	}
	return out, nil
}

func (s *Service) ContentsAffectedBy(ctx context.Context, entryIDs []uuid.UUID, after contentkind.ContentRef, limit int32) ([]contentkind.ContentRef, error) {
	rows, err := s.queries(ctx).ContentsAffectedByEntries(ctx, store.ContentsAffectedByEntriesParams{EntryIds: entryIDs, AfterKind: string(after.Kind), AfterID: after.ID, PageSize: limit})
	if err != nil {
		return nil, err
	}
	refs := make([]contentkind.ContentRef, len(rows))
	for i, row := range rows {
		refs[i] = contentkind.ContentRef{Kind: contentkind.Kind(row.ContentKind), ID: row.ContentID}
	}
	return refs, nil
}

func (s *Service) DisabledSamplesOfContent(ctx context.Context, measureID uuid.UUID, ref contentkind.ContentRef) ([]model.Sample, error) {
	rows, err := s.queries(ctx).DisabledEntriesOfContent(ctx, store.DisabledEntriesOfContentParams{MeasureID: measureID, ContentKind: string(ref.Kind), ContentID: ref.ID})
	if err != nil {
		return nil, err
	}
	samples := make([]model.Sample, len(rows))
	for i, row := range rows {
		samples[i] = sample(store.EnabledEntriesOfAccountsRow(row))
	}
	return samples, nil
}
