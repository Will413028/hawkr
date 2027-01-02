package post

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
)

type Matcher interface {
	Match(context.Context, contentmatch.Content, ids.MeasureID, ...ids.BankEntryID) (contentmatch.MatchHit, bool, error)
	MatchesHigh(context.Context, contentmatch.Content) (bool, error)
}

type FingerprintReader interface {
	ImageFingerprints(context.Context, db.DBTX, []ids.AssetID) (map[ids.AssetID]media.ImageFingerprint, error)
}

func (s *Service) MatchContent(ctx context.Context, postID uuid.UUID, onlyMeasureID ids.MeasureID, excluded ...ids.BankEntryID) (contentmatch.ContentHit, error) {
	row, err := s.q(ctx).GetPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return contentmatch.ContentHit{}, nil
	}
	if err != nil {
		return contentmatch.ContentHit{}, err
	}
	content, err := s.matchable(ctx, row.SocialPost)
	out := contentmatch.ContentHit{StoreID: row.SocialPost.StoreID, Identity: content.Identity}
	if err != nil || content.Identity == "" {
		return out, err
	}
	out.MatchHit, out.Found, err = s.d.Matcher.Match(ctx, content, onlyMeasureID, excluded...)
	return out, err
}

func (s *Service) matchable(ctx context.Context, p store.SocialPost) (contentmatch.Content, error) {
	if model.PostStatus(p.Status) == model.StatusDraft || p.ImageAssetID == nil {
		return contentmatch.Content{}, nil
	}
	content := contentmatch.Content{Kind: contentkind.Post, ID: p.ID, Identity: model.ContentIdentity(p.Body, model.ImageIDs(p.ImageAssetID)...), Title: p.Body}
	byAsset, err := s.d.Fingerprints.ImageFingerprints(ctx, s.d.DB.Conn(ctx), []ids.AssetID{*p.ImageAssetID})
	if err != nil {
		return content, err
	}
	if fp, ok := byAsset[*p.ImageAssetID]; ok {
		content.Fingerprints = []contentmatch.ImageFingerprint{{AssetID: *p.ImageAssetID, Hash: fp.Hash, Quality: fp.Quality}}
	}
	content.AccountID, err = s.d.StoreAccount(ctx, p.StoreID)
	return content, err
}

func (s *Service) holdIfMatched(ctx context.Context, postID uuid.UUID) error {
	p, err := s.q(ctx).LockPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("social：鎖定要比對的貼文 %s：%w", postID, err)
	}
	content, err := s.matchable(ctx, p)
	if err != nil {
		return fmt.Errorf("social：讀取要比對的貼文 %s：%w", postID, err)
	}
	high, err := s.d.Matcher.MatchesHigh(ctx, content)
	if err != nil {
		return fmt.Errorf("social：比對貼文 %s：%w", postID, err)
	}
	if high {
		held, err := s.q(ctx).InsertMatchHold(ctx, store.InsertMatchHoldParams{PostID: postID, CreatedAt: s.d.Now().UTC()})
		if err != nil {
			return fmt.Errorf("social：扣住貼文 %s：%w", postID, err)
		}
		if held == 0 {
			return nil
		}
		return s.d.Cache.BustPost(ctx, postID, p.StoreID)
	}
	return s.deleteHold(ctx, postID, p.StoreID)
}

func (s *Service) deleteHold(ctx context.Context, postID uuid.UUID, storeID ids.StoreID) error {
	released, err := s.q(ctx).DeleteMatchHold(ctx, postID)
	if err != nil {
		return fmt.Errorf("social：解除貼文 %s 的扣住：%w", postID, err)
	}
	if released == 0 {
		return nil
	}
	return s.d.Cache.BustPost(ctx, postID, storeID)
}

func (s *Service) ReleaseHold(ctx context.Context, postID uuid.UUID, identity string) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		p, err := s.q(ctx).LockPost(ctx, postID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("social：鎖定貼文 %s：%w", postID, err)
		}
		if model.ContentIdentity(p.Body, model.ImageIDs(p.ImageAssetID)...) != identity {
			return nil
		}
		return s.deleteHold(ctx, postID, p.StoreID)
	})
}

func (s *Service) ClearStoreHolds(ctx context.Context, storeID ids.StoreID) error {
	postIDs, err := s.q(ctx).DeleteStoreMatchHolds(ctx, storeID)
	if err != nil {
		return fmt.Errorf("social：清除店家 %s 的扣住：%w", storeID, err)
	}
	slices.SortFunc(postIDs, uuid.UUID.Compare)
	for _, postID := range postIDs {
		if err := s.d.Cache.BustPost(ctx, postID, storeID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ListScreenable(ctx context.Context, accountIDs []ids.AccountID, after uuid.UUID, limit int32) ([]uuid.UUID, error) {
	var storeIDs []ids.StoreID
	for _, accountID := range accountIDs {
		ids, err := s.d.StoreIDsByAccount(ctx, accountID)
		if err != nil {
			return nil, err
		}
		storeIDs = append(storeIDs, ids...)
	}
	slices.SortFunc(storeIDs, ids.StoreID.Compare)
	storeIDs = slices.Compact(storeIDs)
	if len(storeIDs) == 0 {
		return nil, nil
	}
	ids, err := s.q(ctx).ListScreenablePosts(ctx, store.ListScreenablePostsParams{StoreIds: ids.UUIDs(storeIDs), AfterID: after, PageSize: limit})
	if err != nil {
		return nil, fmt.Errorf("social：列出可比對的貼文：%w", err)
	}
	return ids, nil
}

func (s *Service) CurrentImages(ctx context.Context, postID uuid.UUID) (contentaction.CurrentContent, bool, error) {
	row, err := s.q(ctx).GetPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return contentaction.CurrentContent{}, false, nil
	}
	if err != nil {
		return contentaction.CurrentContent{}, false, err
	}
	p := row.SocialPost
	out := contentaction.CurrentContent{StoreID: p.StoreID, Identity: model.ContentIdentity(p.Body, model.ImageIDs(p.ImageAssetID)...)}
	if p.ImageAssetID == nil {
		return out, true, nil
	}
	byAsset, err := s.d.Fingerprints.ImageFingerprints(ctx, s.d.DB.Conn(ctx), []ids.AssetID{*p.ImageAssetID})
	if err != nil {
		return contentaction.CurrentContent{}, false, err
	}
	fp, ok := byAsset[*p.ImageAssetID]
	key := ""
	if p.ImageKey != nil {
		key = *p.ImageKey
	}
	out.Images = []contentaction.ContentImage{{AssetID: *p.ImageAssetID, ObjectKey: key, RepostDetectable: ok && fp.Quality >= pdq.MinUsableQuality, Fingerprint: fp.Hash}}
	return out, true, nil
}
