package intake

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type blockResolver struct {
	registry.Resolver
	buyerPairs     map[[2]ids.BuyerID]bool
	buyerBlocksStr map[[2]uuid.UUID]bool
	strBlocksBuyer map[[2]uuid.UUID]bool
	err            error
}

func (b blockResolver) BuyersBlockedBetween(_ context.Context, x, y ids.BuyerID) (bool, error) {
	return b.buyerPairs[[2]ids.BuyerID{x, y}] || b.buyerPairs[[2]ids.BuyerID{y, x}], b.err
}

func (b blockResolver) BuyerBlocksStore(_ context.Context, buyer ids.BuyerID, store uuid.UUID) (bool, error) {
	return b.buyerBlocksStr[[2]uuid.UUID{buyer.UUID(), store}], b.err
}

func (b blockResolver) StoreBlocksBuyer(_ context.Context, store uuid.UUID, buyer ids.BuyerID) (bool, error) {
	return b.strBlocksBuyer[[2]uuid.UUID{store, buyer.UUID()}], b.err
}

func buyerP(id uuid.UUID) registry.Principal {
	return registry.Principal{Side: model.AudienceBuyer, ID: id}
}
func storeP(id uuid.UUID) registry.Principal {
	return registry.Principal{Side: model.AudienceStore, ID: id}
}

func actors(ps ...registry.Principal) []registry.Actor {
	out := make([]registry.Actor, len(ps))
	for i, p := range ps {
		out[i] = registry.Actor{Principal: p, AccountID: idfixture.Account(idfixture.Number(idfixture.Offset(p.ID, int64(1000))))}
	}
	return out
}

func TestBlockedCoversEveryPairAndDirection(t *testing.T) {
	t.Parallel()
	r := blockResolver{
		buyerPairs:     map[[2]ids.BuyerID]bool{{idfixture.Buyer(1), idfixture.Buyer(2)}: true},
		buyerBlocksStr: map[[2]uuid.UUID]bool{{idfixture.Buyer(3).UUID(), idfixture.Store(30)}: true},
		strBlocksBuyer: map[[2]uuid.UUID]bool{{idfixture.Store(40), idfixture.Buyer(4).UUID()}: true},
	}
	cases := []struct {
		name   string
		self   registry.Principal
		actors []registry.Actor
		want   bool
	}{
		{"買家對買家：收件人封鎖 actor", buyerP(idfixture.Buyer(1).UUID()), actors(buyerP(idfixture.Buyer(2).UUID())), true},
		{"買家對買家：actor 封鎖收件人", buyerP(idfixture.Buyer(2).UUID()), actors(buyerP(idfixture.Buyer(1).UUID())), true},
		{"買家對買家：沒有封鎖", buyerP(idfixture.Buyer(1).UUID()), actors(buyerP(idfixture.Buyer(5).UUID())), false},
		{"收件買家封鎖 actor 店", buyerP(idfixture.Buyer(3).UUID()), actors(storeP(idfixture.Store(30))), true},
		{"actor 店封鎖收件買家", buyerP(idfixture.Buyer(4).UUID()), actors(storeP(idfixture.Store(40))), true},
		{"收件店被 actor 買家封鎖", storeP(idfixture.Store(30)), actors(buyerP(idfixture.Buyer(3).UUID())), true},
		{"收件店封鎖 actor 買家", storeP(idfixture.Store(40)), actors(buyerP(idfixture.Buyer(4).UUID())), true},
		{"買家與店沒有封鎖", buyerP(idfixture.Buyer(3).UUID()), actors(storeP(idfixture.Store(40))), false},
		{"買家號碼與店號碼是兩個空間：買家 30 不是店 30", buyerP(idfixture.Store(30)), actors(storeP(idfixture.Buyer(3).UUID())), false},
		{"店與店沒有封鎖", storeP(idfixture.Store(30)), actors(storeP(idfixture.Store(40))), false},
		{"任一位 actor 有封鎖就略過", buyerP(idfixture.Buyer(1).UUID()), actors(buyerP(idfixture.Buyer(5).UUID()), buyerP(idfixture.Buyer(2).UUID())), true},
		{"沒有 actor", buyerP(idfixture.Buyer(1).UUID()), nil, false},
		{"沒有 Self（參數裡已有帳號的型別）", registry.Principal{}, actors(buyerP(idfixture.Buyer(2).UUID())), false},
	}
	for _, c := range cases {
		got, err := Blocked(context.Background(), r, c.self, c.actors)
		if err != nil || got != c.want {
			t.Errorf("%s：Blocked = %v（%v），預期 %v", c.name, got, err, c.want)
		}
	}
}

func TestBlockedReturnsReadErrorsInsteadOfDelivering(t *testing.T) {
	t.Parallel()
	boom := errors.New("db down")
	got, err := Blocked(context.Background(), blockResolver{err: boom}, buyerP(idfixture.Buyer(1).UUID()), actors(buyerP(idfixture.Buyer(2).UUID())))
	if !errors.Is(err, boom) || got {
		t.Fatalf("Blocked = %v（%v），讀不到封鎖時要回錯誤讓 job 重試，不能當作沒封鎖", got, err)
	}
}
