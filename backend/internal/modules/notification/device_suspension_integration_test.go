//go:build integration

package notification

import (
	"context"
	"errors"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"slices"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func (f *fixture) suspendAccount(ctx context.Context, account ids.AccountID) error {
	return f.identity.SuspendAccount(ctx, identity.SuspendInput{MeasureID: suspensionOf(account), AccountID: account, At: time.Now()})
}

func suspensionOf(account ids.AccountID) ids.MeasureID {
	measure := account.UUID()
	measure[0] ^= 0xff
	return ids.From[ids.MeasureID](measure)
}

func (f *fixture) suspensionPurge(t *testing.T, account ids.AccountID) purge.SuspendedTokensArgs {
	t.Helper()
	if err := f.suspendAccount(context.Background(), account); err != nil {
		t.Fatal(err)
	}
	got := f.jobs.takeTokenPurges()
	if len(got) != 1 || got[0].AccountID != account {
		t.Fatalf("停權排的清除工作 = %+v", got)
	}
	return got[0]
}

func (f *fixture) tokenRegisteredAt(t *testing.T, account ids.AccountID, token string, at time.Time) {
	t.Helper()
	f.mustExec(t, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ($1, $2, 'BUYER', $3)`, token, account, at)
}

func wantSuspensionRefusal(t *testing.T, err error) {
	t.Helper()
	var refused *apperr.Error
	if !errors.As(err, &refused) || refused.Kind() != apperr.KindPermissionDenied || refused.Reason != apperr.ReasonAccountSuspended {
		t.Fatalf("err = %v，預期 ACCOUNT_SUSPENDED 的 permission denied", err)
	}
}

func TestSuspendedAccountsLoseEveryTokenEvenOnesStampedAfterTheSuspension(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct, other := f.newAccount(t), f.newAccount(t)
	a := f.suspensionPurge(t, acct)
	f.tokenRegisteredAt(t, acct, "before", a.SuspendedAt.Add(-time.Hour))
	f.tokenRegisteredAt(t, acct, "clock-ahead", a.SuspendedAt.Add(time.Hour))
	f.tokenRegisteredAt(t, other, "other", a.SuspendedAt.Add(-time.Hour))

	if err := f.module.purge.SuspendedTokens(ctx, a); err != nil {
		t.Fatal(err)
	}
	if got := f.tokens(t, acct); len(got) != 0 {
		t.Fatalf("停權中的帳號還有 token %v", got)
	}
	if got := f.tokens(t, other); !slices.Equal(got, []string{"other"}) {
		t.Fatalf("別的帳號的 token = %v", got)
	}
}

func TestPurgeRunAfterTheReleaseKeepsTokensRegisteredSince(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct := f.newAccount(t)
	f.tokenRegisteredAt(t, acct, "before", time.Now().Add(-time.Hour))
	a := f.suspensionPurge(t, acct)
	if err := f.identity.UnsuspendAccount(ctx, acct, suspensionOf(acct), time.Now()); err != nil {
		t.Fatalf("解除停權 = %v", err)
	}
	if err := f.module.RegisterDeviceToken(ctx, acct, DeviceAppBuyer, "after"); err != nil {
		t.Fatal(err)
	}

	if err := f.module.purge.SuspendedTokens(ctx, a); err != nil {
		t.Fatal(err)
	}
	if got := f.tokens(t, acct); !slices.Equal(got, []string{"after"}) {
		t.Fatalf("token = %v，預期只留解除後註冊的", got)
	}
}

func TestSuspensionPurgeIsDoneWhenTheAccountIsGone(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct := f.newAccount(t)
	a := f.suspensionPurge(t, acct)
	if err := f.identity.DeleteAccount(ctx, acct); err != nil {
		t.Fatal(err)
	}
	for _, account := range []ids.AccountID{acct, idfixture.OffsetAccount(acct, 1000)} {
		a.AccountID = account
		if err := f.module.purge.SuspendedTokens(ctx, a); err != nil {
			t.Fatalf("帳號 %s：%v", account, err)
		}
	}
}

func TestSuspendedAccountCannotRegisterATokenButCanDeleteOne(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct := f.newAccount(t)
	f.tokenRegisteredAt(t, acct, "old", time.Now())
	f.suspensionPurge(t, acct)

	wantSuspensionRefusal(t, f.module.RegisterDeviceToken(uitext.WithRequestedLocale(ctx, uitext.EN), acct, DeviceAppBuyer, "new"))
	if got := f.tokens(t, acct); !slices.Equal(got, []string{"old"}) {
		t.Fatalf("token = %v，被拒的註冊不該留列", got)
	}
	if got, err := f.identity.PreferredLocale(ctx, acct); err != nil || got != uitext.ZhTW {
		t.Fatalf("語系 = %v, %v，被拒的註冊要整筆回滾", got, err)
	}
	if err := f.module.DeleteDeviceToken(ctx, acct, "old"); err != nil {
		t.Fatalf("停權中登出要能刪 token：%v", err)
	}
	if got := f.tokens(t, acct); len(got) != 0 {
		t.Fatalf("登出後 token = %v", got)
	}
}

func TestRegistrationWaitsForTheSuspendingTransactionAndIsRefused(t *testing.T) {
	for _, c := range []struct {
		name string
		ctx  context.Context
	}{
		{"停在共享鎖", context.Background()},
		{"停在語系更新", uitext.WithRequestedLocale(context.Background(), uitext.EN)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setupIntake(t)
			ctx := context.Background()
			acct := f.newAccount(t)
			held, release, suspendDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
			go func() {
				suspendDone <- f.db.InTx(ctx, func(ctx context.Context) error {
					if err := f.suspendAccount(ctx, acct); err != nil {
						return err
					}
					close(held)
					<-release
					return nil
				})
			}()
			select {
			case <-held:
			case err := <-suspendDone:
				t.Fatalf("停權沒有停在交易中：%v", err)
			}
			registered := make(chan error, 1)
			go func() { registered <- f.module.RegisterDeviceToken(c.ctx, acct, DeviceAppBuyer, "racing") }()
			deadline := time.Now().Add(15 * time.Second)
			for f.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) == 0 {
				select {
				case err := <-registered:
					close(release)
					t.Fatalf("註冊沒有等停權的帳號鎖就結束了：%v", err)
				default:
				}
				if time.Now().After(deadline) {
					close(release)
					t.Fatal("沒有連線在等鎖")
				}
				time.Sleep(5 * time.Millisecond)
			}
			close(release)
			if err := <-suspendDone; err != nil {
				t.Fatal(err)
			}
			wantSuspensionRefusal(t, <-registered)
			if got := f.tokens(t, acct); len(got) != 0 {
				t.Fatalf("token = %v，被拒的註冊不該留列", got)
			}
		})
	}
}
