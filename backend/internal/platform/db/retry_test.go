package db

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestRetryTxRunsAgainOnlyForDeadlockAndSerializationFailures(t *testing.T) {
	t.Parallel()
	wrapped := func(code string) error {
		return fmt.Errorf("db：commit：%w", &pgconn.PgError{Code: code})
	}
	cases := map[string]struct {
		err  error
		runs int
	}{
		"死結":           {wrapped("40P01"), maxTxAttempts},
		"序列化失敗":        {wrapped("40001"), maxTxAttempts},
		"rollback 也失敗": {errors.Join(wrapped("40P01"), errors.New("rollback")), maxTxAttempts},
		"唯一鍵":          {wrapped("23505"), 1},
		"鎖逾時":          {wrapped("55P03"), 1},
		"一般錯誤":         {errors.New("boom"), 1},
		"成功":           {nil, 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runs := 0
			err := retryTx(context.Background(), func() error {
				runs++
				return c.err
			})
			if runs != c.runs {
				t.Fatalf("runs = %d，預期 %d", runs, c.runs)
			}
			if !errors.Is(err, c.err) {
				t.Fatalf("err = %v，預期保留最後一次的錯誤鏈 %v", err, c.err)
			}
		})
	}
}

func TestRetryTxReturnsTheLastAttemptsError(t *testing.T) {
	t.Parallel()
	var last error
	runs := 0
	err := retryTx(context.Background(), func() error {
		runs++
		last = fmt.Errorf("第 %d 次：%w", runs, &pgconn.PgError{Code: "40001"})
		return last
	})
	if runs != maxTxAttempts || !errors.Is(err, last) {
		t.Fatalf("runs = %d, err = %v", runs, err)
	}
}

func TestRetryTxStopsOnSuccess(t *testing.T) {
	t.Parallel()
	runs := 0
	err := retryTx(context.Background(), func() error {
		runs++
		if runs == 1 {
			return &pgconn.PgError{Code: "40P01"}
		}
		return nil
	})
	if err != nil || runs != 2 {
		t.Fatalf("runs = %d, err = %v", runs, err)
	}
}

func TestRetryTxStopsWaitingWhenTheContextIsCancelled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	runs := 0
	failure := &pgconn.PgError{Code: "40001"}
	err := retryTx(ctx, func() error {
		runs++
		cancel()
		return failure
	})
	if runs != 1 || !errors.Is(err, context.Canceled) || !errors.Is(err, failure) {
		t.Fatalf("runs = %d, err = %v", runs, err)
	}
}
