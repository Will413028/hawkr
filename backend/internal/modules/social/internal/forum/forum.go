package forum

import (
	"bytes"
	"context"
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
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/textcheck"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type Deps struct {
	DB     *db.DB
	Actors actor.Resolver
	NewID  func() uuid.UUID
	Now    func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func entryNotFound(ctx context.Context) error {
	return apperr.ForUser(apperr.KindNotFound, text.ForumEntryNotFound(uitext.LocaleFrom(ctx)))
}

func authorOf(e store.SocialForumEntry) model.Actor {
	return model.Actor{Kind: model.ActorKind(e.ActorKind), ID: e.ActorID}
}

func visible(e store.SocialForumEntry) model.ForumEntry {
	return model.ForumEntry{
		ID: e.ID, StoreID: e.StoreID, ParentID: e.ParentID, ReplyToID: e.ReplyToID, State: model.CommentVisible,
		Actor: authorOf(e), Body: model.BodyText(e.Body), CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt, Version: e.Version,
	}
}

func versionConflict(ctx context.Context) error {
	return apperr.DeveloperOnly(apperr.KindVersionConflict, "the comment was modified since it was read")
}

func withStats(ctx context.Context, q *store.Queries, out model.ForumEntry) (model.ForumEntry, error) {
	n, err := q.GetForumEntryReplyCount(ctx, out.ID)
	if err != nil {
		return model.ForumEntry{}, fmt.Errorf("social：讀取討論區留言的計數 %s：%w", out.ID, err)
	}
	out.ReplyCount = n
	return out, nil
}

func (s *Service) currentOf(ctx context.Context, q *store.Queries, row store.SocialForumEntry) (model.ForumEntry, error) {
	st, err := reads.One[reads.StateRow](ctx, s.d.DB.Conn(ctx), reads.ForumEntryState(row.ID))
	if err != nil {
		return model.ForumEntry{}, fmt.Errorf("social：讀取討論區留言的狀態 %s：%w", row.ID, err)
	}
	out := visible(row)
	if out.State = model.CommentState(st.State); out.State != model.CommentVisible {
		out.Actor, out.Body = model.Actor{}, ""
	}
	return withStats(ctx, q, out)
}

func (s *Service) Readable(ctx context.Context, c model.Caller, storeID int64, now time.Time) (bool, error) {
	ok, err := reads.Flag(ctx, s.d.DB.Conn(ctx), reads.ForumIsReadable(storeID, now, actor.ViewerFor(c, storeID)))
	if err != nil {
		return false, fmt.Errorf("social：讀取店家 %d：%w", storeID, err)
	}
	return ok, nil
}

func (s *Service) Create(ctx context.Context, c model.Caller, in model.ForumInput) (model.ForumEntry, error) {
	body, err := textcheck.Body(uitext.LocaleFrom(ctx), "Body", textcheck.Comment, in.Body, model.MaxCommentBodyRunes, true)
	if err != nil {
		return model.ForumEntry{}, err
	}
	if in.ReplyToID != nil && in.ParentID == nil {
		return model.ForumEntry{}, apperr.ForUser(apperr.KindInvalidInput, text.ReplyParentRequired(uitext.LocaleFrom(ctx))).On("ReplyToID")
	}
	now := s.d.Now().UTC()
	var created store.SocialForumEntry
	var replayed model.ForumEntry
	var isReplay bool
	var hash []byte
	if in.RequestID != nil {
		hash = model.RequestHash("forum", rpcID(in.StoreID), model.OptionalID(in.ParentID), model.OptionalID(in.ReplyToID), body)
	}
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		viewer := actor.ViewerFor(c, in.StoreID)
		readable, err := s.Readable(ctx, c, in.StoreID, now)
		if err != nil {
			return err
		}
		if !readable {
			return apperr.ForUser(apperr.KindNotFound, text.ForumStoreNotFound(uitext.LocaleFrom(ctx)))
		}
		a, err := s.d.Actors.ForWrite(ctx, c, in.StoreID, seller.CapMarketing)
		if err != nil {
			return err
		}
		if row, ok, err := s.replay(ctx, q, a, in.RequestID, hash); err != nil || ok {
			if err == nil {
				isReplay = true
				replayed, err = s.currentOf(ctx, q, row)
			}
			return err
		}
		var parentID, replyToID *uuid.UUID
		if in.ParentID != nil {
			parent, err := q.GetForumEntry(ctx, *in.ParentID)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && (parent.DeletedAt != nil || parent.StoreID != in.StoreID) {
				return entryNotFound(ctx)
			}
			if err != nil {
				return fmt.Errorf("social：讀取討論區留言 %s：%w", *in.ParentID, err)
			}
			if gone, err := q.AuthorIsInactive(ctx, store.AuthorIsInactiveParams{ActorKind: parent.ActorKind, ActorID: parent.ActorID}); err != nil {
				return fmt.Errorf("social：讀取作者是否停用：%w", err)
			} else if gone {
				return entryNotFound(ctx)
			}
			top := parent.ID
			if parent.ParentID != nil {
				top = *parent.ParentID
			}
			parentID = &top
			target := top
			if in.ReplyToID != nil {
				target = *in.ReplyToID
			}
			ok, err := reads.Flag(ctx, s.d.DB.Conn(ctx), reads.ForumReplyTargetIsReadable(target, in.StoreID, top, viewer))
			if err != nil {
				return fmt.Errorf("social：讀取討論區留言 %s：%w", target, err)
			}
			if !ok {
				return apperr.ForUser(apperr.KindInvalidInput, text.ReplySameThreadOnly(uitext.LocaleFrom(ctx))).On("ReplyToID")
			}
			replyToID = &target
		}
		created, err = q.InsertForumEntry(ctx, store.InsertForumEntryParams{
			ID: s.d.NewID(), StoreID: in.StoreID, ParentID: parentID, ReplyToID: replyToID,
			ActorKind: string(a.Kind), ActorID: a.ID, Body: body, Now: now, RequestID: in.RequestID, RequestHash: hash,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			row, ok, rerr := s.replay(ctx, q, a, in.RequestID, hash)
			if rerr != nil {
				return rerr
			}
			if !ok {
				return fmt.Errorf("social：討論區留言的 request_id %s 衝突，卻查不到原本那一則", in.RequestID)
			}
			isReplay = true
			replayed, rerr = s.currentOf(ctx, q, row)
			return rerr
		}
		if err != nil {
			return fmt.Errorf("social：新增討論區留言：%w", err)
		}
		return nil
	})
	if err != nil {
		return model.ForumEntry{}, err
	}
	if isReplay {
		replayed.Readable = true
		return replayed, nil
	}
	out := visible(created)
	out.Readable = true
	return out, nil
}

func (s *Service) replay(ctx context.Context, q *store.Queries, a model.Actor, requestID *uuid.UUID, hash []byte) (store.SocialForumEntry, bool, error) {
	if requestID == nil {
		return store.SocialForumEntry{}, false, nil
	}
	row, err := q.ForumEntryByRequest(ctx, store.ForumEntryByRequestParams{ActorKind: string(a.Kind), ActorID: a.ID, RequestID: requestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.SocialForumEntry{}, false, nil
	}
	if err != nil {
		return store.SocialForumEntry{}, false, fmt.Errorf("social：讀取討論區留言的 request_id %s：%w", requestID, err)
	}
	if !bytes.Equal(row.RequestHash, hash) {
		return store.SocialForumEntry{}, false, apperr.ForUser(apperr.KindInvalidInput, text.RequestIdReused(uitext.LocaleFrom(ctx))).On("RequestID")
	}
	return row, true, nil
}

func rpcID(storeID int64) string { return strconv.FormatInt(storeID, 10) }

func (s *Service) Update(ctx context.Context, c model.Caller, id uuid.UUID, version int64, newText string) (model.ForumEntry, error) {
	body, err := textcheck.Body(uitext.LocaleFrom(ctx), "Body", textcheck.Comment, newText, model.MaxCommentBodyRunes, true)
	if err != nil {
		return model.ForumEntry{}, err
	}
	now := s.d.Now().UTC()
	var updated model.ForumEntry
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		pre, err := q.GetForumEntry(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && pre.DeletedAt != nil {
			return entryNotFound(ctx)
		}
		if err != nil {
			return fmt.Errorf("social：讀取討論區留言 %s：%w", id, err)
		}
		author := authorOf(pre)
		if !c.IsAuthor(author) {
			return apperr.ForUser(apperr.KindPermissionDenied, text.CommentEditAuthorOnly(uitext.LocaleFrom(ctx)))
		}
		if err := s.d.Actors.ForAuthor(ctx, c, author, pre.StoreID, seller.CapMarketing); err != nil {
			return err
		}
		row, err := q.LockForumEntry(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && row.DeletedAt != nil {
			return entryNotFound(ctx)
		}
		if err != nil {
			return fmt.Errorf("social：鎖定討論區留言 %s：%w", id, err)
		}
		hidden, err := reads.Flag(ctx, s.d.DB.Conn(ctx), reads.ForumEntryIsHidden(id))
		if err != nil {
			return fmt.Errorf("social：讀取討論區留言的隱藏 %s：%w", id, err)
		}
		if hidden {
			return apperr.ForUser(apperr.KindFailedPrecondition, text.CommentEditHidden(uitext.LocaleFrom(ctx)))
		}
		if row.Version != version {
			return versionConflict(ctx)
		}
		row2, err := q.UpdateForumEntryBody(ctx, store.UpdateForumEntryBodyParams{ID: id, Body: body, Now: now})
		if err != nil {
			return fmt.Errorf("social：修改討論區留言 %s：%w", id, err)
		}
		updated, err = withStats(ctx, q, visible(row2))
		if err != nil {
			return err
		}
		updated.Readable, err = s.Readable(ctx, c, pre.StoreID, now)
		return err
	})
	if err != nil {
		return model.ForumEntry{}, err
	}
	return updated, nil
}

func (s *Service) Delete(ctx context.Context, c model.Caller, id uuid.UUID, version int64) error {
	now := s.d.Now().UTC()
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := s.q(ctx)
		row, err := q.LockForumEntry(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return entryNotFound(ctx)
		}
		if err != nil {
			return fmt.Errorf("social：鎖定討論區留言 %s：%w", id, err)
		}
		isAuthor := c.IsAuthor(authorOf(row))
		ownsStore := c.OwnsStore(row.StoreID)
		if !isAuthor && !ownsStore {
			return apperr.ForUser(apperr.KindPermissionDenied, text.ForumDeleteAuthorOrStoreOnly(uitext.LocaleFrom(ctx)))
		}
		if gone, err := q.AuthorIsInactive(ctx, store.AuthorIsInactiveParams{ActorKind: row.ActorKind, ActorID: row.ActorID}); err != nil {
			return fmt.Errorf("social：讀取作者是否停用：%w", err)
		} else if gone && !isAuthor {
			return nil
		}
		if row.DeletedAt != nil {
			return nil
		}
		if version != 0 && row.Version != version {
			return versionConflict(ctx)
		}
		if ownsStore || row.ActorKind == string(model.ActorStore) {
			if err := seller.Authorize(uitext.LocaleFrom(ctx), *c.Store, seller.CapContentContract); err != nil {
				return err
			}
		}
		if _, err := q.SoftDeleteForumEntry(ctx, store.SoftDeleteForumEntryParams{ID: id, Now: &now}); err != nil {
			return fmt.Errorf("social：刪除討論區留言 %s：%w", id, err)
		}
		return nil
	})
}

func toEntry(r reads.EntryRow) model.ForumEntry {
	out := model.ForumEntry{
		ID: r.ID, StoreID: r.StoreID, ParentID: r.ParentID, ReplyToID: r.ReplyToID, State: model.CommentState(r.State),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: r.Version, ReplyCount: r.ReplyCount,
	}
	if out.State == model.CommentVisible {
		out.Actor = model.Actor{Kind: model.ActorKind(r.ActorKind), ID: r.ActorID}
		out.Body = r.Body
	}
	return out
}

func (s *Service) finish(ctx context.Context, c model.Caller, storeID int64, rows []reads.EntryRow, size int32, now time.Time) (model.ForumPage, error) {
	out := pageOf(rows, size)
	if len(rows) == 0 {
		var err error
		if out.Readable, err = s.Readable(ctx, c, storeID, now); err != nil {
			return model.ForumPage{}, err
		}
	}
	return out, nil
}

func pageOf(rows []reads.EntryRow, size int32) model.ForumPage {
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := model.ForumPage{Entries: make([]model.ForumEntry, len(rows)), Readable: len(rows) > 0}
	for i, r := range rows {
		out.Entries[i] = toEntry(r)
	}
	if more {
		last := rows[len(rows)-1]
		out.Next = &model.CommentCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return out
}

func (s *Service) ListTopLevel(ctx context.Context, c model.Caller, storeID int64, after *model.CommentCursor, size int32) (model.ForumPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.ForumPage{}, err
	}
	now := s.d.Now().UTC()
	at, id := after.Key()
	rows, err := reads.Many[reads.EntryRow](ctx, s.d.DB.Conn(ctx), reads.ListTopLevelForumEntries(storeID, now, actor.ViewerFor(c, storeID), reads.CommentPage{AfterCreated: at, AfterID: id, Limit: int64(size) + 1}))
	if err != nil {
		return model.ForumPage{}, fmt.Errorf("social：列出討論區留言：%w", err)
	}
	return s.finish(ctx, c, storeID, rows, size, now)
}

func (s *Service) ListReplies(ctx context.Context, c model.Caller, storeID int64, parentID uuid.UUID, after *model.CommentCursor, size int32) (model.ForumPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.ForumPage{}, err
	}
	parent, err := s.q(ctx).GetForumEntry(ctx, parentID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (parent.StoreID != storeID || parent.ParentID != nil) {
		return model.ForumPage{}, entryNotFound(ctx)
	}
	if err != nil {
		return model.ForumPage{}, fmt.Errorf("social：讀取討論區留言 %s：%w", parentID, err)
	}
	now := s.d.Now().UTC()
	at, id := after.Key()
	rows, err := reads.Many[reads.EntryRow](ctx, s.d.DB.Conn(ctx), reads.ListForumReplies(parentID, now, actor.ViewerFor(c, parent.StoreID), reads.CommentPage{AfterCreated: at, AfterID: id, Limit: int64(size) + 1}))
	if err != nil {
		return model.ForumPage{}, fmt.Errorf("social：列出討論區回覆：%w", err)
	}
	return s.finish(ctx, c, parent.StoreID, rows, size, now)
}

func (s *Service) GetThread(ctx context.Context, c model.Caller, storeID int64, threadID uuid.UUID, size int32) (model.ForumThreadView, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.ForumThreadView{}, err
	}
	now := s.d.Now().UTC()
	rows, err := reads.Many[reads.EntryRow](ctx, s.d.DB.Conn(ctx), reads.GetForumThreadTop(storeID, threadID, now, actor.ViewerFor(c, storeID)))
	if err != nil {
		return model.ForumThreadView{}, fmt.Errorf("social：讀取討論串 %s：%w", threadID, err)
	}
	if len(rows) == 0 {
		return model.ForumThreadView{}, entryNotFound(ctx)
	}
	replyRows, err := reads.Many[reads.EntryRow](ctx, s.d.DB.Conn(ctx), reads.ListForumReplies(threadID, now, actor.ViewerFor(c, storeID), reads.CommentPage{Limit: int64(size) + 1}))
	if err != nil {
		return model.ForumThreadView{}, fmt.Errorf("social：列出討論區回覆：%w", err)
	}
	replies := pageOf(replyRows, size)
	replies.Readable = true
	return model.ForumThreadView{Top: toEntry(rows[0]), Replies: replies}, nil
}
