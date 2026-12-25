package purge

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func (s *Service) EraseBatchForTest(ctx context.Context, kind model.PartyKind, id int64) (int, error) {
	done, err := preservation.Drain(ctx, s.d.DB, s.gate, eraseHolds, batchSize,
		func(ctx context.Context, after uuid.UUID) ([]locked, error) {
			return s.lockBatch(ctx, s.q(ctx), kind, id, after)
		},
		func(m locked) uuid.UUID { return m.id },
		func(ctx context.Context, free, held []locked) (int64, error) {
			return int64(len(free)), s.eraseMessages(ctx, kind, id, free, held)
		})
	return int(done.Cleared), err
}
