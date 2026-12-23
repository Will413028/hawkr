package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

func jobRow(attempt int) *rivertype.JobRow {
	return &rivertype.JobRow{ID: 42, Kind: "test.kind", Attempt: attempt, MaxAttempts: 3}
}

func assertDiscardEvent(t *testing.T, out *bytes.Buffer, wantError string) {
	t.Helper()
	dec := json.NewDecoder(out)
	var got map[string]any
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("want one discard event, got none: %v", err)
	}
	want := map[string]any{
		"level": "ERROR", "msg": "jobs.job_discarded", "job_kind": "test.kind",
		"job_id": float64(42), "attempt": float64(3), "max_attempts": float64(3), "error": wantError,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if dec.More() {
		t.Error("want exactly one discard event, got more")
	}
}

func TestHandleErrorLogsDiscardedOnlyOnTheFinalAttempt(t *testing.T) {
	var out bytes.Buffer
	h := discardHandler{log: slog.New(slog.NewJSONHandler(&out, nil))}
	boom := errors.New("boom")

	if res := h.HandleError(context.Background(), jobRow(2), boom); res != nil {
		t.Errorf("result before the final attempt = %+v, want nil", res)
	}
	if out.Len() != 0 {
		t.Fatalf("logged before the final attempt: %s", out.String())
	}
	if res := h.HandleError(context.Background(), jobRow(3), boom); res != nil {
		t.Errorf("result on the final attempt = %+v, want nil", res)
	}
	assertDiscardEvent(t, &out, "boom")
}

func TestHandlePanicLogsDiscardedOnlyOnTheFinalAttempt(t *testing.T) {
	var out bytes.Buffer
	h := discardHandler{log: slog.New(slog.NewJSONHandler(&out, nil))}

	if res := h.HandlePanic(context.Background(), jobRow(2), "kaboom", "trace"); res != nil {
		t.Errorf("result before the final attempt = %+v, want nil", res)
	}
	if out.Len() != 0 {
		t.Fatalf("logged before the final attempt: %s", out.String())
	}
	if res := h.HandlePanic(context.Background(), jobRow(3), "kaboom", "trace"); res != nil {
		t.Errorf("result on the final attempt = %+v, want nil", res)
	}
	assertDiscardEvent(t, &out, "kaboom")
}

func TestWorkerConfigReportsDiscardedJobsToTheGivenLogger(t *testing.T) {
	var out bytes.Buffer
	cfg := workerConfig(river.NewWorkers(), map[string]int{river.QueueDefault: 1}, nil, slog.New(slog.NewJSONHandler(&out, nil)))

	if cfg.ErrorHandler == nil {
		t.Fatal("worker config has no ErrorHandler")
	}
	cfg.ErrorHandler.HandleError(context.Background(), jobRow(3), errors.New("boom"))
	assertDiscardEvent(t, &out, "boom")
}
