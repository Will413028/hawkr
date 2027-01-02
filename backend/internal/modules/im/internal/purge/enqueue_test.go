package purge

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
)

func TestEnqueueEraseRejectsInvalidParties(t *testing.T) {
	t.Parallel()
	s := New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Parties: unitParties()})
	for _, c := range []struct {
		kind model.PartyKind
		id   ids.StoreID
	}{{model.PartyBuyer, ids.StoreID{}}, {model.PartyKind("OTHER"), idfixture.Store(5)}, {model.PartyKind(""), idfixture.Store(5)}} {
		if err := s.EnqueueErase(context.Background(), c.kind, c.id.UUID()); err == nil {
			t.Errorf("%q/%s 應該被拒絕", c.kind, c.id)
		}
	}
}

func unitParties() retention.PartyAccounts {
	none := func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) { return nil, nil }
	buyers := func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) { return nil, nil }
	return retention.PartyAccounts{Buyers: buyers, Stores: none}
}
