package measure

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/sanction"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/store"
)

func (s *Service) CreateNote(ctx context.Context, in sanction.CreateMeasureNoteInput) (sanction.GovernanceNote, error) {
	if err := sanction.Positive(in.AdminID); err != nil {
		return sanction.GovernanceNote{}, err
	}
	body, err := sanction.NoteBody(in.Body, "Body")
	if err != nil {
		return sanction.GovernanceNote{}, err
	}
	var note sanction.GovernanceNote
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		row, err := store.New(s.d.DB.Conn(ctx)).InsertGovernanceNote(ctx, store.InsertGovernanceNoteParams{
			NoteID: uuid.NewV7(), MeasureID: &in.MeasureID, AdminID: in.AdminID, Body: body, Now: s.now(),
		})
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23503" && pg.ConstraintName == "governance_notes_measure_id_fkey" {
			return errMeasureNotFound(ctx)
		}
		if err != nil {
			return err
		}
		note = sanction.GovernanceNote{ID: row.NoteID, AdminID: row.AdminID, Body: row.Body, CreatedAt: row.CreatedAt}
		return s.audit(ctx, in.AdminID, in.Action, in.MeasureID, map[string]any{"note_id": row.NoteID.String()})
	})
	if err != nil {
		return sanction.GovernanceNote{}, err
	}
	return note, nil
}

func (s *Service) Notes(ctx context.Context, in sanction.MeasureNoteListInput) (sanction.NotePage, error) {
	size, err := pageSize(in.PageSize)
	if err != nil {
		return sanction.NotePage{}, err
	}
	params := store.MeasureNotesParams{MeasureID: &in.MeasureID, PageSize: size + 1}
	if in.After != nil {
		params.AfterCreatedAt, params.AfterID = &in.After.CreatedAt, &in.After.ID
	}
	var page sanction.NotePage
	err = s.d.DB.InReadSnapshot(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if _, err := q.MeasureByID(ctx, in.MeasureID); errors.Is(err, pgx.ErrNoRows) {
			return errMeasureNotFound(ctx)
		} else if err != nil {
			return err
		}
		rows, err := q.MeasureNotes(ctx, params)
		if err != nil {
			return err
		}
		page.Items = make([]sanction.GovernanceNote, len(rows))
		for i, n := range rows {
			page.Items[i] = sanction.GovernanceNote{ID: n.NoteID, AdminID: n.AdminID, Body: n.Body, CreatedAt: n.CreatedAt}
		}
		return nil
	})
	if err != nil {
		return sanction.NotePage{}, err
	}
	if len(page.Items) > int(size) {
		page.Items = page.Items[:size]
		last := page.Items[size-1]
		page.Next = &sanction.NoteCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return page, nil
}
