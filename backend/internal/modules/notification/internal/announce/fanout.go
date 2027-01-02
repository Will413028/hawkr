package announce

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	ChunkSize = 200
	MaxChunk  = 1000
)

type InboxArgs struct {
	AnnouncementID ids.AnnouncementID `json:"announcement_id"`
	Audience       model.Audience     `json:"audience"`
	After          uuid.UUID          `json:"after"`
}

func (InboxArgs) Kind() string { return "notification.announcement_inbox" }

type PushArgs struct {
	AnnouncementID ids.AnnouncementID `json:"announcement_id"`
	Audience       model.Audience     `json:"audience"`
	After          uuid.UUID          `json:"after"`
}

func (PushArgs) Kind() string { return "notification.announcement_push" }

type inboxWorker struct {
	river.WorkerDefaults[InboxArgs]
	s *Service
}

func (w *inboxWorker) Work(ctx context.Context, job *river.Job[InboxArgs]) error {
	return w.s.ProcessInbox(ctx, job.Args)
}

func (s *Service) ProcessInbox(ctx context.Context, a InboxArgs) error {
	return s.page(ctx, pageSpec{
		id: a.AnnouncementID, audience: a.Audience, after: a.After,
		write: s.writeInbox,
		nextPage: func(after uuid.UUID) river.JobArgs {
			return InboxArgs{AnnouncementID: a.AnnouncementID, Audience: a.Audience, After: after}
		},
		nextAudience: func(aud model.Audience) river.JobArgs {
			return InboxArgs{AnnouncementID: a.AnnouncementID, Audience: aud}
		},
		markDone: func(ctx context.Context, q *store.Queries, now time.Time) error {
			return q.MarkAnnouncementInboxDone(ctx, store.MarkAnnouncementInboxDoneParams{ID: a.AnnouncementID, Now: &now})
		},
	})
}

type pushWorker struct {
	river.WorkerDefaults[PushArgs]
	s *Service
}

func (w *pushWorker) Work(ctx context.Context, job *river.Job[PushArgs]) error {
	return w.s.ProcessPush(ctx, job.Args)
}

func (s *Service) ProcessPush(ctx context.Context, a PushArgs) error {
	return s.page(ctx, pageSpec{
		id: a.AnnouncementID, audience: a.Audience, after: a.After,
		write: s.writePush,
		nextPage: func(after uuid.UUID) river.JobArgs {
			return PushArgs{AnnouncementID: a.AnnouncementID, Audience: a.Audience, After: after}
		},
		nextAudience: func(aud model.Audience) river.JobArgs {
			return PushArgs{AnnouncementID: a.AnnouncementID, Audience: aud}
		},
		markDone: func(ctx context.Context, q *store.Queries, now time.Time) error {
			return q.MarkAnnouncementPushDone(ctx, store.MarkAnnouncementPushDoneParams{ID: a.AnnouncementID, Now: &now})
		},
	})
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &inboxWorker{s: s})
	river.AddWorker(workers, &pushWorker{s: s})
}

type pageSpec struct {
	id           ids.AnnouncementID
	audience     model.Audience
	after        uuid.UUID
	write        func(context.Context, store.NotificationAnnouncement, model.Audience, Recipient) error
	nextPage     func(after uuid.UUID) river.JobArgs
	nextAudience func(model.Audience) river.JobArgs
	markDone     func(context.Context, *store.Queries, time.Time) error
}

func (s *Service) page(ctx context.Context, p pageSpec) error {
	ann, err := store.New(s.d.DB.Conn(ctx)).AnnouncementByID(ctx, p.id)
	if errors.Is(err, pgx.ErrNoRows) {
		return river.JobCancel(fmt.Errorf("公告 %s 不存在", p.id))
	}
	if err != nil {
		return fmt.Errorf("讀取公告：%w", err)
	}
	recipients, err := s.recipients(ctx, p.audience, p.after)
	if err != nil {
		return err
	}
	for _, r := range recipients {
		err := p.write(ctx, ann, p.audience, r)
		switch {
		case err == nil:
		case permanent(err):
			s.d.Logger.ErrorContext(ctx, "notification.announcement_recipient_failed", "announcement_id", ann.ID, "audience", p.audience, "account_id", r.AccountID, "store_id", r.StoreID, "error", err)
		default:
			return err
		}
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if len(recipients) >= s.d.Chunk {
			return s.d.Jobs.Enqueue(ctx, p.nextPage(recipients[len(recipients)-1].Cursor), uniqueByArgs)
		}
		if i := slices.Index(ann.Audiences, string(p.audience)); i >= 0 && i+1 < len(ann.Audiences) {
			return s.d.Jobs.Enqueue(ctx, p.nextAudience(model.Audience(ann.Audiences[i+1])), uniqueByArgs)
		}
		return p.markDone(ctx, store.New(s.d.DB.Conn(ctx)), s.d.Now())
	})
}

func permanent(err error) bool {
	if slices.Contains([]apperr.Kind{apperr.KindInvalidInput, apperr.KindNotFound, apperr.KindFailedPrecondition, apperr.KindPermissionDenied}, apperr.KindOf(err)) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23"))
}

func (s *Service) recipients(ctx context.Context, aud model.Audience, after uuid.UUID) ([]Recipient, error) {
	switch aud {
	case model.AudienceBuyer:
		return s.d.Directory.Buyers(ctx, ids.From[ids.BuyerID](after), s.d.Chunk)
	case model.AudienceStore:
		return s.d.Directory.Stores(ctx, ids.From[ids.StoreID](after), s.d.Chunk)
	default:
		return nil, river.JobCancel(fmt.Errorf("公告受眾 %q 不合法", aud))
	}
}

func storeID(r Recipient) *ids.StoreID {
	if !r.StoreID.IsZero() {
		return &r.StoreID
	}
	return nil
}

func (s *Service) writeInbox(ctx context.Context, ann store.NotificationAnnouncement, aud model.Audience, r Recipient) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		gone, err := intake.CheckRecipient(ctx, s.d.Checks, aud, r.AccountID, r.StoreID)
		if err != nil || gone != intake.GoneNone {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		id := ids.New[ids.InboxItemID](s.d.NewID)
		n, err := q.InsertAnnouncementInbox(ctx, store.InsertAnnouncementInboxParams{
			ID: id, AccountID: r.AccountID, Audience: string(aud), StoreID: storeID(r),
			OccurredAt: ann.CreatedAt, Now: s.d.Now(), AnnouncementID: ann.ID.UUID(),
		})
		if err != nil {
			return fmt.Errorf("寫入公告的收件匣列：%w", err)
		}
		if n == 0 {
			return nil
		}
		if err := q.AddAnnouncementInboxCount(ctx, store.AddAnnouncementInboxCountParams{ID: ann.ID, Delta: int32(n)}); err != nil { //nolint:gosec // 一次只寫一列
			return fmt.Errorf("遞增公告的收件匣人數：%w", err)
		}
		if s.d.Signals != nil {
			if err := s.d.Signals.InboxChanged(ctx, r.AccountID, aud, r.StoreID, model.StateHintNone, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) writePush(ctx context.Context, ann store.NotificationAnnouncement, aud model.Audience, r Recipient) error {
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		gone, err := intake.CheckRecipient(ctx, s.d.Checks, aud, r.AccountID, r.StoreID)
		if err != nil || gone != intake.GoneNone {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		overrides, err := q.PreferenceOverrides(ctx, store.PreferenceOverridesParams{
			AccountID: r.AccountID, Audience: string(aud), Category: string(model.CategoryAnnouncement),
		})
		if err != nil {
			return fmt.Errorf("讀取偏好：%w", err)
		}
		byChannel := make(map[model.Channel]bool, len(overrides))
		for _, o := range overrides {
			byChannel[model.Channel(o.Channel)] = o.Enabled
		}
		if !model.Enabled(aud, model.CategoryAnnouncement, model.ChannelPush, byChannel) {
			return nil
		}
		deliveryID, err := q.InsertDelivery(ctx, store.InsertDeliveryParams{
			ID: ids.New[ids.DeliveryID](s.d.NewID), IntentID: ids.From[ids.NotificationIntentID](ann.ID.UUID()), AccountID: r.AccountID, Audience: string(aud), StoreID: storeID(r),
			Channel: string(model.ChannelPush), Now: s.d.Now(),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("寫入公告的投遞紀錄：%w", err)
		}
		if err := s.d.Jobs.Enqueue(ctx, intake.DeliverArgs{DeliveryID: deliveryID}, uniqueByArgs); err != nil {
			return fmt.Errorf("排入渠道 job：%w", err)
		}
		return nil
	})
}
