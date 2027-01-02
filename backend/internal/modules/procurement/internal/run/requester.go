package run

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
)

func (l Ledger) StopIfRequesterClosed(ctx context.Context, runID ids.AgentRunID) (bool, error) {
	var stopped bool
	err := l.DB.InTx(ctx, func(ctx context.Context) error {
		stopped = false
		r, err := l.lockRun(ctx, runID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			return nil
		}
		if err != nil {
			return err
		}
		closed, err := store.New(l.DB.Conn(ctx)).RequesterClosed(ctx, r.BuyerID.UUID())
		if err != nil {
			return fmt.Errorf("run：讀取買家 %s 是否已離開：%w", r.BuyerID, err)
		}
		if !closed {
			return nil
		}
		stopped = true
		if IsTerminal(r.Status) {
			return nil
		}
		if r.Status != StatusCancelRequested {
			if _, err := l.Transition(ctx, runID, StatusCancelRequested, ""); err != nil {
				return err
			}
		}
		_, err = l.Transition(ctx, runID, StatusCancelled, "")
		return err
	})
	return stopped, err
}
