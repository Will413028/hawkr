package sanction

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/readcache"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/reads"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/social/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
)

type Deps struct {
	DB     *db.DB
	Events *events.Bus
	Cache  readcache.Cache
	NewID  func() uuid.UUID
	Now    func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

func (s *Service) q(ctx context.Context) *store.Queries { return store.New(s.d.DB.Conn(ctx)) }

func (s *Service) Owner(ctx context.Context, t model.Target) (model.ContentOwner, error) {
	now := s.d.Now().UTC()
	switch t.Kind {
	case model.TargetComment:
		r, err := reads.One[reads.OwnerRow](ctx, s.d.DB.Conn(ctx), reads.GetCommentOwner(t.ID, now))
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ContentOwner{}, nil
		}
		if err != nil {
			return model.ContentOwner{}, fmt.Errorf("social：讀取留言的歸屬 %s：%w", t.ID, err)
		}
		return model.ContentOwner{Exists: r.ExistsNow, Author: model.Actor{Kind: model.ActorKind(r.ActorKind), ID: r.ActorID}, StoreID: r.StoreID, Readable: r.Readable}, nil
	case model.TargetForumEntry:
		r, err := reads.One[reads.OwnerRow](ctx, s.d.DB.Conn(ctx), reads.GetForumEntryOwner(t.ID, now))
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ContentOwner{}, nil
		}
		if err != nil {
			return model.ContentOwner{}, fmt.Errorf("social：讀取討論區留言的歸屬 %s：%w", t.ID, err)
		}
		return model.ContentOwner{Exists: r.ExistsNow, Author: model.Actor{Kind: model.ActorKind(r.ActorKind), ID: r.ActorID}, StoreID: r.StoreID, Readable: r.Readable}, nil
	case model.TargetPost:
		r, err := reads.One[reads.PostOwnerRow](ctx, s.d.DB.Conn(ctx), reads.GetPostOwner(t.ID, now))
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ContentOwner{}, nil
		}
		if err != nil {
			return model.ContentOwner{}, fmt.Errorf("social：讀取貼文的歸屬 %s：%w", t.ID, err)
		}
		return model.ContentOwner{Exists: r.ExistsNow, Author: model.Actor{Kind: model.ActorStore, ID: r.StoreID}, StoreID: r.StoreID, Readable: r.Readable}, nil
	}
	return model.ContentOwner{}, apperr.ForUser(apperr.KindInvalidInput, text.HideTargetKindInvalid()).On("Target")
}

func (s *Service) AuthorFor(ctx context.Context, c model.Caller, t model.Target) (model.ContentAuthor, error) {
	if t.Kind != model.TargetComment && t.Kind != model.TargetForumEntry {
		return model.ContentAuthor{}, apperr.ForUser(apperr.KindInvalidInput, text.HideTargetKindInvalid()).On("Target")
	}
	now := s.d.Now().UTC()
	conn := s.d.DB.Conn(ctx)
	var queries []reads.Stmt
	comment := t.Kind == model.TargetComment
	if c.Store != nil {
		if comment {
			queries = append(queries, reads.OwnerCommentAuthor(t.ID, c.Store.StoreID))
		} else {
			queries = append(queries, reads.OwnerForumEntryAuthor(t.ID, c.Store.StoreID))
		}
	}
	if c.BuyerID > 0 {
		if comment {
			queries = append(queries, reads.ReadableCommentAuthor(t.ID, now, c.BuyerID))
		} else {
			queries = append(queries, reads.ReadableForumEntryAuthor(t.ID, now, c.BuyerID))
		}
	}
	for _, q := range queries {
		r, err := reads.One[reads.AuthorRow](ctx, conn, q)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return model.ContentAuthor{}, fmt.Errorf("social：讀取內容的作者 %s：%w", t.ID, err)
		}
		return model.ContentAuthor{Found: true, Author: model.Actor{Kind: model.ActorKind(r.ActorKind), ID: r.ActorID}, StoreID: r.StoreID}, nil
	}
	return model.ContentAuthor{}, nil
}

func (s *Service) EvidenceContent(ctx context.Context, t model.Target) (model.EvidenceContent, error) {
	o, err := s.Owner(ctx, t)
	if err != nil {
		return model.EvidenceContent{}, err
	}
	if !o.Exists {
		return model.EvidenceContent{}, nil
	}
	out := model.EvidenceContent{Exists: true, Author: o.Author, StoreID: o.StoreID, Readable: o.Readable, MediaRefs: []string{}}
	q := s.q(ctx)
	switch t.Kind {
	case model.TargetComment:
		r, err := q.ReadCommentForEvidence(ctx, t.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !r.ExistsNow) {
			return model.EvidenceContent{}, nil
		}
		if err != nil {
			return model.EvidenceContent{}, fmt.Errorf("social: read comment evidence content %s: %w", t.ID, err)
		}
		out.Body, out.AuthoredAt, out.PostID = deref(r.Body), r.AuthoredAt, r.PostID
	case model.TargetForumEntry:
		r, err := q.ReadForumEntryForEvidence(ctx, t.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !r.ExistsNow) {
			return model.EvidenceContent{}, nil
		}
		if err != nil {
			return model.EvidenceContent{}, fmt.Errorf("social: read forum evidence content %s: %w", t.ID, err)
		}
		out.Body, out.AuthoredAt, out.ThreadID = deref(r.Body), r.AuthoredAt, r.ThreadID
	case model.TargetPost:
		r, err := q.ReadPostForEvidence(ctx, t.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !r.ExistsNow) {
			return model.EvidenceContent{}, nil
		}
		if err != nil {
			return model.EvidenceContent{}, fmt.Errorf("social: read post evidence content %s: %w", t.ID, err)
		}
		out.Body, out.AuthoredAt, out.PostID = r.Body, r.AuthoredAt, t.ID
		if r.ImageAssetID != nil {
			out.MediaRefs = append(out.MediaRefs, r.ImageAssetID.String())
		}
	default:
		return model.EvidenceContent{}, apperr.ForUser(apperr.KindInvalidInput, text.HideTargetKindInvalid()).On("Target")
	}
	return out, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *Service) AvailableLinks(ctx context.Context, postIDs []uuid.UUID, threads []model.ForumThread) (model.LinkAvailability, error) {
	out := model.LinkAvailability{Posts: map[uuid.UUID]bool{}, Threads: map[model.ForumThread]bool{}}
	q := s.q(ctx)
	if len(postIDs) > 0 {
		ids, err := q.AvailableLinkPosts(ctx, postIDs)
		if err != nil {
			return model.LinkAvailability{}, fmt.Errorf("social：讀取連結的貼文是否存在：%w", err)
		}
		for _, id := range ids {
			out.Posts[id] = true
		}
	}
	if len(threads) > 0 {
		ids := make([]uuid.UUID, len(threads))
		for i, t := range threads {
			ids[i] = t.ThreadID
		}
		rows, err := reads.Many[reads.EntryRow](ctx, s.d.DB.Conn(ctx), reads.ForumThreadsReadable(ids, s.d.Now().UTC()))
		if err != nil {
			return model.LinkAvailability{}, fmt.Errorf("social：讀取連結的討論串是否對外可讀：%w", err)
		}
		for _, r := range rows {
			out.Threads[model.ForumThread{StoreID: r.StoreID, ThreadID: r.ID}] = true
		}
	}
	return out, nil
}

func (s *Service) ContentPreviews(ctx context.Context, ids []uuid.UUID) ([]model.ContentPreview, error) {
	rows, err := s.q(ctx).ContentPreviewsByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("social：讀取下架的買家內容：%w", err)
	}
	out := make([]model.ContentPreview, len(rows))
	for i, r := range rows {
		item := model.ContentPreview{Target: model.Target{Kind: model.TargetKind(r.ContentKind), ID: r.ContentID}, Body: r.Body}
		if item.Target.Kind == model.TargetComment {
			item.PostID = &r.PostID
		} else {
			item.StoreID = &r.StoreID
		}
		out[i] = item
	}
	return out, nil
}

func (s *Service) ContentVisible(ctx context.Context, id uuid.UUID) (bool, error) {
	visible, err := s.q(ctx).TakedownContentVisible(ctx, id)
	if err != nil {
		return false, fmt.Errorf("social：讀取內容是否可見 %s：%w", id, err)
	}
	return visible, nil
}
