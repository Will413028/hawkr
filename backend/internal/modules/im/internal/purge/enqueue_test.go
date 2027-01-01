package purge

import (
	"context"
	"log/slog"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
)

func TestEnqueueEraseRejectsInvalidParties(t *testing.T) {
	t.Parallel()
	s := New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Parties: unitParties()})
	for _, c := range []struct {
		kind model.PartyKind
		id   int64
	}{{model.PartyBuyer, 0}, {model.PartyStore, -1}, {model.PartyKind("OTHER"), 5}, {model.PartyKind(""), 5}} {
		if err := s.EnqueueErase(context.Background(), c.kind, c.id); err == nil {
			t.Errorf("%q/%d 應該被拒絕", c.kind, c.id)
		}
	}
}

func unitParties() retention.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]uuid.UUID, error) { return nil, nil }
	return retention.PartyAccounts{Buyers: none, Stores: none}
}
