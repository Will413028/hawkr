package purge

import (
	"context"
	"log/slog"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/platform/retention"

	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
)

func TestParsePartyRejectsInvalidParties(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		kind model.PartyKind
		id   uuid.UUID
	}{{model.PartyBuyer, uuid.Nil()}, {model.PartyStore, uuid.Nil()}, {model.PartyKind("OTHER"), idfixture.Store(5).UUID()}, {model.PartyKind(""), idfixture.Store(5).UUID()}} {
		if party, err := ParseParty(c.kind, c.id); err == nil || !party.IsZero() {
			t.Errorf("%q/%s 應該被拒絕，得到 %s、%v", c.kind, c.id, party, err)
		}
	}
	for kind, want := range map[model.PartyKind]model.PartyRef{model.PartyBuyer: model.BuyerRef(idfixture.Buyer(5)), model.PartyStore: model.StoreRef(idfixture.Store(5))} {
		if got, err := ParseParty(kind, want.ID()); err != nil || got != want {
			t.Errorf("%s = %s、%v，預期 %s", kind, got, err, want)
		}
	}
}

func TestEraseRejectsTheEmptyParty(t *testing.T) {
	t.Parallel()
	s := New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, Parties: unitParties()})
	if err := s.EnqueueErase(context.Background(), model.PartyRef{}); err == nil {
		t.Error("沒有身分不能排入清除")
	}
	if err := s.Erase(context.Background(), model.PartyRef{}); err == nil {
		t.Error("沒有身分不能清除")
	}
}

func unitParties() retention.PartyAccounts {
	none := func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) { return nil, nil }
	buyers := func(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) { return nil, nil }
	return retention.PartyAccounts{Buyers: buyers, Stores: none}
}
