package app

import (
	"context"
	"io"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type mediaSettings struct {
	store media.StoreConfig
	keks  string
}

type mediaPort interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []uuid.UUID) error
	ReadSecure(ctx context.Context, assetID uuid.UUID) (io.ReadCloser, string, error)
	CopyPublic(ctx context.Context, uploader media.Uploader, sourceID uuid.UUID) (media.PutPublicResult, error)
	CopyToSecure(ctx context.Context, uploader media.Uploader, sourceID uuid.UUID) (uuid.UUID, error)
	ImageFingerprints(context.Context, db.DBTX, []uuid.UUID) (map[uuid.UUID]media.ImageFingerprint, error)
}

var _ mediaPort = (*media.Module)(nil)

func readMedia(e *config.Env) mediaSettings {
	return mediaSettings{store: media.StoreConfigFromEnv(e), keks: e.String("MEDIA_KEKS")}
}

func openMedia(s mediaSettings, open func(media.StoreConfig) (*media.ObjectStore, error)) (*media.ObjectStore, *media.Keyring, error) {
	store, err := open(s.store)
	if err != nil {
		return nil, nil, err
	}
	keyring, err := media.ParseKeyring(s.keks)
	if err != nil {
		return nil, nil, err
	}
	return store, keyring, nil
}
