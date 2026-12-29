//go:build integration

package notification

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) clearWhileHoldIsPlaced(t *testing.T, accountID int64, subject preservation.Subject, clearData func(context.Context) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	register := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	placed, commit, holder := make(chan int32, 1), make(chan struct{}), make(chan error, 1)
	go func() {
		holder <- f.db.InTx(ctx, func(ctx context.Context) error {
			if _, err := f.identity.LockAccount(ctx, accountID); err != nil {
				return err
			}
			if err := register.PlaceSubject(ctx, subject, preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite()); err != nil {
				return err
			}
			var pid int32
			if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
				return err
			}
			placed <- pid
			<-commit
			return nil
		})
	}()
	var pid int32
	select {
	case pid = <-placed:
	case err := <-holder:
		t.Fatalf("登記保留失敗：%v", err)
	}
	cleared := make(chan error, 1)
	go func() { cleared <- clearData(ctx) }()
	early := false
	for waiting := false; !waiting && !early; {
		if err := f.db.Pool().QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid)))", pid).Scan(&waiting); err != nil {
			close(commit)
			t.Fatal(err)
		}
		select {
		case err := <-cleared:
			cleared <- err
			early = true
		default:
		}
	}
	close(commit)
	if err := <-holder; err != nil {
		t.Fatal(err)
	}
	if err := <-cleared; err != nil {
		t.Fatal(err)
	}
	if early {
		t.Error("清除沒有等正在登記的保留")
	}
}

func TestSkippingADepartedRecipientWaitsForAHoldBeingPlaced(t *testing.T) {
	f := setupResolution(t)
	ctx := context.Background()
	_, actorBuyer := f.newBuyer(t)
	owner, _ := f.newBuyer(t)
	storeID := f.openStore(t, owner)
	if _, err := sellerfixture.Close(ctx, f.db, f.sellerMod, owner); err != nil {
		t.Fatal(err)
	}
	f.accept(t, "test_store_comment", storeCommentParams{EventID: "racing", StoreID: storeID, ActorBuyerID: actorBuyer})
	f.clearWhileHoldIsPlaced(t, owner, preservation.Subject{Kind: preservation.SubjectStore, ID: storeID}, func(ctx context.Context) error {
		for _, j := range f.jobs.take() {
			if err := f.module.intake.Process(ctx, j.IntentID); err != nil {
				return err
			}
		}
		return nil
	})
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE idempotency_key = 'test_store_comment:racing' AND params <> '{}'::jsonb AND kept_account_id = $1`, owner); n != 1 {
		t.Fatal("登記中的保留生效後，意圖參數要留著")
	}
}

func TestPurgingARecipientWaitsForAHoldBeingPlaced(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "racing"})
	f.run(t)
	if f.inboxCount(t, acct) != 1 {
		t.Fatal("前提不成立：收件匣要有一列")
	}
	f.clearWhileHoldIsPlaced(t, acct, preservation.Subject{Kind: preservation.SubjectAccount, ID: acct}, func(ctx context.Context) error {
		return f.module.purge.Recipient(ctx, purge.RecipientArgs{AccountID: acct})
	})
	if f.inboxCount(t, acct) != 1 {
		t.Fatal("登記中的保留生效後，收件匣要留著")
	}
}
