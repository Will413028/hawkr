package suppress

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/emailaddr"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
)

const (
	ReasonHardBounce = "HARD_BOUNCE"
	ReasonComplaint  = "COMPLAINT"
)

const MinKeyBytes = 32

type Keys struct {
	Current  []byte
	Previous []byte
}

type Hasher struct{ keys Keys }

func NewHasher(k Keys) Hasher { return Hasher{keys: k} }

var errNoKey = errors.New("email suppression 的 HMAC 密鑰沒有設定")

func mac(key []byte, normalized string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(normalized))
	return m.Sum(nil)
}

func (h Hasher) Hash(address string) ([]byte, bool, error) {
	norm, ok := emailaddr.Normalize(address)
	if !ok {
		return nil, false, nil
	}
	if len(h.keys.Current) == 0 {
		return nil, false, errNoKey
	}
	return mac(h.keys.Current, norm), true, nil
}

func (h Hasher) Lookup(normalized string) ([][]byte, error) {
	if len(h.keys.Current) == 0 {
		return nil, errNoKey
	}
	out := [][]byte{mac(h.keys.Current, normalized)}
	if len(h.keys.Previous) > 0 {
		out = append(out, mac(h.keys.Previous, normalized))
	}
	return out, nil
}

const Provider = "resend"

const EventRetention = 14 * 24 * time.Hour

const routeKey = "email"

type Deps struct {
	DB            *db.DB
	Inbox         *inbox.Inbox
	WebhookSecret string
	Hasher        Hasher
	Now           func() time.Time
}

type Service struct{ d Deps }

func New(d Deps) *Service {
	s := &Service{d: d}
	if d.Inbox != nil {
		d.Inbox.Register(inbox.Source{Provider: Provider, Retention: EventRetention, Handle: s.Handle})
	}
	return s
}

func (s *Service) Receive(ctx context.Context, header http.Header, body []byte) error {
	if s.d.WebhookSecret == "" || s.d.Inbox == nil {
		return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "the Resend webhook is not configured")
	}
	ev, err := resend.Verify(s.d.WebhookSecret, header, body, s.d.Now())
	if errors.Is(err, resend.ErrSignature) || errors.Is(err, resend.ErrMalformed) {
		return apperr.DeveloperOnly(apperr.KindInvalidInput, "the Resend webhook signature or payload is invalid")
	}
	if err != nil {
		return err
	}
	if !ev.Suppresses() {
		return nil
	}
	payload, err := s.redact(ev)
	if err != nil {
		return err
	}
	if payload == nil {
		return nil
	}
	return s.d.DB.InTx(ctx, func(ctx context.Context) error {
		_, err := s.d.Inbox.Record(ctx, inbox.Event{Provider: Provider, EventID: ev.ID, RouteKey: routeKey, Payload: payload})
		return err
	})
}

type event struct {
	Reason        string   `json:"reason"`
	AddressHashes []string `json:"address_hashes"`
}

func (s *Service) redact(ev resend.Event) ([]byte, error) {
	reason := ReasonHardBounce
	if ev.Type == resend.EventComplained {
		reason = ReasonComplaint
	}
	out := event{Reason: reason}
	for _, to := range ev.To {
		h, ok, err := s.d.Hasher.Hash(to)
		if err != nil {
			return nil, err
		}
		if ok {
			out.AddressHashes = append(out.AddressHashes, hex.EncodeToString(h))
		}
	}
	if len(out.AddressHashes) == 0 {
		return nil, nil
	}
	return json.Marshal(out)
}

func (s *Service) Handle(ctx context.Context, e inbox.Event) error {
	var ev event
	if err := json.Unmarshal(e.Payload, &ev); err != nil {
		return fmt.Errorf("解析 suppression 事件：%w", err)
	}
	if ev.Reason != ReasonHardBounce && ev.Reason != ReasonComplaint {
		return fmt.Errorf("suppression 事件的原因 %q 不認得", ev.Reason)
	}
	q := store.New(s.d.DB.Conn(ctx))
	for _, hx := range ev.AddressHashes {
		h, err := hex.DecodeString(hx)
		if err != nil || len(h) != sha256.Size {
			return fmt.Errorf("suppression 事件的位址雜湊格式不合")
		}
		if err := q.InsertEmailSuppression(ctx, store.InsertEmailSuppressionParams{AddressHash: h, Reason: ev.Reason, Now: s.d.Now()}); err != nil {
			return fmt.Errorf("寫入 suppression 名單：%w", err)
		}
	}
	return s.d.Inbox.MarkProcessed(ctx, e.Provider, e.EventID, "notification.suppress")
}

func (s *Service) RemoveHardBounce(ctx context.Context, address string) (bool, error) {
	norm, ok := emailaddr.Normalize(address)
	if !ok {
		return false, apperr.DeveloperOnly(apperr.KindInvalidInput, "email address is malformed").On("Address")
	}
	hashes, err := s.d.Hasher.Lookup(norm)
	if err != nil {
		return false, err
	}
	removed := false
	err = s.d.DB.InTx(ctx, func(ctx context.Context) error {
		q := store.New(s.d.DB.Conn(ctx))
		n, err := q.DeleteHardBounceSuppressions(ctx, hashes)
		if err != nil {
			return fmt.Errorf("移除 suppression：%w", err)
		}
		removed = n > 0
		reasons, err := q.EmailSuppressionReasons(ctx, hashes)
		if err != nil {
			return fmt.Errorf("讀取 suppression 原因：%w", err)
		}
		for _, r := range reasons {
			if r == ReasonComplaint {
				return apperr.DeveloperOnly(apperr.KindFailedPrecondition, "a complained address cannot be removed from the suppression list")
			}
		}
		return nil
	})
	return removed && err == nil, err
}

func (Keys) LogValue() slog.Value { return slog.StringValue("***") }

func (Deps) LogValue() slog.Value { return slog.StringValue("***") }
