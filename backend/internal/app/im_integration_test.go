//go:build integration

package app

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

func TestIMDeletionTimingSubscribesOnlyToBuyerDeleted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	r := newRealModules(t, d, bus)
	owner := r.buyers
	m := newIM(d, bus, r.queue, owner, r.sellers, r.media, ordering.NewReader(d, time.Now), r.logger)
	subscribeIM(bus, m)
	if err := owner.OnAccountCreated(ctx, identity.AccountCreated{AccountID: 7001, Name: "買家"}); err != nil {
		t.Fatal(err)
	}
	profile, err := owner.Profile(ctx, 7001)
	if err != nil {
		t.Fatal(err)
	}
	buyerID, storeID := profile.BuyerID, int64(22)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at)
		OVERRIDING SYSTEM VALUE VALUES ($1, 2600000022, 7002, 'x', 'TWD', now(), now())`, storeID); err != nil {
		t.Fatal(err)
	}
	send := func(text string) error {
		_, err := m.Send(ctx, im.SendInput{RequestID: uuid.NewV4(), Sender: im.Party{Kind: im.PartyBuyer, BuyerID: buyerID}, CounterpartID: storeID, Type: im.TypeText, Text: text})
		return err
	}
	count := func(sql string) int64 {
		var n int64
		if err := d.Conn(ctx).QueryRow(ctx, sql).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const eraseJobs = "SELECT count(*) FROM river.river_job WHERE kind = 'im.erase_party'"
	const hideJobs = "SELECT count(*) FROM river.river_job WHERE kind = 'im.hide_buyer'"
	if err := send("before"); err != nil {
		t.Fatal(err)
	}

	if err := owner.BeginDeletion(ctx, buyerID); err != nil {
		t.Fatal(err)
	}
	if err := send("while pending deletion"); err != nil {
		t.Fatalf("等待刪除的買家仍能為開啟中的訂單聯絡店家：%v", err)
	}
	if n := count(eraseJobs) + count("SELECT count(*) FROM im.messages WHERE erased_at IS NOT NULL"); n != 0 {
		t.Fatalf("BuyerDeletionRequested 不該排 job 或抹除：%d", n)
	}

	if err := owner.CloseForDeletion(ctx, buyerID); err != nil {
		t.Fatal(err)
	}
	if n := count(hideJobs); n != 1 || count(eraseJobs) != 0 {
		t.Fatalf("BuyerDeleted 要排 1 個隱藏 job、不排抹除：%d", n)
	}
	if err := send("after"); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("BuyerDeleted 之後要擋送出：%v", err)
	}
	if n := count("SELECT count(*) FROM im.messages WHERE erased_at IS NOT NULL"); n != 0 {
		t.Fatalf("抹除由 job 做，訂閱者不抹：%d", n)
	}
	if err := m.ErasePartyMessages(ctx, im.PartyBuyer, buyerID); err != nil {
		t.Fatal(err)
	}
	if n := count("SELECT count(*) FROM im.messages WHERE erased_at IS NOT NULL"); n != 2 {
		t.Fatalf("job 跑完抹除 2 則：%d", n)
	}
}
