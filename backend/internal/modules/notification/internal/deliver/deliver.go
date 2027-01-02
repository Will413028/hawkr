package deliver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/emailaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/required"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

const (
	ReasonRecipientGone      = "recipient_gone"
	ReasonIntentMissing      = "intent_missing"
	ReasonTypeUnregistered   = "type_unregistered"
	ReasonRenderFailed       = "render_failed"
	ReasonNoDeviceToken      = "no_device_token"
	ReasonTokenGone          = "token_unregistered"
	ReasonPushRejected       = "push_rejected"
	ReasonNoEmailAddress     = "no_email_address"
	ReasonSuppressed         = "email_suppressed"
	ReasonEmailRejected      = "email_rejected"
	ReasonRetriesExhausted   = "retries_exhausted"
	ReasonNoLongerValid      = "no_longer_valid"
	ReasonChannelUnsupported = "channel_unsupported"
)

func Reasons() []string {
	return []string{
		ReasonRecipientGone, ReasonIntentMissing, ReasonTypeUnregistered, ReasonRenderFailed, ReasonNoDeviceToken, ReasonTokenGone, ReasonPushRejected,
		ReasonNoEmailAddress, ReasonSuppressed, ReasonEmailRejected, ReasonRetriesExhausted, ReasonNoLongerValid, ReasonChannelUnsupported,
	}
}

const (
	appBuyer  = "BUYER"
	appSeller = "SELLER"
)

type Contacts interface {
	ContactEmail(ctx context.Context, accountID ids.AccountID) (identity.ContactEmail, bool, error)
}

type Locales interface {
	PreferredLocale(ctx context.Context, accountID ids.AccountID) (uitext.Locale, error)
}

type Suppression interface {
	Lookup(normalized string) ([][]byte, error)
}

type Pusher interface {
	Send(ctx context.Context, tokens []string, m fcm.Message) ([]fcm.Result, error)
}

type Mailer interface {
	Send(ctx context.Context, e resend.Email) error
}

type Registry interface {
	Lookup(name string) (registry.Entry, bool)
}

type Deps struct {
	DB       *db.DB
	Checks   intake.Checks
	Contacts Contacts
	Locales  Locales
	Registry Registry

	Validity registry.Validity

	Sources registry.Sources
	Push    Pusher

	ImageURL func(key string) string
	Mail     Mailer

	Suppression Suppression
	Now         func() time.Time
	Logger      *slog.Logger
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	required.Deps("deliver.New", map[string]bool{"Logger": d.Logger == nil})
	return &Service{d: d}
}

type plan struct {
	delivery    store.DeliveryForUpdateRow
	typeName    string
	entry       registry.Entry
	params      json.RawMessage
	rendered    registry.Rendered
	tokens      []string
	inboxItemID *ids.InboxItemID
	imageURL    string
	address     string
}

func (s *Service) Deliver(ctx context.Context, id ids.DeliveryID, final bool) error {
	head, err := store.New(s.d.DB.Conn(ctx)).DeliveryByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("讀取投遞紀錄：%w", err)
	}
	if head.Status != "PENDING" {
		return nil
	}
	var p plan
	var done bool
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var err error
		p, done, err = s.prepare(ctx, head)
		return err
	})
	if err != nil || done {
		return err
	}
	if model.Channel(head.Channel) == model.ChannelPush {
		wait, err := s.quietWait(p)
		if errors.Is(err, registry.ErrBadParams) {
			s.d.Logger.WarnContext(ctx, "notification.delivery_params_unassessable", "delivery_id", p.delivery.ID, "type", p.typeName, "error", err)
			return s.settle(ctx, p, false, ReasonRenderFailed)
		}
		if wait > 0 {
			s.d.Logger.InfoContext(ctx, "notification.delivery_quiet_hours_deferred", "delivery_id", p.delivery.ID, "type", p.typeName, "wait_ms", wait.Milliseconds())
			return river.JobSnooze(wait)
		}
	}
	ok, err := p.entry.StillValid(ctx, s.d.Validity, p.params)
	switch {
	case errors.Is(err, registry.ErrBadParams):
		s.d.Logger.WarnContext(ctx, "notification.delivery_params_unrecheckable", "delivery_id", p.delivery.ID, "type", p.typeName, "error", err)
		return s.settle(ctx, p, false, ReasonRenderFailed)
	case err != nil:
		return s.retryOrFail(ctx, p, final, fmt.Errorf("送出前重查：%w", err))
	case !ok:
		s.d.Logger.InfoContext(ctx, "notification.delivery_source_obsolete", "delivery_id", p.delivery.ID, "type", p.typeName)
		return s.settle(ctx, p, false, ReasonNoLongerValid)
	}
	if model.Channel(head.Channel) == model.ChannelPush {
		return s.sendPush(ctx, p, final)
	}
	return s.sendEmail(ctx, p, final)
}

func (s *Service) quietWait(p plan) (time.Duration, error) {
	if class, _ := model.ClassOf(p.entry.Spec().Category); class != model.ClassMarketing {
		return 0, nil
	}
	now := s.d.Now()
	end := intake.QuietHoursEnd(now)
	if end.IsZero() {
		return 0, nil
	}
	notAfter, ok, err := p.entry.NotAfter(p.params)
	if err != nil {
		return 0, err
	}
	if ok && !notAfter.After(end) {
		return 0, nil
	}
	return end.Sub(now), nil
}

func recipientStoreID(d store.DeliveryByIDRow) ids.StoreID {
	if d.StoreID == nil {
		return ids.StoreID{}
	}
	return *d.StoreID
}

func (s *Service) prepare(ctx context.Context, head store.DeliveryByIDRow) (plan, bool, error) {
	q := store.New(s.d.DB.Conn(ctx))
	aud := model.Audience(head.Audience)
	gone, err := intake.CheckRecipient(ctx, s.d.Checks, aud, head.AccountID, recipientStoreID(head))
	if err != nil {
		return plan{}, false, err
	}
	d, err := q.DeliveryForUpdate(ctx, head.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return plan{}, true, nil
	}
	if err != nil {
		return plan{}, false, fmt.Errorf("鎖定投遞紀錄：%w", err)
	}
	if d.Status != "PENDING" {
		return plan{}, true, nil
	}
	fail := func(reason string) (plan, bool, error) {
		return plan{}, true, s.markFailed(ctx, q, d.ID, reason)
	}
	if gone != intake.GoneNone {
		s.d.Logger.InfoContext(ctx, "notification.delivery_recipient_gone", "delivery_id", d.ID, "gone", string(gone))
		return fail(ReasonRecipientGone)
	}
	intent, err := q.IntentByID(ctx, d.IntentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(ReasonIntentMissing)
	}
	if err != nil {
		return plan{}, false, fmt.Errorf("讀取通知意圖：%w", err)
	}
	entry, ok := s.d.Registry.Lookup(intent.Type)
	if !ok {
		return fail(ReasonTypeUnregistered)
	}
	locale, err := s.d.Locales.PreferredLocale(ctx, d.AccountID)
	if err != nil {
		return plan{}, false, fmt.Errorf("讀取帳號語系：%w", err)
	}
	loaded, rowErrs, err := entry.Load(ctx, s.d.Sources, []json.RawMessage{intent.Params})
	if err != nil {
		return plan{}, false, fmt.Errorf("解析通知內容：%w", err)
	}
	if rowErrs[0] != nil {
		s.d.Logger.WarnContext(ctx, "notification.delivery_params_unparseable", "delivery_id", d.ID, "type", intent.Type, "error", rowErrs[0])
		return fail(ReasonRenderFailed)
	}
	rendered, err := entry.RenderLoaded(locale, intent.Params, loaded[0])
	if err != nil {
		s.d.Logger.WarnContext(ctx, "notification.delivery_render_failed", "delivery_id", d.ID, "type", intent.Type, "error", err)
		return fail(ReasonRenderFailed)
	}
	p := plan{delivery: d, typeName: intent.Type, entry: entry, params: intent.Params, rendered: rendered}
	switch model.Channel(d.Channel) {
	case model.ChannelPush:
		tokens, err := q.DeviceTokensForRecipient(ctx, store.DeviceTokensForRecipientParams{AccountID: d.AccountID, App: appFor(model.Audience(d.Audience))})
		if err != nil {
			return plan{}, false, fmt.Errorf("讀取裝置 token：%w", err)
		}
		if len(tokens) == 0 {
			return fail(ReasonNoDeviceToken)
		}
		p.tokens = tokens
		item, err := q.InboxItemForDelivery(ctx, store.InboxItemForDeliveryParams{AccountID: d.AccountID, Audience: d.Audience, StoreID: d.StoreID, IntentID: d.IntentID.UUID()})
		switch {
		case err == nil:
			p.inboxItemID = &item
		case !errors.Is(err, pgx.ErrNoRows):
			return plan{}, false, fmt.Errorf("讀取收件匣列：%w", err)
		}
		if rendered.ImageKey != "" && s.d.ImageURL != nil {
			p.imageURL = s.d.ImageURL(rendered.ImageKey)
		}
	case model.ChannelEmail:
		address, reason, err := s.emailTarget(ctx, q, d.AccountID)
		if err != nil {
			return plan{}, false, err
		}
		if reason != "" {
			return fail(reason)
		}
		p.address = address
	case model.ChannelInbox:
		return fail(ReasonChannelUnsupported)
	}
	return p, false, nil
}

func appFor(a model.Audience) string {
	if a == model.AudienceStore {
		return appSeller
	}
	return appBuyer
}

func (s *Service) emailTarget(ctx context.Context, q *store.Queries, accountID ids.AccountID) (address, reason string, err error) {
	c, ok, err := s.d.Contacts.ContactEmail(ctx, accountID)
	switch {
	case apperr.KindOf(err) == apperr.KindNotFound:
		return "", ReasonRecipientGone, nil
	case err != nil:
		return "", "", fmt.Errorf("讀取聯絡信箱：%w", err)
	case !ok || c.Source != identity.ContactEmailVerified:
		return "", ReasonNoEmailAddress, nil
	}
	norm, valid := emailaddr.Normalize(c.Address)
	if !valid {
		return "", ReasonNoEmailAddress, nil
	}
	if s.d.Suppression == nil {
		return "", "", errors.New("email suppression 的雜湊沒有設定")
	}
	hashes, err := s.d.Suppression.Lookup(norm)
	if err != nil {
		return "", "", err
	}
	suppressed, err := q.EmailSuppressed(ctx, hashes)
	if err != nil {
		return "", "", fmt.Errorf("查 suppression 名單：%w", err)
	}
	if suppressed {
		return "", ReasonSuppressed, nil
	}
	return norm, "", nil
}

func (s *Service) markFailed(ctx context.Context, q *store.Queries, id ids.DeliveryID, reason string) error {
	if _, err := q.MarkDeliveryFailed(ctx, store.MarkDeliveryFailedParams{ID: id, Reason: reason, Now: s.d.Now()}); err != nil {
		return fmt.Errorf("標記投遞永久失敗：%w", err)
	}
	return nil
}

func (s *Service) settle(ctx context.Context, p plan, sent bool, failReason string) error {
	d := p.delivery
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		var storeID ids.StoreID
		if d.StoreID != nil {
			storeID = *d.StoreID
		}
		gone, err := intake.CheckRecipient(ctx, s.d.Checks, model.Audience(d.Audience), d.AccountID, storeID)
		if err != nil {
			return err
		}
		q := store.New(s.d.DB.Conn(ctx))
		cur, err := q.DeliveryForUpdate(ctx, d.ID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && cur.Status != "PENDING") {
			return nil
		}
		if err != nil {
			return fmt.Errorf("鎖定投遞紀錄：%w", err)
		}
		switch {
		case sent && gone != intake.GoneNone:
			_, err = q.MarkDeliverySent(ctx, store.MarkDeliverySentParams{ID: d.ID, Now: s.d.Now()})
		case sent:
			locale, title, body := string(p.rendered.Locale), p.rendered.Title, p.rendered.Body
			_, err = q.MarkDeliverySent(ctx, store.MarkDeliverySentParams{ID: d.ID, Locale: &locale, Title: &title, Body: &body, Now: s.d.Now()})
		case gone != intake.GoneNone:
			return s.markFailed(ctx, q, d.ID, ReasonRecipientGone)
		default:
			return s.markFailed(ctx, q, d.ID, failReason)
		}
		if err != nil {
			return fmt.Errorf("標記投遞已送出：%w", err)
		}
		return nil
	})
}

func (s *Service) retryOrFail(ctx context.Context, p plan, final bool, cause error) error {
	if final {
		s.d.Logger.ErrorContext(ctx, "notification.delivery_retries_exhausted", "delivery_id", p.delivery.ID, "channel", p.delivery.Channel, "error", cause)
		return s.settle(ctx, p, false, ReasonRetriesExhausted)
	}
	return cause
}

func (s *Service) AddWorkers(workers *river.Workers) {
	river.AddWorker(workers, &worker{svc: s})
}

type worker struct {
	river.WorkerDefaults[intake.DeliverArgs]
	svc *Service
}

func (w *worker) Work(ctx context.Context, job *river.Job[intake.DeliverArgs]) error {
	return w.svc.Deliver(ctx, job.Args.DeliveryID, job.Attempt >= job.MaxAttempts)
}

func (w *worker) Timeout(*river.Job[intake.DeliverArgs]) time.Duration { return 2 * time.Minute }
