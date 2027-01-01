package live

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Streams interface {
	Open(ctx context.Context, kind model.PartyKind, partyID uuid.UUID, id uuid.UUID, max int, ttl time.Duration) error

	Extend(ctx context.Context, streams []Stream, ttl time.Duration) error

	Delete(ctx context.Context, ids []uuid.UUID) error

	DatabaseNow(ctx context.Context) (time.Time, error)
}

type Stream struct {
	ID      uuid.UUID
	Kind    model.PartyKind
	PartyID uuid.UUID
}

type DBStreams struct{ DB *db.DB }

func (d DBStreams) Open(ctx context.Context, kind model.PartyKind, partyID uuid.UUID, id uuid.UUID, max int, ttl time.Duration) error {
	return d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(d.DB.Conn(ctx))
		if err := q.LockPartyStreams(ctx, store.LockPartyStreamsParams{Kind: string(kind), PartyID: partyID}); err != nil {
			return err
		}
		n, err := q.CountLivePartyStreams(ctx, store.CountLivePartyStreamsParams{Kind: string(kind), PartyID: partyID})
		if err != nil {
			return err
		}
		if n >= int64(max) {
			return apperr.ForUser(apperr.KindResourceExhausted, text.ImStreamLimit(uitext.LocaleFrom(ctx))).WithRetryAfter(0)
		}
		return q.InsertPresenceStream(ctx, store.InsertPresenceStreamParams{StreamID: id, Kind: string(kind), PartyID: partyID, TtlMs: ttl.Milliseconds()})
	})
}

func (d DBStreams) Extend(ctx context.Context, streams []Stream, ttl time.Duration) error {
	p := store.ExtendPresenceStreamsParams{TtlMs: ttl.Milliseconds()}
	for _, st := range streams {
		p.Ids, p.Kinds, p.PartyIds = append(p.Ids, st.ID), append(p.Kinds, string(st.Kind)), append(p.PartyIds, st.PartyID)
	}
	_, err := store.New(d.DB.Conn(ctx)).ExtendPresenceStreams(ctx, p)
	return err
}

func (d DBStreams) DatabaseNow(ctx context.Context) (time.Time, error) {
	return store.New(d.DB.Conn(ctx)).DatabaseNow(ctx)
}

func (d DBStreams) Sweep(ctx context.Context) (int64, error) {
	return store.New(d.DB.Conn(ctx)).SweepPresenceStreams(ctx)
}

func (d DBStreams) Delete(ctx context.Context, ids []uuid.UUID) error {
	return store.New(d.DB.Conn(ctx)).DeletePresenceStreams(ctx, ids)
}
