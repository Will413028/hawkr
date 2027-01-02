package stripe

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	sdk "github.com/stripe/stripe-go/v87"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const DefaultBaseURL = "https://api.stripe.com"

const DefaultTimeout = 30 * time.Second

const (
	maxResponseBytes = 8 << 20
	maxAttempts      = 3
	baseBackoff      = 500 * time.Millisecond
	maxBackoff       = 5 * time.Second
)

type Config struct {
	BaseURL       string
	SecretKey     string
	WebhookSecret string

	AccountNamespace string

	Timeout    time.Duration
	HTTPClient *http.Client

	Wait func(ctx context.Context, d time.Duration) error

	Logger *slog.Logger
}

type Client struct {
	sdk       *sdk.Client
	whsecret  string
	namespace string
	timeout   time.Duration
	wait      func(ctx context.Context, d time.Duration) error
}

func New(cfg Config) (*Client, error) {
	if cfg.SecretKey == "" {
		return nil, errors.New("stripe：缺少 SecretKey")
	}
	if strings.TrimSpace(cfg.WebhookSecret) == "" {
		return nil, errors.New("stripe：缺少 WebhookSecret")
	}
	if cfg.Logger == nil {
		return nil, errors.New("stripe：缺少 Logger")
	}
	if strings.TrimSpace(cfg.WebhookSecret) != cfg.WebhookSecret {
		return nil, errors.New("stripe：WebhookSecret 前後有空白或換行，請去掉後再設定")
	}
	if err := ValidateNamespace(cfg.AccountNamespace); err != nil {
		return nil, err
	}
	raw := cfg.BaseURL
	if raw == "" {
		raw = DefaultBaseURL
	}
	base, err := url.Parse(strings.TrimRight(raw, "/"))
	if err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") {
		return nil, fmt.Errorf("stripe：BaseURL %q 不是有效的網址", raw)
	}
	hc := &http.Client{}
	if cfg.HTTPClient != nil {
		cp := *cfg.HTTPClient
		hc = &cp
	}
	next := hc.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	hc.Transport = recorder{next: next, log: cfg.Logger}
	backends := sdk.NewBackendsWithConfig(&sdk.BackendConfig{
		URL:               sdk.String(base.String()),
		HTTPClient:        hc,
		MaxNetworkRetries: sdk.Int64(0),
		EnableTelemetry:   sdk.Bool(false),
		LeveledLogger:     &sdk.LeveledLogger{Level: sdk.LevelNull},
	})
	c := &Client{
		sdk:       sdk.NewClient(cfg.SecretKey, sdk.WithBackends(backends)),
		whsecret:  cfg.WebhookSecret,
		namespace: cfg.AccountNamespace,
		timeout:   cfg.Timeout,
		wait:      cfg.Wait,
	}
	if c.timeout <= 0 {
		c.timeout = DefaultTimeout
	}
	if c.wait == nil {
		c.wait = sleep
	}
	return c, nil
}

const (
	metaStoreID     = "store_id"
	metaNamespace   = "hawkr_namespace"
	maxNamespaceLen = 40
)

func ValidateNamespace(ns string) error {
	if ns == "" {
		return errors.New("stripe：缺少 AccountNamespace")
	}
	if len(ns) > maxNamespaceLen {
		return fmt.Errorf("stripe：AccountNamespace 超過 %d 個字元", maxNamespaceLen)
	}
	for i, r := range ns {
		alnum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if alnum || (i > 0 && (r == '-' || r == '_')) {
			continue
		}
		return fmt.Errorf("stripe：AccountNamespace %q 只能用小寫英文字母、數字、連字號與底線，開頭是英數", ns)
	}
	return nil
}

func (c *Client) accountMetadata(storeID ids.StoreID) map[string]string {
	return map[string]string{metaStoreID: storeID.String(), metaNamespace: c.namespace}
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("stripe：HTTP %d %s：%s", e.Status, e.Code, e.Message)
}

func (e *APIError) LogText() string { return fmt.Sprintf("stripe：HTTP %d %s", e.Status, e.Code) }

func (e *APIError) Permanent() bool {
	if e.Status == http.StatusConflict {
		return e.Code == "idempotency_error"
	}
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusRequestTimeout, http.StatusTooManyRequests:
		return false
	}
	return e.Status >= 400 && e.Status < 500
}

type exchange struct {
	status int
	header http.Header
	body   []byte
}

type exchangeKey struct{}

func (e *exchange) apiError() *APIError {
	var env struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal(e.body, &env)
	return &APIError{Status: e.status, Code: env.Error.Code, Message: scrub(env.Error.Message)}
}

type recorder struct {
	next http.RoundTripper
	log  *slog.Logger
}

func (r recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := r.next.RoundTrip(req)
	if err != nil {
		r.log.LogAttrs(req.Context(), slog.LevelWarn, "stripe.request_failed", append(requestAttrs(req, start), slog.String("error", scrubbedError{err}.Error()))...)
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	_ = resp.Body.Close()
	if err != nil {
		r.logReadFailure(req, start, resp, err)
		return nil, fmt.Errorf("stripe：讀回應失敗：%w", err)
	}
	if len(data) > maxResponseBytes {
		r.logReadFailure(req, start, resp, errors.New("response too large"))
		return nil, fmt.Errorf("stripe：回應超過 %d bytes", maxResponseBytes)
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	resp.ContentLength = int64(len(data))
	level := slog.LevelInfo
	attrs := append(requestAttrs(req, start), responseAttrs(resp)...)
	if resp.StatusCode >= 400 {
		level = slog.LevelWarn
		attrs = append(attrs, errorAttrs(data)...)
	}
	r.log.LogAttrs(req.Context(), level, "stripe.request", attrs...)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if ex, ok := req.Context().Value(exchangeKey{}).(*exchange); ok {
			*ex = exchange{status: resp.StatusCode, header: resp.Header.Clone(), body: data}
		}
	}
	return resp, nil
}

func (r recorder) logReadFailure(req *http.Request, start time.Time, resp *http.Response, err error) {
	attrs := append(requestAttrs(req, start), responseAttrs(resp)...)
	r.log.LogAttrs(req.Context(), slog.LevelWarn, "stripe.response_unreadable", append(attrs, slog.String("error", scrub(err.Error())))...)
}

func requestAttrs(req *http.Request, start time.Time) []slog.Attr {
	attrs := []slog.Attr{
		slog.String("method", req.Method),
		slog.String("path", scrub(req.URL.Path)),
		slog.String("idempotency_key", scrub(req.Header.Get("Idempotency-Key"))),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	}
	if account := cmp.Or(req.Header.Get("Stripe-Account"), req.Header.Get("Stripe-Context")); account != "" {
		attrs = append(attrs, slog.String("stripe_account", scrub(account)))
	}
	return attrs
}

func responseAttrs(resp *http.Response) []slog.Attr {
	return []slog.Attr{
		slog.Int("http_status", resp.StatusCode),
		slog.String("stripe_request_id", scrub(resp.Header.Get("Request-Id"))),
	}
}

func errorAttrs(body []byte) []slog.Attr {
	var env struct {
		Error struct {
			Type        string `json:"type"`
			Code        string `json:"code"`
			DeclineCode string `json:"decline_code"`
			Param       string `json:"param"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &env)
	var attrs []slog.Attr
	for _, f := range []slog.Attr{
		slog.String("error_type", env.Error.Type), slog.String("error_code", env.Error.Code),
		slog.String("decline_code", env.Error.DeclineCode), slog.String("param", env.Error.Param),
	} {
		if v := f.Value.String(); v != "" {
			attrs = append(attrs, slog.String(f.Key, scrub(v)))
		}
	}
	return attrs
}

func (c *Client) call(ctx context.Context, fn func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	for attempt := 1; ; attempt++ {
		ex := &exchange{}
		err := fn(context.WithValue(ctx, exchangeKey{}, ex))
		if err == nil {
			return nil
		}
		if ex.status == 0 {
			return scrubbedError{err}
		}
		if ex.status == http.StatusTooManyRequests && attempt < maxAttempts {
			if werr := c.wait(ctx, backoff(attempt, ex.header.Get("Retry-After"))); werr != nil {
				return fmt.Errorf("stripe：限流退避被中斷：%w", werr)
			}
			continue
		}
		return ex.apiError()
	}
}

type scrubbedError struct{ cause error }

func (e scrubbedError) Error() string {
	cause := e.cause
	var ue *url.Error
	if errors.As(cause, &ue) {
		cause = ue.Err
	}
	text, _, _ := strings.Cut(cause.Error(), ", body sample:")
	return scrub(text)
}

func (e scrubbedError) Unwrap() error { return e.cause }

func backoff(attempt int, retryAfter string) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && s >= 0 {
		return min(time.Duration(s)*time.Second, maxBackoff)
	}
	return min(baseBackoff<<(attempt-1), maxBackoff)
}

type Dashboard string

const (
	DashboardExpress Dashboard = "express"
	DashboardNone    Dashboard = "none"
)

func (c *Client) CreateAccountShell(ctx context.Context, idempotencyKey string, storeID ids.StoreID) (string, error) {
	params := &sdk.V2CoreAccountCreateParams{Metadata: c.accountMetadata(storeID)}
	if idempotencyKey != "" {
		params.IdempotencyKey = sdk.String(idempotencyKey)
	}
	var out *sdk.V2CoreAccount
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V2CoreAccounts.Create(ctx, params)
		return err
	}); err != nil {
		return "", err
	}
	if out == nil || out.ID == "" {
		return "", errors.New("stripe：建立帳戶的回應沒有 id")
	}
	return out.ID, nil
}

func (c *Client) UpdateAccount(ctx context.Context, accountID string, dashboard Dashboard, contactEmail string) error {
	params := &sdk.V2CoreAccountUpdateParams{
		Identity: &sdk.V2CoreAccountUpdateIdentityParams{Country: sdk.String("us"), EntityType: sdk.String("individual")},
		Configuration: &sdk.V2CoreAccountUpdateConfigurationParams{Recipient: &sdk.V2CoreAccountUpdateConfigurationRecipientParams{
			Capabilities: &sdk.V2CoreAccountUpdateConfigurationRecipientCapabilitiesParams{
				StripeBalance: &sdk.V2CoreAccountUpdateConfigurationRecipientCapabilitiesStripeBalanceParams{
					StripeTransfers: &sdk.V2CoreAccountUpdateConfigurationRecipientCapabilitiesStripeBalanceStripeTransfersParams{Requested: sdk.Bool(true)},
				},
			},
		}},
		Defaults: &sdk.V2CoreAccountUpdateDefaultsParams{Responsibilities: &sdk.V2CoreAccountUpdateDefaultsResponsibilitiesParams{
			FeesCollector: sdk.String("application"), LossesCollector: sdk.String("application"),
		}},
		Dashboard:    sdk.String(string(dashboard)),
		ContactEmail: sdk.String(contactEmail),
	}
	return c.call(ctx, func(ctx context.Context) error {
		_, err := c.sdk.V2CoreAccounts.Update(ctx, accountID, params)
		return err
	})
}

func (c *Client) CreateAccount(ctx context.Context, idempotencyKey string, storeID ids.StoreID, dashboard Dashboard, contactEmail string) (string, error) {
	id, err := c.CreateAccountShell(ctx, idempotencyKey, storeID)
	if err != nil {
		return "", err
	}
	if err := c.UpdateAccount(ctx, id, dashboard, contactEmail); err != nil {
		return "", err
	}
	return id, nil
}

type AccountLink struct {
	URL       string
	ExpiresAt *time.Time
}

func (c *Client) CreateAccountLink(ctx context.Context, accountID, returnURL, refreshURL string) (AccountLink, error) {
	params := &sdk.V2CoreAccountLinkCreateParams{
		Account: sdk.String(accountID),
		UseCase: &sdk.V2CoreAccountLinkCreateUseCaseParams{
			Type: sdk.String("account_onboarding"),
			AccountOnboarding: &sdk.V2CoreAccountLinkCreateUseCaseAccountOnboardingParams{
				ReturnURL:  sdk.String(returnURL),
				RefreshURL: sdk.String(refreshURL),
			},
		},
	}
	var out *sdk.V2CoreAccountLink
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V2CoreAccountLinks.Create(ctx, params)
		return err
	}); err != nil {
		return AccountLink{}, err
	}
	if out == nil || out.URL == "" {
		return AccountLink{}, errors.New("stripe：Account Link 的回應沒有 url")
	}
	link := AccountLink{URL: out.URL}
	if !out.ExpiresAt.IsZero() {
		t := out.ExpiresAt.UTC()
		link.ExpiresAt = &t
	}
	return link, nil
}

type AccountSession struct {
	ClientSecret string
	ExpiresAt    *time.Time
}

func (c *Client) CreateAccountSession(ctx context.Context, accountID string) (AccountSession, error) {
	return c.createAccountSession(ctx, accountID, &sdk.AccountSessionCreateComponentsParams{AccountOnboarding: &sdk.AccountSessionCreateComponentsAccountOnboardingParams{
		Enabled:  sdk.Bool(true),
		Features: &sdk.AccountSessionCreateComponentsAccountOnboardingFeaturesParams{DisableStripeUserAuthentication: sdk.Bool(true)},
	}})
}

func (c *Client) CreatePayoutViewSession(ctx context.Context, accountID string, platformCollected bool) (AccountSession, error) {
	features := &sdk.AccountSessionCreateComponentsBalancesFeaturesParams{
		EditPayoutSchedule: sdk.Bool(false),
		InstantPayouts:     sdk.Bool(false),
		StandardPayouts:    sdk.Bool(false),
	}
	if platformCollected {
		features.DisableStripeUserAuthentication = sdk.Bool(true)
		features.ExternalAccountCollection = sdk.Bool(false)
	}
	return c.createAccountSession(ctx, accountID, &sdk.AccountSessionCreateComponentsParams{
		Balances:    &sdk.AccountSessionCreateComponentsBalancesParams{Enabled: sdk.Bool(true), Features: features},
		PayoutsList: &sdk.AccountSessionCreateComponentsPayoutsListParams{Enabled: sdk.Bool(true)},
	})
}

func (c *Client) createAccountSession(ctx context.Context, accountID string, components *sdk.AccountSessionCreateComponentsParams) (AccountSession, error) {
	params := &sdk.AccountSessionCreateParams{Account: sdk.String(accountID), Components: components}
	var out *sdk.AccountSession
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1AccountSessions.Create(ctx, params)
		return err
	}); err != nil {
		return AccountSession{}, err
	}
	if out == nil || out.ClientSecret == "" {
		return AccountSession{}, errors.New("stripe：Account Session 的回應沒有 client_secret")
	}
	s := AccountSession{ClientSecret: out.ClientSecret}
	if out.ExpiresAt != 0 {
		t := time.Unix(out.ExpiresAt, 0).UTC()
		s.ExpiresAt = &t
	}
	return s, nil
}

type StatusDetail struct {
	Code       string `json:"code"`
	Resolution string `json:"resolution"`
}

type Capability struct {
	Status  string
	Details []StatusDetail
}

type Account struct {
	ID string

	Closed       bool
	Transfers    Capability
	Payouts      Capability
	Requirements json.RawMessage
}

func (c *Client) RetrieveAccount(ctx context.Context, accountID string) (Account, error) {
	params := &sdk.V2CoreAccountRetrieveParams{Include: sdk.StringSlice([]string{"configuration.recipient", "requirements"})}
	var out *sdk.V2CoreAccount
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V2CoreAccounts.Retrieve(ctx, accountID, params)
		return err
	}); err != nil {
		return Account{}, err
	}
	if out == nil || out.ID == "" {
		return Account{}, errors.New("stripe：讀取帳戶的回應沒有 id")
	}
	if out.Closed {
		return Account{ID: out.ID, Closed: true}, nil
	}
	var bal *sdk.V2CoreAccountConfigurationRecipientCapabilitiesStripeBalance
	if out.Configuration != nil && out.Configuration.Recipient != nil && out.Configuration.Recipient.Capabilities != nil {
		bal = out.Configuration.Recipient.Capabilities.StripeBalance
	}
	if bal == nil || bal.StripeTransfers == nil {
		return Account{}, fmt.Errorf("stripe：帳戶 %s 的回應沒有 stripe_transfers 能力", out.ID)
	}
	acct := Account{ID: out.ID, Requirements: rawRequirements(out.LastResponse)}
	acct.Transfers = Capability{Status: string(bal.StripeTransfers.Status)}
	for _, d := range bal.StripeTransfers.StatusDetails {
		if d != nil {
			acct.Transfers.Details = append(acct.Transfers.Details, StatusDetail{Code: string(d.Code), Resolution: string(d.Resolution)})
		}
	}
	if p := bal.Payouts; p != nil {
		acct.Payouts = Capability{Status: string(p.Status)}
		for _, d := range p.StatusDetails {
			if d != nil {
				acct.Payouts.Details = append(acct.Payouts.Details, StatusDetail{Code: string(d.Code), Resolution: string(d.Resolution)})
			}
		}
	}
	return acct, nil
}

func rawRequirements(res *sdk.APIResponse) json.RawMessage {
	if res == nil {
		return nil
	}
	var env struct {
		Requirements json.RawMessage `json:"requirements"`
	}
	if json.Unmarshal(res.RawJSON, &env) != nil {
		return nil
	}
	return env.Requirements
}

func (c *Client) CloseAccount(ctx context.Context, accountID string) error {
	const attempts = 2
	for attempt := 1; ; attempt++ {
		acct, err := c.retrieveRaw(ctx, accountID)
		if err != nil {
			return err
		}
		if acct.Closed {
			return nil
		}
		err = c.closeWith(ctx, accountID, acct)
		var api *APIError
		if err == nil || !errors.As(err, &api) {
			return err
		}
		switch {
		case api.Status == http.StatusForbidden:
			again, rerr := c.retrieveRaw(ctx, accountID)
			if rerr != nil {
				return rerr
			}
			if again.Closed {
				return nil
			}
			return err
		case api.Code == "configs_must_match_to_close" && attempt < attempts:
			continue
		}
		return err
	}
}

func (c *Client) closeWith(ctx context.Context, accountID string, acct *sdk.V2CoreAccount) error {
	applied := make([]string, 0, len(acct.AppliedConfigurations))
	for _, cfg := range acct.AppliedConfigurations {
		applied = append(applied, string(cfg))
	}
	return c.call(ctx, func(ctx context.Context) error {
		svc := c.sdk.V2CoreAccounts
		params := &closeParams{AppliedConfigurations: applied}
		params.Context = ctx
		return svc.B.Call(http.MethodPost, sdk.FormatURLPath("/v2/core/accounts/%s/close", accountID), svc.Key, params, &sdk.V2CoreAccount{})
	})
}

type closeParams struct {
	sdk.Params            `json:"-"`
	AppliedConfigurations []string `json:"applied_configurations"`
}

func (c *Client) retrieveRaw(ctx context.Context, accountID string) (*sdk.V2CoreAccount, error) {
	var acct *sdk.V2CoreAccount
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		acct, err = c.sdk.V2CoreAccounts.Retrieve(ctx, accountID, &sdk.V2CoreAccountRetrieveParams{})
		return err
	}); err != nil {
		return nil, err
	}
	if acct == nil || acct.ID == "" {
		return nil, errors.New("stripe：讀取帳戶的回應沒有 id")
	}
	return acct, nil
}

const (
	bankAccountsPageLimit = 100
	maxBankAccountPages   = 20
)

func (c *Client) ListBankAccountFingerprints(ctx context.Context, accountID string) ([]string, error) {
	var out []string
	startingAfter := ""
	for range maxBankAccountPages {
		params := &sdk.BankAccountListParams{Account: sdk.String(accountID)}
		params.Limit = sdk.Int64(bankAccountsPageLimit)
		params.Single = true
		if startingAfter != "" {
			params.StartingAfter = sdk.String(startingAfter)
		}
		var data []*sdk.BankAccount
		var hasMore bool
		if err := c.call(ctx, func(ctx context.Context) error {
			list := c.sdk.V1BankAccounts.List(ctx, params)
			if err := list.Err(); err != nil {
				return err
			}
			data, hasMore = list.Data(), list.Meta().HasMore
			return nil
		}); err != nil {
			return nil, err
		}
		for _, ba := range data {
			if ba != nil && ba.Fingerprint != "" {
				out = append(out, ba.Fingerprint)
			}
		}
		if !hasMore {
			return out, nil
		}
		if len(data) == 0 || data[len(data)-1] == nil || data[len(data)-1].ID == "" {
			return nil, errors.New("stripe：外部銀行帳號的回應 has_more 為真但沒有可接續的項目")
		}
		startingAfter = data[len(data)-1].ID
	}
	return nil, fmt.Errorf("stripe：外部銀行帳號超過 %d 頁", maxBankAccountPages)
}

func (Config) LogValue() slog.Value { return slog.StringValue("***") }

func (AccountSession) LogValue() slog.Value { return slog.StringValue("***") }
