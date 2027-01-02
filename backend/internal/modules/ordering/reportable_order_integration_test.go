//go:build integration

package ordering

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestReportableOrderIsTheReportersOwnOrderOfThatStoreHoldingTheProduct(t *testing.T) {
	seed, reads := newReadSeed(t)
	product, other := ids.New[ids.ProductID](uuid.NewV7), ids.New[ids.ProductID](uuid.NewV7)
	mine := seed.order(orderSpec{buyer: idfixture.Buyer(1), store: idfixture.Store(10), payable: 120, status: StatusCompleted})
	seed.item(mine.id, product)
	check := func(buyer ids.BuyerID, store ids.StoreID, productID *ids.ProductID, no string) error {
		return seed.d.InTx(context.Background(), func(ctx context.Context) error {
			return reads.ReportableOrder(ctx, buyer, store, productID, no)
		})
	}

	if err := check(idfixture.Buyer(1), idfixture.Store(10), &product, mine.no); err != nil {
		t.Fatalf("檢舉商品附自己含該商品的訂單：%v", err)
	}
	if err := check(idfixture.Buyer(1), idfixture.Store(10), nil, mine.no); err != nil {
		t.Fatalf("檢舉店家附自己在該店的訂單：%v", err)
	}

	var first string
	for name, err := range map[string]error{
		"別人的訂單":   check(idfixture.Buyer(2), idfixture.Store(10), &product, mine.no),
		"別家店的訂單":  check(idfixture.Buyer(1), idfixture.Store(11), &product, mine.no),
		"不含該商品":   check(idfixture.Buyer(1), idfixture.Store(10), &other, mine.no),
		"不存在的訂單":  check(idfixture.Buyer(1), idfixture.Store(10), &product, "OREAD99999999"),
		"沒有訂單編號":  check(idfixture.Buyer(1), idfixture.Store(10), nil, ""),
		"店家檢舉別人的": check(idfixture.Buyer(2), idfixture.Store(10), nil, mine.no),
	} {
		if !errors.Is(err, ErrOrderNotFound) || apperr.KindOf(err) != apperr.KindNotFound {
			t.Errorf("%s：err = %v，要找不到訂單", name, err)
			continue
		}
		if first == "" {
			first = err.Error()
		}
		if err.Error() != first {
			t.Errorf("%s 的錯誤與其他情況不同：%q、%q", name, err.Error(), first)
		}
	}
}
