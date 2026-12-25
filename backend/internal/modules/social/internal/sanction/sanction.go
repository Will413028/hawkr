package sanction

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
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
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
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

func checkReason(category, reason, sourceRef string, adminID int64) error {
	if !policy.Category(category).CommunityAssessable() {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideReasonCategoryInvalid()).On("Category")
	}
	if utf8.RuneCountInString(reason) > model.MaxHideReasonRunes {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideReasonTooLong(text.HideReasonTooLongArgs{Max: model.MaxHideReasonRunes})).On("Text")
	}
	if n := utf8.RuneCountInString(sourceRef); n > model.MaxSourceRefRunes {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideSourceRefTooLong(text.HideSourceRefTooLongArgs{Max: model.MaxSourceRefRunes})).On("SourceRef")
	}
	if adminID <= 0 {
		return apperr.ForUser(apperr.KindInvalidInput, text.HideAdminRequired()).On("AdminID")
	}
	return nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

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

func (s *Service) lockTarget(ctx context.Context, t model.Target) error {
	q := s.q(ctx)
	var err error
	if t.Kind == model.TargetComment {
		_, err = q.LockComment(ctx, t.ID)
	} else {
		_, err = q.LockForumEntry(ctx, t.ID)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("social：鎖定隱藏的目標 %s：%w", t.ID, err)
	}
	return nil
}

func (s *Service) requireBuyerContent(ctx context.Context, t model.Target) (model.ContentOwner, error) {
	if t.Kind != model.TargetComment && t.Kind != model.TargetForumEntry {
		return model.ContentOwner{}, apperr.ForUser(apperr.KindInvalidInput, text.HideTargetNotHideable()).On("Target")
	}
	if err := s.lockTarget(ctx, t); err != nil {
		return model.ContentOwner{}, err
	}
	o, err := s.Owner(ctx, t)
	if err != nil {
		return model.ContentOwner{}, err
	}
	if !o.Exists {
		return model.ContentOwner{}, apperr.ForUser(apperr.KindNotFound, text.HideContentNotFound())
	}
	if o.Author.Kind != model.ActorBuyer {
		return model.ContentOwner{}, apperr.ForUser(apperr.KindFailedPrecondition, text.HideStoreContent())
	}
	return o, nil
}

func toHide(r store.SocialHide, created bool) model.Hide {
	h := model.Hide{ID: r.ID, Category: r.ReasonCategory, Text: r.ReasonText, AdminID: r.AdminID, HiddenAt: r.HiddenAt, RestoredAt: r.RestoredAt, Created: created}
	if r.SourceRef != nil {
		h.SourceRef = *r.SourceRef
	}
	switch {
	case r.CommentID != nil:
		h.Target = model.Target{Kind: model.TargetComment, ID: *r.CommentID}
	case r.ForumEntryID != nil:
		h.Target = model.Target{Kind: model.TargetForumEntry, ID: *r.ForumEntryID}
	}
	return h
}

func (s *Service) bust(ctx context.Context, t model.Target, o model.ContentOwner, postID func() (uuid.UUID, error)) error {
	if t.Kind == model.TargetForumEntry {
		return s.d.Cache.BustStore(ctx, o.StoreID)
	}
	id, err := postID()
	if err != nil {
		return err
	}
	return s.d.Cache.BustPost(ctx, id, o.StoreID)
}

func (s *Service) postOf(ctx context.Context, t model.Target) func() (uuid.UUID, error) {
	return func() (uuid.UUID, error) {
		c, err := s.q(ctx).GetComment(ctx, t.ID)
		if err != nil {
			return uuid.UUID{}, fmt.Errorf("social：讀取留言 %s：%w", t.ID, err)
		}
		return c.SocialComment.PostID, nil
	}
}

func (s *Service) Hide(ctx context.Context, in model.HideInput) (model.Hide, error) {
	in.Text, in.SourceRef = trimtext.Trim(in.Text), trimtext.Trim(in.SourceRef)
	if err := checkReason(in.Category, in.Text, in.SourceRef, in.AdminID); err != nil {
		return model.Hide{}, err
	}
	var out model.Hide
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		o, err := s.requireBuyerContent(ctx, in.Target)
		if err != nil {
			return err
		}
		q := s.q(ctx)
		id := s.d.NewID()
		now := s.d.Now().UTC()
		var row store.SocialHide
		if in.Target.Kind == model.TargetComment {
			row, err = q.InsertCommentHide(ctx, store.InsertCommentHideParams{ID: id, CommentID: &in.Target.ID, ReasonCategory: in.Category, ReasonText: in.Text, SourceRef: optional(in.SourceRef), AdminID: in.AdminID, Now: now})
		} else {
			row, err = q.InsertForumEntryHide(ctx, store.InsertForumEntryHideParams{ID: id, ForumEntryID: &in.Target.ID, ReasonCategory: in.Category, ReasonText: in.Text, SourceRef: optional(in.SourceRef), AdminID: in.AdminID, Now: now})
		}
		if err != nil {
			return fmt.Errorf("social：隱藏 %s：%w", in.Target.ID, err)
		}
		out = toHide(row, row.ID == id)
		if !out.Created {
			return nil
		}
		if err := s.bust(ctx, in.Target, o, s.postOf(ctx, in.Target)); err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, model.ContentHidden{
			EventID: s.d.NewID(), OccurredAt: now, SanctionID: out.ID, Target: in.Target, Author: o.Author,
			Category: policy.Category(out.Category), SourceRef: out.SourceRef, AppealPath: policy.AppealNone,
		})
	})
	return out, err
}

func (s *Service) Restore(ctx context.Context, in model.RestoreInput) (model.Hide, error) {
	in.Reason = trimtext.Trim(in.Reason)
	if in.AdminID <= 0 {
		return model.Hide{}, apperr.ForUser(apperr.KindInvalidInput, text.HideAdminRequired()).On("AdminID")
	}
	if n := utf8.RuneCountInString(in.Reason); n < 1 || n > model.MaxHideReasonRunes {
		return model.Hide{}, apperr.ForUser(apperr.KindInvalidInput, text.HideRestoreReason(text.HideRestoreReasonArgs{Max: model.MaxHideReasonRunes})).On("Reason")
	}
	var out model.Hide
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		o, err := s.requireBuyerContent(ctx, in.Target)
		if err != nil {
			return err
		}
		q := s.q(ctx)
		now := s.d.Now().UTC()
		var row store.SocialHide
		var active bool
		missing := false
		if in.Target.Kind == model.TargetComment {
			row, err = q.RestoreCommentHide(ctx, store.RestoreCommentHideParams{CommentID: &in.Target.ID, AdminID: &in.AdminID, Reason: &in.Reason, Now: &now, SourceRef: optional(in.SourceRef)})
			if missing = errors.Is(err, pgx.ErrNoRows); missing {
				active, err = q.HasActiveCommentHide(ctx, &in.Target.ID)
			}
		} else {
			row, err = q.RestoreForumEntryHide(ctx, store.RestoreForumEntryHideParams{ForumEntryID: &in.Target.ID, AdminID: &in.AdminID, Reason: &in.Reason, Now: &now, SourceRef: optional(in.SourceRef)})
			if missing = errors.Is(err, pgx.ErrNoRows); missing {
				active, err = q.HasActiveForumEntryHide(ctx, &in.Target.ID)
			}
		}
		if missing && err == nil {
			if active {
				return apperr.ForUser(apperr.KindFailedPrecondition, text.HideSourceMismatch())
			}
			return apperr.ForUser(apperr.KindFailedPrecondition, text.HideNotHidden())
		}
		if err != nil {
			return fmt.Errorf("social：還原 %s：%w", in.Target.ID, err)
		}
		out = toHide(row, false)
		if err := s.bust(ctx, in.Target, o, s.postOf(ctx, in.Target)); err != nil {
			return err
		}
		return events.Publish(ctx, s.d.Events, model.ContentRestored{
			EventID: s.d.NewID(), OccurredAt: now, SanctionID: out.ID, Target: in.Target, Author: o.Author,
			Category: policy.Category(out.Category), SourceRef: out.SourceRef, AppealPath: policy.AppealNone,
		})
	})
	return out, err
}

func (s *Service) Warn(ctx context.Context, in model.WarnInput) (model.Sanction, error) {
	in.Text, in.SourceRef = trimtext.Trim(in.Text), trimtext.Trim(in.SourceRef)
	if in.BuyerID <= 0 {
		return model.Sanction{}, apperr.ForUser(apperr.KindInvalidInput, text.SanctionBuyerRequired()).On("BuyerID")
	}
	if err := checkReason(in.Category, in.Text, in.SourceRef, in.AdminID); err != nil {
		return model.Sanction{}, err
	}
	var out model.Sanction
	err := s.d.DB.InTx(ctx, func(ctx context.Context) error {
		now := s.d.Now().UTC()
		row, err := s.q(ctx).InsertSanction(ctx, store.InsertSanctionParams{
			ID: s.d.NewID(), BuyerID: in.BuyerID, Kind: string(model.SanctionWarning), ReasonCategory: in.Category, ReasonText: in.Text,
			SourceRef: optional(in.SourceRef), AdminID: in.AdminID, Now: now,
		})
		if err != nil {
			return fmt.Errorf("social：警告買家 %d：%w", in.BuyerID, err)
		}
		out = toSanction(row)
		return events.Publish(ctx, s.d.Events, model.BuyerWarned{
			EventID: s.d.NewID(), OccurredAt: now, SanctionID: out.ID, BuyerID: out.BuyerID,
			Category: policy.Category(out.Category), SourceRef: out.SourceRef, AppealPath: policy.AppealNone,
		})
	})
	return out, err
}

func toSanction(r store.SocialSanction) model.Sanction {
	out := model.Sanction{ID: r.ID, BuyerID: r.BuyerID, Kind: model.SanctionKind(r.Kind), Category: r.ReasonCategory, Text: r.ReasonText, AdminID: r.AdminID, CreatedAt: r.CreatedAt}
	if r.SourceRef != nil {
		out.SourceRef = *r.SourceRef
	}
	return out
}

func (s *Service) MySanctions(ctx context.Context, buyerID int64, after *model.SanctionCursor, size int32) (model.SanctionPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.SanctionPage{}, err
	}
	at, id := after.Key()
	p := store.ListSanctionsParams{BuyerID: buyerID, AfterCreated: at, AfterID: id, MaxRows: size + 1}
	rows, err := s.q(ctx).ListSanctions(ctx, p)
	if err != nil {
		return model.SanctionPage{}, fmt.Errorf("social：列出處分：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := model.SanctionPage{Sanctions: make([]model.Sanction, len(rows))}
	for i, r := range rows {
		out.Sanctions[i] = toSanction(r)
	}
	if more {
		last := rows[len(rows)-1]
		out.Next = &model.SanctionCursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return out, nil
}

func (s *Service) MyHiddenContent(ctx context.Context, buyerID int64, after *model.HiddenCursor, size int32) (model.HiddenPage, error) {
	size, err := pagination.PageSize(size, model.DefaultPageSize, model.MaxPageSize)
	if err != nil {
		return model.HiddenPage{}, err
	}
	at, id := after.Key()
	p := store.ListHiddenContentOfParams{BuyerID: buyerID, AfterHidden: at, AfterID: id, MaxRows: size + 1}
	rows, err := s.q(ctx).ListHiddenContentOf(ctx, p)
	if err != nil {
		return model.HiddenPage{}, fmt.Errorf("social：列出被隱藏的內容：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := model.HiddenPage{Items: make([]model.HiddenContent, len(rows))}
	for i, r := range rows {
		kind := model.TargetComment
		if r.ContentKind == string(model.TargetForumEntry) {
			kind = model.TargetForumEntry
		}
		item := model.HiddenContent{
			HideID: r.HideID, Target: model.Target{Kind: kind, ID: r.ContentID},
			Body: r.Body, CreatedAt: r.CreatedAt, Category: r.ReasonCategory, Text: r.ReasonText, HiddenAt: r.HiddenAt,
		}
		if kind == model.TargetComment {
			item.PostID = &r.PostID
		} else {
			item.StoreID = &r.StoreID
		}
		out.Items[i] = item
	}
	if more {
		last := rows[len(rows)-1]
		out.Next = &model.HiddenCursor{HiddenAt: last.HiddenAt, HideID: last.HideID}
	}
	return out, nil
}
