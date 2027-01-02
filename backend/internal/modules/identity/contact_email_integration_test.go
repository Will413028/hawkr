//go:build integration

package identity_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	. "github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func (f *fixture) selfEntered(t *testing.T, accountID ids.AccountID) *string {
	t.Helper()
	var v *string
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT self_entered_email FROM identity.accounts WHERE id = $1`, accountID).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestContactEmailPrefersTheVerifiedEmail(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.emails["both"] = "Verified@Example.com"
	both := f.account(t, "both")
	if _, err := f.db.Pool().Exec(ctx, `UPDATE identity.accounts SET self_entered_email = 'self@example.com' WHERE id = $1`, both); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.m.ContactEmail(ctx, both)
	if err != nil || !ok || got != (ContactEmail{Address: "verified@example.com", Source: ContactEmailVerified}) {
		t.Fatalf("兩者都有：%+v %v %v", got, ok, err)
	}
	onlySelf := f.account(t, "only_self")
	if _, err := f.db.Pool().Exec(ctx, `UPDATE identity.accounts SET self_entered_email = 'self@example.com' WHERE id = $1`, onlySelf); err != nil {
		t.Fatal(err)
	}
	got, ok, err = f.m.ContactEmail(ctx, onlySelf)
	if err != nil || !ok || got != (ContactEmail{Address: "self@example.com", Source: ContactEmailSelfEntered}) {
		t.Fatalf("只有自填：%+v %v %v", got, ok, err)
	}
	if got, ok, err = f.m.ContactEmail(ctx, f.account(t, "neither")); err != nil || ok || got != (ContactEmail{}) {
		t.Fatalf("都沒有：%+v %v %v", got, ok, err)
	}
	_, _, err = f.m.ContactEmail(ctx, idfixture.Account(999999))
	wantKind(t, err, apperr.KindNotFound)
}

func TestSetSelfEnteredEmail(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "no_email")
	got, err := f.m.SetSelfEnteredEmail(ctx, id, "  Me@Example.COM ")
	if err != nil || got != (ContactEmail{Address: "me@example.com", Source: ContactEmailSelfEntered}) {
		t.Fatalf("設定：%+v %v", got, err)
	}
	if v := f.selfEntered(t, id); v == nil || *v != "me@example.com" {
		t.Fatalf("存的值=%v", v)
	}
	if again, err := f.m.SetSelfEnteredEmail(ctx, id, "me@example.com"); err != nil || again != got {
		t.Fatalf("以同一個值重送：%+v %v", again, err)
	}
	if next, err := f.m.SetSelfEnteredEmail(ctx, id, "other@example.com"); err != nil || next.Address != "other@example.com" {
		t.Fatalf("改成另一個：%+v %v", next, err)
	}

	f.emails["verified"] = "v@example.com"
	verified := f.account(t, "verified")
	_, err = f.m.SetSelfEnteredEmail(ctx, verified, "me@example.com")
	wantKind(t, err, apperr.KindFailedPrecondition)
	if v := f.selfEntered(t, verified); v != nil {
		t.Fatalf("被拒絕之後不該寫入：%v", *v)
	}

	for _, bad := range []string{"", "   ", "no-at.example.com", "user@localhost", "Name <a@b.co>", strings.Repeat("a", 250) + "@b.co"} {
		_, err := f.m.SetSelfEnteredEmail(ctx, id, bad)
		wantKind(t, err, apperr.KindInvalidInput)
		var ae *apperr.Error
		if !errors.As(err, &ae) || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "Email" {
			t.Fatalf("%q：欄位違規=%v", bad, err)
		}
	}
	if v := f.selfEntered(t, id); v == nil || *v != "other@example.com" {
		t.Fatalf("無效輸入之後值被改了：%v", v)
	}

	_, err = f.m.SetSelfEnteredEmail(ctx, idfixture.Account(999999), "me@example.com")
	wantKind(t, err, apperr.KindNotFound)
	gone := f.account(t, "gone")
	if err := f.m.DeleteAccount(ctx, gone); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.SetSelfEnteredEmail(ctx, gone, "me@example.com")
	wantKind(t, err, apperr.KindNotFound)

	if n := f.count(t, `SELECT count(*) FROM identity.account_identities WHERE email IS NOT NULL AND account_id = $1`, id); n != 0 {
		t.Fatalf("自填信箱不該寫進 account_identities：%d 列", n)
	}
}

func TestDeletionClearsTheSelfEnteredEmail(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	id := f.account(t, "leaving")
	if _, err := f.m.SetSelfEnteredEmail(ctx, id, "me@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := f.m.DeleteAccount(ctx, id); err != nil {
		t.Fatal(err)
	}
	if v := f.selfEntered(t, id); v == nil {
		t.Fatal("刪除交易只停用，自填信箱要留到放行清除")
	}
	if err := f.m.ReleaseErasure(ctx, id); err != nil {
		t.Fatal(err)
	}
	if v := f.selfEntered(t, id); v != nil {
		t.Fatalf("刪除之後仍有自填信箱：%v", *v)
	}
	if _, ok, err := f.m.ContactEmail(ctx, id); err != nil || ok {
		t.Fatalf("墓碑的聯絡信箱：ok=%v err=%v", ok, err)
	}
	if _, err := f.db.Pool().Exec(ctx, `UPDATE identity.accounts SET self_entered_email = 'x@example.com' WHERE id = $1`, id); err == nil {
		t.Fatal("accounts_erasable_check 應該擋下已放行墓碑上的自填信箱")
	}
}

func TestSelfEnteredEmailIsNotAnAutoLinkAnchor(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	line := f.loginAs(t, who{provider: ProviderLine, subject: "line-s", email: "", verified: false}, ClientApp)
	if _, err := f.m.SetSelfEnteredEmail(ctx, line.AccountID, "shared@gmail.com"); err != nil {
		t.Fatal(err)
	}
	g := f.loginAs(t, who{provider: ProviderGoogle, subject: "google-s", email: "shared@gmail.com", verified: true}, ClientWeb)
	if !g.Created || g.Linked || g.AccountID == line.AccountID {
		t.Fatalf("Google 登入 = %+v，預期建新帳而不是連到自填信箱的帳號 %s", g, line.AccountID)
	}
	f.loginAs(t, who{provider: ProviderLine, subject: "line-s", email: "line@example.com", verified: true}, ClientApp)
	got, ok, err := f.m.ContactEmail(ctx, line.AccountID)
	if err != nil || !ok || got != (ContactEmail{Address: "line@example.com", Source: ContactEmailVerified}) {
		t.Fatalf("取得已驗證 email 之後：%+v %v %v", got, ok, err)
	}
	if v := f.selfEntered(t, line.AccountID); v == nil || *v != "shared@gmail.com" {
		t.Fatalf("自填的值應保留：%v", v)
	}
}

func TestInvalidVerifiedEmailIsTreatedAsAbsent(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	f.emails["bad"] = "not-an-email"
	bad := f.account(t, "bad")
	if got, ok, err := f.m.ContactEmail(ctx, bad); err != nil || ok || got != (ContactEmail{}) {
		t.Fatalf("壞的已驗證信箱且沒有自填：%+v %v %v", got, ok, err)
	}
	if _, err := f.db.Pool().Exec(ctx, `UPDATE identity.accounts SET self_entered_email = 'self@example.com' WHERE id = $1`, bad); err != nil {
		t.Fatal(err)
	}
	got, ok, err := f.m.ContactEmail(ctx, bad)
	if err != nil || !ok || got != (ContactEmail{Address: "self@example.com", Source: ContactEmailSelfEntered}) {
		t.Fatalf("壞的已驗證信箱加自填：%+v %v %v", got, ok, err)
	}

	f.emails["bad2"] = "user@localhost"
	bad2 := f.account(t, "bad2")
	set, err := f.m.SetSelfEnteredEmail(ctx, bad2, "me@example.com")
	if err != nil || set != (ContactEmail{Address: "me@example.com", Source: ContactEmailSelfEntered}) {
		t.Fatalf("壞的已驗證信箱時設定：%+v %v", set, err)
	}
	if got, ok, err := f.m.ContactEmail(ctx, bad2); err != nil || !ok || got != set {
		t.Fatalf("設定之後讀到：%+v %v %v", got, ok, err)
	}

	f.emails["good"] = "good@example.com"
	good := f.account(t, "good")
	_, err = f.m.SetSelfEnteredEmail(ctx, good, "me@example.com")
	wantKind(t, err, apperr.KindFailedPrecondition)
	if v := f.selfEntered(t, good); v != nil {
		t.Fatalf("被拒絕之後不該寫入：%v", *v)
	}
}
