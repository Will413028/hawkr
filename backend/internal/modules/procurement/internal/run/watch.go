package run

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"uuid"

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

func (w Watcher) Watch(ctx context.Context, buyerID int64, runID uuid.UUID, cursor string, send func(Event) error) error {
	after, err := parseCursor(cursor)
	if err != nil {
		return err
	}
	q := store.New(w.DB.Conn(ctx))
	r, err := q.GetRunForBuyer(ctx, store.GetRunForBuyerParams{ID: runID, BuyerID: buyerID})
	if err != nil {
		return readRunError(uitext.LocaleFrom(ctx), err)
	}
	if after+1 < r.MinAvailableSeq {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "cursor is older than the retained events").WithReason(apperr.ReasonReplayCursorExpired)
	}
	if after > r.LastEventSeq {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "cursor is ahead of the latest event").WithReason(apperr.ReasonReplayCursorAhead)
	}
	sub, err := w.Hub.Subscribe(uitext.LocaleFrom(ctx), runID)
	if err != nil {
		return err
	}
	defer sub.Close()

	ctx, cancel := context.WithTimeout(ctx, w.Window)
	defer cancel()
	for {
		r, err := q.GetRunForBuyer(ctx, store.GetRunForBuyerParams{ID: runID, BuyerID: buyerID})
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return readRunError(uitext.LocaleFrom(ctx), err)
		}
		ended := IsTerminal(r.Status)
		events, err := q.ListRunEventsAfter(ctx, store.ListRunEventsAfterParams{RunID: runID, AfterSeq: after, PageSize: watchPage})
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		for _, e := range events {
			if err := send(Event{Seq: e.Seq, Type: e.EventType, Payload: e.Payload, OccurredAt: e.OccurredAt}); err != nil {
				return err
			}
			after = e.Seq
			if IsTerminalEvent(e.EventType) {
				return nil
			}
		}
		if len(events) == watchPage {
			continue
		}
		if drainedEndedRun(ended, len(events)) {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-sub.C:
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
