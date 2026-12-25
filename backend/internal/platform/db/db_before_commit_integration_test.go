//go:build integration

package db_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func TestBeforeCommitRunsAfterTheBodyAndDropsHooksOfARolledBackSavepoint(t *testing.T) {
	t.Parallel()
	database := setup(t)
	var order []string
	note := func(name string) func(context.Context) error {
		return func(context.Context) error {
			order = append(order, name)
			return nil
		}
	}
	failed := errors.New("savepoint failed")
	err := database.InTx(context.Background(), func(ctx context.Context) error {
		if err := db.BeforeCommit(ctx, note("hook")); err != nil {
			return err
		}
		if err := database.InSavepoint(ctx, func(ctx context.Context) error {
			if err := db.BeforeCommit(ctx, note("rolled back")); err != nil {
				return err
			}
			return failed
		}); !errors.Is(err, failed) {
			return err
		}
		order = append(order, "body")
		return nil
	})
	if err != nil || !slices.Equal(order, []string{"body", "hook"}) {
		t.Fatalf("order=%v err=%v", order, err)
	}
	if err := db.BeforeCommit(context.Background(), note("outside")); !errors.Is(err, db.ErrBeforeCommitWithoutTx) {
		t.Fatalf("outside a transaction: %v", err)
	}
}

func TestAFailingBeforeCommitHookRollsTheTransactionBack(t *testing.T) {
	t.Parallel()
	database := setup(t)
	ctx := context.Background()
	if _, err := database.Pool().Exec(ctx, "CREATE TABLE hooked (n int)"); err != nil {
		t.Fatal(err)
	}
	failed := errors.New("hook failed")
	err := database.InTx(ctx, func(ctx context.Context) error {
		if _, err := database.Conn(ctx).Exec(ctx, "INSERT INTO hooked VALUES (1)"); err != nil {
			return err
		}
		return db.BeforeCommit(ctx, func(context.Context) error { return failed })
	})
	var n int
	if scanErr := database.Pool().QueryRow(ctx, "SELECT count(*) FROM hooked").Scan(&n); scanErr != nil {
		t.Fatal(scanErr)
	}
	if !errors.Is(err, failed) || n != 0 {
		t.Fatalf("err=%v rows=%d", err, n)
	}
}
