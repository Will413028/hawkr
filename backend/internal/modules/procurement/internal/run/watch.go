package run

import (
	"context"
	"errors"
	"iter"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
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

func (w Watcher) Open(ctx context.Context, buyerID ids.BuyerID, runID ids.AgentRunID, cursor string) (iter.Seq2[Delivery, error], error) {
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
	return follow(ctx, w.Hub, runID, w.Window, after, load), nil
}

func follow(ctx context.Context, hub *Hub, runID ids.AgentRunID, window time.Duration, after int64, load loadFunc) iter.Seq2[Delivery, error] {
	return func(yield func(Delivery, error) bool) {
		sub, err := hub.Subscribe(uitext.LocaleFrom(ctx), runID)
		if err != nil {
			yield(Delivery{}, err)
			return
		}
		defer sub.Close()
		ctx, cancel := context.WithTimeout(ctx, window)
		defer cancel()
		last := after
		for {
			events, ended, err := load(ctx, last)
			if err != nil {
				if ctx.Err() == nil {
					sub.Close()
					yield(Delivery{}, err)
				}
				return
			}
			for _, e := range events {
				last = e.Seq
				terminal := IsTerminalEvent(e.Type)
				if terminal {
					sub.Close()
				}
				if !yield(Delivery{Cursor: Cursor(e.Seq), Payload: e.Payload, OccurredAt: e.OccurredAt}, nil) || terminal {
					return
				}
			}
			if drainedEndedRun(ended, len(events)) {
				return
			}
			if len(events) < watchPage {
				select {
				case <-ctx.Done():
					return
				case <-sub.C:
				}
			}
		}
	}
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
