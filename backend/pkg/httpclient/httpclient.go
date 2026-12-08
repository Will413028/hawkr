package httpclient

import (
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

const defaultTimeout = 30 * time.Second

type Option func(*http.Client)

func WithTimeout(d time.Duration) Option {
	return func(c *http.Client) { c.Timeout = d }
}

func WithCheckRedirect(f func(req *http.Request, via []*http.Request) error) Option {
	return func(c *http.Client) { c.CheckRedirect = f }
}

func New(opts ...Option) *http.Client {
	c := &http.Client{
		Timeout:   defaultTimeout,
		Transport: otelhttp.NewTransport(http.DefaultTransport),
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}
