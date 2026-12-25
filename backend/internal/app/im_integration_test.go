//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type imTestBuyers struct{ owner *buyer.Module }

func (imTestBuyers) AccountIDByBuyerID(_ context.Context, id int64) (int64, error) {
	return 1000 + id, nil
}
func (imTestBuyers) ProfileByBuyerID(context.Context, int64) (buyer.Profile, error) {
	return buyer.Profile{}, nil
}
func (imTestBuyers) IsBlockingStore(context.Context, int64, int64) (bool, error) { return false, nil }
func (b imTestBuyers) LockNotClosed(ctx context.Context, id int64) error {
	return b.owner.LockNotClosed(ctx, id)
}

type imTestStores struct{}

func (imTestStores) Store(_ context.Context, id int64) (seller.Store, error) {
	return seller.Store{
		StoreID: id, AccountID: 2000 + id, Status: seller.Active, Sanctions: seller.NoSanctions(),
		Conditions: seller.Conditions{Derived: true, Active: true, NotClosing: true},
	}, nil
}
func (imTestStores) StoreBlocksBuyer(context.Context, int64, int64) (bool, error) { return false, nil }
func (imTestStores) StoresBlockingBuyer(context.Context, int64, []int64) (map[int64]bool, error) {
	return map[int64]bool{}, nil
}
func (imTestStores) BuyersBlockedByStore(context.Context, int64, []int64) (map[int64]bool, error) {
	return map[int64]bool{}, nil
}
func (imTestStores) LockNotRetired(context.Context, int64) error { return nil }

type imNoOrders struct{}

func (imNoOrders) OpenOrderBetween(context.Context, int64, int64) (bool, error) { return false, nil }

func TestIMDeletionTimingSubscribesOnlyToBuyerDeleted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "im", Dir: im.Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	bus := events.NewBus()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	fakeMedia := mediatest.NewFake()
	owner := sellerfixture.BuyerWithFakes(buyer.Deps{DB: d, Events: bus, Now: time.Now, Logger: log}, sellerfixture.BuyerFakes{Media: fakeMedia})
	m := imWithFakes(d, bus, queue, imTestBuyers{owner: owner}, imTestStores{}, fakeMedia, imNoOrders{}, log)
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
