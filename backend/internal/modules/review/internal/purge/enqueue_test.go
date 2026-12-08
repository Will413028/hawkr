package purge

import (
	"context"
	"testing"
)

func TestEnqueuePurgeRejectsNonPositiveBuyer(t *testing.T) {
	t.Parallel()
	s := New(Deps{})
	for _, id := range []int64{0, -1} {
		if err := s.EnqueuePurge(context.Background(), id); err == nil {
			t.Errorf("buyer %d 應該被拒絕", id)
		}
	}
}
