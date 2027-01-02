package media

import (
	"context"
	"fmt"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type Vault interface {
	CopyToSecure(ctx context.Context, uploader Uploader, sourceID ids.AssetID) (ids.AssetID, error)
	MarkDeleted(ctx context.Context, assetIDs []ids.AssetID) error
}

type Published struct {
	AssetID ids.AssetID
	Missing func(context.Context) error
	Repoint func(ctx context.Context, kept ids.AssetID) error
}

func Withdraw(ctx context.Context, vault Vault, uploader Uploader, items []Published) error {
	var published []ids.AssetID
	for _, item := range items {
		kept, err := vault.CopyToSecure(ctx, uploader, item.AssetID)
		if apperr.KindOf(err) == apperr.KindNotFound {
			if item.Missing != nil {
				if err := item.Missing(ctx); err != nil {
					return fmt.Errorf("media：標記資產 %s 已下架：%w", item.AssetID, err)
				}
			}
			continue
		}
		if err != nil {
			return fmt.Errorf("media：保留資產 %s 的副本：%w", item.AssetID, err)
		}
		if err := item.Repoint(ctx, kept); err != nil {
			return fmt.Errorf("media：改指資產 %s 的副本：%w", item.AssetID, err)
		}
		published = append(published, item.AssetID)
	}
	if len(published) == 0 {
		return nil
	}
	return vault.MarkDeleted(ctx, published)
}
