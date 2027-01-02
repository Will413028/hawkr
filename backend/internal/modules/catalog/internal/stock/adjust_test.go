package stock

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAdjustRejectsInvalidInputBeforeTouchingTheDatabase(t *testing.T) {
	t.Parallel()
	s := New(Deps{})
	sku := ids.New[ids.SkuID](uuid.NewV7)
	cases := map[string]struct {
		store ids.StoreID
		sku   ids.SkuID
		delta int32
	}{
		"no store":   {ids.StoreID{}, sku, 1},
		"zero delta": {idfixture.Store(501), sku, 0},
		"nil sku":    {idfixture.Store(501), ids.SkuID{}, 1},
	}
	for name, c := range cases {
		if err := s.Adjust(context.Background(), c.store, c.sku, c.delta, nil); !errors.Is(err, model.ErrInvalidStockInput) {
			t.Errorf("%s: err = %v, want ErrInvalidStockInput", name, err)
		}
	}
}
