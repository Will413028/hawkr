package read

import (
	"context"

	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type Deps struct {
	DB *db.DB
}

type Service struct {
	d Deps
}

func New(d Deps) *Service {
	if d.DB == nil {
		panic("ordering/read: missing DB")
	}
	return &Service{d: d}
}

func (s *Service) OwnsOrder(ctx context.Context, orderNo string) (bool, error) {
	return store.New(s.d.DB.Conn(ctx)).OwnsOrder(ctx, orderNo)
}
