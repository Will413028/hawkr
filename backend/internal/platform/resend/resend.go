package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

var ErrTransient = errors.New("resend：暫時性失敗")

var ErrPermanent = errors.New("resend：永久失敗")

var ErrAuth = errors.New("resend：金鑰被拒")

type Email struct {
	To             string
	Subject        string
	Text           string
	IdempotencyKey string
}

type sender interface {
	Send(ctx context.Context, e Email) error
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

func (s *Sender) Send(ctx context.Context, e Email) error { return s.impl.Send(ctx, e) }

const (
	defaultBaseURL = "https://api.resend.com"
	maxResponse    = 1 << 20
)

type Config struct {
	APIKey     string
	From       string
	BaseURL    string
	HTTPClient *http.Client
}

type client struct {
	key, from, base string
	http            *http.Client
}

func New(c Config) (*Sender, error) {
	if c.APIKey == "" || c.From == "" {
		return nil, errors.New("resend：APIKey 與 From 必填")
	}
	cl := &client{key: c.APIKey, from: c.From, base: c.BaseURL, http: c.HTTPClient}
	if cl.base == "" {
		cl.base = defaultBaseURL
	}
	if cl.http == nil {
		cl.http = &http.Client{Timeout: 15 * time.Second}
	}
	return &Sender{impl: cl}, nil
}

func (c *client) Send(ctx context.Context, e Email) error {
	body, err := json.Marshal(map[string]any{"from": c.from, "to": []string{e.To}, "subject": e.Subject, "text": e.Text})
	if err != nil {
		return fmt.Errorf("%w：組請求", ErrPermanent)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/emails", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w：組請求", ErrPermanent)
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Content-Type", "application/json")
	if e.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", e.IdempotencyKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w：網路", ErrTransient)
	}
	defer resp.Body.Close() //nolint:errcheck // 回應本文已讀完
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponse))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	var apiErr struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(raw, &apiErr)
	return classify(resp.StatusCode, apiErr.Name)
}

func classify(status int, name string) error {
	detail := fmt.Sprintf("http %d %s", status, name)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return fmt.Errorf("%w：%w：%s", ErrTransient, ErrAuth, detail)
	case status == http.StatusConflict && name == "invalid_idempotent_request":
		return fmt.Errorf("%w：%s", ErrPermanent, detail)
	case status == http.StatusTooManyRequests || status == http.StatusRequestTimeout || status == http.StatusConflict || status >= 500:
		return fmt.Errorf("%w：%s", ErrTransient, detail)
	default:
		return fmt.Errorf("%w：%s", ErrPermanent, detail)
	}
}

func (Config) LogValue() slog.Value { return slog.StringValue("***") }
