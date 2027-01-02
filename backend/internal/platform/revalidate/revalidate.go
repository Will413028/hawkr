package revalidate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const (
	timeout     = 5 * time.Second
	maxAttempts = 5
)

func PostTag(postID uuid.UUID) string {
	return "post:" + postID.String()
}

func ProductTag(productID ids.ProductID) string {
	return "product:" + productID.String()
}

func StoreTags(storeID ids.StoreID, storeCode int64) []string {
	return []string{"seller:" + storeID.String(), "seller:" + strconv.FormatInt(storeCode, 10)}
}

type Args struct {
	Tags []string `json:"tags"`
}

func (Args) Kind() string { return "revalidate" }

func (Args) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: maxAttempts}
}

type Config struct {
	BaseURL string
	Secret  string
}

func (c Config) Enabled() bool { return c.BaseURL != "" && c.Secret != "" }

type Worker struct {
	river.WorkerDefaults[Args]
	cfg  Config
	http *http.Client
	log  *slog.Logger
}

func NewWorker(cfg Config, log *slog.Logger) *Worker {
	if !cfg.Enabled() {
		log.Warn("revalidate.disabled")
	}
	return &Worker{cfg: cfg, http: &http.Client{}, log: log}
}

func (w *Worker) Timeout(*river.Job[Args]) time.Duration { return timeout }

func (w *Worker) Work(ctx context.Context, job *river.Job[Args]) error {
	if !w.cfg.Enabled() || len(job.Args.Tags) == 0 {
		return nil
	}
	err := w.send(ctx, job.Args.Tags)
	if err == nil {
		return nil
	}
	if retryable(err) {
		return err
	}
	return river.JobCancel(err)
}

func (w *Worker) send(ctx context.Context, tags []string) error {
	body, err := json.Marshal(Args{Tags: tags})
	if err != nil {
		return fmt.Errorf("revalidate：編碼：%w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.cfg.BaseURL+"/api/revalidate", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("revalidate：建立請求：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-revalidate-secret", w.cfg.Secret)
	resp, err := w.http.Do(req)
	if err != nil {
		return &transportError{err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return &statusError{code: resp.StatusCode}
}

type statusError struct {
	code int
}

func (e *statusError) Error() string {
	return fmt.Sprintf("revalidate：status %d", e.code)
}

type transportError struct{ err error }

func (e *transportError) Error() string { return "revalidate：送出：" + e.err.Error() }
func (e *transportError) Unwrap() error { return e.err }

func retryable(err error) bool {
	var te *transportError
	if errors.As(err, &te) {
		return true
	}
	var se *statusError
	return errors.As(err, &se) && (se.code >= 500 || se.code == http.StatusTooManyRequests)
}

func (Config) LogValue() slog.Value { return slog.StringValue("***") }
