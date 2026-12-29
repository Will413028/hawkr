package intake

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
)

type Accounts interface {
	ShareLockAccount(ctx context.Context, id int64) (deleted bool, err error)
	Account(ctx context.Context, id int64) (identity.Account, error)
}

type Buyers interface {
	ClosedByAccount(ctx context.Context, accountID int64) (closed bool, err error)
}

type Stores interface {
	RequireNotRetired(ctx context.Context, storeID int64) error
}

type Signals interface {
	InboxChanged(ctx context.Context, accountID int64, audience model.Audience, storeID int64, hint model.StateHint, itemID uuid.UUID) error
}

type Registry interface {
	Lookup(name string) (registry.Entry, bool)
}

type Deps struct {
	StoreAccounts func(context.Context, []int64) (map[int64]int64, error)
	DB            *db.DB
	Accounts      Accounts
	Buyers        Buyers
	Stores        Stores
	Registry      Registry

	Resolver registry.Resolver
	Signals  Signals
	Jobs     jobs.Enqueuer

	FanoutChunk  int
	Now          func() time.Time
	NewID        func() uuid.UUID
	Logger       *slog.Logger
	Preservation *preservation.Module
}

type Service struct {
	d    Deps
	gate retention.Gate
}

func New(d Deps) *Service {
	return &Service{d: d, gate: retention.NewStoreGate(d.Preservation, d.StoreAccounts)}
}

type ProcessArgs struct {
	IntentID uuid.UUID `json:"intent_id"`
}

const KindProcessIntent = "notification.process_intent"

func (ProcessArgs) Kind() string { return KindProcessIntent }

type DeliverArgs struct {
	DeliveryID uuid.UUID `json:"delivery_id"`
	RequeuedAt int64     `json:"requeued_at,omitempty"`
}

func (DeliverArgs) Kind() string { return "notification.deliver" }

func (s *Service) Accept(ctx context.Context, typeName string, params any) error {
	e, ok := s.d.Registry.Lookup(typeName)
	if !ok {
		return fmt.Errorf("通知型別 %q 沒有註冊", typeName)
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("通知型別 %s 的參數無法序列化：%w", typeName, err)
	}
	key, err := e.IdempotencyKey(raw)
	if err != nil {
		return err
	}
	occurredAt, err := e.OccurredAt(raw)
	if err != nil {
		return err
	}
	id := s.d.NewID()
	_, err = store.New(s.d.DB.Conn(ctx)).InsertIntent(ctx, store.InsertIntentParams{
		ID: id, Type: typeName, IdempotencyKey: key, Params: raw, OccurredAt: occurredAt, CreatedAt: s.d.Now(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("寫入通知意圖：%w", err)
	}
	return s.d.Jobs.Enqueue(ctx, ProcessArgs{IntentID: id}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}})
}

func (s *Service) Process(ctx context.Context, intentID uuid.UUID) error {
	intent, err := store.New(s.d.DB.Conn(ctx)).IntentByID(ctx, intentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("讀取通知意圖：%w", err)
	}
	e, ok := s.d.Registry.Lookup(intent.Type)
	if !ok {
		err := fmt.Errorf("通知型別 %q 沒有註冊", intent.Type)
		s.log().WarnContext(ctx, "通知意圖的型別沒有註冊，取消 job", "intent_id", intent.ID, "type", intent.Type)
		return river.JobCancel(err)
	}
	spec := e.Spec()
	if spec.Broadcast {
		return s.startFanout(ctx, intent)
	}
	x, ok, err := e.Expand(ctx, s.d.Resolver, intent.Params)
	if errors.Is(err, registry.ErrBadParams) {
		s.log().WarnContext(ctx, "通知意圖的參數快照無法解析，取消 job", "intent_id", intent.ID, "type", intent.Type, "error", err)
		return river.JobCancel(err)
	}
	if err != nil {
		return fmt.Errorf("解析通知收件人：%w", err)
	}
	if !ok {
		s.log().InfoContext(ctx, "沒有存活的收件人，略過通知", "intent_id", intent.ID, "type", intent.Type)
		return s.skipDeparted(ctx, e, intent)
	}
	resolved := x.Resolved
	if slices.Contains(resolved.ActorAccounts, resolved.Recipient.AccountID) {
		s.log().InfoContext(ctx, "收件人就是 actor，略過通知", "intent_id", intent.ID, "type", intent.Type)
		return s.d.DB.InTx(ctx, func(ctx context.Context) error { return s.scrubSkipped(ctx, intent.ID) })
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		gone, err := CheckRecipient(ctx, Checks{Accounts: s.d.Accounts, Buyers: s.d.Buyers, Stores: s.d.Stores}, spec.Audience(), resolved.Recipient.AccountID, resolved.Recipient.StoreID)
		if err != nil {
			return err
		}
		if gone != GoneNone {
			s.logGone(ctx, intent, gone)
			if gone == GoneNoAccount || gone == GoneNoBuyer {
				return s.scrubSkipped(ctx, intent.ID)
			}
			return s.skipRecipient(ctx, intent.ID, resolved.Recipient)
		}
		blocked, err := Blocked(ctx, s.d.Resolver, x.Self, x.Actors)
		if err != nil {
			return fmt.Errorf("檢查封鎖：%w", err)
		}
		if blocked {
			s.log().InfoContext(ctx, "收件人與 actor 之間有封鎖，略過通知", "intent_id", intent.ID, "type", intent.Type)
			return s.scrubSkipped(ctx, intent.ID)
		}
		wroteInbox, itemID, err := s.deliver(ctx, intent, spec, resolved)
		if err != nil {
			return err
		}
		if wroteInbox && s.d.Signals != nil {
			if err := s.d.Signals.InboxChanged(ctx, resolved.Recipient.AccountID, spec.Audience(), resolved.Recipient.StoreID, spec.StateHint, itemID); err != nil {
				return err
			}
		}
		return nil
	})
}

type retaining interface{ Retained() registry.Resolver }

func (s *Service) skipDeparted(ctx context.Context, e registry.Entry, intent store.NotificationIntent) error {
	var departed *registry.Recipient
	if r, ok := s.d.Resolver.(retaining); ok {
		x, found, err := e.Expand(ctx, r.Retained(), intent.Params)
		if err != nil {
			return fmt.Errorf("解析已停用的收件人：%w", err)
		}
		if found {
			departed = &x.Recipient
		}
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		if departed == nil {
			return s.scrubSkipped(ctx, intent.ID)
		}
		return s.skipRecipient(ctx, intent.ID, *departed)
	})
}

func (s *Service) skipRecipient(ctx context.Context, intentID uuid.UUID, to registry.Recipient) error {
	if _, err := s.d.Accounts.ShareLockAccount(ctx, to.AccountID); err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		return fmt.Errorf("鎖定略過的收件帳號：%w", err)
	}
	releasable, err := skippedIntentHolds.Releasable(ctx, s.gate, to)
	if err != nil {
		return fmt.Errorf("讀取收件人的依法保留：%w", err)
	}
	if releasable {
		return s.scrubSkipped(ctx, intentID)
	}
	var storeID *int64
	if to.StoreID > 0 {
		storeID = &to.StoreID
	}
	if err := store.New(s.d.DB.Conn(ctx)).KeepIntentForRecipient(ctx, store.KeepIntentForRecipientParams{ID: intentID, AccountID: &to.AccountID, StoreID: storeID}); err != nil {
		return fmt.Errorf("記下保留中的通知收件人：%w", err)
	}
	return nil
}

var skippedIntentHolds = retention.Policy[registry.Recipient]{
	Job:      KindProcessIntent,
	Accounts: func(to registry.Recipient) []int64 { return retention.Self(to.AccountID) },
	Stores: func(to registry.Recipient) []int64 {
		if to.StoreID <= 0 {
			return nil
		}
		return retention.Self(to.StoreID)
	},
}

func (s *Service) scrubSkipped(ctx context.Context, intentID uuid.UUID) error {
	q := store.New(s.d.DB.Conn(ctx))
	written, err := q.IntentHasRecipientRows(ctx, intentID)
	if err != nil {
		return fmt.Errorf("檢查意圖是否已寫過收件人：%w", err)
	}
	if written {
		return nil
	}
	if err := q.ScrubIntentParams(ctx, intentID); err != nil {
		return fmt.Errorf("清除略過的通知意圖參數：%w", err)
	}
	return nil
}

func (s *Service) logGone(ctx context.Context, intent store.NotificationIntent, gone Gone) {
	switch gone {
	case GoneNone:
	case GoneNoAccount:
		s.log().WarnContext(ctx, "收件帳號不存在，略過通知", "intent_id", intent.ID, "type", intent.Type)
	case GoneAccountDeleted:
		s.log().InfoContext(ctx, "收件帳號已刪除，略過通知", "intent_id", intent.ID, "type", intent.Type)
	case GoneNoBuyer:
		s.log().WarnContext(ctx, "收件帳號沒有買家列，略過通知", "intent_id", intent.ID, "type", intent.Type)
	case GoneBuyerClosed:
		s.log().InfoContext(ctx, "收件買家已關閉，略過通知", "intent_id", intent.ID, "type", intent.Type)
	case GoneStoreRetired:
		s.log().InfoContext(ctx, "收件店家已退場，略過通知", "intent_id", intent.ID, "type", intent.Type)
	}
}

func (s *Service) log() *slog.Logger {
	if s.d.Logger != nil {
		return s.d.Logger
	}
	return slog.Default()
}

func (s *Service) deliver(ctx context.Context, intent store.NotificationIntent, spec registry.Spec, r registry.Resolved) (bool, uuid.UUID, error) {
	q := store.New(s.d.DB.Conn(ctx))
	var storeID *int64
	if r.Recipient.StoreID > 0 {
		storeID = &r.Recipient.StoreID
	}
	overrides, err := q.PreferenceOverrides(ctx, store.PreferenceOverridesParams{
		AccountID: r.Recipient.AccountID, Audience: string(spec.Audience()), Category: string(spec.Category),
	})
	if err != nil {
		return false, uuid.Nil(), fmt.Errorf("讀取偏好：%w", err)
	}
	override := make(map[model.Channel]bool, len(overrides))
	for _, o := range overrides {
		override[model.Channel(o.Channel)] = o.Enabled
	}
	enabled := func(ch model.Channel) bool { return model.Enabled(spec.Audience(), spec.Category, ch, override) }
	now := s.d.Now()
	touchedInbox := false
	var itemID uuid.UUID
	for _, ch := range spec.Channels {
		if !enabled(ch) {
			continue
		}
		if model.DeliveryChannel(ch) {
			id, err := q.InsertDelivery(ctx, store.InsertDeliveryParams{
				ID: s.d.NewID(), IntentID: intent.ID, AccountID: r.Recipient.AccountID, Audience: string(spec.Audience()),
				StoreID: storeID, Channel: string(ch), Now: now,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return false, uuid.Nil(), fmt.Errorf("寫入投遞紀錄：%w", err)
			}
			opts := &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByArgs: true}}
			if err := s.d.Jobs.Enqueue(ctx, DeliverArgs{DeliveryID: id}, opts); err != nil {
				return false, uuid.Nil(), fmt.Errorf("排入渠道 job：%w", err)
			}
			continue
		}
		id, err := s.writeInbox(ctx, q, intent, spec, r, storeID, now)
		if err != nil {
			return false, uuid.Nil(), err
		}
		touchedInbox = true
		itemID = id
	}
	return touchedInbox, itemID, nil
}

func (s *Service) writeInbox(ctx context.Context, q *store.Queries, intent store.NotificationIntent, spec registry.Spec, r registry.Resolved, storeID *int64, now time.Time) (uuid.UUID, error) {
	linked, err := q.InboxItemIntentLinked(ctx, intent.ID)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("檢查收件匣連結：%w", err)
	}
	if linked {
		return uuid.Nil(), nil
	}
	var aggKey *string
	if r.AggregationKey != "" {
		aggKey = &r.AggregationKey
	}
	actors := slices.Clone(r.ActorAccounts)
	if actors == nil {
		actors = []int64{}
	}
	itemID, err := q.UpsertInboxItem(ctx, store.UpsertInboxItemParams{
		ID: s.d.NewID(), AccountID: r.Recipient.AccountID, Audience: string(spec.Audience()), StoreID: storeID, Type: intent.Type,
		Params: intent.Params, AggregationKey: aggKey, ActorAccountIds: actors, OccurredAt: intent.OccurredAt, Now: now,
	})
	if err != nil {
		return uuid.Nil(), fmt.Errorf("寫入收件匣：%w", err)
	}
	if err := q.LinkInboxItemIntent(ctx, store.LinkInboxItemIntentParams{IntentID: intent.ID, InboxItemID: itemID}); err != nil {
		return uuid.Nil(), fmt.Errorf("寫入收件匣連結：%w", err)
	}
	return itemID, nil
}

func QuietHoursEnd(now time.Time) time.Time {
	local := now.In(twtime.Taipei)
	y, m, d := local.Date()
	switch h := local.Hour(); {
	case h >= quietFromHour:
		return time.Date(y, m, d+1, quietUntilHour, 0, 0, 0, twtime.Taipei)
	case h < quietUntilHour:
		return time.Date(y, m, d, quietUntilHour, 0, 0, 0, twtime.Taipei)
	default:
		return time.Time{}
	}
}

const (
	quietFromHour  = 22
	quietUntilHour = 9
)
