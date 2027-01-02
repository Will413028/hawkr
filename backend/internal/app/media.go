package app

import (
	"context"
	"io"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type mediaSettings struct {
	store media.StoreConfig
	keks  string
}

type mediaPort interface {
	Confirm(ctx context.Context, uploader media.Uploader, token string, want media.Visibility) (media.ConfirmedAsset, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
	ReadSecure(ctx context.Context, assetID ids.AssetID) (io.ReadCloser, string, error)
	CopyPublic(ctx context.Context, uploader media.Uploader, sourceID ids.AssetID) (media.PutPublicResult, error)
	CopyToSecure(ctx context.Context, uploader media.Uploader, sourceID ids.AssetID) (ids.AssetID, error)
	ImageFingerprints(context.Context, db.DBTX, []ids.AssetID) (map[ids.AssetID]media.ImageFingerprint, error)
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
