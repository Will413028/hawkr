package provider

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/oidc"
)

type AppLoginConfig struct {
	Provider model.Provider

	ClientID string

	AuthorizedParties []string

	JWKSURL    string
	HTTPClient *http.Client
	Now        func() time.Time

	Context context.Context
}

type AppLogin struct {
	provider model.Provider
	parties  []string
	verifier *oidc.Verifier
}

func NewAppLogin(cfg AppLoginConfig) (*AppLogin, error) {
	if cfg.ClientID == "" {
		return nil, errors.New("identity：App 登入需要 client ID")
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: webLoginTimeout}
	}
	oc := oidc.Config{Audiences: []string{cfg.ClientID}, HTTPClient: hc, Now: cfg.Now, Context: cfg.Context}
	a := &AppLogin{provider: cfg.Provider}
	switch cfg.Provider {
	case model.ProviderGoogle:
		if len(cfg.AuthorizedParties) == 0 || slices.Contains(cfg.AuthorizedParties, "") {
			return nil, errors.New("identity：Google 的 App 登入需要 azp 允許清單")
		}
		a.parties = slices.Clone(cfg.AuthorizedParties)
		oc.Issuers = []string{oidc.GoogleIssuer, oidc.GoogleIssuerNoScheme}
		oc.JWKSURL = cmpOr(cfg.JWKSURL, oidc.GoogleJWKS)
	case model.ProviderLine:
		if len(cfg.AuthorizedParties) != 0 {
			return nil, errors.New("identity：LINE 的 App 登入沒有 azp")
		}
		oc.Issuers = []string{lineIssuer}
		oc.JWKSURL = cmpOr(cfg.JWKSURL, oidc.LineJWKS)
		oc.Algorithm = "ES256"
	default:
		return nil, fmt.Errorf("identity：%q 沒有 App 登入", cfg.Provider)
	}
	v, err := oidc.New(oc)
	if err != nil {
		return nil, fmt.Errorf("identity：%s 的 App ID token 驗證器：%w", cfg.Provider, err)
	}
	a.verifier = v
	return a, nil
}

func (a *AppLogin) Provider() model.Provider { return a.provider }

func (a *AppLogin) Verify(ctx context.Context, idToken, wantNonce string) (model.ProviderIdentity, error) {
	if wantNonce == "" {
		return model.ProviderIdentity{}, errors.New("identity：App 登入的 nonce 是空的")
	}
	c, err := a.verifier.Verify(ctx, idToken)
	if errors.Is(err, oidc.ErrInvalid) {
		return model.ProviderIdentity{}, errors.Join(err, model.ErrInvalidToken)
	}
	if err != nil {
		return model.ProviderIdentity{}, fmt.Errorf("identity：%s 驗證 App 的 ID token：%w", a.provider, err)
	}
	if subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(wantNonce)) != 1 {
		return model.ProviderIdentity{}, fmt.Errorf("identity：%s 的 ID token nonce 不符：%w", a.provider, model.ErrInvalidToken)
	}
	if a.provider == model.ProviderGoogle && !slices.Contains(a.parties, c.AuthorizedParty) {
		return model.ProviderIdentity{}, fmt.Errorf("identity：Google 的 ID token azp %q 不在允許清單：%w", c.AuthorizedParty, model.ErrInvalidToken)
	}
	return model.ProviderIdentity{
		Provider: a.provider, Subject: c.Subject, Email: c.Email, EmailVerified: c.EmailVerified,
		HostedDomain: c.HostedDomain, Name: c.Name,
	}, nil
}

func (AppLoginConfig) LogValue() slog.Value { return slog.StringValue("***") }
