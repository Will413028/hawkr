//go:build integration

package notification

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/announce"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/app"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/deliver"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/suppress"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type checkHook struct {
	kind string
	skip int
	run  func()
}

func (h *checkHook) arm(kind string, skip int, run func()) { h.kind, h.skip, h.run = kind, skip, run }

func (h *checkHook) fire(ctx context.Context, kind string) {
	if _, ok := db.TxFrom(ctx); !ok || h.run == nil || h.kind != kind {
		return
	}
	if h.skip > 0 {
		h.skip--
		return
	}
	run := h.run
	h.run = nil
	run()
}

type hookedAccounts struct {
	*identity.Module
	hook *checkHook
}

func (a hookedAccounts) Account(ctx context.Context, id ids.AccountID) (identity.Account, error) {
	account, err := a.Module.Account(ctx, id)
	a.hook.fire(ctx, "account")
	return account, err
}

type hookedBuyers struct {
	intake.Buyers
	hook *checkHook
}

func (b hookedBuyers) ClosedByAccount(ctx context.Context, accountID ids.AccountID) (bool, error) {
	closed, err := b.Buyers.ClosedByAccount(ctx, accountID)
	b.hook.fire(ctx, "buyer")
	return closed, err
}

type hookedStores struct {
	intake.Stores
	hook *checkHook
}

func (s *hookedStores) RequireNotRetired(ctx context.Context, storeID ids.StoreID) error {
	err := s.Stores.RequireNotRetired(ctx, storeID)
	s.hook.fire(ctx, "store")
	return err
}

type departingBuyers interface {
	CurrentBuyerID(ctx context.Context, accountID ids.AccountID) (ids.BuyerID, error)
	BeginDeletion(ctx context.Context, buyerID ids.BuyerID) error
	CloseForDeletion(ctx context.Context, buyerID ids.BuyerID) error
}

func departAccount(t *testing.T, accounts *identity.Module, buyers departingBuyers, accountID ids.AccountID) func() {
	t.Helper()
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		buyerID, err := buyers.CurrentBuyerID(ctx, accountID)
		if err == nil {
			err = buyers.BeginDeletion(ctx, buyerID)
		}
		if err == nil {
			err = buyers.CloseForDeletion(ctx, buyerID)
		}
		if err == nil {
			err = accounts.DeleteAccount(ctx, accountID)
		}
		if err != nil {
			t.Errorf("刪帳不該等收件人檢查所在的交易：%v", err)
		}
	}
}

func (f *fixture) eraseBySweep(t *testing.T, accountID ids.AccountID) {
	t.Helper()
	f.mustExec(t, `UPDATE identity.accounts SET erasable_at = deleted_at WHERE id = $1`, accountID)
	for _, args := range departedSweep(t, f) {
		if err := f.module.purge.Recipient(context.Background(), args); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) wantNoRecipientData(t *testing.T, accountID ids.AccountID) {
	t.Helper()
	if n := f.inboxCount(t, accountID); n != 0 {
		t.Fatalf("補掃後還有 %d 列收件匣", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND (sent_title IS NOT NULL OR sent_body IS NOT NULL OR locale IS NOT NULL)`, accountID); n != 0 {
		t.Fatalf("補掃後還有 %d 筆投遞帶送出文字", n)
	}
}

func TestAnInboxRowCommittedAfterItsRecipientLeftIsClearedBySweep(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "late"})
	f.hook.arm("buyer", 0, departAccount(t, f.identity, f.buyer, acct))
	f.run(t)
	if f.inboxCount(t, acct) != 1 {
		t.Fatal("檢查通過後才離開的收件人，這一列要照常提交")
	}
	f.jobs.takePurges()
	f.eraseBySweep(t, acct)
	f.wantNoRecipientData(t, acct)
	f.intentParamsScrubbed(t)
}

func TestAStoreInboxRowCommittedAfterItsStoreRetiredIsClearedBySweep(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct := f.newAccount(t)
	owner, err := sellerfixture.NewAccount(ctx, f.db, epoch)
	if err != nil {
		t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStore(ctx, f.db, owner, epoch)
	if err != nil {
		t.Fatal(err)
	}
	sellers, err := sellerfixture.NewModule(f.db, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	f.hookedStores.Stores = sellers
	f.accept(t, "test_store_note", storeNoteParams{AccountID: acct, StoreID: storeID, EventID: "late"})
	f.hook.arm("store", 0, func() { f.retireWithoutWaiting(t, storeID) })
	f.run(t)
	if f.inboxCount(t, acct) != 1 {
		t.Fatal("檢查通過後才退場的店，這一列要照常提交")
	}
	f.jobs.takePurges()
	for _, args := range departedSweep(t, f) {
		if err := f.module.purge.Recipient(ctx, args); err != nil {
			t.Fatal(err)
		}
	}
	f.wantNoRecipientData(t, acct)

	f.accept(t, "test_store_note", storeNoteParams{AccountID: acct, StoreID: storeID, EventID: "after"})
	f.run(t)
	f.wantNoRecipientData(t, acct)
}

func (f *fixture) retireWithoutWaiting(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	ctx := context.Background()
	tx, err := f.db.Pool().Begin(ctx)
	if err != nil {
		t.Error(err)
		return
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`SET LOCAL lock_timeout = '2s'`, nil},
		{`SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE`, []any{storeID}},
		{`WITH closure AS (INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1::uuid, $2::timestamptz) RETURNING store_id, closed_at),
			reason AS (INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders)
				SELECT store_id, closed_at, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', closed_at, FALSE FROM closure)
			UPDATE seller.stores SET status = 'CLOSED', current_closed_at = $2, description = NULL, prize = NULL, website_url = NULL, logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL, retired_at = $2 WHERE store_id = $1`, []any{storeID, epoch}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			t.Errorf("退場不該等收件人檢查所在的交易：%v", err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Error(err)
	}
}

func TestADeliveryPreparedBeforeItsRecipientLeftRecordsNoSentText(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.contacts.set(acct, buyerAddress, identity.ContactEmailVerified)
	id := f.emailDelivery(t, acct)
	f.hook.arm("buyer", 0, departAccount(t, f.identity, f.buyer, acct))
	svc := f.hookedDeliver()
	if err := svc.Deliver(context.Background(), id, false); err != nil {
		t.Fatal(err)
	}
	if s := f.state(t, id); s.Status != "SENT" || s.Title != nil || s.Body != nil || s.Locale != nil {
		t.Fatalf("送出前離開的收件人不留送出文字：%+v", s)
	}
}

func TestSentTextSettledAfterItsRecipientLeftIsClearedBySweep(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.contacts.set(acct, buyerAddress, identity.ContactEmailVerified)
	id := f.emailDelivery(t, acct)
	f.hook.arm("buyer", 1, departAccount(t, f.identity, f.buyer, acct))
	svc := f.hookedDeliver()
	if err := svc.Deliver(context.Background(), id, false); err != nil {
		t.Fatal(err)
	}
	if s := f.state(t, id); s.Status != "SENT" || s.Title == nil {
		t.Fatalf("檢查通過後才離開，結算要照常寫入：%+v", s)
	}
	f.jobs.takePurges()
	f.eraseBySweep(t, acct)
	f.wantNoRecipientData(t, acct)
}

func (f *fixture) hookedDeliver() *deliver.Service {
	return deliver.New(deliver.Deps{
		Logger: slog.New(slog.DiscardHandler),
		DB:     f.db, Checks: intake.Checks{Accounts: f.identity, Buyers: hookedBuyers{f.buyer, f.hook}, Stores: f.stores}, Contacts: f.contacts, Locales: f.identity,
		Registry: testRegistry{}, Sources: f.module.app, Push: f.push, Mail: f.mail, Suppression: suppress.NewHasher(testSuppressionKeys), Now: time.Now,
	})
}

func TestAnAnnouncementRowCommittedAfterItsRecipientLeftIsClearedBySweep(t *testing.T) {
	f := setupAnnounce(t, 0)
	ctx := context.Background()
	acct := f.newAccount(t)
	hook := &checkHook{}
	svc := announce.New(announce.Deps{
		DB: f.db, Checks: intake.Checks{Accounts: f.identity, Buyers: hookedBuyers{f.buyers, hook}, Stores: f.stores}, Directory: f.dir,
		Audit: adminaudit.New(f.db, f.clock.Now), Signals: dbSignals{f.db}, Jobs: f.jobs, Now: f.clock.Now, NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler),
	})
	a := f.create(t, announce.CreateInput{Audiences: []string{"BUYER"}})
	for {
		j, ok := f.jobs.pop()
		if !ok {
			break
		}
		if args, ok := j.(announce.InboxArgs); ok {
			if f.inboxRows(t, a.ID) == 0 {
				hook.arm("buyer", 0, departAccount(t, f.identity, f.buyers, acct))
			}
			if err := svc.ProcessInbox(ctx, args); err != nil {
				t.Fatal(err)
			}
		}
	}
	if f.inboxRowFor(t, a.ID, acct) != 1 {
		t.Fatal("檢查通過後才離開的收件人，公告列要照常提交")
	}
	if _, err := f.db.Pool().Exec(ctx, `UPDATE identity.accounts SET erasable_at = deleted_at WHERE id = $1`, acct); err != nil {
		t.Fatal(err)
	}
	purges := &recorder{}
	sweeper := purge.New(purge.Deps{
		Preservation: preservation.New(preservation.Deps{DB: f.db, Now: time.Now}), DB: f.db, Accounts: f.identity, Jobs: purges, Now: time.Now,
		Logger: slog.New(slog.DiscardHandler), Erasable: erasableBy(f.identity), StoreAccounts: partyfixture.Each(noBuyerAccount, fakeStoreAccount).Stores,
	})
	if _, err := sweeper.SweepDepartedPage(ctx, purge.DepartedCursor{}); err != nil {
		t.Fatal(err)
	}
	for _, args := range purges.takePurges() {
		if err := sweeper.Recipient(ctx, args); err != nil {
			t.Fatal(err)
		}
	}
	if n := f.inboxRowFor(t, a.ID, acct); n != 0 {
		t.Fatalf("清除後還有 %d 列公告收件匣", n)
	}
}

func TestAnAnnouncementPushQueuedAsItsRecipientLeftIsNeverSent(t *testing.T) {
	f := setupAnnounce(t, 0)
	ctx := context.Background()
	acct := f.newAccount(t)
	mustExec(t, f.db, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ('tok', $1, 'BUYER', $2)`, acct, epoch)
	hook := &checkHook{}
	svc := announce.New(announce.Deps{
		DB: f.db, Checks: intake.Checks{Accounts: f.identity, Buyers: hookedBuyers{f.buyers, hook}, Stores: f.stores}, Directory: f.dir,
		Audit: adminaudit.New(f.db, f.clock.Now), Signals: dbSignals{f.db}, Jobs: f.jobs, Now: f.clock.Now, NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler),
	})
	a := f.create(t, announce.CreateInput{Audiences: []string{"BUYER"}})
	for {
		j, ok := f.jobs.pop()
		if !ok {
			break
		}
		switch args := j.(type) {
		case announce.InboxArgs:
			if err := svc.ProcessInbox(ctx, args); err != nil {
				t.Fatal(err)
			}
		case announce.PushArgs:
			hook.arm("buyer", 0, departAccount(t, f.identity, f.buyers, acct))
			if err := svc.ProcessPush(ctx, args); err != nil {
				t.Fatal(err)
			}
		}
	}
	if f.pushRows(t, a.ID) != 1 {
		t.Fatal("檢查通過後才離開的收件人，投遞列要照常提交")
	}
	var id ids.DeliveryID
	if err := f.db.Pool().QueryRow(ctx, `SELECT id FROM notification.deliveries WHERE intent_id = $1 AND account_id = $2`, a.ID, acct).Scan(&id); err != nil {
		t.Fatal(err)
	}
	sender := deliver.New(deliver.Deps{Logger: slog.New(slog.DiscardHandler), DB: f.db, Checks: intake.Checks{Accounts: f.identity, Buyers: f.buyers, Stores: f.stores}, Registry: registry.Registry{}, Now: time.Now})
	if err := sender.Deliver(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	if n := f.scan(t, `SELECT count(*) FROM notification.deliveries WHERE id = $1 AND status = 'FAILED_PERMANENT' AND failure_reason = $2 AND sent_body IS NULL`, id, deliver.ReasonRecipientGone); n != 1 {
		t.Fatal("離開的收件人的投遞要標為永久失敗")
	}
}

func TestAPreferenceCommittedAfterItsAccountLeftIsClearedBySweep(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct := f.newAccount(t)
	hook := &checkHook{}
	svc := app.New(app.Deps{DB: f.db, Accounts: hookedAccounts{f.identity, hook}, Registry: testRegistry{}, Now: time.Now, Logger: slog.New(slog.DiscardHandler)})
	recipient := app.Recipient{AccountID: acct, Audience: model.AudienceBuyer}
	update := func() error {
		_, err := svc.UpdatePreference(ctx, recipient, model.CategoryChat, model.ChannelPush, false)
		return err
	}
	hook.arm("account", 0, departAccount(t, f.identity, f.buyer, acct))
	if err := update(); err != nil {
		t.Fatal(err)
	}
	overrides := `SELECT count(*) FROM notification.preference_overrides WHERE account_id = $1`
	if f.count(t, overrides, acct) != 1 {
		t.Fatal("檢查通過後才刪帳，偏好列要照常提交")
	}
	f.jobs.takePurges()
	f.eraseBySweep(t, acct)
	if n := f.count(t, overrides, acct); n != 0 {
		t.Fatalf("補掃後還有 %d 列偏好", n)
	}
	if err := update(); err == nil {
		t.Fatal("已刪除的帳號仍可改偏好")
	}
}
