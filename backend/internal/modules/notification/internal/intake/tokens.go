package intake

import (
	"context"
	"fmt"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
)

func (s *Service) deleteAccountTokens(ctx context.Context, accountID uuid.UUID) error {
	if _, err := store.New(s.d.DB.Conn(ctx)).DeleteDeviceTokensByAccount(ctx, accountID); err != nil {
		return fmt.Errorf("刪除帳號 %s 的裝置 token：%w", accountID, err)
	}
	return nil
}
