package provider

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"golang.org/x/oauth2"

	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/identity/internal/oidc"
)

const (
	googleAuthURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	googleExchangeURL = "https://oauth2.googleapis.com/token"
	lineIssuer        = "https://access.line.me"
	lineAuthURL       = "https://access.line.me/oauth2/v2.1/authorize"
	lineExchangeURL   = "https://api.line.me/oauth2/v2.1/token"

	webLoginTimeout = 10 * time.Second
)

type WebEndpoints struct {
	AuthURL  string
	TokenURL string
	JWKSURL  string
}

type WebLoginConfig struct {
	Provider     model.Provider
	ClientID     string
	ClientSecret string
	RedirectURL  string
	Endpoints    WebEndpoints
	HTTPClient   *http.Client
	Now          func() time.Time

	Context context.Context
}

type WebLogin struct {
	provider model.Provider
	issuer   string
	oauth    oauth2.Config
	verifier *oidc.Verifier
	hc       *http.Client
}

func NewWebLogin(cfg WebLoginConfig) (*WebLogin, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.RedirectURL == "" {
		return nil, errors.New("identity：web 登入需要 client ID、client secret 與 redirect URL")
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: webLoginTimeout}
	}
	w := &WebLogin{provider: cfg.Provider, hc: hc}
	oc := oidc.Config{Audiences: []string{cfg.ClientID}, HTTPClient: hc, Now: cfg.Now, Context: cfg.Context}
	endpoint := oauth2.Endpoint{AuthStyle: oauth2.AuthStyleInParams}
	var scopes []string
	switch cfg.Provider {
	case model.ProviderGoogle:
		w.issuer = oidc.GoogleIssuer
		oc.Issuers = []string{oidc.GoogleIssuer, oidc.GoogleIssuerNoScheme}
		oc.JWKSURL = cmpOr(cfg.Endpoints.JWKSURL, oidc.GoogleJWKS)
		endpoint.AuthURL = cmpOr(cfg.Endpoints.AuthURL, googleAuthURL)
		endpoint.TokenURL = cmpOr(cfg.Endpoints.TokenURL, googleExchangeURL)
		scopes = []string{"openid", "email", "profile"}
	case model.ProviderLine:
		w.issuer = lineIssuer
		oc.Issuers = []string{lineIssuer}
		oc.HMACSecret = []byte(cfg.ClientSecret)
		endpoint.AuthURL = cmpOr(cfg.Endpoints.AuthURL, lineAuthURL)
		endpoint.TokenURL = cmpOr(cfg.Endpoints.TokenURL, lineExchangeURL)
		scopes = []string{"openid", "profile", "email"}
	default:
		return nil, fmt.Errorf("identity：%q 沒有 web 登入", cfg.Provider)
	}
	v, err := oidc.New(oc)
	if err != nil {
		return nil, fmt.Errorf("identity：%s 的 ID token 驗證器：%w", cfg.Provider, err)
	}
	w.verifier = v
	w.oauth = oauth2.Config{ClientID: cfg.ClientID, ClientSecret: cfg.ClientSecret, Endpoint: endpoint, RedirectURL: cfg.RedirectURL, Scopes: scopes}
	return w, nil
}

func cmpOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

func (w *WebLogin) Provider() model.Provider { return w.provider }

func (w *WebLogin) AuthURL(state, nonce, verifier string) string {
	return w.oauth.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("nonce", nonce))
}

func (w *WebLogin) CheckIssuer(iss string) bool {
	return subtle.ConstantTimeCompare([]byte(iss), []byte(w.issuer)) == 1
}

func (w *WebLogin) RequiresIssuer() bool { return w.provider == model.ProviderGoogle }

func (w *WebLogin) Exchange(ctx context.Context, code, verifier, wantNonce string) (model.ProviderIdentity, error) {
	if wantNonce == "" {
		return model.ProviderIdentity{}, errors.New("identity：web 登入的 nonce 是空的")
	}
	ctx, cancel := context.WithTimeout(ctx, webLoginTimeout)
	defer cancel()
	ctx = context.WithValue(ctx, oauth2.HTTPClient, w.hc)
	tok, err := w.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		err = safeExchangeError(err)
		var re *oauth2.RetrieveError
		if errors.As(err, &re) && re.Response != nil && re.Response.StatusCode >= 400 && re.Response.StatusCode < 500 {
			return model.ProviderIdentity{}, errors.Join(err, model.ErrRejected)
		}
		return model.ProviderIdentity{}, fmt.Errorf("identity：%s 換 token：%w", w.provider, err)
	}
	raw, _ := tok.Extra("id_token").(string)
	if raw == "" {
		return model.ProviderIdentity{}, fmt.Errorf("identity：%s 的 token 回應沒有 ID token：%w", w.provider, model.ErrInvalidToken)
	}
	c, err := w.verifier.Verify(ctx, raw)
	if errors.Is(err, oidc.ErrInvalid) {
		return model.ProviderIdentity{}, errors.Join(err, model.ErrInvalidToken)
	}
	if err != nil {
		return model.ProviderIdentity{}, fmt.Errorf("identity：%s 驗證 ID token：%w", w.provider, err)
	}
	if subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(wantNonce)) != 1 {
		return model.ProviderIdentity{}, fmt.Errorf("identity：%s 的 ID token nonce 不符：%w", w.provider, model.ErrInvalidToken)
	}
	return model.ProviderIdentity{
		Provider: w.provider, Subject: c.Subject, Email: c.Email, EmailVerified: c.EmailVerified,
		HostedDomain: c.HostedDomain, Name: c.Name,
	}, nil
}

type exchangeError struct {
	text  string
	cause error
}

func (e exchangeError) Error() string { return e.text }

func (e exchangeError) Unwrap() error { return e.cause }

func safeExchangeError(err error) error {
	var re *oauth2.RetrieveError
	if !errors.As(err, &re) {
		return err
	}
	status := 0
	if re.Response != nil {
		status = re.Response.StatusCode
	}
	return exchangeError{text: fmt.Sprintf("oauth2: token endpoint HTTP %d %q", status, re.ErrorCode), cause: err}
}

func (WebLoginConfig) LogValue() slog.Value { return slog.StringValue("***") }
