//go:build integration

package identity_test

import (
	"context"
	"fmt"
	"testing"
	"time"
	"uuid"

	. "github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/reveal"
)

func (f *fixture) hold(t *testing.T, accountID ids.AccountID) preservation.Holder {
	t.Helper()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(accountID), holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	return holder
}

func (f *fixture) unhold(t *testing.T, holder preservation.Holder) {
	t.Helper()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		return registry.Release(ctx, preservation.OwnerIdentity, holder)
	}); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) waitForLockWaiter(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for f.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("放行沒有在等帳號列鎖")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (f *fixture) erasableRows(t *testing.T, accountID ids.AccountID) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM identity.accounts WHERE id = $1 AND erasable_at IS NOT NULL`, accountID)
}

func (f *fixture) deletedWithEmails(t *testing.T, subject, email string) ids.AccountID {
	t.Helper()
	f.emails[subject] = email
	id := f.account(t, subject)
	if _, err := f.db.Pool().Exec(context.Background(), `UPDATE identity.accounts SET self_entered_email = 'own@example.com' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool().Exec(context.Background(), `UPDATE identity.account_identities SET email = $2 WHERE account_id = $1`, id, email); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeleteAccount(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestReleaseClearsIdentityDataAndPublishesOnce(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.deletedWithEmails(t, "user_1", "alice@example.com")
	for range 2 {
		if err := f.m.ReleaseErasure(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.erasable) != 1 || f.erasable[0].AccountID != id || !f.erasable[0].ErasableAt.Equal(f.now) {
		t.Fatalf("AccountErasable = %+v", f.erasable)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.accounts WHERE id = $1 AND email IS NULL AND self_entered_email IS NULL AND erasable_at IS NOT NULL`, id); n != 1 {
		t.Fatalf("個資未清：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.account_identities WHERE account_id = $1 AND email IS NOT NULL`, id); n != 0 {
		t.Fatalf("身分 email 未清：%d", n)
	}
	acc, err := f.m.Account(ctx, id)
	if err != nil || !acc.Erasable {
		t.Fatalf("帳號 = %+v, %v", acc, err)
	}
}

func TestHeldAccountIsReleasedOnlyAfterEveryHoldEnds(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.deletedWithEmails(t, "user_1", "alice@example.com")
	first, second := f.hold(t, id), f.hold(t, id)
	sweep := func() {
		if err := f.m.ReleaseErasureSweep(ctx); err != nil {
			t.Fatal(err)
		}
	}
	sweep()
	f.unhold(t, first)
	sweep()
	if f.erasableRows(t, id) != 0 || len(f.erasable) != 0 {
		t.Fatal("還有一個保留時不能放行")
	}
	if n := f.count(t, `SELECT count(*) FROM identity.accounts WHERE id = $1 AND email IS NOT NULL AND self_entered_email IS NOT NULL`, id); n != 1 {
		t.Fatalf("保留中的 email 要在：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM identity.account_identities WHERE account_id = $1 AND email IS NOT NULL`, id); n != 1 {
		t.Fatalf("保留中的登入身分 email 要在：%d", n)
	}
	acc, err := f.m.Account(ctx, id)
	if err != nil || acc.Email != "" {
		t.Fatalf("保留中的已刪除帳號對外不能帶 email：%+v, %v", acc, err)
	}
	f.unhold(t, second)
	sweep()
	if f.erasableRows(t, id) != 1 || len(f.erasable) != 1 {
		t.Fatal("保留全部解除後要放行")
	}
}

func TestSweepContinuesPastAFailingAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	first := f.deletedWithEmails(t, "user_1", "a@example.com")
	second := f.deletedWithEmails(t, "user_2", "b@example.com")
	if _, err := f.db.Pool().Exec(ctx, `CREATE FUNCTION identity.fail_first() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.id = TG_ARGV[0]::uuid THEN RAISE EXCEPTION 'forced'; END IF; RETURN NEW; END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Pool().Exec(ctx, fmt.Sprintf(`CREATE TRIGGER fail_first BEFORE UPDATE ON identity.accounts FOR EACH ROW EXECUTE FUNCTION identity.fail_first('%s')`, first)); err != nil {
		t.Fatal(err)
	}
	if err := f.m.ReleaseErasureSweep(ctx); err == nil {
		t.Fatal("失敗要回報")
	}
	if f.erasableRows(t, first) != 0 || f.erasableRows(t, second) != 1 {
		t.Fatal("一個帳號失敗不能擋住後面的帳號")
	}
}

func TestReleaseAndHoldRegistrationSerializeOnTheAccountRow(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.deletedWithEmails(t, "user_1", "alice@example.com")
	registry := preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	released := make(chan error, 1)
	err := f.db.InTx(ctx, func(tx context.Context) error {
		if _, err := f.m.LockAccount(tx, id); err != nil {
			return err
		}
		go func() { released <- f.m.ReleaseErasure(ctx, id) }()
		f.waitForLockWaiter(t)
		return registry.PlaceSubject(tx, preservation.Account(id), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-released; err != nil {
		t.Fatal(err)
	}
	if f.erasableRows(t, id) != 0 {
		t.Fatal("登記先取得帳號鎖時，放行必須看到保留")
	}
}

func TestDeletedAccountWithHoldDoesNotBlockNewRegistration(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	gone := f.loginAs(t, googleAlice, ClientWeb)
	f.hold(t, gone.AccountID)
	if err := f.m.DeleteAccount(ctx, gone.AccountID); err != nil {
		t.Fatal(err)
	}
	if err := f.m.ReleaseErasure(ctx, gone.AccountID); err != nil {
		t.Fatal(err)
	}
	other := googleAlice.identity()
	other.Subject = "google-alice-2"
	res, err := f.m.Login(ctx, LoginInput{Identity: other, Client: ClientWeb})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.Linked || res.AccountID == gone.AccountID {
		t.Fatalf("保留中的 email 不得自動連結到舊帳號：%+v", res)
	}
	page, err := f.m.ListAccounts(ctx, ListAccountsInput{Filter: AccountFilter{Email: "alice@gmail.com"}})
	if err != nil || page.Total != 1 || page.Accounts[0].ID != res.AccountID {
		t.Fatalf("後台以 email 搜尋 = %+v, %v", page, err)
	}
	_, err = f.m.AdminRevealEmail(ctx, adminaudit.Actor{}, gone.AccountID, reveal.ContactGrounds{})
	if apperr.KindOf(err) != apperr.KindNotFound && apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatal("已刪除帳號不能揭露 email")
	}
}
