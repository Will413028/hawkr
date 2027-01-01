package kyc

import (
	"context"
	"uuid"
)

func (s *Service) RehashBatchForTest(ctx context.Context, keyID string, after *uuid.UUID) (applications, stores int, last uuid.UUID, err error) {
	return s.rehashBatchFor(ctx, keyID, after)
}

func NewForRehashTest(d Deps) *Service { return &Service{d: d, p: protector{mac: d.MAC}} }
