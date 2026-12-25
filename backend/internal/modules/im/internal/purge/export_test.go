package purge

import (
	"context"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
)

func (s *Service) EraseBatchForTest(ctx context.Context, kind model.PartyKind, id int64) (int, error) {
	_, n, _, err := s.eraseBatch(ctx, kind, id, uuid.UUID{})
	return n, err
}
