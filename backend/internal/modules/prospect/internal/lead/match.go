package lead

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/prospect/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func loadContacts(ctx context.Context, q *store.Queries, prospectID ids.ProspectID) ([]model.ContactPoint, error) {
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

func replaceContacts(ctx context.Context, q *store.Queries, prospectID ids.ProspectID, contacts []model.ContactPoint) error {
	if err := q.ClearProspectContacts(ctx, prospectID); err != nil {
		return err
	}
	return addContacts(ctx, q, prospectID, contacts)
}

func addContacts(ctx context.Context, q *store.Queries, prospectID ids.ProspectID, contacts []model.ContactPoint) error {
	if len(contacts) == 0 {
		return nil
	}
	p := store.AddProspectContactsParams{ProspectID: prospectID.UUID()}
	for _, c := range contacts {
		p.Kinds = append(p.Kinds, string(c.Kind))
		p.Values = append(p.Values, c.Value)
		p.MatchKeys = append(p.MatchKeys, model.ContactMatchKey(c.Kind, c.Value))
		p.Primaries = append(p.Primaries, c.Primary)
	}
	return q.AddProspectContacts(ctx, p)
}

func resolveMatches(ctx context.Context, q *store.Queries, self ids.ProspectID, keys []string, confirmed []ids.ProspectID) ([]ids.ProspectID, error) {
	holders, err := sharedHolders(ctx, q, self, keys)
	if err != nil {
		return nil, err
	}
	matched := make([]ids.ProspectID, 0, len(holders))
	for _, h := range holders {
		if len(matched) == 0 || matched[len(matched)-1] != h.ProspectID {
			matched = append(matched, h.ProspectID)
		}
	}
	for _, id := range matched {
		if !slices.Contains(confirmed, id) {
			return nil, model.NewProspectMatchFound(matched)
		}
	}
	return matched, nil
}

func sharedHolders(ctx context.Context, q *store.Queries, self ids.ProspectID, keys []string) ([]store.SharedKeyHoldersRow, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	return q.SharedKeyHolders(ctx, store.SharedKeyHoldersParams{SelfID: self.UUID(), Keys: keys})
}

func confirmDistinct(ctx context.Context, q *store.Queries, prospectID ids.ProspectID, adminID ids.AdminID, now time.Time, others []ids.ProspectID) error {
	if len(others) == 0 {
		return nil
	}
	return q.ConfirmDistinctProspects(ctx, store.ConfirmDistinctProspectsParams{ProspectID: prospectID.UUID(), AdminID: adminID, Now: now, Others: ids.UUIDs(others)})
}

func taxIDHolder(ctx context.Context, q *store.Queries, self ids.ProspectID, taxID *string) (holder store.LiveProspectByTaxIDRow, ok bool, err error) {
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
