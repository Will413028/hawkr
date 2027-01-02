package purge

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func (s *Service) EraseBatchForTest(ctx context.Context, party model.PartyRef) (int, error) {
	done, err := retention.Drain(ctx, s.d.DB, s.gate, eraseHolds, batchSize,
		func(ctx context.Context, after uuid.UUID) ([]locked, error) {
			return s.lockBatch(ctx, s.q(ctx), party, after)
		},
		func(m locked) uuid.UUID { return m.id },
		func(ctx context.Context, free, held []locked) (int64, error) {
			return int64(len(free)), s.eraseMessages(ctx, party, free, held)
		})
	return int(done.Cleared), err
}
