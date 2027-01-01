package purge

import (
	"context"
	"log/slog"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func TestEnqueuePurgeRejectsNonPositiveBuyer(t *testing.T) {
	t.Parallel()
	s := New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Parties: unitParties()})
	for _, id := range []int64{0, -1} {
		if err := s.EnqueuePurge(context.Background(), id); err == nil {
			t.Errorf("buyer %d 應該被拒絕", id)
		}
	}
}

func unitParties() retention.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]uuid.UUID, error) { return nil, nil }
	return retention.PartyAccounts{Buyers: none, Stores: none}
}
