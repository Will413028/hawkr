package evidence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func (s *Service) MatchContent(ctx context.Context, postID uuid.UUID) (contentmatch.ContentHit, bool, error) {
	var none contentmatch.ContentHit
	if _, ok := db.TxFrom(ctx); ok {
		return none, false, errors.New("social: content matching must run outside a transaction")
	}
	row, err := s.q(ctx).GetPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return none, false, nil
	}
	if err != nil {
		return none, false, err
	}
	p := row.SocialPost
	if model.PostStatus(p.Status) != model.StatusPublished || p.ImageAssetID == nil {
		return none, false, nil
	}
	identity := postIdentity(p)
	conn := s.db.Conn(ctx)
	byAsset, err := s.fingerprints.ImageFingerprints(ctx, conn, []uuid.UUID{*p.ImageAssetID})
	if err != nil {
		return none, false, err
	}
	fp, ok := byAsset[*p.ImageAssetID]
	if !ok {
		return none, false, nil
	}
	accountID, err := s.storeAccount(ctx, p.StoreID)
	if err != nil {
		return none, false, err
	}
	candidates, err := s.candidates.Candidates(ctx, conn, s.now(), accountID, contentkind.Post)
	if err != nil {
		return none, false, err
	}
	hit, ok := contentmatch.BestMatch(candidates, []contentmatch.ImageFingerprint{{Hash: fp.Hash, Quality: fp.Quality}}, p.Body)
	if !ok {
		return none, false, nil
	}
	return contentmatch.ContentHit{StoreID: p.StoreID, Identity: identity, MatchHit: hit}, true, nil
}

func (s *Service) FreezeMatched(ctx context.Context, postID uuid.UUID, identity string) (seller.EvidenceSnapshotRef, bool, error) {
	var none seller.EvidenceSnapshotRef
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
	if model.PostStatus(p.Status) != model.StatusPublished || p.ImageAssetID == nil || postIdentity(p) != identity {
		return none, false, nil
	}
	prints, err := s.fingerprints.ImageFingerprints(ctx, s.db.Conn(ctx), []uuid.UUID{*p.ImageAssetID})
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

func (s *Service) ChangedSince(ctx context.Context, postID uuid.UUID, ref *seller.EvidenceSnapshotRef) (bool, error) {
	if _, ok := db.TxFrom(ctx); !ok {
		return false, errors.New("social: content comparison requires the caller's transaction")
	}
	row, err := s.q(ctx).GetPost(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if model.PostStatus(row.SocialPost.Status) != model.StatusPublished {
		return false, nil
	}
	if ref == nil {
		return true, nil
	}
	frozen, found, err := s.frozenIdentity(ctx, postID, *ref)
	if err != nil {
		return false, err
	}
	return !found || frozen != postIdentity(row.SocialPost), nil
}

func (s *Service) frozenIdentity(ctx context.Context, postID uuid.UUID, ref seller.EvidenceSnapshotRef) (string, bool, error) {
	if ref.OwnerKind != seller.EvidenceOwnerSocial {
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
	images := make([]uuid.UUID, 0, len(frozen.Images))
	for _, image := range frozen.Images {
		images = append(images, image.OriginalAssetID)
	}
	return model.ContentIdentity(frozen.Body, images...), true, nil
}
