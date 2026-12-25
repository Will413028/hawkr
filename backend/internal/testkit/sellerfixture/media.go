//go:build integration

package sellerfixture

import (
	"encoding/base64"
	"log/slog"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

type (
	Media          = media.Module
	FakeMedia      = mediatest.Fake
	MemoryStore    = mediatest.MemoryStore
	Uploader       = media.Uploader
	Visibility     = media.Visibility
	ConfirmedAsset = media.ConfirmedAsset
)

const (
	VisibilityPublic = media.VisibilityPublic
	AssetStaged      = media.AssetStaged
)

var (
	AssetStateOf       = media.AssetStateOf
	CountAssetsInState = media.CountAssetsInState
	NewMemoryStore     = mediatest.NewMemoryStore
)

func MediaMigration() migrate.Module {
	return migrate.Module{Name: "media", Dir: media.Migrations()}
}

func NewMedia(d *db.DB, queue *jobs.Client, store *MemoryStore, now func() time.Time, logger *slog.Logger) (*Media, error) {
	ring, err := media.ParseKeyring("k1:" + base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		return nil, err
	}
	return media.New(media.Deps{DB: d, Jobs: queue, Store: store.ObjectStore(), Keyring: ring, NewID: uuid.NewV7, Now: now, Logger: logger}), nil
}
