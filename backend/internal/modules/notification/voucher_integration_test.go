//go:build integration

package notification

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/twtime"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

type buyerResolver struct {
	registry.Resolver
	buyers *buyer.Module
}

func (r buyerResolver) BuyerAccounts(ctx context.Context, ids []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return r.buyers.ResolvePrincipals(ctx, ids)
}

type noVouchers struct{}

func (noVouchers) VoucherAvailable(context.Context, ids.BuyerID, ids.VoucherID) (bool, error) {
	return true, nil
}

type fakeVouchers struct {
	mu          sync.Mutex
	unavailable map[ids.VoucherID]bool
}

func (f *fakeVouchers) VoucherAvailable(_ context.Context, _ ids.BuyerID, id ids.VoucherID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.unavailable[id], nil
}

func (f *fakeVouchers) retire(id ids.VoucherID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.unavailable[id] = true
}

type voucherEnv struct {
	*fixture
	clock    *testClock
	vouchers *fakeVouchers
}

func setupVoucher(t *testing.T) *voucherEnv {
	t.Helper()
	t.Parallel()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.MediaMigration(),
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "notification", Dir: Migrations()},
	))
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	bus := events.NewBus()
	id := identity.New(identity.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: time.Now, Logger: log})
	owners := sellerfixture.NewProviders(t, d, time.Now, log)
	buyers := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), DB: d, Events: bus, Now: time.Now, Logger: log, Media: owners.Media, Jobs: owners.Jobs})
	events.Subscribe[identity.AccountCreated](bus, buyers.OnAccountCreated)
	rec := &recorder{}
	clock := &testClock{t: time.Date(2026, 11, 24, 10, 0, 0, 0, twtime.Taipei)}
	vouchers := &fakeVouchers{unavailable: map[ids.VoucherID]bool{}}
	push, mail, contacts := fcm.NewFake(nil), resend.NewFake(nil), &fakeContacts{m: map[ids.AccountID]identity.ContactEmail{}}
	m := newModule(ports{
		Preservation:  preservation.New(preservation.Deps{DB: d, Now: clock.Now}),
		StoreAccounts: partyfixture.DB(d).Stores,
		DB:            d, Identity: id, Buyer: buyers, Seller: &fakeStores{retired: map[ids.StoreID]bool{}}, Resolver: buyerResolver{buyers: buyers}, Validity: vouchers,
		Jobs: rec, Now: clock.Now, NewID: uuid.NewV7, Logger: log,
		Contacts: contacts, Locales: id, Push: push, Mail: mail, ImageURL: testImageURL, SuppressionKeys: testSuppressionKeys,
	}, testRegistry{})
	events.SubscribeNamed(bus, coupon.ExpiringHandler, m.OnVoucherExpiring)
	f := &fixture{db: d, identity: id, buyer: buyers, bus: bus, jobs: rec, module: m, logs: logs, push: push, mail: mail, contacts: contacts}
	return &voucherEnv{fixture: f, clock: clock, vouchers: vouchers}
}

func (e *voucherEnv) expiring(t *testing.T, buyerID ids.BuyerID, voucher ids.VoucherID) {
	t.Helper()
	e.expiringAt(t, buyerID, voucher, e.clock.Now().Add(24*time.Hour).UTC())
}

func (e *voucherEnv) expiringAt(t *testing.T, buyerID ids.BuyerID, voucher ids.VoucherID, expiresAt time.Time) {
	t.Helper()
	err := e.db.InTx(context.Background(), func(ctx context.Context) error {
		return events.PublishRequired(ctx, e.bus, coupon.VoucherExpiring{
			EventID: uuid.NewV7(), OccurredAt: e.clock.Now(), BuyerID: buyerID, VoucherID: voucher, CampaignID: ids.New[ids.CampaignID](uuid.NewV7), ExpiresAt: expiresAt,
		}, coupon.ExpiringHandler)
	})
	if err != nil {
		t.Fatal(err)
	}
	e.run(t)
}

func (e *voucherEnv) buyerWithToken(t *testing.T, token string) (account ids.AccountID, buyerID ids.BuyerID) {
	t.Helper()
	account, buyerID = e.newBuyer(t)
	e.addToken(t, account, "BUYER", token)
	return account, buyerID
}

func TestVoucherExpiringCreatesOneInboxRowAndOnePushPerVoucher(t *testing.T) {
	e := setupVoucher(t)
	account, buyerID := e.buyerWithToken(t, "tok-1")
	voucher := ids.New[ids.VoucherID](uuid.NewV7)
	e.expiring(t, buyerID, voucher)
	e.expiring(t, buyerID, voucher)
	if n := e.typeCount(t, account, "voucher_expiring"); n != 1 {
		t.Fatalf("重複事件後收件匣有 %d 列，預期 1", n)
	}
	if n := e.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND channel = 'PUSH'`, account); n != 1 {
		t.Fatalf("重複事件後有 %d 筆推播投遞，預期 1", n)
	}
	id := e.deliveryID(t, account, "PUSH")
	if err := e.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	if s := e.state(t, id); s.Status != "SENT" || e.push.Delivered() != 1 {
		t.Fatalf("狀態 %+v，送出 %d 次", s, e.push.Delivered())
	}
	other := ids.New[ids.VoucherID](uuid.NewV7)
	e.expiring(t, buyerID, other)
	if n := e.typeCount(t, account, "voucher_expiring"); n != 2 {
		t.Errorf("兩張券應有兩則（不聚合），現在 %d 列", n)
	}
}

func TestVoucherNoLongerAvailableAtSendTimeSendsNoPush(t *testing.T) {
	e := setupVoucher(t)
	account, buyerID := e.buyerWithToken(t, "tok-1")
	voucher := ids.New[ids.VoucherID](uuid.NewV7)
	e.expiring(t, buyerID, voucher)
	id := e.deliveryID(t, account, "PUSH")
	e.vouchers.retire(voucher)
	if err := e.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	s := e.state(t, id)
	if s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != "no_longer_valid" || e.push.Delivered() != 0 || len(e.push.Calls()) != 0 {
		t.Fatalf("狀態 %+v，呼叫 %d 次", s, len(e.push.Calls()))
	}
	if n := e.typeCount(t, account, "voucher_expiring"); n != 1 {
		t.Errorf("收件匣列仍應保留，現在 %d 列", n)
	}
}

func taipeiAt(day, hour, minute int) time.Time {
	return time.Date(2026, 11, day, hour, minute, 0, 0, twtime.Taipei)
}

func requireSnooze(t *testing.T, err error, want time.Duration) {
	t.Helper()
	var snooze *river.JobSnoozeError
	if !errors.As(err, &snooze) || snooze.Duration != want {
		t.Fatalf("預期 snooze %v，得到 %v", want, err)
	}
}

func TestMarketingPushIsHeldDuringQuietHoursButTheInboxRowIsImmediate(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		hold time.Duration
	}{
		{"23:00 延到隔天 09:00", taipeiAt(24, 23, 0), 10 * time.Hour},
		{"凌晨 02:00 延到當天 09:00", taipeiAt(25, 2, 0), 7 * time.Hour},
		{"10:00 立即", taipeiAt(24, 10, 0), 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := setupVoucher(t)
			account, buyerID := e.buyerWithToken(t, "tok-1")
			e.clock.set(c.now)
			e.expiring(t, buyerID, ids.New[ids.VoucherID](uuid.NewV7))
			if n := e.typeCount(t, account, "voucher_expiring"); n != 1 {
				t.Fatalf("收件匣 %d 列，預期立即建立 1 列", n)
			}
			id := e.deliveryID(t, account, "PUSH")
			err := e.deliver(id, false)
			if c.hold > 0 {
				requireSnooze(t, err, c.hold)
				if s := e.state(t, id); s.Status != "PENDING" || len(e.push.Calls()) != 0 {
					t.Fatalf("靜音時段狀態 %+v，呼叫 %d 次，預期仍 PENDING 且沒有送出", s, len(e.push.Calls()))
				}
				e.clock.set(c.now.Add(c.hold))
				err = e.deliver(id, false)
			}
			if err != nil {
				t.Fatal(err)
			}
			if s := e.state(t, id); s.Status != "SENT" || e.push.Delivered() != 1 {
				t.Errorf("靜音結束後狀態 %+v，送出 %d 次", s, e.push.Delivered())
			}
		})
	}
}

func TestARetryInsideQuietHoursIsDeferredNotSent(t *testing.T) {
	e := setupVoucher(t)
	account, buyerID := e.buyerWithToken(t, "tok-1")
	e.clock.set(taipeiAt(24, 21, 40))
	e.expiring(t, buyerID, ids.New[ids.VoucherID](uuid.NewV7))
	id := e.deliveryID(t, account, "PUSH")
	e.push.Script("tok-1", fcm.OutcomeTransient)
	if err := e.deliver(id, false); err == nil {
		t.Fatal("暫時性錯誤要回錯誤讓 River 重試")
	}
	e.clock.set(taipeiAt(24, 22, 30))
	requireSnooze(t, e.deliver(id, true), 10*time.Hour+30*time.Minute)
	if s := e.state(t, id); s.Status != "PENDING" || e.push.Delivered() != 0 {
		t.Fatalf("狀態 %+v，送出 %d 次，預期 PENDING 且沒有送出", s, e.push.Delivered())
	}
	e.clock.set(taipeiAt(25, 9, 0))
	if err := e.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	if s := e.state(t, id); s.Status != "SENT" || e.push.Delivered() != 1 {
		t.Errorf("09:00 後狀態 %+v，送出 %d 次", s, e.push.Delivered())
	}
}

func TestVoucherExpiringBeforeQuietHoursEndIsSentImmediately(t *testing.T) {
	cases := []struct {
		name    string
		expires time.Time
		hold    bool
	}{
		{"06:00 到期，23:30 建立：立即送出", taipeiAt(25, 6, 0), false},
		{"09:00 整到期：立即送出", taipeiAt(25, 9, 0), false},
		{"10:00 到期：延後到 09:00", taipeiAt(25, 10, 0), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := setupVoucher(t)
			account, buyerID := e.buyerWithToken(t, "tok-1")
			e.clock.set(taipeiAt(24, 23, 30))
			e.expiringAt(t, buyerID, ids.New[ids.VoucherID](uuid.NewV7), c.expires.UTC())
			id := e.deliveryID(t, account, "PUSH")
			err := e.deliver(id, false)
			if c.hold {
				requireSnooze(t, err, 9*time.Hour+30*time.Minute)
				if s := e.state(t, id); s.Status != "PENDING" || e.push.Delivered() != 0 {
					t.Fatalf("狀態 %+v，送出 %d 次", s, e.push.Delivered())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if s := e.state(t, id); s.Status != "SENT" || e.push.Delivered() != 1 {
				t.Errorf("狀態 %+v，送出 %d 次，預期立即送出", s, e.push.Delivered())
			}
		})
	}
}

func TestQuietHoursOnlyDelayMarketingPush(t *testing.T) {
	e := setupVoucher(t)
	account, _ := e.buyerWithToken(t, "tok-1")
	e.clock.set(taipeiAt(24, 23, 0))
	id := e.pushDelivery(t, account, "e1")
	if err := e.deliver(id, false); err != nil {
		t.Fatalf("非行銷類推播在 23:00 不該延後：%v", err)
	}
	if s := e.state(t, id); s.Status != "SENT" || e.push.Delivered() != 1 {
		t.Errorf("狀態 %+v，送出 %d 次", s, e.push.Delivered())
	}
}
