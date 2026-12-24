package kyc

import "context"

func (s *Service) RehashBatchForTest(ctx context.Context, keyID string, after *int64) (applications, stores int, last int64, err error) {
	return s.rehashBatchFor(ctx, keyID, after)
}

func NewForRehashTest(d Deps) *Service { return &Service{d: d, p: protector{mac: d.MAC}} }
