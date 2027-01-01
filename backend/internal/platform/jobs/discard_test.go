package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Will413028/hawkr/backend/internal/platform/logging"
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
		"job_id": float64(42), "job_attempt": float64(3), "max_attempts": float64(3), "error": wantError,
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

func assertRetryEvent(t *testing.T, out *bytes.Buffer) {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("want one line before the final attempt: %v: %s", err, out.String())
	}
	if got["level"] != "WARN" || got["msg"] != "jobs.job_failed" || got["job_attempt"] != float64(2) {
		t.Fatalf("line = %v", got)
	}
	out.Reset()
}

func TestHandleErrorLogsDiscardedOnlyOnTheFinalAttempt(t *testing.T) {
	var out bytes.Buffer
	h := discardHandler{log: logging.New(&out, "test")}
	boom := errors.New("boom")

	if res := h.HandleError(context.Background(), jobRow(2), boom); res != nil {
		t.Errorf("result before the final attempt = %+v, want nil", res)
	}
	assertRetryEvent(t, &out)
	if res := h.HandleError(context.Background(), jobRow(3), boom); res != nil {
		t.Errorf("result on the final attempt = %+v, want nil", res)
	}
	assertDiscardEvent(t, &out, "boom")
}

func TestHandlePanicLogsDiscardedOnlyOnTheFinalAttempt(t *testing.T) {
	var out bytes.Buffer
	h := discardHandler{log: logging.New(&out, "test")}

	if res := h.HandlePanic(context.Background(), jobRow(2), "kaboom", "trace"); res != nil {
		t.Errorf("result before the final attempt = %+v, want nil", res)
	}
	assertRetryEvent(t, &out)
	if res := h.HandlePanic(context.Background(), jobRow(3), "kaboom", "trace"); res != nil {
		t.Errorf("result on the final attempt = %+v, want nil", res)
	}
	assertDiscardEvent(t, &out, "kaboom")
}

func TestWorkerConfigReportsDiscardedJobsToTheGivenLogger(t *testing.T) {
	var out bytes.Buffer
	cfg := workerConfig(river.NewWorkers(), map[string]int{river.QueueDefault: 1}, nil, logging.New(&out, "test"))

	if cfg.ErrorHandler == nil {
		t.Fatal("worker config has no ErrorHandler")
	}
	cfg.ErrorHandler.HandleError(context.Background(), jobRow(3), errors.New("boom"))
	assertDiscardEvent(t, &out, "boom")
}

func TestACancelledJobIsReportedOnceWithItsFields(t *testing.T) {
	var out bytes.Buffer
	m := jobLogging{log: logging.New(&out, "test")}
	err := m.Work(context.Background(), jobRow(1), func(context.Context) error { return river.JobCancel(errors.New("boom")) })
	var got map[string]any
	if jsonErr := json.Unmarshal(out.Bytes(), &got); jsonErr != nil || err == nil {
		t.Fatalf("err = %v, output = %s", err, out.String())
	}
	if got["level"] != "ERROR" || got["msg"] != "jobs.job_cancelled" || got["job_id"] != float64(42) || got["job_kind"] != "test.kind" {
		t.Fatalf("line = %v", got)
	}
	out.Reset()
	if err := m.Work(context.Background(), jobRow(1), func(context.Context) error { return errors.New("retry me") }); err == nil || out.Len() != 0 {
		t.Fatalf("err = %v, output = %s", err, out.String())
	}
}
