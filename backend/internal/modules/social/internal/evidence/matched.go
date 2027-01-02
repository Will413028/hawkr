package evidence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

func (s *Service) FreezeMatched(ctx context.Context, postID uuid.UUID, identity string) (contentkind.EvidenceSnapshotRef, bool, error) {
	var none contentkind.EvidenceSnapshotRef
	if _, ok := db.TxFrom(ctx); !ok {
		return none, false, errors.New("social: matched evidence must be frozen in a transaction")
	}
	p, err := s.q(ctx).LockPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	if model.PostStatus(p.Status) == model.StatusDraft || p.ImageAssetID == nil || postIdentity(p) != identity {
		return none, false, nil
	}
	prints, err := s.fingerprints.ImageFingerprints(ctx, s.db.Conn(ctx), []ids.AssetID{*p.ImageAssetID})
	if err != nil {
		return none, false, err
	}
	accountID, err := s.storeAccount(ctx, p.StoreID)
	if err != nil {
		return none, false, err
	}
	ref, err := s.freezeScreened(ctx, p, prints, accountID)
	if err != nil {
		return none, false, err
	}
	return ref, true, nil
}

func postIdentity(p store.SocialPost) string {
	return model.ContentIdentity(p.Body, model.ImageIDs(p.ImageAssetID)...)
}

func (s *Service) ChangedSince(ctx context.Context, postID uuid.UUID, ref *contentkind.EvidenceSnapshotRef) (bool, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return false, errors.New("social: content comparison requires the caller's transaction")
	}
	p, err := s.q(ctx).LockPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if model.PostStatus(p.Status) != model.StatusPublished {
		return false, nil
	}
	if ref == nil {
		return true, nil
	}
	frozen, found, err := s.frozenIdentity(ctx, postID, *ref)
	if err != nil {
		return false, err
	}
	return !found || frozen != postIdentity(p), nil
}

func (s *Service) frozenIdentity(ctx context.Context, postID uuid.UUID, ref contentkind.EvidenceSnapshotRef) (string, bool, error) {
	if ref.OwnerKind != contentkind.EvidenceOwnerSocial {
		return "", false, nil
	}
	rows, err := s.q(ctx).ListEvidenceSnapshotsByIDs(ctx, []uuid.UUID{ref.SnapshotID})
	if err != nil || len(rows) != 1 || rows[0].ContentID != postID {
		return "", false, err
	}
	var frozen Content
	if err := json.Unmarshal(rows[0].Content, &frozen); err != nil {
		return "", false, fmt.Errorf("social: decode evidence snapshot: %w", err)
	}
	images := make([]ids.AssetID, 0, len(frozen.Images))
	for _, image := range frozen.Images {
		images = append(images, image.OriginalAssetID)
	}
	return model.ContentIdentity(frozen.Body, images...), true, nil
}

func (s *Service) CheckSeen(ctx context.Context, postID uuid.UUID, identity string) error {
	p, err := s.q(ctx).LockPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if postIdentity(p) != identity {
		return &contentaction.ContentChangedError{Content: contentkind.ContentRef{Kind: contentkind.Post, ID: postID}}
	}
	return nil
}
