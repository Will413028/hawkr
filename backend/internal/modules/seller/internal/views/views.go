package views

import (
	"context"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/seller/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ProductStores interface {
	StoreIDs(ctx context.Context, productIDs []uuid.UUID) (map[uuid.UUID]int64, error)
}

type Deps struct {
	DB            *db.DB
	ProductStores ProductStores
	Now           func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) Record(ctx context.Context, productID uuid.UUID) error {
	return s.Ingest(ctx, uuid.NewV7(), productID, s.d.Now())
}

func (s *Service) Ingest(ctx context.Context, eventID uuid.UUID, productID uuid.UUID, occurredAt time.Time) error {
	if productID == (uuid.UUID{}) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "product ID is required")
	}
	return store.New(s.d.DB.Conn(ctx)).InsertProductViewEvent(ctx, store.InsertProductViewEventParams{
		EventID: eventID, ProductID: productID, OccurredAt: occurredAt.UTC(),
	})
}

func (s *Service) Between(ctx context.Context, storeID int64, start, end time.Time) (int64, error) {
	if err := model.Positive(storeID); err != nil {
		return 0, err
	}
	first, endDay, err := model.ViewRange(uitext.LocaleFrom(ctx), start, end)
	if err != nil {
		return 0, err
	}
	return store.New(s.d.DB.Conn(ctx)).ProductViewsBetween(ctx, store.ProductViewsBetweenParams{StoreID: storeID, FirstDay: first, EndDay: endDay})
}
