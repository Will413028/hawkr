package restock

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestInvalidRestockInputsAreRejectedBeforeDatabaseAccess(t *testing.T) {
	service := New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Now: time.Now})
	ctx := context.Background()
	valid, nilID := ids.New[ids.ProductID](uuid.NewV7), ids.ProductID{}
	validSKU, nilSKU := ids.New[ids.SkuID](uuid.NewV7), ids.SkuID{}
	tooMany := make([]ids.ProductID, model.MaxRestockBatch+1)
	for i := range tooMany {
		tooMany[i] = ids.New[ids.ProductID](uuid.NewV7)
	}
	cases := map[string]func() error{
		"subscribe product": func() error { return service.Subscribe(ctx, idfixture.Buyer(1), nilID, validSKU) },
		"subscribe sku":     func() error { return service.Subscribe(ctx, idfixture.Buyer(1), valid, nilSKU) },
		"subscribe buyer":   func() error { return service.Subscribe(ctx, ids.BuyerID{}, valid, validSKU) },
		"unsubscribe sku":   func() error { return service.Unsubscribe(ctx, idfixture.Buyer(1), nilSKU) },
		"unsubscribe buyer": func() error { return service.Unsubscribe(ctx, ids.BuyerID{}, validSKU) },
		"batch buyer":       func() error { _, err := service.BatchCheck(ctx, ids.BuyerID{}, nil); return err },
		"batch nil id": func() error {
			_, err := service.BatchCheck(ctx, idfixture.Buyer(1), []ids.ProductID{valid, nilID})
			return err
		},
		"batch too large": func() error { _, err := service.BatchCheck(ctx, idfixture.Buyer(1), tooMany); return err },
		"list buyer":      func() error { _, err := service.List(ctx, model.RestockListInput{}); return err },
		"list cursor": func() error {
			_, err := service.List(ctx, model.RestockListInput{BuyerID: idfixture.Buyer(1), After: &model.RestockCursor{Time: time.Now()}})
			return err
		},
		"enqueue buyer purge": func() error { return service.EnqueueBuyerPurge(ctx, ids.BuyerID{}) },
		"purge buyer":         func() error { return service.PurgeBuyer(ctx, ids.BuyerID{}) },
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			if err := call(); apperr.KindOf(err) != apperr.KindInvalidInput {
				t.Fatalf("err=%v, want invalid input", err)
			}
		})
	}
}
