package post

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/hashtag"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/schedule"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/text"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/textcheck"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/visibility"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type ProductVerifier interface {
	VerifyProduct(ctx context.Context, productID uuid.UUID, storeID int64) error
}

var (
	ErrProductNotAvailable = errors.New("social：商品不存在或沒有上架")
	ErrProductNotOwned     = errors.New("social：商品不屬於這家店")
)

type Deps struct {
	DB       *db.DB
	Media    model.Media
	Jobs     jobs.Enqueuer
	Events   *events.Bus
	Products ProductVerifier
	Cache    readcache.Cache

	Cancel schedule.Canceler

	Stores readcache.Stores
	NewID  func() uuid.UUID
	Now    func() time.Time
	Logger *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func versionConflict(ctx context.Context) error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "the post was modified since it was read")
}

func notFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.PostNotFound(uitext.LocaleFrom(ctx)))
}

func publishGap(ctx context.Context, body string, hasImage bool) (uitext.Message, string, bool) {
	if !hasImage {
		return text.PostPublishImageRequired(uitext.LocaleFrom(ctx)), "ImageToken", true
	}
	if body == "" {
		return text.PostPublishBodyRequired(uitext.LocaleFrom(ctx)), "Body", true
	}
	return uitext.Message{}, "", false
}

func checkPublishable(ctx context.Context, body string, hasImage bool) error {
	if m, field, ok := publishGap(ctx, body, hasImage); ok {
		return apperr.ForUser(apperr.KindInvalidInput, m).On(field)
	}
	return nil
}

func requirePublishable(ctx context.Context, body string, hasImage bool) error {
	if m, _, ok := publishGap(ctx, body, hasImage); ok {
		return apperr.ForUser(apperr.KindFailedPrecondition, m)
	}
	return nil
}

func (s *Service) verifyProduct(ctx context.Context, productID *uuid.UUID, storeID int64) error {
	if productID == nil {
		return nil
	}
	if *productID == uuid.Nil() {
		return apperr.ForUser(apperr.KindInvalidInput, text.PostProductInvalid(uitext.LocaleFrom(ctx))).On("ProductID")
	}
	err := s.d.Products.VerifyProduct(ctx, *productID, storeID)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrProductNotAvailable):
		return apperr.ForUser(apperr.KindInvalidInput, text.PostProductNotAvailable(uitext.LocaleFrom(ctx))).On("ProductID")
	case errors.Is(err, ErrProductNotOwned):
		return apperr.ForUser(apperr.KindInvalidInput, text.PostProductNotOwned(uitext.LocaleFrom(ctx))).On("ProductID")
	default:
		return apperr.WithCause(apperr.ForUser(apperr.KindUnavailable, text.PostProductUnverifiable(uitext.LocaleFrom(ctx))), err)
	}
}

func uploaderFor(st seller.Store, actor *delegatedactor.Actor) media.Uploader {
	if actor != nil {
		return media.Uploader{ID: actor.AdminID, Admin: true, Store: st.StoreID}
	}
	return media.Uploader{ID: st.AccountID}
}

func (s *Service) confirmImage(ctx context.Context, st seller.Store, token string, actor *delegatedactor.Actor) (*media.ConfirmedAsset, error) {
	if token == "" {
		return nil, nil
	}
	a, err := media.ConfirmField(ctx, s.d.Media, uploaderFor(st, actor), "ImageToken", token, media.VisibilityPublic)
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Service) writeTags(ctx context.Context, q *store.Queries, postID uuid.UUID, tags []hashtag.Tag) error {
	if err := q.DeletePostHashtags(ctx, postID); err != nil {
		return fmt.Errorf("social：清除貼文標籤：%w", err)
	}
	for i, t := range tags {
		if err := q.InsertPostHashtag(ctx, store.InsertPostHashtagParams{PostID: postID, Position: int16(i), Name: t.Name, DisplayName: t.Display}); err != nil {
			return fmt.Errorf("social：寫入貼文標籤：%w", err)
		}
	}
	return nil
}

func (s *Service) publishedEvent(ctx context.Context, p store.SocialPost, now time.Time, origin model.PostOrigin, sc store.SocialPostSchedule, actor *delegatedactor.Actor) error {
	e := model.PostPublished{
		EventID: uuid.NewV7(), OccurredAt: now, PostID: p.ID, StoreID: p.StoreID,
		Preview: model.TruncateRunes(p.Body, model.PreviewMaxRunes), Version: p.Version, Origin: origin, Actor: actor,
	}
	if origin == model.OriginScheduled {
		e.ScheduleID, e.ScheduledBy = sc.ID, model.ScheduledBy{Kind: model.ScheduleKind(sc.ScheduledByKind), Ref: sc.ScheduledByRef}
	}
	return delegatedactor.Publish(ctx, s.d.Events, e, actor)
}

func (s *Service) postWritten(p model.Post, actor *delegatedactor.Actor) model.PostWritten {
	return model.PostWritten{
		EventID: uuid.NewV7(), OccurredAt: s.d.Now().UTC(), PostID: p.ID, StoreID: p.StoreID,
		Preview: model.TruncateRunes(p.Body, model.PreviewMaxRunes), Version: p.Version, Actor: actor,
	}
}

func (s *Service) rowWritten(row store.SocialPost, actor *delegatedactor.Actor) model.PostWritten {
	return s.postWritten(model.Post{ID: row.ID, StoreID: row.StoreID, Body: row.Body, Version: row.Version}, actor)
}

func (s *Service) publishLocked(ctx context.Context, q *store.Queries, row store.SocialPost, now time.Time, origin model.PostOrigin, sc store.SocialPostSchedule, actor *delegatedactor.Actor) error {
	if err := requirePublishable(ctx, row.Body, row.ImageKey != nil); err != nil {
		return err
	}
	upd, err := q.SetPostStatus(ctx, store.SetPostStatusParams{ID: row.ID, Status: string(model.StatusPublished), Now: now, ExpectedVersion: row.Version})
	if errors.Is(err, pgx.ErrNoRows) {
		return versionConflict(ctx)
	}
	if err != nil {
		return fmt.Errorf("social：發布貼文 %s：%w", row.ID, err)
	}
	if err := s.publishedEvent(ctx, upd, now, origin, sc, actor); err != nil {
		return err
	}
	if err := s.ContentChanged(ctx, row.ID); err != nil {
		return err
	}
	return s.d.Cache.BustPost(ctx, row.ID, row.StoreID)
}

func (s *Service) ContentChanged(ctx context.Context, postID uuid.UUID) error {
	return events.PublishRequired(ctx, s.d.Events, model.PostContentChanged{PostID: postID}, model.ContentSubscriber)
}

func (s *Service) rejectIfUnderReview(ctx context.Context, postID uuid.UUID) error {
	pending, err := store.New(s.d.DB.Conn(ctx)).HasPendingMatchReview(ctx, postID)
	if err != nil {
		return fmt.Errorf("social：讀取貼文的重刊比對待審 %s：%w", postID, err)
	}
	if pending {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the post has a pending content match review").WithReason(apperr.ReasonContentMatchReviewPending)
	}
	return nil
}

func (s *Service) Create(ctx context.Context, st seller.Store, in model.CreatePostInput, actor *delegatedactor.Actor) (model.Post, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, seller.CapMarketing); err != nil {
		return model.Post{}, err
	}
	body, err := textcheck.Body(uitext.LocaleFrom(ctx), "Body", textcheck.PostBody, in.Body, model.MaxPostBodyRunes, false)
	if err != nil {
		return model.Post{}, err
	}
	tags, err := hashtag.RequireSet(uitext.LocaleFrom(ctx), in.Hashtags)
	if err != nil {
		return model.Post{}, err
	}
	if in.Publish && in.Schedule != nil {
		return model.Post{}, errors.New("social：建立貼文不能同時立即發布與排程")
	}
	if in.Publish || in.Schedule != nil {
		if err := checkPublishable(ctx, body, in.ImageToken != ""); err != nil {
			return model.Post{}, err
		}
	}
	now := s.d.Now().UTC()
	var publishAt time.Time
	var by model.ScheduledBy
	if in.Schedule != nil {
		if by, err = s.scheduledBy(st, in.Schedule.By, actor); err != nil {
			return model.Post{}, err
		}
		if publishAt, err = scheduleTime(ctx, in.Schedule.PublishAt, now); err != nil {
			return model.Post{}, err
		}
	}
	if err := s.verifyProduct(ctx, in.ProductID, st.StoreID); err != nil {
		return model.Post{}, err
	}
	id := s.d.NewID()
	params := store.InsertPostParams{ID: id, StoreID: st.StoreID, Body: body, ProductID: in.ProductID, Status: string(model.StatusDraft), Now: now}
	if in.Publish {
		params.Status, params.PublishedAt = string(model.StatusPublished), &now
	}
	var out model.Post
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		asset, err := s.confirmImage(ctx, st, in.ImageToken, actor)
		if err != nil {
			return err
		}
		if asset != nil {
			params.ImageKey, params.ImageAssetID = &asset.ObjectKey, &asset.ID
		}
		row, err := q.InsertPost(ctx, params)
		if err != nil {
			return fmt.Errorf("social：新增貼文：%w", err)
		}
		if err := s.writeTags(ctx, q, id, tags); err != nil {
			return err
		}
		if in.Publish {
			if err := s.publishedEvent(ctx, row, now, model.OriginDirect, store.SocialPostSchedule{}, actor.ForEvent("publish")); err != nil {
				return err
			}
			if err := s.ContentChanged(ctx, id); err != nil {
				return err
			}
			if err := s.d.Cache.BustPost(ctx, id, st.StoreID); err != nil {
				return err
			}
		}
		if in.Schedule != nil {
			inserted, err := s.insertSchedule(ctx, q, row, publishAt, by, now)
			if err != nil {
				return err
			}
			scheduled := actor.ForEvent("schedule")
			if err := delegatedactor.Publish(ctx, s.d.Events, scheduledEvent(s.rowWritten(row, scheduled), inserted), scheduled); err != nil {
				return err
			}
		}
		if out, err = s.Own(ctx, st.StoreID, id); err != nil {
			return err
		}
		return delegatedactor.Publish(ctx, s.d.Events, model.PostCreated{PostWritten: s.postWritten(out, actor)}, actor)
	})
	if err != nil {
		return model.Post{}, err
	}
	return out, nil
}

func (s *Service) lockOwned(ctx context.Context, q *store.Queries, storeID int64, id uuid.UUID) (store.SocialPost, error) {
	row, err := q.LockPost(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.SocialPost{}, notFound(ctx)
	}
	if err != nil {
		return store.SocialPost{}, fmt.Errorf("social：鎖定貼文 %s：%w", id, err)
	}
	if row.StoreID != storeID {
		return store.SocialPost{}, s.foreignWriteError(ctx, id)
	}
	return row, nil
}

func rejectIfTakenDown(ctx context.Context, q *store.Queries, postID uuid.UUID, msg uitext.Message) error {
	down, err := q.PostIsTakenDown(ctx, &postID)
	if err != nil {
		return fmt.Errorf("social：讀取貼文的下架 %s：%w", postID, err)
	}
	if down {
		return apperr.ForUser(apperr.KindFailedPrecondition, msg)
	}
	return nil
}

func (s *Service) foreignWriteError(ctx context.Context, id uuid.UUID) error {
	pub, err := reads.One[reads.BoolRow](ctx, s.d.DB.Conn(ctx), reads.PostIsPublic(id, s.d.Now().UTC(), visibility.Viewer{}))
	if err != nil {
		return fmt.Errorf("social：判斷貼文 %s 是否公開：%w", id, err)
	}
	if pub.Value {
		return apperr.ForUser(apperr.KindPermissionDenied, text.PostOwnerOnly(uitext.LocaleFrom(ctx)))
	}
	return notFound(ctx)
}

func (s *Service) Update(ctx context.Context, st seller.Store, in model.UpdatePostInput, actor *delegatedactor.Actor) (model.Post, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, seller.CapMarketing); err != nil {
		return model.Post{}, err
	}
	if in.Version <= 0 {
		return model.Post{}, apperr.ForUser(apperr.KindInvalidInput, text.PostUpdateEtagRequired(uitext.LocaleFrom(ctx)))
	}
	var newBody *string
	if in.Body != nil {
		b, err := textcheck.Body(uitext.LocaleFrom(ctx), "Body", textcheck.PostBody, *in.Body, model.MaxPostBodyRunes, false)
		if err != nil {
			return model.Post{}, err
		}
		newBody = &b
	}
	var err error
	var tags []hashtag.Tag
	if in.Hashtags != nil {
		if tags, err = hashtag.RequireSet(uitext.LocaleFrom(ctx), *in.Hashtags); err != nil {
			return model.Post{}, err
		}
	}
	if in.ClearImage && in.ImageToken != "" {
		return model.Post{}, apperr.ForUser(apperr.KindInvalidInput, text.PostImageReplaceAndClear(uitext.LocaleFrom(ctx))).On("ClearImage")
	}
	if in.SetProduct {
		if err := s.verifyProduct(ctx, in.ProductID, st.StoreID); err != nil {
			return model.Post{}, err
		}
	}
	now := s.d.Now().UTC()
	var out model.Post
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := s.lockOwned(ctx, q, st.StoreID, in.PostID)
		if err != nil {
			return err
		}
		if err := rejectIfTakenDown(ctx, q, row.ID, text.PostUpdateTakenDown(uitext.LocaleFrom(ctx))); err != nil {
			return err
		}
		if row.Version != in.Version {
			return versionConflict(ctx)
		}
		body, productID := row.Body, row.ProductID
		if newBody != nil {
			body = *newBody
		}
		if in.SetProduct {
			productID = in.ProductID
		}
		hasImage := row.ImageKey != nil && !in.ClearImage || in.ImageToken != ""
		scheduled, err := s.hasPendingSchedule(ctx, q, in.PostID)
		if err != nil {
			return err
		}
		if row.Status == string(model.StatusPublished) || scheduled {
			if err := checkPublishable(ctx, body, hasImage); err != nil {
				return err
			}
		}
		params := store.UpdatePostParams{ID: in.PostID, Body: body, ProductID: productID, ClearImage: in.ClearImage, Now: now, ExpectedVersion: in.Version}
		asset, err := s.confirmImage(ctx, st, in.ImageToken, actor)
		if err != nil {
			return err
		}
		if asset != nil {
			params.NewImageKey, params.NewImageAssetID = &asset.ObjectKey, &asset.ID
		}
		upd, err := q.UpdatePost(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return versionConflict(ctx)
		}
		if err != nil {
			return fmt.Errorf("social：修改貼文 %s：%w", in.PostID, err)
		}
		if in.Hashtags != nil {
			if err := s.writeTags(ctx, q, in.PostID, tags); err != nil {
				return err
			}
		}
		kept := row.ImageAssetID
		if in.ClearImage {
			kept = nil
		}
		if asset != nil {
			kept = &asset.ID
		}
		if retired := media.RetiredAssets(media.AssetIDs(row.ImageAssetID), media.AssetIDs(kept)); len(retired) > 0 {
			if err := s.d.Media.MarkDeleted(ctx, retired); err != nil {
				return err
			}
		}
		if upd.Status == string(model.StatusPublished) {
			if model.ContentIdentity(row.Body, model.ImageIDs(row.ImageAssetID)...) != model.ContentIdentity(upd.Body, model.ImageIDs(upd.ImageAssetID)...) {
				if err := s.ContentChanged(ctx, in.PostID); err != nil {
					return err
				}
			}
			if err := s.d.Cache.BustPost(ctx, in.PostID, st.StoreID); err != nil {
				return err
			}
		}
		if out, err = s.Own(ctx, st.StoreID, in.PostID); err != nil {
			return err
		}
		return delegatedactor.Publish(ctx, s.d.Events, model.PostUpdated{PostWritten: s.postWritten(out, actor)}, actor)
	})
	if err != nil {
		return model.Post{}, err
	}
	return out, nil
}

func (s *Service) Publish(ctx context.Context, st seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (model.Post, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, seller.CapMarketing); err != nil {
		return model.Post{}, err
	}
	if version <= 0 {
		return model.Post{}, apperr.ForUser(apperr.KindInvalidInput, text.PostPublishEtagRequired(uitext.LocaleFrom(ctx)))
	}
	now := s.d.Now().UTC()
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := s.lockOwned(ctx, q, st.StoreID, postID)
		if err != nil {
			return err
		}
		if err := rejectIfTakenDown(ctx, q, row.ID, text.PostPublishTakenDown(uitext.LocaleFrom(ctx))); err != nil {
			return err
		}
		if err := s.rejectIfUnderReview(ctx, row.ID); err != nil {
			return err
		}
		if row.Status == string(model.StatusPublished) {
			w := s.rowWritten(row, actor)
			return delegatedactor.Publish(ctx, s.d.Events, model.PostPublishRepeated{PostWritten: w}, actor)
		}
		if row.Version != version {
			return versionConflict(ctx)
		}
		if _, err := s.d.Cancel.FromLockedPosts(ctx, []uuid.UUID{postID}, model.CancelReplaced, now, schedule.CallerBumps); err != nil {
			return err
		}
		if err := s.publishLocked(ctx, q, row, now, model.OriginDirect, store.SocialPostSchedule{}, actor); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return model.Post{}, err
	}
	return s.Own(ctx, st.StoreID, postID)
}

func (s *Service) Unpublish(ctx context.Context, st seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) (model.Post, error) {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, seller.CapContentContract); err != nil {
		return model.Post{}, err
	}
	if version <= 0 {
		return model.Post{}, apperr.ForUser(apperr.KindInvalidInput, text.PostUnpublishEtagRequired(uitext.LocaleFrom(ctx)))
	}
	now := s.d.Now().UTC()
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := s.lockOwned(ctx, q, st.StoreID, postID)
		if err != nil {
			return err
		}
		switch model.PostStatus(row.Status) {
		case model.StatusUnpublished:
			w := s.rowWritten(row, actor)
			return delegatedactor.Publish(ctx, s.d.Events, model.PostUnpublishRepeated{PostWritten: w}, actor)
		case model.StatusDraft:
			return apperr.ForUser(apperr.KindFailedPrecondition, text.PostUnpublishDraft(uitext.LocaleFrom(ctx)))
		case model.StatusPublished:
		}
		if row.Version != version {
			return versionConflict(ctx)
		}
		upd, err := q.SetPostStatus(ctx, store.SetPostStatusParams{ID: postID, Status: string(model.StatusUnpublished), Now: now, ExpectedVersion: version})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return versionConflict(ctx)
			}
			return fmt.Errorf("social：下架貼文 %s：%w", postID, err)
		}
		if err := s.d.Cache.BustPost(ctx, postID, st.StoreID); err != nil {
			return err
		}
		w := s.rowWritten(upd, actor)
		return delegatedactor.Publish(ctx, s.d.Events, model.PostUnpublished{PostWritten: w}, actor)
	})
	if err != nil {
		return model.Post{}, err
	}
	return s.Own(ctx, st.StoreID, postID)
}

func (s *Service) DeleteOwn(ctx context.Context, st seller.Store, postID uuid.UUID, version int64, actor *delegatedactor.Actor) error {
	if err := seller.Authorize(uitext.LocaleFrom(ctx), st, seller.CapContentContract); err != nil {
		return err
	}
	now := s.d.Now().UTC()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := s.lockOwned(ctx, q, st.StoreID, postID)
		if err != nil {
			return err
		}
		if _, err := s.d.Cancel.FromLockedPosts(ctx, []uuid.UUID{postID}, model.CancelDeleted, now, schedule.CallerBumps); err != nil {
			return err
		}
		n, err := q.SoftDeletePost(ctx, store.SoftDeletePostParams{ID: postID, Now: &now, ExpectedVersion: version})
		if err != nil {
			return fmt.Errorf("social：刪除貼文 %s：%w", postID, err)
		}
		if n == 0 {
			return versionConflict(ctx)
		}
		if err := s.d.Cache.BustPost(ctx, postID, st.StoreID); err != nil {
			return err
		}
		return delegatedactor.Publish(ctx, s.d.Events, model.PostDeleted{PostWritten: s.rowWritten(row, actor)}, actor)
	})
}

func validStatus(s model.PostStatus) bool {
	for _, v := range model.PostStatusValues() {
		if v == s {
			return true
		}
	}
	return false
}

func errInvalidStatus(ctx context.Context) error {
	return apperr.ForUser(apperr.KindInvalidInput, text.PostStatusInvalid(uitext.LocaleFrom(ctx))).On("Status")
}
func errNegative(ctx context.Context) error {
	return apperr.ForUser(apperr.KindInvalidInput, text.QueryCountNegative(uitext.LocaleFrom(ctx)))
}
func errBadWindow(ctx context.Context) error {
	return apperr.ForUser(apperr.KindInvalidInput, text.QueryWindowOrder(uitext.LocaleFrom(ctx)))
}
func errWindowTooLong(ctx context.Context) error {
	return apperr.ForUser(apperr.KindInvalidInput, text.QueryWindowTooLong(uitext.LocaleFrom(ctx), text.QueryWindowTooLongArgs{Days: int(model.MaxTrendingWindow / (24 * time.Hour))}))
}
