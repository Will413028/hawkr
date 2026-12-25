package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/stripe"
)

const StripeName = "stripe"

type Stripe struct {
	client         *stripe.Client
	collection     model.RequirementCollection
	publishableKey string
}

func NewStripe(client *stripe.Client, collection model.RequirementCollection, publishableKey string) (*Stripe, error) {
	if client == nil {
		return nil, errors.New("payment：Stripe client 必填")
	}
	if collection != model.CollectionProvider && collection != model.CollectionPlatform {
		return nil, fmt.Errorf("payment：Stripe 不支援收件方式 %q", collection)
	}
	if publishableKey == "" {
		return nil, errors.New("payment：Stripe 需要公開金鑰")
	}
	return &Stripe{client: client, collection: collection, publishableKey: publishableKey}, nil
}

func (s *Stripe) Name() string { return StripeName }

func (s *Stripe) Capabilities() Capabilities {
	embedded := []model.EmbeddedRuntime{model.RuntimeStripeConnectJS}
	if s.collection == model.CollectionPlatform {
		return Capabilities{RequirementCollection: model.CollectionPlatform, EmbeddedRuntimes: embedded}
	}
	return Capabilities{RequirementCollection: model.CollectionProvider, EmbeddedRuntimes: embedded}
}

func (s *Stripe) AcquireAccount(ctx context.Context, in AcquireInput) (string, error) {
	if in.IdempotencyKey == "" {
		return "", fmt.Errorf("%w：缺少冪等鍵", ErrPermanent)
	}
	id, err := s.client.CreateAccountShell(ctx, in.IdempotencyKey, in.StoreID)
	return id, classify(err)
}

func (s *Stripe) ConfigureAccount(ctx context.Context, in ConfigureInput) error {
	if in.ExternalID == "" {
		return fmt.Errorf("%w：缺少外部帳戶 ID", ErrPermanent)
	}
	var dashboard stripe.Dashboard
	switch in.Collection {
	case model.CollectionProvider:
		dashboard = stripe.DashboardExpress
	case model.CollectionPlatform:
		dashboard = stripe.DashboardNone
	default:
		return fmt.Errorf("%w：不支援的收件方式 %q", ErrPermanent, in.Collection)
	}
	if in.ContactEmail == "" {
		return fmt.Errorf("%w：缺少聯絡信箱", ErrPermanent)
	}
	return classify(s.client.UpdateAccount(ctx, in.ExternalID, dashboard, in.ContactEmail))
}

func (s *Stripe) CreateOnboardingSession(ctx context.Context, in SessionInput) (model.OnboardingSession, error) {
	if in.ExternalAccountID == "" {
		return nil, fmt.Errorf("%w：缺少外部帳戶 ID", ErrPermanent)
	}
	switch in.Kind {
	case SessionEmbedded:
		sess, err := s.client.CreateAccountSession(ctx, in.ExternalAccountID)
		if err != nil {
			return nil, classify(err)
		}
		return model.StripeEmbeddedSession{ClientSecret: sess.ClientSecret, PublishableKey: s.publishableKey}, nil
	case SessionHosted:
		link, err := s.client.CreateAccountLink(ctx, in.ExternalAccountID, in.ReturnURL, in.RefreshURL)
		if err != nil {
			return nil, classify(err)
		}
		return model.HostedSession{URL: link.URL}, nil
	}
	return nil, fmt.Errorf("%w：不支援的 session 形狀 %d", ErrPermanent, in.Kind)
}

func (s *Stripe) CreatePayoutViewSession(ctx context.Context, externalID string, collection model.RequirementCollection) (model.StripeEmbeddedSession, error) {
	if externalID == "" {
		return model.StripeEmbeddedSession{}, fmt.Errorf("%w：缺少外部帳戶 ID", ErrPermanent)
	}
	sess, err := s.client.CreatePayoutViewSession(ctx, externalID, collection == model.CollectionPlatform)
	if err != nil {
		return model.StripeEmbeddedSession{}, classify(err)
	}
	return model.StripeEmbeddedSession{ClientSecret: sess.ClientSecret, PublishableKey: s.publishableKey}, nil
}

func (s *Stripe) FetchAccount(ctx context.Context, externalID string) (Snapshot, error) {
	if externalID == "" {
		return Snapshot{}, fmt.Errorf("%w：缺少外部帳戶 ID", ErrPermanent)
	}
	acct, err := s.client.RetrieveAccount(ctx, externalID)
	if err != nil {
		return Snapshot{}, classify(err)
	}
	if acct.Closed {
		return Snapshot{Closed: true, Requirements: json.RawMessage(`{}`)}, nil
	}
	fingerprints, err := s.client.ListBankAccountFingerprints(ctx, externalID)
	if err != nil {
		return Snapshot{}, classify(err)
	}
	snap := Snapshot{
		BankFingerprints: fingerprints,
		Transfers:        capabilityState(acct.Transfers),
		PayoutsActive:    capabilityState(acct.Payouts) == CapabilityActive,
		Requirements:     requirementsObject(acct.Requirements),

		RequirementsDeadline: requirementsDeadline(acct.Requirements),
	}
	for _, d := range acct.Transfers.Details {
		snap.Details = append(snap.Details, StatusDetail{Resolution: resolutionOf(d.Resolution), Reason: d.Code})
	}
	return snap, nil
}

func (s *Stripe) CloseAccount(ctx context.Context, externalID string) error {
	if externalID == "" {
		return fmt.Errorf("%w：缺少外部帳戶 ID", ErrPermanent)
	}
	return classify(s.client.CloseAccount(ctx, externalID))
}

func (s *Stripe) ParseEvent(header http.Header, body []byte) (Event, error) {
	ev, err := s.client.ParseEvent(header, body)
	switch {
	case errors.Is(err, stripe.ErrNotHandled):
		return Event{}, errors.Join(ErrIgnoredEvent, err)
	case errors.Is(err, stripe.ErrSignature), errors.Is(err, stripe.ErrMalformed):
		return Event{}, errors.Join(ErrInvalidEvent, err)
	case err != nil:
		return Event{}, err
	}
	return Event{ID: ev.ID, ExternalAccountID: ev.AccountID}, nil
}

func classify(err error) error {
	var api *stripe.APIError
	if errors.As(err, &api) && api.Permanent() {
		return fmt.Errorf("%w：%w", ErrPermanent, err)
	}
	return err
}

func capabilityState(c stripe.Capability) CapabilityState {
	if s := CapabilityState(c.Status); s.Valid() {
		return s
	}
	return CapabilityUnknown
}

func resolutionOf(r string) Resolution {
	switch r {
	case "provide_info":
		return ResolutionSellerAction
	case "contact_stripe":
		return ResolutionPlatformAction
	case "no_resolution":
		return ResolutionNone
	}
	return ResolutionUnknown
}

func requirementsObject(raw json.RawMessage) json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func requirementsDeadline(raw json.RawMessage) *time.Time {
	var env struct {
		Summary struct {
			MinimumDeadline struct {
				Time time.Time `json:"time"`
			} `json:"minimum_deadline"`
		} `json:"summary"`
	}
	if json.Unmarshal(raw, &env) != nil || env.Summary.MinimumDeadline.Time.IsZero() {
		return nil
	}
	t := env.Summary.MinimumDeadline.Time.UTC()
	return &t
}
