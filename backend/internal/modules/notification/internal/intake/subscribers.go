package intake

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
)

func (s *Service) PurgeTokensOnAccountDeleted(ctx context.Context, e identity.AccountDeleted) error {
	return s.deleteAccountTokens(ctx, e.AccountID)
}
