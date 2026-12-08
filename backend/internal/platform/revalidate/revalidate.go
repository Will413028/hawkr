package revalidate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"
	"uuid"

	"github.com/riverqueue/river"
)

const (
	timeout     = 5 * time.Second
	maxAttempts = 5
)

func PostTag(postID uuid.UUID) string {
	return "post:" + postID.String()
}

func ProductTag(productID uuid.UUID) string {
	return "product:" + productID.String()
}

func StoreTags(storeID, storeCode int64) []string {
	return []string{"seller:" + strconv.FormatInt(storeID, 10), "seller:" + strconv.FormatInt(storeCode, 10)}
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
		log.Warn("revalidate 未啟用：WEB_REVALIDATE_BASE_URL 或 WEB_REVALIDATE_SECRET 沒有設定，website 的快取不會失效")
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
	w.log.WarnContext(ctx, "revalidate 送出失敗", "tags", job.Args.Tags, "attempt", job.Attempt, "error", err)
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
	preview, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	return &statusError{code: resp.StatusCode, body: string(preview)}
}

type statusError struct {
	code int
	body string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("revalidate：status %d：%s", e.code, e.body)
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
