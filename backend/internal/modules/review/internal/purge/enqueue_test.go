package purge

import (
	"context"
	"log/slog"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
)

func TestEnqueuePurgeRejectsNonPositiveBuyer(t *testing.T) {
	t.Parallel()
	s := New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Parties: unitParties()})
	for _, id := range []uuid.UUID{uuid.Nil()} {
		if err := s.EnqueuePurge(context.Background(), ids.From[ids.BuyerID](id)); err == nil {
			t.Errorf("buyer %s 應該被拒絕", id)
		}
	}
}

func unitParties() retention.PartyAccounts {
	none := func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) { return nil, nil }
	buyers := func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) { return nil, nil }
	return retention.PartyAccounts{Buyers: buyers, Stores: none}
}
