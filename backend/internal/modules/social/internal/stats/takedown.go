package stats

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

type TakedownContentError struct {
	Kind contentkind.Kind
	ID   uuid.UUID
}

func (e *TakedownContentError) Error() string {
	return fmt.Sprintf("social：內容下架的對象不屬於措施的當事人：%s %s", e.Kind, e.ID)
}

type Content struct {
	Kind contentkind.Kind
	ID   uuid.UUID
}

type contentSet struct {
	posts, comments, entries []uuid.UUID
}

func splitContents(cs []Content) (contentSet, error) {
	var out contentSet
	for _, c := range cs {
		switch c.Kind {
		case contentkind.Post:
			out.posts = append(out.posts, c.ID)
		case contentkind.Comment:
			out.comments = append(out.comments, c.ID)
		case contentkind.ForumEntry:
			out.entries = append(out.entries, c.ID)
		case contentkind.ChatMessage, contentkind.ReviewReply, contentkind.Product, contentkind.Review, contentkind.Buyer, contentkind.Store:
			return contentSet{}, fmt.Errorf("social：%s 不是社群內容，由擁有它的模組處理（%s）", c.Kind, c.ID)
		default:
			return contentSet{}, fmt.Errorf("social：不認得的內容下架種類 %q（%s）", c.Kind, c.ID)
		}
	}
	out.posts, out.comments, out.entries = Sorted(out.posts), Sorted(out.comments), Sorted(out.entries)
	return out, nil
}

func (c contentSet) empty() bool { return len(c.posts)+len(c.comments)+len(c.entries) == 0 }

func (s *Service) OpenMatchReview(ctx context.Context, postID, reviewID uuid.UUID) error {
	q := store.New(s.d.DB.Conn(ctx))
	if err := q.InsertPendingMatchReview(ctx, store.InsertPendingMatchReviewParams{PostID: postID, ReviewID: reviewID}); err != nil {
		return fmt.Errorf("social：記下重刊比對待審 %s：%w", postID, err)
	}
	return nil
}

func (s *Service) CloseMatchReview(ctx context.Context, reviewID uuid.UUID) error {
	if err := store.New(s.d.DB.Conn(ctx)).DeletePendingMatchReview(ctx, reviewID); err != nil {
		return fmt.Errorf("social：解除重刊比對待審 %s：%w", reviewID, err)
	}
	return nil
}

func (s *Service) ClearStoreMatchReviews(ctx context.Context, storeID int64) ([]uuid.UUID, error) {
	postIDs, err := store.New(s.d.DB.Conn(ctx)).DeleteStorePendingReviews(ctx, storeID)
	if err != nil {
		return nil, fmt.Errorf("social：清除店家 %d 的重刊比對待審：%w", storeID, err)
	}
	slices.SortFunc(postIDs, uuid.UUID.Compare)
	return postIDs, nil
}

type Party struct {
	StoreID int64
	BuyerID int64
}

func (s *Service) ApplyTakedowns(ctx context.Context, measureID uuid.UUID, party Party, at time.Time, contents []Content) error {
	set, err := splitContents(contents)
	if err != nil {
		return err
	}
	if set.empty() {
		return nil
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		if len(set.posts) > 0 {
			if _, err := q.LockPostsByID(ctx, set.posts); err != nil {
				return fmt.Errorf("social：鎖定被下架的貼文：%w", err)
			}
		}
		if err := s.lockContent(ctx, set); err != nil {
			return err
		}
		set, err := s.checkTakedownOwnership(ctx, party, set)
		if err != nil {
			return err
		}
		if set.empty() {
			return nil
		}
		returned, err := q.InsertTakedowns(ctx, store.InsertTakedownsParams{
			MeasureID: measureID, PostIds: set.posts, CommentIds: set.comments, ForumEntryIds: set.entries,
		})
		if db.ViolatesUniqueOn(err, "content_takedowns") {
			return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "content already has an active takedown").WithReason(apperr.ReasonContentTakedownActive)
		}
		if err != nil {
			return fmt.Errorf("social：記下內容下架 %s：%w", measureID, err)
		}
		var posts []uuid.UUID
		for _, r := range returned {
			if r.PostID != nil {
				posts = append(posts, *r.PostID)
			}
		}
		if _, err := s.d.Cancel.FromLockedPosts(ctx, posts, model.CancelTakenDown, at, schedule.BumpVersion); err != nil {
			return err
		}
		return s.afterTakedownChange(ctx, set)
	})
}

var ErrBuyerContentGone = errors.New("social：買家的下架內容已刪除或已清除")

func (s *Service) checkTakedownOwnership(ctx context.Context, party Party, set contentSet) (contentSet, error) {
	q := store.New(s.d.DB.Conn(ctx))
	if err := s.checkAuthor(ctx, party, set); err != nil {
		return contentSet{}, err
	}
	deleted, err := q.GoneTakedownContents(ctx, store.GoneTakedownContentsParams{
		PostIds: set.posts, CommentIds: set.comments, ForumEntryIds: set.entries,
	})
	if err != nil {
		return contentSet{}, fmt.Errorf("social：讀取已刪除或已清除的下架內容：%w", err)
	}
	if party.BuyerID > 0 && len(deleted) > 0 {
		return contentSet{}, ErrBuyerContentGone
	}
	gone := map[uuid.UUID]bool{}
	for _, d := range deleted {
		gone[d.ContentID] = true
	}
	return contentSet{posts: liveIDs(set.posts, gone), comments: liveIDs(set.comments, gone), entries: liveIDs(set.entries, gone)}, nil
}

func (s *Service) checkAuthor(ctx context.Context, party Party, set contentSet) error {
	q := store.New(s.d.DB.Conn(ctx))
	if party.BuyerID > 0 {
		if len(set.posts) > 0 {
			return &TakedownContentError{Kind: contentkind.Post, ID: set.posts[0]}
		}
		bad, err := q.InvalidBuyerTakedownContents(ctx, store.InvalidBuyerTakedownContentsParams{
			BuyerID: party.BuyerID, CommentIds: set.comments, ForumEntryIds: set.entries,
		})
		if err != nil {
			return fmt.Errorf("social：核對買家內容下架的歸屬：%w", err)
		}
		if len(bad) > 0 {
			return &TakedownContentError{Kind: contentkind.Kind(bad[0].ContentKind), ID: bad[0].ContentID}
		}
		return nil
	}
	bad, err := q.InvalidTakedownContents(ctx, store.InvalidTakedownContentsParams{
		StoreID: party.StoreID, PostIds: set.posts, CommentIds: set.comments, ForumEntryIds: set.entries,
	})
	if err != nil {
		return fmt.Errorf("social：核對內容下架的歸屬：%w", err)
	}
	if len(bad) > 0 {
		return &TakedownContentError{Kind: contentkind.Kind(bad[0].ContentKind), ID: bad[0].ContentID}
	}
	return nil
}

func liveIDs(ids []uuid.UUID, gone map[uuid.UUID]bool) []uuid.UUID {
	var out []uuid.UUID
	for _, id := range ids {
		if !gone[id] {
			out = append(out, id)
		}
	}
	return out
}

func (s *Service) ReleaseTakedowns(ctx context.Context, measureID uuid.UUID) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		rows, err := q.TakedownsOfMeasure(ctx, measureID)
		if err != nil {
			return fmt.Errorf("social：讀取措施的內容下架 %s：%w", measureID, err)
		}
		var set contentSet
		for _, r := range rows {
			switch {
			case r.PostID != nil:
				set.posts = append(set.posts, *r.PostID)
			case r.CommentID != nil:
				set.comments = append(set.comments, *r.CommentID)
			case r.ForumEntryID != nil:
				set.entries = append(set.entries, *r.ForumEntryID)
			}
		}
		set.posts, set.comments, set.entries = Sorted(set.posts), Sorted(set.comments), Sorted(set.entries)
		if set.empty() {
			return nil
		}
		if err := s.lockContent(ctx, set); err != nil {
			return err
		}
		if _, err := q.DeleteTakedownsOfMeasure(ctx, measureID); err != nil {
			return fmt.Errorf("social：刪除措施的內容下架 %s：%w", measureID, err)
		}
		return s.afterTakedownChange(ctx, set)
	})
}

func (s *Service) lockContent(ctx context.Context, set contentSet) error {
	q := store.New(s.d.DB.Conn(ctx))
	if len(set.comments) > 0 {
		if _, err := q.LockCommentsByID(ctx, set.comments); err != nil {
			return fmt.Errorf("social：鎖定被下架的留言：%w", err)
		}
	}
	if len(set.entries) > 0 {
		if _, err := q.LockForumEntriesByID(ctx, set.entries); err != nil {
			return fmt.Errorf("social：鎖定被下架的討論區留言：%w", err)
		}
	}
	return nil
}

func (s *Service) afterTakedownChange(ctx context.Context, set contentSet) error {
	if _, err := s.Reevaluate(ctx, set.comments, set.entries); err != nil {
		return err
	}
	q := store.New(s.d.DB.Conn(ctx))
	posts, err := q.TakedownPostStores(ctx, store.TakedownPostStoresParams{PostIds: set.posts, CommentIds: set.comments})
	if err != nil {
		return fmt.Errorf("social：讀取內容下架影響的貼文：%w", err)
	}
	for _, p := range posts {
		if err := s.d.Cache.BustPost(ctx, p.ID, p.StoreID); err != nil {
			return err
		}
	}
	if len(set.entries) == 0 {
		return nil
	}
	stores, err := q.TakedownForumStores(ctx, set.entries)
	if err != nil {
		return fmt.Errorf("social：讀取內容下架影響的討論區：%w", err)
	}
	for _, id := range stores {
		if err := s.d.Cache.BustStore(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
