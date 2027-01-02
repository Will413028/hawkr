package lead

import (
	"cmp"
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) Archive(ctx context.Context, in model.ArchiveProspectInput) (model.Prospect, error) {
	if err := cmp.Or(model.NonNil(in.ProspectID), model.NonNil(in.AdminID)); err != nil {
		return model.Prospect{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Prospect{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
	}
	var out model.Prospect
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := lockOne(ctx, q, in.ProspectID)
		if err != nil {
			return err
		}
		if row.Version != in.ExpectedVersion {
			return errVersionConflict()
		}
		if row.Status == string(model.ProspectStatusConverted) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ConvertedNoArchive())
		}
		if row.Status == string(model.ProspectStatusActive) {
			locked := row
			if row, err = q.ArchiveProspect(ctx, store.ArchiveProspectParams{ProspectID: row.ProspectID, AdminID: &in.AdminID, Now: s.d.Now().UTC()}); err != nil {
				return err
			}
			if err := s.retireImages(ctx, locked); err != nil {
				return err
			}
		}
		out, err = load(ctx, q, row)
		return err
	})
	if err != nil {
		return model.Prospect{}, conflictError(err)
	}
	return out, nil
}

func (s *Service) Restore(ctx context.Context, in model.RestoreProspectInput) (model.Prospect, error) {
	if err := cmp.Or(model.NonNil(in.ProspectID), model.NonNil(in.AdminID)); err != nil {
		return model.Prospect{}, err
	}
	if err := model.NonNil(in.ConfirmedDistinct...); err != nil {
		return model.Prospect{}, err
	}
	var out model.Prospect
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := lockOne(ctx, q, in.ProspectID)
		if err != nil {
			return err
		}
		switch model.ProspectStatus(row.Status) {
		case model.ProspectStatusConverted:
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ConvertedNoRestore())
		case model.ProspectStatusActive:
		case model.ProspectStatusArchived:
			if row.MergedInto != nil {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.MergedNoRestore())
			}
			if holder, held, err := taxIDHolder(ctx, q, row.ProspectID, row.TaxID); err != nil {
				return err
			} else if held {
				return errTaxIDHeld(holder, opRestore)
			}
			contacts, err := loadContacts(ctx, q, row.ProspectID)
			if err != nil {
				return err
			}
			confirmed, err := resolveMatches(ctx, q, row.ProspectID, model.ContactMatchKeys(contacts), in.ConfirmedDistinct)
			if err != nil {
				return err
			}
			now := s.d.Now().UTC()
			if row, err = q.RestoreProspect(ctx, store.RestoreProspectParams{ProspectID: row.ProspectID, AdminID: &in.AdminID, Now: now}); err != nil {
				return err
			}
			if err := confirmDistinct(ctx, q, row.ProspectID, in.AdminID, now, confirmed); err != nil {
				return err
			}
		}
		out, err = load(ctx, q, row)
		return err
	})
	if err != nil {
		return model.Prospect{}, err
	}
	return out, nil
}

func (s *Service) MarkDistinct(ctx context.Context, in model.MarkProspectsDistinctInput) error {
	if err := cmp.Or(model.NonNil(in.FirstID, in.SecondID), model.NonNil(in.AdminID)); err != nil {
		return err
	}
	if in.FirstID == in.SecondID {
		return apperr.ForUser(apperr.KindInvalidInput, text.DistinctSelf()).On("SecondID")
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.LockProspects(ctx, ids.UUIDs([]ids.ProspectID{in.FirstID, in.SecondID}))
		if err != nil {
			return err
		}
		if len(rows) != 2 {
			return errNotFound()
		}
		for _, row := range rows {
			if model.ProspectStatus(row.Status) != model.ProspectStatusActive {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.DistinctActiveOnly(text.DistinctActiveOnlyArgs{Name: row.DisplayName}))
			}
		}
		return q.MarkDistinctPair(ctx, store.MarkDistinctPairParams{FirstID: in.FirstID.UUID(), SecondID: in.SecondID.UUID(), AdminID: in.AdminID, Now: s.d.Now().UTC()})
	})
}

func (s *Service) Merge(ctx context.Context, in model.MergeProspectsInput) (model.Prospect, error) {
	if err := cmp.Or(model.NonNil(in.WinnerID, in.LoserID), model.NonNil(in.AdminID)); err != nil {
		return model.Prospect{}, err
	}
	if in.WinnerID == in.LoserID {
		return model.Prospect{}, apperr.ForUser(apperr.KindInvalidInput, text.MergeSelf()).On("LoserID")
	}
	if in.WinnerVersion <= 0 {
		return model.Prospect{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "winner expected version is required").On("WinnerVersion")
	}
	if in.LoserVersion <= 0 {
		return model.Prospect{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "loser expected version is required").On("LoserVersion")
	}
	var out model.Prospect
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.LockProspects(ctx, ids.UUIDs([]ids.ProspectID{in.WinnerID, in.LoserID}))
		if err != nil {
			return err
		}
		if len(rows) != 2 {
			return errNotFound()
		}
		winner, loser := rows[0], rows[1]
		if winner.ProspectID != in.WinnerID {
			winner, loser = loser, winner
		}
		if winner.Version != in.WinnerVersion || loser.Version != in.LoserVersion {
			return errVersionConflict()
		}
		for _, row := range rows {
			if row.Status != string(model.ProspectStatusActive) {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.MergeActiveOnly(text.MergeActiveOnlyArgs{Name: row.DisplayName}))
			}
		}
		now := s.d.Now().UTC()
		if err := q.UnionProspectContacts(ctx, store.UnionProspectContactsParams{WinnerID: winner.ProspectID.UUID(), LoserID: loser.ProspectID.UUID()}); err != nil {
			return err
		}
		if err := q.EnsureProspectPrimaries(ctx, winner.ProspectID); err != nil {
			return err
		}
		if err := q.ClearProspectContacts(ctx, loser.ProspectID); err != nil {
			return err
		}
		if err := q.RepointDistinctPairs(ctx, store.RepointDistinctPairsParams{WinnerID: winner.ProspectID.UUID(), LoserID: loser.ProspectID.UUID()}); err != nil {
			return err
		}
		if err := q.DeleteDistinctPairsOf(ctx, loser.ProspectID); err != nil {
			return err
		}
		if err := q.CopyProspectCategories(ctx, store.CopyProspectCategoriesParams{WinnerID: winner.ProspectID, LoserID: loser.ProspectID}); err != nil {
			return err
		}
		if err := q.ClearProspectCategories(ctx, loser.ProspectID); err != nil {
			return err
		}
		if err := q.RepointMergedProspects(ctx, store.RepointMergedProspectsParams{WinnerID: &winner.ProspectID, LoserID: &loser.ProspectID}); err != nil {
			return err
		}
		if _, err := q.ArchiveMergedLoser(ctx, store.ArchiveMergedLoserParams{
			WinnerID: &winner.ProspectID, LoserID: loser.ProspectID, AdminID: &in.AdminID, Now: now,
		}); err != nil {
			return err
		}
		if err := s.retireImages(ctx, loser); err != nil {
			return err
		}
		var merged store.ProspectProspect
		if loser.TaxID != nil && winner.TaxID == nil {
			merged, err = q.CarryProspectTaxID(ctx, store.CarryProspectTaxIDParams{TaxID: loser.TaxID, WinnerID: winner.ProspectID, AdminID: &in.AdminID, Now: now})
		} else {
			merged, err = q.TouchProspect(ctx, store.TouchProspectParams{ProspectID: winner.ProspectID, AdminID: &in.AdminID, Now: now})
		}
		if err != nil {
			return err
		}
		out, err = load(ctx, q, merged)
		return err
	})
	if err != nil {
		return model.Prospect{}, conflictError(err)
	}
	return out, nil
}

func (s *Service) Convert(ctx context.Context, in model.ConvertProspectInput) (model.Prospect, error) {
	if err := cmp.Or(model.NonNil(in.ProspectID), model.NonNil(in.AdminID), model.Positive(in.StoreID)); err != nil {
		return model.Prospect{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Prospect{}, apperr.DeveloperOnly(apperr.KindInvalidInput, "expected version is required").On("ExpectedVersion")
	}
	var out model.Prospect
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		row, err := lockOne(ctx, q, in.ProspectID)
		if err != nil {
			return err
		}
		if row.Version != in.ExpectedVersion {
			return errVersionConflict()
		}
		switch model.ProspectStatus(row.Status) {
		case model.ProspectStatusConverted:
			return apperr.ForUser(apperr.KindFailedPrecondition, text.AlreadyConverted())
		case model.ProspectStatusArchived:
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ConvertInactive())
		case model.ProspectStatusActive:
		}
		exists, err := s.d.Stores.CurrentStoreExists(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if !exists {
			return apperr.ForUser(apperr.KindNotFound, text.StoreNotFound())
		}
		now := s.d.Now().UTC()
		converted, err := q.ConvertProspect(ctx, store.ConvertProspectParams{ProspectID: row.ProspectID, StoreID: &in.StoreID, Now: &now, AdminID: &in.AdminID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.NoLongerActive())
		}
		if err != nil {
			return err
		}
		out, err = load(ctx, q, converted)
		return err
	})
	if err != nil {
		return model.Prospect{}, conflictError(err)
	}
	return out, nil
}
