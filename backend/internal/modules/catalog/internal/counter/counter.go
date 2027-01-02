package counter

import (
	"bytes"
	"context"
	"errors"
	"math"
	"slices"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const maxOrderNoRunes = 200

type Deps struct {
	DB  *db.DB
	Now func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) SetRating(ctx context.Context, productID uuid.UUID, average float64, count int32) (ids.StoreID, bool, error) {
	switch {
	case productID == uuid.Nil():
		return ids.StoreID{}, false, model.Invalid("ProductID", model.ReasonRequired)
	case math.IsNaN(average) || average < 0 || average > 5:
		return ids.StoreID{}, false, model.Invalid("Average", model.ReasonOutOfRange)
	case count < 0:
		return ids.StoreID{}, false, model.Invalid("Count", model.ReasonOutOfRange)
	case count == 0 && average != 0:
		return ids.StoreID{}, false, model.Invalid("Average", model.ReasonInvalid)
	}
	r, err := s.q(ctx).SetProductRating(ctx, store.SetProductRatingParams{ID: productID, RatingAverage: average, ReviewCount: count, Now: s.d.Now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return ids.StoreID{}, false, model.ErrProductNotFound
	}
	if err != nil {
		return ids.StoreID{}, false, err
	}
	return r.StoreID, r.Changed, nil
}

func (s *Service) RecordSales(ctx context.Context, orderNo string, items []model.SalesItem) error {
	if n := utf8.RuneCountInString(orderNo); n < 1 || n > maxOrderNoRunes || trimtext.Trim(orderNo) != orderNo {
		return model.Invalid("OrderNo", model.ReasonInvalid)
	}
	if len(items) == 0 || len(items) > model.MaxSalesItems {
		return model.Invalid("Items", model.ReasonOutOfRange)
	}
	byProduct := make(map[uuid.UUID]int64, len(items))
	for _, it := range items {
		if it.ProductID == uuid.Nil() || it.Quantity <= 0 {
			return model.Invalid("Items", model.ReasonInvalid)
		}
		byProduct[it.ProductID] += int64(it.Quantity)
	}
	ids := make([]uuid.UUID, 0, len(byProduct))
	for id := range byProduct {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		now := s.d.Now()
		fresh, err := q.ClaimSalesOrder(ctx, store.ClaimSalesOrderParams{OrderNo: orderNo, Now: now})
		if err != nil {
			return err
		}
		if fresh == 0 {
			return nil
		}
		for _, id := range ids {
			n, err := q.AddProductSales(ctx, store.AddProductSalesParams{ID: id, Quantity: byProduct[id], Now: now})
			if err != nil {
				return err
			}
			if n == 0 {
				return model.ErrProductNotFound
			}
		}
		return nil
	})
}
