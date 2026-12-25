package engage

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"strconv"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/actor"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Actors actor.Resolver
	Now    func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) LikePost(ctx context.Context, buyerID int64, postID uuid.UUID) (bool, error) {
	now := s.d.Now().UTC()
	var added bool
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		post, err := reads.One[reads.PostRow](ctx, s.d.DB.Conn(ctx), reads.GetPublicPost(postID, now, visibility.Viewer{BuyerID: buyerID}))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.PostNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("social：讀取貼文 %s：%w", postID, err)
		}
		if err := s.d.Actors.ForBuyerWrite(ctx, buyerID, post.StoreID); err != nil {
			return err
		}
		n, err := q.InsertPostLike(ctx, store.InsertPostLikeParams{PostID: postID, BuyerID: buyerID, Now: now})
		if err != nil {
			return fmt.Errorf("social：按讚：%w", err)
		}
		if added = n == 1; !added {
			return nil
		}
		return events.Publish(ctx, s.d.Events, model.PostLiked{
			EventID: uuid.NewV7(), OccurredAt: now, PostID: postID, StoreID: post.StoreID, BuyerID: buyerID,
		})
	})
	return added, err
}

func (s *Service) UnlikePost(ctx context.Context, buyerID int64, postID uuid.UUID) (bool, error) {
	if buyerID <= 0 {
		return false, apperr.ForUser(apperr.KindPermissionDenied, text.CallerBuyerRequired(uitext.LocaleFrom(ctx)))
	}
	n, err := s.q(ctx).DeletePostLike(ctx, store.DeletePostLikeParams{PostID: postID, BuyerID: buyerID})
	if err != nil {
		return false, fmt.Errorf("social：取消讚：%w", err)
	}
	return n == 1, nil
}

func (s *Service) PostsLikedBy(ctx context.Context, buyerID int64, postIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if buyerID <= 0 || len(postIDs) == 0 {
		return out, nil
	}
	ids, err := s.q(ctx).PostsLikedBy(ctx, store.PostsLikedByParams{BuyerID: buyerID, PostIds: postIDs})
	if err != nil {
		return nil, fmt.Errorf("social：讀取按讚：%w", err)
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func (s *Service) LikeComment(ctx context.Context, c model.Caller, commentID uuid.UUID) (bool, error) {
	now := s.d.Now().UTC()
	var added bool
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		target, err := q.GetComment(ctx, commentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.CommentNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("social：讀取留言 %s：%w", commentID, err)
		}
		storeID := target.PostStoreID
		_, err = reads.One[reads.StoreIDRow](ctx, s.d.DB.Conn(ctx), reads.ReadableCommentPost(commentID, now, actor.ViewerFor(c, storeID)))
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ForUser(apperr.KindNotFound, text.CommentNotFound(uitext.LocaleFrom(ctx)))
		}
		if err != nil {
			return fmt.Errorf("social：讀取留言 %s：%w", commentID, err)
		}
		a, err := s.d.Actors.ForWrite(ctx, c, storeID, seller.CapMarketing)
		if err != nil {
			return err
		}
		n, err := q.InsertCommentLike(ctx, store.InsertCommentLikeParams{CommentID: commentID, ActorKind: string(a.Kind), ActorID: a.ID, Now: now})
		if err != nil {
			return fmt.Errorf("social：留言按讚：%w", err)
		}
		if added = n == 1; !added {
			return nil
		}
		return events.Publish(ctx, s.d.Events, model.CommentLiked{
			EventID: uuid.NewV7(), OccurredAt: now, CommentID: commentID, PostID: target.SocialComment.PostID, StoreID: storeID,
			Actor: a, Author: model.ActorFrom(target.SocialComment.ActorKind, target.SocialComment.ActorID),
		})
	})
	return added, err
}

func (s *Service) UnlikeComment(ctx context.Context, c model.Caller, commentID uuid.UUID) (bool, error) {
	q := s.q(ctx)
	row, err := q.GetComment(ctx, commentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, apperr.ForUser(apperr.KindNotFound, text.CommentNotFound(uitext.LocaleFrom(ctx)))
	}
	if err != nil {
		return false, fmt.Errorf("social：讀取留言 %s：%w", commentID, err)
	}
	a, ok := actor.ForViewer(c, row.PostStoreID)
	if !ok {
		return false, apperr.ForUser(apperr.KindPermissionDenied, text.CallerLoginRequired(uitext.LocaleFrom(ctx)))
	}
	n, err := q.DeleteCommentLike(ctx, store.DeleteCommentLikeParams{CommentID: commentID, ActorKind: string(a.Kind), ActorID: a.ID})
	if err != nil {
		return false, fmt.Errorf("social：取消留言的讚：%w", err)
	}
	return n == 1, nil
}

func (s *Service) CommentsLikedBy(ctx context.Context, a model.Actor, commentIDs []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if a.ID <= 0 || len(commentIDs) == 0 {
		return out, nil
	}
	ids, err := s.q(ctx).CommentsLikedBy(ctx, store.CommentsLikedByParams{ActorKind: string(a.Kind), ActorID: a.ID, CommentIds: commentIDs})
	if err != nil {
		return nil, fmt.Errorf("social：讀取留言的讚：%w", err)
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func (s *Service) RecordShare(ctx context.Context, buyerID int64, postID uuid.UUID) (bool, error) {
	now := s.d.Now().UTC()
	var added bool
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if err := s.d.Actors.ForSelfService(ctx, buyerID); err != nil {
			return err
		}
		q := s.q(ctx)
		ok, err := reads.Flag(ctx, s.d.DB.Conn(ctx), reads.PostIsPublic(postID, now, visibility.Viewer{BuyerID: buyerID}))
		if err != nil {
			return fmt.Errorf("social：讀取貼文 %s：%w", postID, err)
		}
		if !ok {
			return apperr.ForUser(apperr.KindNotFound, text.PostNotFound(uitext.LocaleFrom(ctx)))
		}
		n, err := q.InsertPostShare(ctx, store.InsertPostShareParams{PostID: postID, BuyerID: buyerID, Now: now})
		if err != nil {
			return fmt.Errorf("social：記錄分享：%w", err)
		}
		added = n == 1
		return nil
	})
	return added, err
}

type Viewer struct {
	AccountID int64
	IP        string
	UserAgent string
}

func (s *Service) RecordView(ctx context.Context, c model.Caller, postID uuid.UUID, v Viewer) (bool, error) {
	if v.AccountID <= 0 && v.IP == "" {
		return false, nil
	}
	now := s.d.Now().UTC()
	day := twtime.Day(now)
	var counted bool
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		counted = false
		q := s.q(ctx)
		if c.Store != nil {
			post, err := q.GetPost(ctx, postID)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return fmt.Errorf("social：讀取貼文 %s：%w", postID, err)
			}
			if c.OwnsStore(post.SocialPost.StoreID) {
				return nil
			}
		}
		ok, err := reads.Flag(ctx, s.d.DB.Conn(ctx), reads.PostIsPublic(postID, now, visibility.Viewer{BuyerID: c.BuyerID}))
		if err != nil {
			return fmt.Errorf("social：讀取貼文 %s：%w", postID, err)
		}
		if !ok {
			return nil
		}
		salt, err := s.salt(ctx, q, day)
		if err != nil {
			return err
		}
		n, err := q.InsertPostView(ctx, store.InsertPostViewParams{PostID: postID, ViewDay: day, ViewerKey: viewerKey(salt, postID, v)})
		if err != nil {
			return fmt.Errorf("social：記錄瀏覽：%w", err)
		}
		counted = n == 1
		return nil
	})
	return counted, err
}

func (s *Service) salt(ctx context.Context, q *store.Queries, day time.Time) ([]byte, error) {
	salt, err := q.GetViewSalt(ctx, day)
	if err == nil {
		return salt, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("social：讀取瀏覽的 salt：%w", err)
	}
	fresh := make([]byte, 32)
	if _, err := rand.Read(fresh); err != nil {
		return nil, fmt.Errorf("social：產生瀏覽的 salt：%w", err)
	}
	if err := q.InsertViewSalt(ctx, store.InsertViewSaltParams{ViewDay: day, Salt: fresh}); err != nil {
		return nil, fmt.Errorf("social：寫入瀏覽的 salt：%w", err)
	}
	salt, err = q.GetViewSalt(ctx, day)
	if err != nil {
		return nil, fmt.Errorf("social：讀取瀏覽的 salt：%w", err)
	}
	return salt, nil
}

func viewerKey(salt []byte, postID uuid.UUID, v Viewer) []byte {
	mac := hmac.New(sha256.New, salt)
	if v.AccountID > 0 {
		mac.Write([]byte("a:" + strconv.FormatInt(v.AccountID, 10)))
	} else {
		mac.Write([]byte("v:" + postID.String() + "\x00" + v.IP + "\x00" + v.UserAgent))
	}
	return mac.Sum(nil)
}
