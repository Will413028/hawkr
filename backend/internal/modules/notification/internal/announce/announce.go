package announce

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
	"github.com/Will413028/hawkr/backend/internal/platform/trimtext"
)

const (
	IntentType = "announcement"

	InboxType = "announcement"

	MaxTitleRunes = 100
	MaxBodyRunes  = 2000

	DefaultPageSize int32 = 20
	MaxPageSize     int32 = 50
)

type Recipient struct {
	AccountID ids.AccountID
	StoreID   ids.StoreID
	Cursor    uuid.UUID
}

type Directory interface {
	Buyers(ctx context.Context, after ids.BuyerID, limit int) ([]Recipient, error)
	Stores(ctx context.Context, after ids.StoreID, limit int) ([]Recipient, error)
}

type Deps struct {
	DB        *db.DB
	Checks    intake.Checks
	Directory Directory
	Audit     *adminaudit.Log

	Signals intake.Signals
	Jobs    jobs.Enqueuer
	Now     func() time.Time
	NewID   func() uuid.UUID
	Logger  *slog.Logger

	Chunk int
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	switch {
	case d.Chunk <= 0:
		d.Chunk = ChunkSize
	case d.Chunk > MaxChunk:
		d.Chunk = MaxChunk
	}
	return &Service{d: d}
}

type Announcement struct {
	ID         ids.AnnouncementID
	Audiences  []string
	Title      string
	Body       string
	CreateTime time.Time

	InboxCount int32

	Dispatched bool
}

type CreateInput struct {
	Actor     adminaudit.Actor
	Audiences []string
	Title     string
	Body      string
	RequestID *uuid.UUID
}

type Cursor struct {
	CreatedAt time.Time          `json:"created_at"`
	ID        ids.AnnouncementID `json:"id"`
}

func (c Cursor) Valid() bool { return !c.CreatedAt.IsZero() && !c.ID.IsZero() }

type Page struct {
	Announcements []Announcement
	Next          *Cursor
}

func normalize(in CreateInput) (CreateInput, error) {
	if len(in.Audiences) == 0 {
		return in, apperr.ForUser(apperr.KindInvalidInput, text.AnnouncementAdminAudienceRequired()).On("Audiences")
	}
	seen := make(map[string]bool, len(in.Audiences))
	for _, a := range in.Audiences {
		if !slices.Contains([]model.Audience{model.AudienceBuyer, model.AudienceStore}, model.Audience(a)) {
			return in, apperr.DeveloperOnly(apperr.KindInvalidInput, "audience must be buyer or store").On("Audiences")
		}
		if seen[a] {
			return in, apperr.ForUser(apperr.KindInvalidInput, text.AnnouncementAdminAudienceDuplicate()).On("Audiences")
		}
		seen[a] = true
	}
	in.Audiences = slices.Sorted(slices.Values(in.Audiences))
	in.Title = trimtext.Trim(in.Title)
	in.Body = trimtext.Trim(in.Body)
	switch n := utf8.RuneCountInString(in.Title); {
	case n == 0:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.AnnouncementAdminTitleRequired()).On("Title")
	case n > MaxTitleRunes:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.AnnouncementAdminTitleTooLong(text.AnnouncementAdminTitleTooLongArgs{Max: MaxTitleRunes})).On("Title")
	}
	switch n := utf8.RuneCountInString(in.Body); {
	case n == 0:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.AnnouncementAdminBodyRequired()).On("Body")
	case n > MaxBodyRunes:
		return in, apperr.ForUser(apperr.KindInvalidInput, text.AnnouncementAdminBodyTooLong(text.AnnouncementAdminBodyTooLongArgs{Max: MaxBodyRunes})).On("Body")
	}
	return in, nil
}

func fromRow(r store.NotificationAnnouncement) Announcement {
	return Announcement{
		ID: r.ID, Audiences: slices.Clone(r.Audiences), Title: r.Title, Body: r.Body, CreateTime: r.CreatedAt,
		InboxCount: r.InboxCount, Dispatched: r.InboxDoneAt != nil && r.PushDoneAt != nil,
	}
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Announcement, error) {
	in, err := normalize(in)
	if err != nil {
		return Announcement{}, err
	}
	var out Announcement
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		id, now := ids.New[ids.AnnouncementID](s.d.NewID), s.d.Now().UTC().Truncate(time.Microsecond)
		_, err := q.InsertAnnouncement(ctx, store.InsertAnnouncementParams{
			ID: id, Audiences: in.Audiences, Title: in.Title, Body: in.Body, AdminID: in.Actor.AdminID, RequestID: in.RequestID, CreatedAt: now,
		})
		if errors.Is(err, pgx.ErrNoRows) && in.RequestID != nil {
			prev, err := q.AnnouncementByRequest(ctx, store.AnnouncementByRequestParams{AdminID: in.Actor.AdminID, RequestID: in.RequestID})
			if err != nil {
				return fmt.Errorf("讀取先前的公告：%w", err)
			}
			if !slices.Equal(prev.Audiences, in.Audiences) || prev.Title != in.Title || prev.Body != in.Body {
				return apperr.DeveloperOnly(apperr.KindInvalidInput, "request_id was already used for an announcement with different content").On("RequestID")
			}
			out = fromRow(prev)
			return nil
		}
		if err != nil {
			return fmt.Errorf("寫入公告：%w", err)
		}
		params, err := json.Marshal(map[string]string{"announcement_id": id.String()})
		if err != nil {
			return err
		}
		if _, err := q.InsertIntent(ctx, store.InsertIntentParams{
			ID: ids.From[ids.NotificationIntentID](id.UUID()), Type: IntentType, IdempotencyKey: IntentType + ":" + id.String(), Params: params, OccurredAt: now, CreatedAt: now,
		}); err != nil {
			return fmt.Errorf("寫入公告的意圖列：%w", err)
		}
		if err := s.d.Audit.Record(ctx, adminaudit.Entry{
			Actor: in.Actor, TargetType: "announcement", TargetID: id.String(), Detail: map[string]any{"audiences": in.Audiences},
		}); err != nil {
			return err
		}
		first := model.Audience(in.Audiences[0])
		if err := s.d.Jobs.Enqueue(ctx, InboxArgs{AnnouncementID: id, Audience: first}, uniqueByArgs); err != nil {
			return fmt.Errorf("排入收件匣派送：%w", err)
		}
		if err := s.d.Jobs.Enqueue(ctx, PushArgs{AnnouncementID: id, Audience: first}, uniqueByArgs); err != nil {
			return fmt.Errorf("排入推播派送：%w", err)
		}
		out = Announcement{ID: id, Audiences: in.Audiences, Title: in.Title, Body: in.Body, CreateTime: now}
		return nil
	})
	if err != nil {
		return Announcement{}, err
	}
	return out, nil
}

var uniqueByArgs = &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}

func (s *Service) List(ctx context.Context, after *Cursor, size int32) (Page, error) {
	size, err := pagination.PageSize(size, DefaultPageSize, MaxPageSize)
	if err != nil {
		return Page{}, err
	}
	p := store.ListAnnouncementsParams{PageSize: size + 1}
	if after != nil {
		p.AfterCreatedAt, p.AfterID = &after.CreatedAt, ids.UUIDPtr(&after.ID)
	}
	rows, err := store.New(s.d.DB.Conn(ctx)).ListAnnouncements(ctx, p)
	if err != nil {
		return Page{}, fmt.Errorf("列出公告：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := Page{Announcements: make([]Announcement, len(rows))}
	for i, r := range rows {
		out.Announcements[i] = fromRow(r)
	}
	if more {
		last := rows[len(rows)-1]
		out.Next = &Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	return out, nil
}
