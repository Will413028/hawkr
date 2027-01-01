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
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestInvalidRestockInputsAreRejectedBeforeDatabaseAccess(t *testing.T) {
	service := New(Deps{Logger: slog.New(slog.DiscardHandler), Preservation: &preservation.Module{}, DB: &db.DB{}, Now: time.Now})
	ctx := context.Background()
	valid, nilID := uuid.NewV7(), uuid.Nil()
	tooMany := make([]uuid.UUID, model.MaxRestockBatch+1)
	for i := range tooMany {
		tooMany[i] = uuid.NewV7()
	}
	cases := map[string]func() error{
		"subscribe product": func() error { return service.Subscribe(ctx, idfixture.Buyer(1), nilID, valid) },
		"subscribe sku":     func() error { return service.Subscribe(ctx, idfixture.Buyer(1), valid, nilID) },
		"subscribe buyer":   func() error { return service.Subscribe(ctx, idfixture.Buyer(0), valid, valid) },
		"unsubscribe sku":   func() error { return service.Unsubscribe(ctx, idfixture.Buyer(1), nilID) },
		"unsubscribe buyer": func() error { return service.Unsubscribe(ctx, -1, valid) },
		"batch buyer":       func() error { _, err := service.BatchCheck(ctx, idfixture.Buyer(0), nil); return err },
		"batch nil id": func() error {
			_, err := service.BatchCheck(ctx, idfixture.Buyer(1), []uuid.UUID{valid, nilID})
			return err
		},
		"batch too large": func() error { _, err := service.BatchCheck(ctx, idfixture.Buyer(1), tooMany); return err },
		"list buyer":      func() error { _, err := service.List(ctx, model.RestockListInput{}); return err },
		"list cursor": func() error {
			_, err := service.List(ctx, model.RestockListInput{BuyerID: idfixture.Buyer(1), After: &model.RestockCursor{Time: time.Now()}})
			return err
		},
		"enqueue buyer purge": func() error { return service.EnqueueBuyerPurge(ctx, idfixture.Buyer(0)) },
		"purge buyer":         func() error { return service.PurgeBuyer(ctx, idfixture.Buyer(0)) },
	}
	for name, call := range cases {
		t.Run(name, func(t *testing.T) {
			if err := call(); apperr.KindOf(err) != apperr.KindInvalidInput {
				t.Fatalf("err=%v, want invalid input", err)
			}
		})
	}
}
