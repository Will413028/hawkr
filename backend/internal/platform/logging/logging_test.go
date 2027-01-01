package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"google.golang.org/genai"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/trace"

	"github.com/Will413028/hawkr/backend/internal/platform/logging"
)

func lines(t *testing.T, b *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, raw := range strings.Split(strings.TrimSpace(b.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatalf("%v: %s", err, raw)
		}
		out = append(out, m)
	}
	return out
}

func TestTheContextSuppliesTraceAndJobFields(t *testing.T) {
	var b bytes.Buffer
	log := logging.New(&b, "hawkr-worker")
	sc := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}})
	ctx := logging.WithJob(trace.ContextWithSpanContext(context.Background(), sc), logging.Job{ID: 7, Kind: "test.kind", Attempt: 3})
	log.With("store_id", 5).InfoContext(ctx, "test.event")
	log.InfoContext(context.Background(), "test.bare")

	got := lines(t, &b)
	for key, want := range map[string]any{
		"service": "hawkr-worker", "trace_id": sc.TraceID().String(), "span_id": sc.SpanID().String(),
		"job_id": float64(7), "job_kind": "test.kind", "job_attempt": float64(3), "store_id": float64(5),
	} {
		if got[0][key] != want {
			t.Errorf("%s = %v, want %v", key, got[0][key], want)
		}
	}
	if v, ok := got[0]["version"].(string); !ok || v == "" {
		t.Errorf("version missing: %v", got[0])
	}
	for _, key := range []string{"trace_id", "span_id", "job_id", "job_kind", "job_attempt"} {
		if v, ok := got[1][key]; ok {
			t.Errorf("%s = %v without a span or a job", key, v)
		}
	}
}

func TestForbiddenKeysAreMaskedAtEveryDepth(t *testing.T) {
	var b bytes.Buffer
	log := logging.New(&b, "s")
	for _, key := range logging.ForbiddenKeys() {
		log.Info("test.event", slog.String(key, "leak-value"), slog.Group("group", slog.String(key, "leak-value")),
			slog.Group(key, slog.String("inner", "leak-value")))
	}
	inherited := "password"
	log.With(inherited, "leak-value").Info("test.event")
	if strings.Contains(b.String(), "leak-value") {
		t.Fatalf("a forbidden key reached the output: %s", b.String())
	}
}

type secretHolder struct{ secret string }

func (secretHolder) LogValue() slog.Value { return slog.StringValue(logging.Redacted) }

func TestValuesThatMaskThemselvesStayMasked(t *testing.T) {
	var b bytes.Buffer
	logging.New(&b, "s").Info("test.event", "config", secretHolder{"leak-value"})
	if strings.Contains(b.String(), "leak-value") || !strings.Contains(b.String(), `"config":"***"`) {
		t.Fatalf("output: %s", b.String())
	}
}

func TestErrorsLoseAddressesAndRejectedDatabaseInput(t *testing.T) {
	var b bytes.Buffer
	log := logging.New(&b, "s")
	pg := &pgconn.PgError{Severity: "ERROR", Code: "22P02", Message: `invalid input syntax for type uuid: "0912345678"`}
	log.Info("test.event", "error", fmt.Errorf("read: %w", pg))
	log.Info("test.event", "error", errors.New("no admin has email someone@example.com"))
	log.Info("test.event", "error", "joined someone@example.com")
	log.Info("test.event", "error", &pgconn.PgError{Severity: "ERROR", Code: "23505", Message: `duplicate key value violates unique constraint "x"`})
	out := b.String()
	for _, leak := range []string{"0912345678", "someone@example.com"} {
		if strings.Contains(out, leak) {
			t.Errorf("%s reached the output: %s", leak, out)
		}
	}
	for _, kept := range []string{"SQLSTATE 22P02", "s***@example.com", "unique constraint"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%s is missing: %s", kept, out)
		}
	}
}

func TestLibraryRecordsKeepTheEventNameFormatAndTheirFloor(t *testing.T) {
	var b bytes.Buffer
	log := logging.Library(logging.New(&b, "s"), "river.message", slog.LevelWarn)
	log.Info("Job errored", "error", "x")
	log.With("client_id", "c").Error("Producer failed", "queue", "default")
	got := lines(t, &b)
	if len(got) != 1 || got[0]["msg"] != "river.message" || got[0]["detail"] != "Producer failed" || got[0]["queue"] != "default" || got[0]["client_id"] != "c" {
		t.Fatalf("output: %v", got)
	}
}

func TestSafeErrorDropsProviderRequestText(t *testing.T) {
	err := fmt.Errorf("generate: %w", genai.APIError{Code: 400, Status: "INVALID_ARGUMENT", Message: "prompt was: buyer secret words"})
	got := logging.SafeError(err)
	if strings.Contains(got, "buyer secret words") || !strings.Contains(got, "INVALID_ARGUMENT") {
		t.Fatalf("SafeError = %q", got)
	}
}

type account struct {
	Email string
	Phone string
}

type described struct{ account }

func (described) String() string { return "described" }

type status string

func TestOnlyPlainValuesReachTheOutput(t *testing.T) {
	leak := account{Email: "leak@example.com", Phone: "leak-phone"}
	id, when := 7, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	logging.New(&out, "test").InfoContext(t.Context(), "test.event",
		"struct", leak, "pointer", &leak, "map", map[string]account{"k": leak}, "list", []account{leak}, "bytes", []byte("leak-bytes"),
		"wrapped", struct{ Inner account }{leak}, "stringer", described{leak},
		"id", &id, "none", (*int)(nil), "status", status("open"), "ids", []int64{1, 2}, "at", &when, "panic", "boom for person@example.com")
	got := out.String()
	for _, secret := range []string{"leak@example.com", "leak-phone", "leak-bytes", "bGVhaw", "person@example.com"} {
		if strings.Contains(got, secret) {
			t.Errorf("%q reached the output: %s", secret, got)
		}
	}
	for _, want := range []string{`"struct":"logging_test.account"`, `"stringer":"described"`, `"id":7`, `"none":null`, `"status":"open"`, `"ids":[1,2]`, `"at":"2027-01-01T00:00:00Z"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s: %s", want, got)
		}
	}
}

func TestSafeErrorCleansEveryJoinedError(t *testing.T) {
	first := &pgconn.PgError{Code: "22P02", Message: "invalid input: first-leak"}
	second := &pgconn.PgError{Code: "22003", Message: "out of range: second-leak"}
	got := logging.SafeError(fmt.Errorf("sweep: %w", errors.Join(first, fmt.Errorf("row 2: %w", second))))
	if strings.Contains(got, "leak") || strings.Count(got, "data exception") != 2 {
		t.Fatalf("SafeError = %q", got)
	}
}
