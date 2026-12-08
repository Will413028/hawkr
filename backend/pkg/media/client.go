package media

import (
	"context"
	"fmt"
	"time"

	pb "github.com/Will413028/hawkr/go-pkg/proto/media"
)

type AssetInfo struct {
	AssetId   string
	ObjectKey string
}

const (
	finalizeTimeout  = 10 * time.Second
	linkTimeout      = 5 * time.Second
	linkMaxAttempts  = 3
	linkRetryBackoff = 200 * time.Millisecond
	releaseTimeout   = 5 * time.Second
)

func FinalizeAndLink(ctx context.Context, client pb.MediaServiceClient, stagedToken, refType, refID string) (AssetInfo, error) {
	finalizeCtx, cancel := context.WithTimeout(ctx, finalizeTimeout)
	defer cancel()

	resp, err := client.FinalizeImages(finalizeCtx, &pb.FinalizeImagesRequest{
		StagedTokens: []string{stagedToken},
		RefType:      refType,
	})
	if err != nil {
		return AssetInfo{}, fmt.Errorf("finalize images: %w", err)
	}
	if resp.GetCode() != 0 {
		return AssetInfo{}, fmt.Errorf("finalize images failed (code=%d): %s", resp.GetCode(), resp.GetMessage())
	}
	if len(resp.GetAssets()) == 0 {
		return AssetInfo{}, fmt.Errorf("finalize returned no assets")
	}

	a := resp.GetAssets()[0]
	info := AssetInfo{
		AssetId:   a.GetAssetId(),
		ObjectKey: a.GetObjectKey(),
	}

	if linkErr := LinkImages(ctx, client, refType, refID, []string{info.AssetId}); linkErr != nil {
		return AssetInfo{}, fmt.Errorf("link images (asset_id=%s, ref=%s/%s): %w",
			info.AssetId, refType, refID, linkErr)
	}

	return info, nil
}

func LinkImages(ctx context.Context, client pb.MediaServiceClient, refType, refID string, assetIDs []string) error {
	if len(assetIDs) == 0 {
		return nil
	}

	var lastErr error

	for attempt := 1; attempt <= linkMaxAttempts; attempt++ {
		linkCtx, cancel := context.WithTimeout(ctx, linkTimeout)
		resp, err := client.LinkImages(linkCtx, &pb.LinkImagesRequest{
			RefType:  refType,
			RefId:    refID,
			AssetIds: assetIDs,
		})
		cancel()

		switch {
		case err != nil:
			lastErr = err
		case resp.GetCode() != 0:
			lastErr = fmt.Errorf("code=%d: %s", resp.GetCode(), resp.GetMessage())
		default:
			return nil
		}

		if attempt == linkMaxAttempts {
			break
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w (context done after %d attempts)", lastErr, attempt)
		case <-time.After(time.Duration(attempt) * linkRetryBackoff):
		}
	}

	return lastErr
}

func ReleaseReferences(ctx context.Context, client pb.MediaServiceClient, refType string, refIDs []string, keepAssetIDs []string) error {
	if len(refIDs) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, releaseTimeout)
	defer cancel()
	resp, err := client.ReleaseReferences(ctx, &pb.ReleaseReferencesRequest{
		RefType:      refType,
		RefIds:       refIDs,
		KeepAssetIds: keepAssetIDs,
	})
	if err != nil {
		return fmt.Errorf("release references: %w", err)
	}
	if resp.GetCode() != 0 {
		return fmt.Errorf("release references failed (code=%d): %s", resp.GetCode(), resp.GetMessage())
	}
	return nil
}
