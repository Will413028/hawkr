package purge

import (
	"context"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func TestEnqueuePurgeRejectsNonPositiveBuyer(t *testing.T) {
	t.Parallel()
	s := New(Deps{Parties: unitParties()})
	for _, id := range []int64{0, -1} {
		if err := s.EnqueuePurge(context.Background(), id); err == nil {
			t.Errorf("buyer %d 應該被拒絕", id)
		}
	}
}

func unitParties() preservation.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]int64, error) { return nil, nil }
	return preservation.PartyAccounts{Buyers: none, Stores: none}
}
