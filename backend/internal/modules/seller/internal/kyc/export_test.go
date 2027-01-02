package kyc

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) RehashBatchForTest(ctx context.Context, keyID string, after *ids.StoreID) (applications, stores int, last ids.StoreID, err error) {
	return s.rehashBatchFor(ctx, keyID, after)
}

func NewForRehashTest(d Deps) *Service { return &Service{d: d, p: protector{mac: d.MAC}} }
