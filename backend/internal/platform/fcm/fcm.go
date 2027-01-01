package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const MaxBatch = 500

const (
	scope       = "https://www.googleapis.com/auth/firebase.messaging"
	endpoint    = "https://fcm.googleapis.com"
	concurrency = 16
	maxResponse = 1 << 20
)

type Message struct {
	Title string
	Body  string

	ImageURL string
	Data     map[string]string
}

type Outcome int

const (
	OutcomeSent Outcome = iota

	OutcomeUnregistered

	OutcomeTransient

	OutcomePermanent

	OutcomeAuth
)

type Result struct {
	Token   string
	Outcome Outcome
	Detail  string
}

type sender interface {
	Send(ctx context.Context, tokens []string, m Message) ([]Result, error)
}

type Sender struct{ impl sender }

func NewFakeSender(f *Fake) *Sender {
	if f == nil {
		return &Sender{}
	}
	return &Sender{impl: f}
}

func (s *Sender) Configured() bool { return s != nil && s.impl != nil }

func (s *Sender) Simulated() bool {
	_, ok := s.impl.(*Fake)
	return ok
}

func (s *Sender) Send(ctx context.Context, tokens []string, m Message) ([]Result, error) {
	return s.impl.Send(ctx, tokens, m)
}

type Config struct {
	ProjectID string

	ServiceAccountJSON []byte

	BaseURL     string
	HTTPClient  *http.Client
	TokenSource oauth2.TokenSource
}

type client struct {
	project string
	base    string
	http    *http.Client
	tokens  oauth2.TokenSource
}

func New(ctx context.Context, c Config) (*Sender, error) {
	if c.ProjectID == "" {
		return nil, errors.New("fcm：缺少 ProjectID")
	}
	ts := c.TokenSource
	if ts == nil {
		if len(c.ServiceAccountJSON) == 0 {
			return nil, errors.New("fcm：缺少服務帳戶金鑰")
		}
		cfg, err := google.JWTConfigFromJSON(c.ServiceAccountJSON, scope)
		if err != nil {
			return nil, fmt.Errorf("fcm：服務帳戶金鑰不合格式：%w", err)
		}
		ts = oauth2.ReuseTokenSource(nil, cfg.TokenSource(ctx))
	}
	cl := &client{project: c.ProjectID, base: c.BaseURL, http: c.HTTPClient, tokens: ts}
	if cl.base == "" {
		cl.base = endpoint
	}
	if cl.http == nil {
		cl.http = &http.Client{Timeout: 15 * time.Second}
	}
	return &Sender{impl: cl}, nil
}

func Chunks(tokens []string) [][]string {
	return slices.Collect(slices.Chunk(tokens, MaxBatch))
}

func (c *client) Send(ctx context.Context, tokens []string, m Message) ([]Result, error) {
	out := make([]Result, 0, len(tokens))
	access, err := c.tokens.Token()
	if err != nil {
		return nil, fmt.Errorf("fcm：取得 access token：%w", tokenError{err})
	}
	for _, batch := range Chunks(tokens) {
		res := make([]Result, len(batch))
		var wg sync.WaitGroup
		sem := make(chan struct{}, concurrency)
		for i, tok := range batch {
			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				res[i] = c.sendOne(ctx, access.AccessToken, tok, m)
			}()
		}
		wg.Wait()
		out = append(out, res...)
		if err := ctx.Err(); err != nil {
			return cancelled(out, tokens, err)
		}
	}
	return out, nil
}

func cancelled(done []Result, tokens []string, err error) ([]Result, error) {
	if !slices.ContainsFunc(done, func(r Result) bool { return r.Outcome == OutcomeSent }) {
		return nil, err
	}
	for _, tok := range tokens[len(done):] {
		done = append(done, Result{Token: tok, Outcome: OutcomeTransient, Detail: "canceled"})
	}
	return done, nil
}

type fcmError struct {
	Error struct {
		Status  string `json:"status"`
		Details []struct {
			ErrorCode string `json:"errorCode"`
		} `json:"details"`
	} `json:"error"`
}

func (c *client) sendOne(ctx context.Context, access, token string, m Message) Result {
	body, err := json.Marshal(Payload(token, m))
	if err != nil {
		return Result{Token: token, Outcome: OutcomePermanent, Detail: "marshal"}
	}
	u := c.base + "/v1/projects/" + url.PathEscape(c.project) + "/messages:send"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return Result{Token: token, Outcome: OutcomePermanent, Detail: "request"}
	}
	req.Header.Set("Authorization", "Bearer "+access)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return Result{Token: token, Outcome: OutcomeTransient, Detail: "network"}
	}
	defer resp.Body.Close() //nolint:errcheck // 回應本文已讀完
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return Result{Token: token, Outcome: OutcomeSent}
	}
	return classify(token, resp.StatusCode, raw)
}

func classify(token string, status int, raw []byte) Result {
	var e fcmError
	_ = json.Unmarshal(raw, &e)
	code := e.Error.Status
	for _, d := range e.Error.Details {
		if d.ErrorCode != "" {
			code = d.ErrorCode
		}
	}
	detail := code
	if detail == "" {
		detail = fmt.Sprintf("http %d", status)
	}
	var o Outcome
	switch {
	case code == "UNREGISTERED" || code == "SENDER_ID_MISMATCH":
		o = OutcomeUnregistered
	case code == "THIRD_PARTY_AUTH_ERROR" || status == http.StatusUnauthorized || status == http.StatusForbidden:
		o = OutcomeAuth
	case code == "QUOTA_EXCEEDED" || code == "UNAVAILABLE" || code == "INTERNAL" || status == http.StatusTooManyRequests || status >= 500:
		o = OutcomeTransient
	default:
		o = OutcomePermanent
	}
	return Result{Token: token, Outcome: o, Detail: detail}
}

func Payload(token string, m Message) map[string]any {
	apns := map[string]any{"payload": map[string]any{"aps": map[string]any{"mutable-content": 1}}}
	if m.ImageURL != "" {
		apns["fcm_options"] = map[string]string{"image": m.ImageURL}
	}
	msg := map[string]any{"token": token, "notification": map[string]string{"title": m.Title, "body": m.Body}, "apns": apns}
	if len(m.Data) > 0 {
		msg["data"] = m.Data
	}
	return map[string]any{"message": msg}
}

func (Config) LogValue() slog.Value { return slog.StringValue("***") }

type tokenError struct{ cause error }

func (e tokenError) Error() string {
	var re *oauth2.RetrieveError
	if !errors.As(e.cause, &re) {
		return e.cause.Error()
	}
	status := 0
	if re.Response != nil {
		status = re.Response.StatusCode
	}
	return fmt.Sprintf("oauth2: token endpoint HTTP %d %q", status, re.ErrorCode)
}

func (e tokenError) Unwrap() error { return e.cause }
