package run

import (
	"context"
	"errors"
	"io"
	"strconv"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const watchPage = 200

type Watcher struct {
	DB  *db.DB
	Hub *Hub

	Window time.Duration
}

type Delivery struct {
	Cursor     string
	Payload    []byte
	OccurredAt time.Time
}

type loadFunc func(ctx context.Context, after int64) (events []Event, ended bool, err error)

type Stream struct {
	ctx    context.Context
	cancel context.CancelFunc
	sub    *Subscription
	load   loadFunc

	after   int64
	pending []Event
	loaded  bool
	listed  int
	ended   bool
	err     error
}

func NewReplayStream(events []Delivery, tail error) *Stream {
	pending := make([]Event, len(events))
	for i, e := range events {
		pending[i] = Event{Payload: e.Payload, OccurredAt: e.OccurredAt}
		pending[i].Seq, _ = strconv.ParseInt(e.Cursor, 10, 64)
	}
	return &Stream{
		ctx: context.Background(), cancel: func() {}, pending: pending,
		load: func(context.Context, int64) ([]Event, bool, error) { return nil, true, tail },
	}
}

func (s *Stream) Next() (Delivery, error) {
	for s.err == nil {
		if len(s.pending) > 0 {
			e := s.pending[0]
			s.pending = s.pending[1:]
			s.after = e.Seq
			if IsTerminalEvent(e.Type) {
				s.Close()
			}
			return Delivery{Cursor: Cursor(e.Seq), Payload: e.Payload, OccurredAt: e.OccurredAt}, nil
		}
		if s.loaded && s.listed < watchPage {
			if drainedEndedRun(s.ended, s.listed) {
				s.Close()
				break
			}
			select {
			case <-s.ctx.Done():
				s.Close()
				continue
			case <-s.sub.C:
			}
		}
		events, ended, err := s.load(s.ctx, s.after)
		if err != nil {
			if s.ctx.Err() == nil {
				s.err = err
			}
			s.Close()
			break
		}
		s.pending, s.ended, s.listed, s.loaded = events, ended, len(events), true
	}
	return Delivery{}, s.err
}

func (s *Stream) Close() {
	if s.err == nil {
		s.err = io.EOF
	}
	s.pending = nil
	if s.sub != nil {
		s.sub.Close()
	}
	s.cancel()
}

func (w Watcher) Open(ctx context.Context, buyerID int64, runID uuid.UUID, cursor string) (*Stream, error) {
	after, err := parseCursor(cursor)
	if err != nil {
		return nil, err
	}
	q := store.New(w.DB.Conn(ctx))
	r, err := q.GetRunForBuyer(ctx, store.GetRunForBuyerParams{ID: runID, BuyerID: buyerID})
	if err != nil {
		return nil, readRunError(uitext.LocaleFrom(ctx), err)
	}
	if after+1 < r.MinAvailableSeq {
		return nil, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "cursor is older than the retained events").WithReason(apperr.ReasonReplayCursorExpired)
	}
	if after > r.LastEventSeq {
		return nil, apperr.DeveloperOnly(apperr.KindFailedPrecondition, "cursor is ahead of the latest event").WithReason(apperr.ReasonReplayCursorAhead)
	}
	sub, err := w.Hub.Subscribe(uitext.LocaleFrom(ctx), runID)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, w.Window)
	load := func(ctx context.Context, after int64) ([]Event, bool, error) {
		r, err := q.GetRunForBuyer(ctx, store.GetRunForBuyerParams{ID: runID, BuyerID: buyerID})
		if err != nil {
			return nil, false, readRunError(uitext.LocaleFrom(ctx), err)
		}
		rows, err := q.ListRunEventsAfter(ctx, store.ListRunEventsAfterParams{RunID: runID, AfterSeq: after, PageSize: watchPage})
		if err != nil {
			return nil, false, err
		}
		events := make([]Event, len(rows))
		for i, e := range rows {
			events[i] = Event{Seq: e.Seq, Type: e.EventType, Payload: e.Payload, OccurredAt: e.OccurredAt}
		}
		return events, IsTerminal(r.Status), nil
	}
	return &Stream{ctx: ctx, cancel: cancel, sub: sub, load: load, after: after}, nil
}

func readRunError(l uitext.Locale, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ForUser(apperr.KindNotFound, proctext.ErrorRunNotFound(l))
	}
	return err
}

func parseCursor(c string) (int64, error) {
	if c == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(c, 10, 64)
	if err != nil || n < 1 {
		return 0, apperr.DeveloperOnly(apperr.KindInvalidInput, "cursor is not valid").On("cursor")
	}
	return n, nil
}

func drainedEndedRun(endedBeforeList bool, listed int) bool {
	return endedBeforeList && listed < watchPage
}
