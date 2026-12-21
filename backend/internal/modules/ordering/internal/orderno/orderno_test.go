package orderno

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

type fakeSavepointRunner struct {
	calls int
}

func (f *fakeSavepointRunner) InSavepoint(ctx context.Context, fn func(context.Context) error) error {
	f.calls++
	return fn(ctx)
}

func TestGenerateFormatAndCharset(t *testing.T) {
	t.Parallel()
	seen := make(map[string]struct{}, 100)
	for range 100 {
		code, err := Generate()
		if err != nil {
			t.Fatalf("Generate() error = %v", err)
		}
		if len(code) != 1+CodeLen {
			t.Fatalf("len(%q) = %d, want %d", code, len(code), 1+CodeLen)
		}
		if !strings.HasPrefix(code, Prefix) {
			t.Fatalf("%q does not start with %q", code, Prefix)
		}
		for i := 1; i < len(code); i++ {
			if !strings.ContainsRune(Alphabet, rune(code[i])) {
				t.Fatalf("%q contains non-Crockford rune %q", code, code[i])
			}
		}
		if _, dup := seen[code]; dup {
			t.Fatalf("duplicate generated order_no %q", code)
		}
		seen[code] = struct{}{}
	}
}

func TestInsertWithOrderNoRetriesOnOrderNoConflict(t *testing.T) {
	t.Parallel()
	runner := &fakeSavepointRunner{}
	candidates := []string{"O000000000001", "O000000000001", "O000000000002"}
	idx := 0
	gen := func() (string, error) {
		c := candidates[idx]
		idx++
		return c, nil
	}
	var seen []string
	got, err := InsertWithOrderNo(context.Background(), runner, DefaultMaxAttempts, gen, func(_ context.Context, orderNo string) error {
		seen = append(seen, orderNo)
		if orderNo == "O000000000001" {
			return &pgconn.PgError{Code: "23505", ConstraintName: orderNoConstraint}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("InsertWithOrderNo() error = %v", err)
	}
	if got != "O000000000002" {
		t.Fatalf("got %q, want O000000000002", got)
	}
	if runner.calls != 3 || len(seen) != 3 {
		t.Fatalf("savepoint calls = %d, attempts = %d, want 3", runner.calls, len(seen))
	}
}

func TestInsertWithOrderNoStopsOnNonOrderNoError(t *testing.T) {
	t.Parallel()
	for name, insertErr := range map[string]error{
		"other unique constraint": &pgconn.PgError{Code: "23505", ConstraintName: "orders_quote_acceptance_id_key"},
		"check violation":         &pgconn.PgError{Code: "23514", ConstraintName: "orders_amounts_check"},
		"generic error":           errors.New("boom"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runner := &fakeSavepointRunner{}
			attempts := 0
			_, err := InsertWithOrderNo(context.Background(), runner, DefaultMaxAttempts, func() (string, error) {
				return "O000000000001", nil
			}, func(context.Context, string) error {
				attempts++
				return insertErr
			})
			if !errors.Is(err, insertErr) {
				t.Fatalf("err = %v, want %v", err, insertErr)
			}
			if attempts != 1 {
				t.Fatalf("attempts = %d, want 1", attempts)
			}
		})
	}
}

func TestInsertWithOrderNoExhaustedRetries(t *testing.T) {
	t.Parallel()
	runner := &fakeSavepointRunner{}
	attempts := 0
	_, err := InsertWithOrderNo(context.Background(), runner, 3, func() (string, error) {
		return "O000000000001", nil
	}, func(context.Context, string) error {
		attempts++
		return &pgconn.PgError{Code: "23505", ConstraintName: orderNoConstraint}
	})
	if err == nil {
		t.Fatal("expected error when retries exhausted")
	}
	if !IsOrderNoConflict(err) {
		t.Fatalf("expected wrapped order_no conflict error, got %v", err)
	}
	if attempts != 3 || runner.calls != 3 {
		t.Fatalf("attempts = %d, calls = %d, want 3", attempts, runner.calls)
	}
}

func TestInsertWithOrderNoValidatesInputs(t *testing.T) {
	t.Parallel()
	runner := &fakeSavepointRunner{}
	gen := func() (string, error) { return "O000000000001", nil }
	ins := func(context.Context, string) error { return nil }
	if _, err := InsertWithOrderNo(context.Background(), nil, 3, gen, ins); err == nil {
		t.Fatal("expected error for nil runner")
	}
	if _, err := InsertWithOrderNo(context.Background(), runner, 0, gen, ins); err == nil {
		t.Fatal("expected error for non-positive maxAttempts")
	}
	if _, err := InsertWithOrderNo(context.Background(), runner, 3, nil, ins); err == nil {
		t.Fatal("expected error for nil gen")
	}
	if _, err := InsertWithOrderNo(context.Background(), runner, 3, gen, nil); err == nil {
		t.Fatal("expected error for nil insert")
	}
}

func TestInsertWithOrderNosGeneratesUniqueBatchAndRetriesOnConflict(t *testing.T) {
	t.Parallel()
	runner := &fakeSavepointRunner{}
	candidates := []string{
		"O000000000001", "O000000000001", "O000000000002",
		"O000000000003", "O000000000004",
	}
	idx := 0
	gen := func() (string, error) {
		c := candidates[idx]
		idx++
		return c, nil
	}
	var batches [][]string
	got, err := InsertWithOrderNos(context.Background(), runner, 3, 2, gen, func(_ context.Context, orderNos []string) error {
		batches = append(batches, append([]string(nil), orderNos...))
		if len(batches) == 1 {
			return &pgconn.PgError{Code: "23505", ConstraintName: orderNoConstraint}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("InsertWithOrderNos() error = %v", err)
	}
	if len(got) != 2 || got[0] != "O000000000003" || got[1] != "O000000000004" {
		t.Fatalf("got = %v, want [O000000000003 O000000000004]", got)
	}
	if runner.calls != 2 || len(batches) != 2 {
		t.Fatalf("savepoint calls = %d, batches = %d, want 2", runner.calls, len(batches))
	}
	if batches[0][0] != "O000000000001" || batches[0][1] != "O000000000002" {
		t.Fatalf("first batch skipped local dup wrong: %v", batches[0])
	}
}

func TestInsertWithOrderNosRejectsNonPositiveCount(t *testing.T) {
	t.Parallel()
	runner := &fakeSavepointRunner{}
	gen := func() (string, error) { return "O000000000001", nil }
	ins := func(context.Context, []string) error { return nil }
	if _, err := InsertWithOrderNos(context.Background(), runner, 3, 0, gen, ins); err == nil {
		t.Fatal("expected error for count=0")
	}
}
