package run

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
)

func (l Ledger) FailAndRefund(ctx context.Context, runID ids.AgentRunID, reason string) (store.ProcurementAgentRun, error) {
	var out store.ProcurementAgentRun
	err := l.DB.InTx(ctx, func(ctx context.Context) error {
		r, err := l.Transition(ctx, runID, StatusFailed, reason)
		if err != nil {
			return err
		}
		out = r
		if r.QuotaPeriodStart == nil {
			return nil
		}
		if _, err := store.New(l.DB.Conn(ctx)).RefundUsage(ctx, store.RefundUsageParams{BuyerID: r.BuyerID, PeriodStart: *r.QuotaPeriodStart, Now: l.Now()}); err != nil {
			return fmt.Errorf("run：退回額度：%w", err)
		}
		return nil
	})
	return out, err
}
