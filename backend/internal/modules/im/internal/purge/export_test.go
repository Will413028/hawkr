package purge

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
)

func (s *Service) EraseBatchForTest(ctx context.Context, kind model.PartyKind, id int64) (int, error) {
	return s.eraseBatch(ctx, kind, id)
}
