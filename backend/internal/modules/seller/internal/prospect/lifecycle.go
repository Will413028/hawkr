package prospect

import (
	"context"
	"errors"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

func (s *Service) Archive(ctx context.Context, in model.ArchiveProspectInput) (model.Prospect, error) {
	if err := model.Positive(in.ProspectID, in.AdminID); err != nil {
		return model.Prospect{}, err
	}
	if in.ExpectedVersion <= 0 {
		return model.Prospect{}, apperr.InvalidInputOn([]string{"ExpectedVersion"}, "必須提供讀取時的版本")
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
			return apperr.FailedPrecondition("已轉成店家的業者不能封存")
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
			return apperr.FailedPrecondition("已轉成店家的業者不需要還原")
		case model.ProspectStatusActive:
		case model.ProspectStatusArchived:
			if row.MergedInto != nil {
				return apperr.FailedPrecondition("已被合併的業者不可還原")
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
		return apperr.InvalidInputOn([]string{"SecondID"}, "不能把業者標記成與自己不是同一家")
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
				return apperr.FailedPrecondition("只有進行中的業者可以標記，業者 %d 不是進行中", row.ProspectID)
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
		return model.Prospect{}, apperr.InvalidInputOn([]string{"LoserID"}, "不能把業者合併進自己")
	}
	if in.WinnerVersion <= 0 {
		return model.Prospect{}, apperr.InvalidInputOn([]string{"WinnerVersion"}, "必須提供贏家讀取時的版本")
	}
	if in.LoserVersion <= 0 {
		return model.Prospect{}, apperr.InvalidInputOn([]string{"LoserVersion"}, "必須提供輸家讀取時的版本")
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
				return apperr.FailedPrecondition("業者 %d 不是進行中，只有進行中的業者可以合併", row.ProspectID)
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
		return model.Prospect{}, apperr.InvalidInputOn([]string{"ExpectedVersion"}, "必須提供讀取時的版本")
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
			return apperr.FailedPrecondition("業者已經轉成店家")
		case model.ProspectStatusArchived:
			return apperr.FailedPrecondition("已封存或被合併的業者不能轉成店家")
		case model.ProspectStatusActive:
		}
		exists, err := q.CurrentStoreExists(ctx, in.StoreID)
		if err != nil {
			return err
		}
		if !exists {
			return apperr.NotFound("店家不存在或已關閉")
		}
		now := s.d.Now().UTC()
		converted, err := q.ConvertProspect(ctx, store.ConvertProspectParams{ProspectID: row.ProspectID, StoreID: &in.StoreID, Now: &now, AdminID: &in.AdminID})
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.FailedPrecondition("業者已經不是進行中")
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
