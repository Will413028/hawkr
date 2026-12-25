package prospect

import (
	"context"
	"errors"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func (s *Service) Archive(ctx context.Context, in model.ArchiveProspectInput) (model.Prospect, error) {
	if err := model.Positive(in.ProspectID, in.AdminID); err != nil {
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
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ProspectConvertedNoArchive())
		}
		if row.Status == string(model.ProspectStatusActive) {
			locked := row
			if row, err = q.ArchiveProspect(ctx, store.ArchiveProspectParams{ProspectID: row.ProspectID, AdminID: &in.AdminID, Now: s.d.Now().UTC()}); err != nil {
				return err
			}
			if err := s.retireImages(ctx, locked); err != nil {
				return err
			}
			if err := events.Publish(ctx, s.d.Events, model.ProspectArchived{
				EventID: uuid.NewV7(), OccurredAt: s.d.Now().UTC(), ProspectID: row.ProspectID,
			}); err != nil {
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
	if err := model.Positive(in.ProspectID, in.AdminID); err != nil {
		return model.Prospect{}, err
	}
	if err := model.Positive(in.ConfirmedDistinct...); err != nil {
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
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ProspectConvertedNoRestore())
		case model.ProspectStatusActive:
		case model.ProspectStatusArchived:
			if row.MergedInto != nil {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.ProspectMergedNoRestore())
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
	if err := model.Positive(in.FirstID, in.SecondID, in.AdminID); err != nil {
		return err
	}
	if in.FirstID == in.SecondID {
		return apperr.ForUser(apperr.KindInvalidInput, text.ProspectDistinctSelf()).On("SecondID")
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.LockProspects(ctx, []int64{in.FirstID, in.SecondID})
		if err != nil {
			return err
		}
		if len(rows) != 2 {
			return errNotFound()
		}
		for _, row := range rows {
			if model.ProspectStatus(row.Status) != model.ProspectStatusActive {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.ProspectDistinctActiveOnly(text.ProspectDistinctActiveOnlyArgs{Id: int(row.ProspectID)}))
			}
		}
		return q.MarkDistinctPair(ctx, store.MarkDistinctPairParams{FirstID: in.FirstID, SecondID: in.SecondID, AdminID: in.AdminID, Now: s.d.Now().UTC()})
	})
}

func (s *Service) Merge(ctx context.Context, in model.MergeProspectsInput) (model.Prospect, error) {
	if err := model.Positive(in.WinnerID, in.LoserID, in.AdminID); err != nil {
		return model.Prospect{}, err
	}
	if in.WinnerID == in.LoserID {
		return model.Prospect{}, apperr.ForUser(apperr.KindInvalidInput, text.ProspectMergeSelf()).On("LoserID")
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
		rows, err := q.LockProspects(ctx, []int64{in.WinnerID, in.LoserID})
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
				return apperr.ForUser(apperr.KindFailedPrecondition, text.ProspectMergeActiveOnly(text.ProspectMergeActiveOnlyArgs{Id: int(row.ProspectID)}))
			}
		}
		now := s.d.Now().UTC()
		if err := q.UnionProspectContacts(ctx, store.UnionProspectContactsParams{WinnerID: winner.ProspectID, LoserID: loser.ProspectID}); err != nil {
			return err
		}
		if err := q.EnsureProspectPrimaries(ctx, winner.ProspectID); err != nil {
			return err
		}
		if err := q.ClearProspectContacts(ctx, loser.ProspectID); err != nil {
			return err
		}
		if err := q.RepointDistinctPairs(ctx, store.RepointDistinctPairsParams{WinnerID: winner.ProspectID, LoserID: loser.ProspectID}); err != nil {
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
		if err := events.Publish(ctx, s.d.Events, model.ProspectMerged{
			EventID: uuid.NewV7(), OccurredAt: now, SourceProspectID: loser.ProspectID, TargetProspectID: winner.ProspectID,
		}); err != nil {
			return err
		}
		var merged store.SellerProspect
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
	if err := model.Positive(in.ProspectID, in.StoreID, in.AdminID); err != nil {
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
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ProspectAlreadyConverted())
		case model.ProspectStatusArchived:
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ProspectConvertInactive())
		case model.ProspectStatusActive:
		}
		exists, err := q.CurrentStoreExists(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if !exists {
			return apperr.ForUser(apperr.KindNotFound, text.ProspectStoreNotFound())
		}
		now := s.d.Now().UTC()
		converted, err := q.ConvertProspect(ctx, store.ConvertProspectParams{ProspectID: row.ProspectID, StoreID: &in.StoreID, Now: &now, AdminID: &in.AdminID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.ProspectNoLongerActive())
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
