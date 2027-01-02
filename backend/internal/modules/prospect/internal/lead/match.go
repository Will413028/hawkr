package lead

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func loadContacts(ctx context.Context, q *store.Queries, prospectID uuid.UUID) ([]model.ContactPoint, error) {
	rows, err := q.ProspectContacts(ctx, prospectID)
	if err != nil {
		return nil, err
	}
	out := make([]model.ContactPoint, len(rows))
	for i, r := range rows {
		out[i] = model.ContactPoint{Kind: model.ContactKind(r.Kind), Value: r.Value, Primary: r.IsPrimary}
	}
	return out, nil
}

func replaceContacts(ctx context.Context, q *store.Queries, prospectID uuid.UUID, contacts []model.ContactPoint) error {
	if err := q.ClearProspectContacts(ctx, prospectID); err != nil {
		return err
	}
	return addContacts(ctx, q, prospectID, contacts)
}

func addContacts(ctx context.Context, q *store.Queries, prospectID uuid.UUID, contacts []model.ContactPoint) error {
	if len(contacts) == 0 {
		return nil
	}
	p := store.AddProspectContactsParams{ProspectID: prospectID}
	for _, c := range contacts {
		p.Kinds = append(p.Kinds, string(c.Kind))
		p.Values = append(p.Values, c.Value)
		p.MatchKeys = append(p.MatchKeys, model.ContactMatchKey(c.Kind, c.Value))
		p.Primaries = append(p.Primaries, c.Primary)
	}
	return q.AddProspectContacts(ctx, p)
}

func resolveMatches(ctx context.Context, q *store.Queries, self uuid.UUID, keys []string, confirmed []uuid.UUID) ([]uuid.UUID, error) {
	holders, err := sharedHolders(ctx, q, self, keys)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(holders))
	for _, h := range holders {
		if len(ids) == 0 || ids[len(ids)-1] != h.ProspectID {
			ids = append(ids, h.ProspectID)
		}
	}
	for _, id := range ids {
		if !slices.Contains(confirmed, id) {
			return nil, model.NewProspectMatchFound(ids)
		}
	}
	return ids, nil
}

func sharedHolders(ctx context.Context, q *store.Queries, self uuid.UUID, keys []string) ([]store.SharedKeyHoldersRow, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	return q.SharedKeyHolders(ctx, store.SharedKeyHoldersParams{SelfID: self, Keys: keys})
}

func confirmDistinct(ctx context.Context, q *store.Queries, prospectID uuid.UUID, adminID ids.AdminID, now time.Time, others []uuid.UUID) error {
	if len(others) == 0 {
		return nil
	}
	return q.ConfirmDistinctProspects(ctx, store.ConfirmDistinctProspectsParams{ProspectID: prospectID, AdminID: adminID, Now: now, Others: others})
}

func taxIDHolder(ctx context.Context, q *store.Queries, self uuid.UUID, taxID *string) (holder store.LiveProspectByTaxIDRow, ok bool, err error) {
	if taxID == nil {
		return store.LiveProspectByTaxIDRow{}, false, nil
	}
	if _, inTx := db.TxFrom(ctx); inTx {
		if err := q.LockProspectTaxID(ctx, *taxID); err != nil {
			return store.LiveProspectByTaxIDRow{}, false, err
		}
	}
	holder, err = q.LiveProspectByTaxID(ctx, taxID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return store.LiveProspectByTaxIDRow{}, false, nil
	case err != nil:
		return store.LiveProspectByTaxIDRow{}, false, err
	}
	return holder, holder.ProspectID != self, nil
}

type taxIDOp int

const (
	opCreate taxIDOp = iota
	opUpdate
	opRestore
)

func errTaxIDHeld(holder store.LiveProspectByTaxIDRow, op taxIDOp) error {
	id := holder.ProspectID.String()
	var e *apperr.Error
	switch {
	case op == opCreate:
		e = apperr.DeveloperOnly(apperr.KindAlreadyExists, fmt.Sprintf("tax id is held by prospect %s", holder.ProspectID))
	case op == opRestore:
		e = apperr.DeveloperOnly(apperr.KindFailedPrecondition, fmt.Sprintf("tax id is held by prospect %s, restoring is not needed if it is the same business", holder.ProspectID))
	case model.ProspectStatus(holder.Status) == model.ProspectStatusConverted:
		e = apperr.DeveloperOnly(apperr.KindFailedPrecondition, fmt.Sprintf("tax id is held by converted prospect %s, archive this one if it is the same business", holder.ProspectID))
	default:
		e = apperr.DeveloperOnly(apperr.KindFailedPrecondition, fmt.Sprintf("tax id is held by prospect %s, merge them", holder.ProspectID))
	}
	return e.WithReason(apperr.ReasonProspectTaxIDHeld).WithMetadata("prospectIds", id)
}
