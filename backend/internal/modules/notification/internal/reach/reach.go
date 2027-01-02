package reach

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/deliver"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pagination"
)

const (
	DefaultMaxCount = 100
	MaxMaxCount     = 500

	MaxResendWindow = 90 * 24 * time.Hour

	DefaultDays = 7
	MaxDays     = 90

	DefaultPageSize int32 = 20
	MaxPageSize     int32 = 50
)

var resendable = []string{
	deliver.ReasonNoDeviceToken, deliver.ReasonTokenGone, deliver.ReasonPushRejected,
	deliver.ReasonNoEmailAddress, deliver.ReasonEmailRejected, deliver.ReasonRetriesExhausted,
}

var notReached = []string{deliver.ReasonNoLongerValid, deliver.ReasonRecipientGone}

func Resendable() []string { return slices.Clone(resendable) }

type Registry interface {
	All() []registry.Entry
}

type Deps struct {
	DB       *db.DB
	Audit    *adminaudit.Log
	Jobs     jobs.Enqueuer
	Registry Registry
	Now      func() time.Time
	NewID    func() uuid.UUID
}

type Service struct{ d Deps }

func New(d Deps) *Service { return &Service{d: d} }

type ResendInput struct {
	Actor     adminaudit.Actor
	FailStart time.Time
	FailEnd   time.Time
	Category  model.PrefCategory
	Channel   model.Channel
	Reasons   []string
	AccountID ids.AccountID
	MaxCount  int
	DryRun    bool
}

type ResendResult struct {
	Count   int
	HasMore bool
}

type resendFilter struct {
	reasons   []string
	channel   *string
	accountID *ids.AccountID
	types     []string
	start     time.Time
	end       time.Time
}

func (s *Service) resendFilter(in ResendInput) (resendFilter, int, error) {
	now := s.d.Now()
	f := resendFilter{start: in.FailStart.UTC(), end: in.FailEnd.UTC()}
	maxCount := in.MaxCount
	switch {
	case in.FailStart.IsZero():
		return f, 0, apperr.ForUser(apperr.KindInvalidInput, text.ResendAdminStartRequired()).On("FailTimeStart")
	case in.FailEnd.IsZero():
		return f, 0, apperr.ForUser(apperr.KindInvalidInput, text.ResendAdminEndRequired()).On("FailTimeEnd")
	case !in.FailStart.Before(in.FailEnd):
		return f, 0, apperr.ForUser(apperr.KindInvalidInput, text.ResendAdminStartNotBeforeEnd()).On("FailTimeStart", "FailTimeEnd")
	case in.FailEnd.After(now):
		return f, 0, apperr.ForUser(apperr.KindInvalidInput, text.ResendAdminEndInFuture()).On("FailTimeEnd")
	case in.FailEnd.Sub(in.FailStart) > MaxResendWindow:
		return f, 0, apperr.ForUser(apperr.KindInvalidInput, text.ResendAdminWindowTooLong(text.ResendAdminWindowTooLongArgs{Max: int(MaxResendWindow / (24 * time.Hour))})).On("FailTimeStart", "FailTimeEnd")
	case maxCount < 0:
		return f, 0, apperr.ForUser(apperr.KindInvalidInput, text.ResendAdminMaxCountNegative()).On("MaxCount")
	}
	if maxCount == 0 {
		maxCount = DefaultMaxCount
	}
	maxCount = min(maxCount, MaxMaxCount)
	if in.Channel != "" {
		if !model.DeliveryChannel(in.Channel) {
			return f, 0, apperr.DeveloperOnly(apperr.KindInvalidInput, "channel must be push or email").On("Channel")
		}
		ch := string(in.Channel)
		f.channel = &ch
	}
	f.reasons = resendable
	if len(in.Reasons) > 0 {
		for _, r := range in.Reasons {
			if !slices.Contains(resendable, r) {
				return f, 0, apperr.DeveloperOnly(apperr.KindInvalidInput, fmt.Sprintf("failure reason %q cannot be resent", r)).On("Reasons")
			}
		}
		f.reasons = in.Reasons
	}
	if !in.AccountID.IsZero() {
		f.accountID = &in.AccountID
	}
	if in.Category != "" {
		if !slices.Contains(model.Categories(), in.Category) {
			return f, 0, apperr.DeveloperOnly(apperr.KindInvalidInput, "unknown notification category").On("Category")
		}
		f.types = []string{}
		for _, e := range s.d.Registry.All() {
			if e.Spec().Category == in.Category {
				f.types = append(f.types, e.Spec().Name)
			}
		}
	}
	return f, maxCount, nil
}

func (s *Service) Resend(ctx context.Context, in ResendInput) (ResendResult, error) {
	f, maxCount, err := s.resendFilter(in)
	if err != nil {
		return ResendResult{}, err
	}
	count := func(ctx context.Context, limit int) (int, error) {
		n, err := store.New(s.d.DB.Conn(ctx)).CountRequeueableDeliveries(ctx, store.CountRequeueableDeliveriesParams{
			Reasons: f.reasons, StartTime: f.start, EndTime: f.end, Channel: f.channel, AccountID: ids.UUIDPtr(f.accountID), Types: f.types, MaxRows: int32(limit), //nolint:gosec // limit 最多 MaxMaxCount+1
		})
		if err != nil {
			return 0, fmt.Errorf("計算可重送的投遞：%w", err)
		}
		return int(n), nil
	}
	if in.DryRun {
		n, err := count(ctx, maxCount+1)
		if err != nil {
			return ResendResult{}, err
		}
		return ResendResult{Count: min(n, maxCount), HasMore: n > maxCount}, nil
	}
	var out ResendResult
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		out = ResendResult{}
		now := s.d.Now().UTC().Truncate(time.Microsecond)
		ids, err := store.New(s.d.DB.Conn(ctx)).RequeueFailedDeliveries(ctx, store.RequeueFailedDeliveriesParams{
			Reasons: f.reasons, StartTime: f.start, EndTime: f.end, Channel: f.channel, AccountID: ids.UUIDPtr(f.accountID), Types: f.types, MaxRows: int32(maxCount), Now: now, //nolint:gosec // maxCount 最多 MaxMaxCount
		})
		if err != nil {
			return fmt.Errorf("重排永久失敗的投遞：%w", err)
		}
		for _, id := range ids {
			if err := s.d.Jobs.Enqueue(ctx, intake.DeliverArgs{DeliveryID: id, RequeuedAt: now.UnixMicro()}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}); err != nil {
				return fmt.Errorf("排入渠道 job：%w", err)
			}
		}
		out.Count = len(ids)
		if len(ids) == maxCount {
			more, err := count(ctx, 1)
			if err != nil {
				return err
			}
			out.HasMore = more > 0
		}
		return s.d.Audit.Record(ctx, adminaudit.Entry{
			Actor: in.Actor, TargetType: "delivery_resend", TargetID: s.d.NewID().String(),
			Detail: map[string]any{
				"count": out.Count, "has_more": out.HasMore, "fail_start": f.start, "fail_end": f.end,
				"category": string(in.Category), "channel": string(in.Channel), "reasons": f.reasons, "account_id": f.accountID,
			},
		})
	})
	if err != nil {
		return ResendResult{}, err
	}
	return out, nil
}

type UnreachedInput struct {
	Days     int
	After    *Cursor
	PageSize int32
}

type Cursor struct {
	CreatedAt  time.Time      `json:"created_at"`
	DeliveryID ids.DeliveryID `json:"delivery_id"`
}

func (c Cursor) Valid() bool { return !c.CreatedAt.IsZero() && !c.DeliveryID.IsZero() }

type Channel struct {
	Channel model.Channel
	Reason  string
}

type Notification struct {
	DeliveryID ids.DeliveryID
	IntentID   ids.NotificationIntentID
	Type       string
	Category   model.PrefCategory
	Audience   model.Audience
	AccountID  ids.AccountID
	StoreID    ids.StoreID
	CreatedAt  time.Time
	Channels   []Channel
}

type Page struct {
	Count         int64
	Notifications []Notification
	Next          *Cursor
}

func (s *Service) TransactionalTypes() []string {
	var out []string
	for _, e := range s.d.Registry.All() {
		if class, ok := model.ClassOf(e.Spec().Category); ok && class == model.ClassTransactional {
			out = append(out, e.Spec().Name)
		}
	}
	return out
}

func (s *Service) Unreached(ctx context.Context, in UnreachedInput) (Page, error) {
	days := in.Days
	switch {
	case days < 0:
		return Page{}, apperr.ForUser(apperr.KindInvalidInput, text.ResendAdminDaysNegative()).On("Days")
	case days == 0:
		days = DefaultDays
	}
	days = min(days, MaxDays)
	size, err := pagination.PageSize(in.PageSize, DefaultPageSize, MaxPageSize)
	if err != nil {
		return Page{}, err
	}
	types := s.TransactionalTypes()
	since := s.d.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	q := store.New(s.d.DB.Conn(ctx))
	total, err := q.CountUnreachedNotifications(ctx, store.CountUnreachedNotificationsParams{Since: since, Types: types, ExcludedReasons: notReached})
	if err != nil {
		return Page{}, fmt.Errorf("計算未觸達的通知：%w", err)
	}
	p := store.ListUnreachedNotificationsParams{Since: since, Types: types, ExcludedReasons: notReached, PageSize: size + 1}
	if in.After != nil {
		p.AfterCreatedAt, p.AfterID = &in.After.CreatedAt, ids.UUIDPtr(&in.After.DeliveryID)
	}
	rows, err := q.ListUnreachedNotifications(ctx, p)
	if err != nil {
		return Page{}, fmt.Errorf("列出未觸達的通知：%w", err)
	}
	more := len(rows) > int(size)
	if more {
		rows = rows[:size]
	}
	out := Page{Count: total, Notifications: make([]Notification, len(rows))}
	byType := make(map[string]model.PrefCategory)
	for _, e := range s.d.Registry.All() {
		byType[e.Spec().Name] = e.Spec().Category
	}
	for i, r := range rows {
		n := Notification{
			DeliveryID: ids.From[ids.DeliveryID](r.RefID), IntentID: r.IntentID, Type: r.Type, Category: byType[r.Type], Audience: model.Audience(r.Audience),
			AccountID: r.AccountID, CreatedAt: r.IntentCreatedAt, Channels: make([]Channel, len(r.Channels)),
		}
		if r.StoreID != nil {
			n.StoreID = *r.StoreID
		}
		for j := range r.Channels {
			n.Channels[j] = Channel{Channel: model.Channel(r.Channels[j]), Reason: r.Reasons[j]}
		}
		out.Notifications[i] = n
	}
	if more {
		last := rows[len(rows)-1]
		out.Next = &Cursor{CreatedAt: last.IntentCreatedAt, DeliveryID: ids.From[ids.DeliveryID](last.RefID)}
	}
	return out, nil
}
