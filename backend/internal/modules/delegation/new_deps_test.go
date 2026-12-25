package delegation

import (
	"context"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
)

func TestNewFailsAtConstructionWithoutEventsOrIDs(t *testing.T) {
	full := func() Deps {
		return Deps{Seller: &seller.Module{}, Social: &social.Module{}, Events: events.NewBus(), NewID: uuid.NewV7, StoreAccounts: unitParties().Stores}
	}
	for name, mutate := range map[string]func(*Deps){
		"Events": func(d *Deps) { d.Events = nil },
		"NewID":  func(d *Deps) { d.NewID = nil },
	} {
		d := full()
		mutate(&d)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("缺 %s 時 New 要在建構時 panic，不能等到第一次結束代行", name)
				}
			}()
			New(d)
		}()
	}
	if New(full()) == nil {
		t.Fatal("依賴齊全時 New 要成功")
	}
}

func unitParties() preservation.PartyAccounts {
	none := func(context.Context, []int64) (map[int64]int64, error) { return nil, nil }
	return preservation.PartyAccounts{Buyers: none, Stores: none}
}
