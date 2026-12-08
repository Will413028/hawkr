package audit

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
)

const replayDeleteBatch = 500

func (m *Module) DeleteEndedSessionReplays(ctx context.Context) (int64, error) {
	now := m.d.Now()
	var total int64
	for {
		n, err := m.q(ctx).DeleteEndedSessionReplays(ctx, store.DeleteEndedSessionReplaysParams{Now: now, IdleSince: model.IdleSince(now), Batch: replayDeleteBatch})
		if err != nil {
			return total, fmt.Errorf("delegation：刪除已結束 session 的重送回應：%w", err)
		}
		total += n
		if n < replayDeleteBatch {
			return total, nil
		}
		if err := ctx.Err(); err != nil {
			return total, err
		}
	}
}
