package stock

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
)

func TestAdjustRejectsInvalidInputBeforeTouchingTheDatabase(t *testing.T) {
	t.Parallel()
	s := New(Deps{})
	sku := uuid.NewV7()
	cases := map[string]struct {
		store int64
		sku   uuid.UUID
		delta int32
	}{
		"no store":       {0, sku, 1},
		"zero delta":     {501, sku, 0},
		"nil sku":        {501, uuid.Nil(), 1},
		"negative store": {-1, sku, 1},
	}
	for name, c := range cases {
		if err := s.Adjust(context.Background(), c.store, c.sku, c.delta, nil); !errors.Is(err, model.ErrInvalidStockInput) {
			t.Errorf("%s: err = %v, want ErrInvalidStockInput", name, err)
		}
	}
}
