package imageai

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai/internal/transform"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
)

type Deps struct {
	DB  *db.DB
	Now func() time.Time

	Seller *seller.Module

	Images llm.ImageModel
	Log    *slog.Logger

	MaxConcurrent int

	Media *media.Module

	NewID func() uuid.UUID
}

type storeReader interface {
	Store(ctx context.Context, storeID ids.StoreID) (seller.Store, error)
}

type storeGuard interface {
	LockNotRetired(ctx context.Context, storeID ids.StoreID) error
}

type ports struct {
	DB  *db.DB
	Now func() time.Time

	Seller storeGuard
	Stores storeReader

	Images transform.Generator
	Log    *slog.Logger

	MaxConcurrent int

	Media model.Media

	NewID func() uuid.UUID
}

func portsOf(d Deps) ports {
	return ports{DB: d.DB, Now: d.Now, Log: d.Log, MaxConcurrent: d.MaxConcurrent, NewID: d.NewID, Seller: d.Seller, Stores: d.Seller, Images: d.Images, Media: d.Media}
}
