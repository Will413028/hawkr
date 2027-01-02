//go:build integration

package notification

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/announce"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/deliver"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/suppress"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
)

type fakeContacts struct {
	mu sync.Mutex
	m  map[ids.AccountID]identity.ContactEmail
}

func (c *fakeContacts) ContactEmail(_ context.Context, id ids.AccountID) (identity.ContactEmail, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[id]
	return e, ok, nil
}

func (c *fakeContacts) set(id ids.AccountID, address string, source identity.ContactEmailSource) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[id] = identity.ContactEmail{Address: address, Source: source}
}

type deliveryState struct {
	Status string
	Reason *string
	Title  *string
	Body   *string
	Locale *string
}

func (f *fixture) deliveryID(t *testing.T, account ids.AccountID, channel string) ids.DeliveryID {
	t.Helper()
	var id ids.DeliveryID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.deliveries WHERE account_id = $1 AND channel = $2`, account, channel).Scan(&id); err != nil {
		t.Fatalf("帳號 %s 的 %s 投遞紀錄：%v", account, channel, err)
	}
	return id
}

func (f *fixture) state(t *testing.T, id ids.DeliveryID) deliveryState {
	t.Helper()
	var s deliveryState
	err := f.db.Pool().QueryRow(context.Background(),
		`SELECT status, failure_reason, sent_title, sent_body, locale FROM notification.deliveries WHERE id = $1`, id).Scan(&s.Status, &s.Reason, &s.Title, &s.Body, &s.Locale)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *fixture) deliver(id ids.DeliveryID, final bool) error {
	return f.module.deliver.Deliver(context.Background(), id, final)
}

func (f *fixture) addToken(t *testing.T, account ids.AccountID, app, token string) {
	t.Helper()
	f.mustExec(t, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ($1, $2, $3, $4)`, token, account, app, time.Now())
}

func (f *fixture) tokens(t *testing.T, account ids.AccountID) []string {
	t.Helper()
	rows, err := f.db.Pool().Query(context.Background(), `SELECT token FROM notification.device_tokens WHERE account_id = $1 ORDER BY token`, account)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var tok string
		if err := rows.Scan(&tok); err != nil {
			t.Fatal(err)
		}
		out = append(out, tok)
	}
	return out
}

func (f *fixture) pushDelivery(t *testing.T, account ids.AccountID, event string) ids.DeliveryID {
	t.Helper()
	f.accept(t, "test_push", pushParams{AccountID: account, EventID: event})
	f.run(t)
	return f.deliveryID(t, account, "PUSH")
}

func (f *fixture) emailDelivery(t *testing.T, account ids.AccountID) ids.DeliveryID {
	t.Helper()
	f.publish(t, suspended(account, ids.New[ids.MeasureID](uuid.NewV7)))
	f.run(t)
	return f.deliveryID(t, account, "EMAIL")
}

const buyerAddress = "buyer@example.com"

func TestPushTransientErrorIsRetriedAndDeliveredOnce(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-1")
	id := f.pushDelivery(t, acct, "e1")
	f.push.Script("tok-1", fcm.OutcomeTransient)

	if err := f.deliver(id, false); err == nil {
		t.Fatal("暫時性錯誤要回錯誤讓 River 重試")
	}
	if s := f.state(t, id); s.Status != "PENDING" || s.Title != nil {
		t.Fatalf("暫時性錯誤後狀態 = %+v，預期 PENDING 且沒有送出文字", s)
	}
	if err := f.deliver(id, false); err != nil {
		t.Fatalf("重試：%v", err)
	}
	s := f.state(t, id)
	if s.Status != "SENT" || s.Title == nil || *s.Title != "t" || s.Locale == nil || *s.Locale != "zh-TW" {
		t.Fatalf("重試後狀態 = %+v，預期 SENT 並記下送出的文字與語系", s)
	}
	if err := f.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	if n := f.push.Delivered(); n != 1 {
		t.Fatalf("送出 %d 次，預期只有 1 次", n)
	}
	var item ids.InboxItemID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.inbox_items WHERE account_id = $1`, acct).Scan(&item); err != nil {
		t.Fatal(err)
	}
	calls := f.push.Calls()
	if len(calls) == 0 || calls[len(calls)-1].Message.Data[deliver.DataInboxItemID] != item.String() {
		t.Fatalf("推播 data = %+v，預期帶 inbox_item_id %s", calls, item)
	}
}

func TestFinalAttemptOfATransientFailureMarksTheDeliveryFailed(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-1")
	id := f.pushDelivery(t, acct, "e1")
	f.push.Script("tok-1", fcm.OutcomeTransient)
	if err := f.deliver(id, true); err != nil {
		t.Fatalf("最後一次嘗試：%v", err)
	}
	if s := f.state(t, id); s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != deliver.ReasonRetriesExhausted || s.Title != nil {
		t.Fatalf("狀態 = %+v", s)
	}
}

func TestPushPermanentErrorIsNotRetriedAndKeepsTheToken(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-1")
	id := f.pushDelivery(t, acct, "e1")
	f.push.Script("tok-1", fcm.OutcomePermanent)

	if err := f.deliver(id, false); err != nil {
		t.Fatalf("永久性錯誤不該回錯誤（River 會重試）：%v", err)
	}
	s := f.state(t, id)
	if s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != deliver.ReasonPushRejected || s.Title != nil {
		t.Fatalf("狀態 = %+v", s)
	}
	if got := f.tokens(t, acct); !slices.Equal(got, []string{"tok-1"}) {
		t.Fatalf("永久性錯誤不能停用 token，剩下 %v", got)
	}
	if calls := len(f.push.Calls()); calls != 1 {
		t.Fatalf("呼叫 %d 次，預期 1 次", calls)
	}
}

func TestEmailTransientErrorIsRetriedOnceAndPermanentErrorIsNot(t *testing.T) {
	f := setupIntake(t)
	transient, permanent := f.newAccount(t), f.newAccount(t)
	f.contacts.set(transient, "transient@example.com", identity.ContactEmailVerified)
	f.contacts.set(permanent, "permanent@example.com", identity.ContactEmailVerified)
	tid, pid := f.emailDelivery(t, transient), f.emailDelivery(t, permanent)
	f.mail.Script("transient@example.com", resend.ErrTransient)
	f.mail.Script("permanent@example.com", resend.ErrPermanent)

	if err := f.deliver(tid, false); err == nil {
		t.Fatal("暫時性錯誤要回錯誤讓 River 重試")
	}
	if err := f.deliver(tid, false); err != nil {
		t.Fatalf("重試：%v", err)
	}
	if err := f.deliver(tid, false); err != nil {
		t.Fatal(err)
	}
	if s := f.state(t, tid); s.Status != "SENT" || s.Title == nil || *s.Title != "帳號已被停權" {
		t.Fatalf("暫時性錯誤重試後 = %+v", s)
	}
	if err := f.deliver(pid, false); err != nil {
		t.Fatalf("永久性錯誤不該回錯誤：%v", err)
	}
	if s := f.state(t, pid); s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != deliver.ReasonEmailRejected || s.Title != nil || s.Body != nil || s.Locale != nil {
		t.Fatalf("永久性錯誤後 = %+v", s)
	}
	sent := f.mail.Sent()
	if len(sent) != 1 || sent[0].Email.To != "transient@example.com" || sent[0].Email.IdempotencyKey != tid.String() {
		t.Fatalf("寄出 %+v，預期只有 transient 帳號一封，且以投遞紀錄 ID 當冪等鍵", sent)
	}
}

func TestPushUnregisteredTokenIsDeactivatedAndOthersKept(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-gone")
	f.addToken(t, acct, "BUYER", "tok-ok")
	id := f.pushDelivery(t, acct, "e1")
	f.push.Script("tok-gone", fcm.OutcomeUnregistered)

	if err := f.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	if got := f.tokens(t, acct); !slices.Equal(got, []string{"tok-ok"}) {
		t.Fatalf("剩下的 token = %v，預期只有 tok-ok", got)
	}
	if s := f.state(t, id); s.Status != "SENT" {
		t.Fatalf("狀態 = %+v", s)
	}
}

func TestPushWithOnlyUnregisteredTokensFailsTheDelivery(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-gone")
	id := f.pushDelivery(t, acct, "e1")
	f.push.Script("tok-gone", fcm.OutcomeUnregistered)
	if err := f.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	if s := f.state(t, id); s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != deliver.ReasonTokenGone {
		t.Fatalf("狀態 = %+v", s)
	}
	if got := f.tokens(t, acct); len(got) != 0 {
		t.Fatalf("失效的 token 還在：%v", got)
	}
}

func TestPushAuthErrorAlertsAndKeepsTheToken(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-1")
	id := f.pushDelivery(t, acct, "e1")
	f.push.Script("tok-1", fcm.OutcomeAuth)
	if err := f.deliver(id, false); err == nil {
		t.Fatal("憑證錯誤要重試（修好設定後可能成功）")
	}
	if got := f.tokens(t, acct); !slices.Equal(got, []string{"tok-1"}) {
		t.Fatalf("token = %v", got)
	}
	logs := f.logs.String()
	if !strings.Contains(logs, "level=ERROR") || !strings.Contains(logs, "notification.push_auth_rejected") {
		t.Fatalf("沒有 error 等級的告警 log：%s", logs)
	}
}

func TestBuyerAudienceNeverPushesToTheSellerApp(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "buyer-app-token")
	f.addToken(t, acct, "SELLER", "seller-app-token")

	buyerPush := f.pushDelivery(t, acct, "buyer-event")
	f.accept(t, "test_store_note", storeNoteParams{AccountID: acct, StoreID: idfixture.Store(11), EventID: "store-event"})
	f.run(t)
	var storePush ids.DeliveryID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.deliveries WHERE account_id = $1 AND audience = 'STORE' AND channel = 'PUSH'`, acct).Scan(&storePush); err != nil {
		t.Fatal(err)
	}

	for _, id := range []ids.DeliveryID{buyerPush, storePush} {
		if err := f.deliver(id, false); err != nil {
			t.Fatal(err)
		}
	}
	var got [][]string
	for _, c := range f.push.Calls() {
		got = append(got, c.Tokens)
	}
	want := [][]string{{"buyer-app-token"}, {"seller-app-token"}}
	if len(got) != 2 || !slices.Equal(got[0], want[0]) || !slices.Equal(got[1], want[1]) {
		t.Fatalf("推播目標 = %v，預期 BUYER 受眾只到 buyer App、STORE 受眾只到 seller App：%v", got, want)
	}
}

func TestAccountDeletionRemovesTokensInTheSameTransaction(t *testing.T) {
	errRollback := errors.New("rollback")
	f := setupIntake(t)
	acct, other := f.newAccount(t), f.newAccount(t)
	f.addToken(t, acct, "BUYER", "a-buyer")
	f.addToken(t, acct, "SELLER", "a-seller")
	f.addToken(t, other, "BUYER", "o-buyer")

	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		if err := f.identity.DeleteAccount(ctx, acct); err != nil {
			return err
		}
		var n int
		if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM notification.device_tokens WHERE account_id = $1`, acct).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return fmt.Errorf("事件的 transaction 內還有 %d 個 token", n)
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatal(err)
	}
	if got := f.tokens(t, acct); len(got) != 2 {
		t.Fatalf("transaction rollback 後 token = %v，預期兩個都還在", got)
	}
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error { return f.identity.DeleteAccount(ctx, acct) }); err != nil {
		t.Fatal(err)
	}
	if got := f.tokens(t, acct); len(got) != 0 {
		t.Fatalf("commit 後 token = %v，預期都沒有", got)
	}
	if got := f.tokens(t, other); !slices.Equal(got, []string{"o-buyer"}) {
		t.Fatalf("別的帳號的 token = %v", got)
	}
}

func TestSuspensionPurgesOnlyTheTokensRegisteredByThenInAJob(t *testing.T) {
	ctx := context.Background()
	errRollback := errors.New("rollback")
	f := setupIntake(t)
	acct, other := f.newAccount(t), f.newAccount(t)
	at := time.Now().UTC().Truncate(time.Microsecond)
	for _, tok := range []struct {
		account ids.AccountID
		token   string
		at      time.Time
	}{
		{acct, "a-before", at.Add(-time.Hour)},
		{acct, "a-at", at},
		{acct, "a-later", at.Add(time.Microsecond)},
		{other, "o-before", at.Add(-time.Hour)},
	} {
		f.mustExec(t, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ($1, $2, 'BUYER', $3)`, tok.token, tok.account, tok.at)
	}
	client, err := jobs.NewInsertOnly(f.db, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	subscriber := purge.New(purge.Deps{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: time.Now}), DB: f.db, Accounts: f.identity, Jobs: client, Now: time.Now, Logger: slog.Default(), StoreAccounts: func(context.Context, []ids.StoreID) (map[ids.StoreID]ids.AccountID, error) { return nil, nil }})
	queued := func() [][]byte {
		t.Helper()
		args, err := jobsfixture.Args(ctx, f.db, purge.SuspendedTokensArgs{}.Kind())
		if err != nil {
			t.Fatal(err)
		}
		return args
	}
	e := identity.AccountSuspended{AccountID: acct, SuspensionID: ids.New[ids.MeasureID](uuid.NewV7), SuspendedAt: at}
	suspend := func(e identity.AccountSuspended, outcome error) {
		t.Helper()
		err := f.db.InTx(ctx, func(ctx context.Context) error {
			if err := subscriber.PurgeTokensOnSuspended(ctx, e); err != nil {
				return err
			}
			return outcome
		})
		if !errors.Is(err, outcome) {
			t.Fatal(err)
		}
	}
	all := []string{"a-at", "a-before", "a-later"}

	f.publish(t, e)
	if got := f.jobs.takeTokenPurges(); len(got) != 1 || got[0].AccountID != acct || !got[0].SuspendedAt.Equal(at) {
		t.Fatalf("停權事件排的清除工作 = %+v", got)
	}
	if got := f.tokens(t, acct); !slices.Equal(got, all) {
		t.Fatalf("停權事件處理完 token = %v，預期 %v", got, all)
	}

	suspend(e, errRollback)
	if got := queued(); len(got) != 0 {
		t.Fatalf("rollback 的 transaction 排了 %d 個 job", len(got))
	}
	suspend(e, nil)
	if got := f.tokens(t, acct); !slices.Equal(got, all) {
		t.Fatalf("停權的 transaction 提交後、job 執行前 token = %v，預期 %v", got, all)
	}
	args := queued()
	if len(args) != 1 {
		t.Fatalf("排了 %d 個 job，預期 1", len(args))
	}
	var a purge.SuspendedTokensArgs
	if err := json.Unmarshal(args[0], &a); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.module.purge.SuspendedTokens(ctx, a); err != nil {
			t.Fatal(err)
		}
		if got := f.tokens(t, acct); !slices.Equal(got, []string{"a-later"}) {
			t.Fatalf("job 執行後 token = %v，預期只留停權之後登記的", got)
		}
	}
	if got := f.tokens(t, other); !slices.Equal(got, []string{"o-before"}) {
		t.Fatalf("別的帳號的 token = %v", got)
	}
	second := e
	second.SuspensionID = ids.New[ids.MeasureID](uuid.NewV7)
	suspend(second, nil)
	if got := queued(); len(got) != 2 {
		t.Fatalf("同一帳號的第二次停權後共有 %d 個 job，預期 2", len(got))
	}
}

func TestStaleDeviceTokensArePurgedAfterSixtyDays(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	now := time.Now()
	for token, age := range map[string]time.Duration{"stale": 61 * 24 * time.Hour, "fresh": 59 * 24 * time.Hour} {
		f.mustExec(t, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ($1, $2, 'BUYER', $3)`, token, acct, now.Add(-age))
	}
	n, err := f.module.purge.SweepStaleTokens(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("清除 %d 個、錯誤 %v，預期 1 個", n, err)
	}
	if got := f.tokens(t, acct); !slices.Equal(got, []string{"fresh"}) {
		t.Fatalf("剩下 %v，預期只有 fresh", got)
	}
}

func testAddressHash(key []byte, normalized string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(normalized))
	return m.Sum(nil)
}

func TestSuppressedAddressIsNotEmailed(t *testing.T) {
	for name, key := range map[string][]byte{"目前的密鑰": testSuppressionKeys.Current, "輪替期間的舊密鑰": testSuppressionKeys.Previous} {
		t.Run(name, func(t *testing.T) {
			f := setupIntake(t)
			acct := f.newAccount(t)
			f.contacts.set(acct, "Buyer@Example.COM", identity.ContactEmailVerified)
			f.mustExec(t, `INSERT INTO notification.email_suppressions (address_hash, reason, created_at) VALUES ($1, 'HARD_BOUNCE', $2)`, testAddressHash(key, buyerAddress), epoch)
			id := f.emailDelivery(t, acct)

			if err := f.deliver(id, false); err != nil {
				t.Fatal(err)
			}
			if s := f.state(t, id); s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != deliver.ReasonSuppressed {
				t.Fatalf("狀態 = %+v", s)
			}
			if sent := f.mail.Sent(); len(sent) != 0 {
				t.Fatalf("suppression 名單內的位址收到了信：%+v", sent)
			}
		})
	}
}

func TestEmailIsNotSentWithoutSuppressionKeys(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.contacts.set(acct, buyerAddress, identity.ContactEmailVerified)
	id := f.emailDelivery(t, acct)
	svc := deliver.New(deliver.Deps{
		Logger: slog.New(slog.DiscardHandler),
		DB:     f.db, Checks: intake.Checks{Accounts: f.identity, Buyers: f.buyer, Stores: f.stores}, Contacts: f.contacts, Locales: f.identity,
		Registry: testRegistry{}, Sources: f.module.app, Push: f.push, Mail: f.mail, Suppression: suppress.NewHasher(SuppressionKeys{}), Now: time.Now,
	})
	if err := svc.Deliver(context.Background(), id, false); err == nil {
		t.Fatal("沒有密鑰要回錯誤讓 job 重試")
	}
	if s := f.state(t, id); s.Status != "PENDING" || len(f.mail.Sent()) != 0 {
		t.Fatalf("狀態 = %+v，寄出 %d 封", s, len(f.mail.Sent()))
	}
}

func TestEmailOnlyGoesToAVerifiedAddress(t *testing.T) {
	f := setupIntake(t)
	selfEntered, none := f.newAccount(t), f.newAccount(t)
	f.contacts.set(selfEntered, "self@example.com", identity.ContactEmailSelfEntered)
	for _, acct := range []ids.AccountID{selfEntered, none} {
		id := f.emailDelivery(t, acct)
		if err := f.deliver(id, false); err != nil {
			t.Fatal(err)
		}
		if s := f.state(t, id); s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != deliver.ReasonNoEmailAddress {
			t.Fatalf("帳號 %s：%+v", acct, s)
		}
	}
	if sent := f.mail.Sent(); len(sent) != 0 {
		t.Fatalf("寄出 %+v", sent)
	}
}

func TestDeliveryToADeletedRecipientFailsWithoutSentText(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-1")
	f.contacts.set(acct, buyerAddress, identity.ContactEmailVerified)
	pushID := f.pushDelivery(t, acct, "e1")
	emailID := f.deliveryID(t, acct, "EMAIL")
	if err := f.identity.DeleteAccount(context.Background(), acct); err != nil {
		t.Fatal(err)
	}

	for _, id := range []ids.DeliveryID{pushID, emailID} {
		if err := f.deliver(id, false); err != nil {
			t.Fatal(err)
		}
		s := f.state(t, id)
		if s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != deliver.ReasonRecipientGone || s.Title != nil || s.Body != nil || s.Locale != nil {
			t.Fatalf("已刪除的收件人：%+v", s)
		}
	}
	if len(f.push.Calls()) != 0 || len(f.mail.Sent()) != 0 {
		t.Fatalf("已刪除的收件人仍呼叫了 provider：push=%d mail=%d", len(f.push.Calls()), len(f.mail.Sent()))
	}
}

func TestAClosedBuyersPendingDeliveriesAreNeverSent(t *testing.T) {
	ctx := context.Background()
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-1")
	f.contacts.set(acct, buyerAddress, identity.ContactEmailVerified)
	pushID := f.pushDelivery(t, acct, "e1")
	emailID := f.deliveryID(t, acct, "EMAIL")
	buyerID, err := f.buyer.CurrentBuyerID(ctx, acct)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.buyer.BeginDeletion(ctx, buyerID); err != nil {
		t.Fatal(err)
	}
	if err := f.buyer.CloseForDeletion(ctx, buyerID); err != nil {
		t.Fatal(err)
	}

	for _, id := range []ids.DeliveryID{pushID, emailID} {
		if err := f.deliver(id, false); err != nil {
			t.Fatal(err)
		}
		if s := f.state(t, id); s.Status != "FAILED_PERMANENT" || s.Reason == nil || *s.Reason != deliver.ReasonRecipientGone {
			t.Fatalf("已停用的買家：%+v", s)
		}
	}
	if len(f.push.Calls()) != 0 || len(f.mail.Sent()) != 0 {
		t.Fatalf("已停用的買家仍呼叫了 provider：push=%d mail=%d", len(f.push.Calls()), len(f.mail.Sent()))
	}
}

type beforeSend struct {
	push *fcm.Fake
	mail *resend.Fake
	hook func()
}

func (b beforeSend) Send(ctx context.Context, tokens []string, m fcm.Message) ([]fcm.Result, error) {
	b.hook()
	return b.push.Send(ctx, tokens, m)
}

type beforeMail beforeSend

func (b beforeMail) Send(ctx context.Context, e resend.Email) error {
	b.hook()
	return b.mail.Send(ctx, e)
}

func TestTokenDeleteFailureAfterASuccessfulPushStillSettlesSent(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-ok")
	f.addToken(t, acct, "BUYER", "tok-gone")
	id := f.pushDelivery(t, acct, "e1")
	f.push.Script("tok-gone", fcm.OutcomeUnregistered)
	f.mustExec(t, `CREATE FUNCTION notification.refuse_token_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'delete refused'; END $$`)
	f.mustExec(t, `CREATE TRIGGER refuse_token_delete BEFORE DELETE ON notification.device_tokens FOR EACH ROW EXECUTE FUNCTION notification.refuse_token_delete()`)

	if err := f.deliver(id, false); err != nil {
		t.Fatalf("刪除 token 失敗不該讓 job 回錯誤：%v", err)
	}
	if s := f.state(t, id); s.Status != "SENT" {
		t.Fatalf("狀態 = %+v，預期 SENT", s)
	}
	if got := f.push.Delivered(); got != 1 {
		t.Fatalf("送出 %d 次，預期 1", got)
	}
	if err := f.deliver(id, false); err != nil || len(f.push.Calls()) != 1 {
		t.Fatalf("再執行不得重推：err=%v calls=%d", err, len(f.push.Calls()))
	}
	if got := f.tokens(t, acct); !slices.Equal(got, []string{"tok-gone", "tok-ok"}) {
		t.Fatalf("token = %v，刪除被拒時兩個都該留著", got)
	}
}

func (f *fixture) deletingService(acct ids.AccountID) *deliver.Service {
	hook := beforeSend{push: f.push, mail: f.mail, hook: func() {
		if err := f.identity.DeleteAccount(context.Background(), acct); err != nil {
			panic(err)
		}
	}}
	return deliver.New(deliver.Deps{
		Logger: slog.New(slog.DiscardHandler),
		DB:     f.db, Checks: intake.Checks{Accounts: f.identity, Buyers: f.buyer, Stores: f.stores}, Contacts: f.contacts, Locales: f.identity,
		Registry: testRegistry{}, Sources: f.module.app, Push: hook, Mail: beforeMail(hook), Suppression: suppress.NewHasher(testSuppressionKeys), Now: time.Now,
	})
}

func TestRecipientDeletedAfterSendIsSentWithoutSentText(t *testing.T) {
	ctx := context.Background()
	t.Run("push", func(t *testing.T) {
		f := setupIntake(t)
		acct := f.newAccount(t)
		f.addToken(t, acct, "BUYER", "tok-1")
		id := f.pushDelivery(t, acct, "e1")
		if err := f.deletingService(acct).Deliver(ctx, id, false); err != nil {
			t.Fatal(err)
		}
		if s := f.state(t, id); s.Status != "SENT" || s.Title != nil || s.Body != nil || s.Locale != nil {
			t.Fatalf("%+v，預期 SENT 且沒有送出文字", s)
		}
		if len(f.push.Calls()) != 1 {
			t.Fatalf("推播應該已送出一次：%d", len(f.push.Calls()))
		}
	})
	t.Run("email", func(t *testing.T) {
		f := setupIntake(t)
		acct := f.newAccount(t)
		f.contacts.set(acct, buyerAddress, identity.ContactEmailVerified)
		id := f.emailDelivery(t, acct)
		if err := f.deletingService(acct).Deliver(ctx, id, false); err != nil {
			t.Fatal(err)
		}
		if s := f.state(t, id); s.Status != "SENT" || s.Title != nil || s.Body != nil || s.Locale != nil {
			t.Fatalf("%+v，預期 SENT 且沒有送出文字", s)
		}
		if len(f.mail.Sent()) != 1 {
			t.Fatalf("email 應該已寄出一次：%d", len(f.mail.Sent()))
		}
	})
}

func TestEmailIsComposedInTheRecipientsPreferredLocale(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.contacts.set(acct, buyerAddress, identity.ContactEmailVerified)
	if changed, err := f.identity.SetPreferredLocale(context.Background(), acct, uitext.EN); err != nil || !changed {
		t.Fatalf("設定帳號語系：changed=%v err=%v", changed, err)
	}
	id := f.emailDelivery(t, acct)
	var params string
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT params::text FROM notification.inbox_items WHERE account_id = $1`, acct).Scan(&params); err != nil {
		t.Fatal(err)
	}
	entry, _ := registry.Lookup("buyer_measure_issued")
	en, err := entry.Render(uitext.EN, []byte(params))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	s := f.state(t, id)
	if s.Status != "SENT" || s.Locale == nil || *s.Locale != "en" || s.Title == nil || *s.Title != en.Title || *s.Body != en.Body {
		t.Fatalf("狀態 = %+v，預期英文標題 %q", s, en.Title)
	}
	sent := f.mail.Sent()
	if len(sent) != 1 || sent[0].Email.Subject != en.Title || sent[0].Email.Text != en.Body {
		t.Fatalf("寄出 %+v", sent)
	}
}

func TestPushOfAnImageTypeCarriesTheImageInTheFCMPayload(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.addToken(t, acct, "BUYER", "tok-1")
	f.accept(t, "test_push_image", pushParams{AccountID: acct, EventID: "img"})
	f.run(t)
	id := f.deliveryID(t, acct, "PUSH")
	if err := f.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	calls := f.push.Calls()
	if len(calls) != 1 {
		t.Fatalf("推播 = %+v", calls)
	}
	want := "https://media.example/i/card/" + testImageKey
	if calls[0].Message.ImageURL != want {
		t.Fatalf("ImageURL = %q，預期 %q", calls[0].Message.ImageURL, want)
	}
	body := fcm.Payload("tok-1", calls[0].Message)["message"].(map[string]any)
	apns := body["apns"].(map[string]any)
	if got := apns["fcm_options"].(map[string]string)["image"]; got != want {
		t.Fatalf("apns.fcm_options.image = %q，預期 %q", got, want)
	}
	other := f.newAccount(t)
	f.addToken(t, other, "BUYER", "tok-2")
	plain := f.pushDelivery(t, other, "plain")
	if err := f.deliver(plain, false); err != nil {
		t.Fatal(err)
	}
	if got := f.push.Calls(); len(got) != 2 || got[1].Message.ImageURL != "" {
		t.Fatalf("沒有圖的型別不該帶圖：%+v", got)
	}
}

func TestRegisterDeviceTokenRecordsTheRequestLocaleForLaterDeliveries(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct := f.newAccount(t)
	f.contacts.set(acct, buyerAddress, identity.ContactEmailVerified)
	id := f.emailDelivery(t, acct)
	if err := f.module.RegisterDeviceToken(uitext.WithRequestedLocale(ctx, uitext.EN), acct, DeviceAppBuyer, "tok-1"); err != nil {
		t.Fatal(err)
	}
	if got, err := f.identity.PreferredLocale(ctx, acct); err != nil || got != uitext.EN {
		t.Fatalf("語系 = %q %v，預期 en", got, err)
	}
	if err := f.deliver(id, false); err != nil {
		t.Fatal(err)
	}
	if s := f.state(t, id); s.Status != "SENT" || s.Locale == nil || *s.Locale != "en" {
		t.Fatalf("狀態 = %+v，預期以英文組字", s)
	}
	if err := f.module.RegisterDeviceToken(uitext.WithRequestedLocale(ctx, uitext.ZhTW), acct, DeviceAppBuyer, "tok-1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.identity.PreferredLocale(ctx, acct); got != uitext.ZhTW {
		t.Fatalf("回前景改成 zh-TW 後語系 = %q", got)
	}
	var tokens int
	if err := f.db.Pool().QueryRow(ctx, `SELECT count(*) FROM notification.device_tokens WHERE account_id = $1`, acct).Scan(&tokens); err != nil || tokens != 1 {
		t.Fatalf("token 數 = %d %v", tokens, err)
	}
}

func TestRegisterDeviceTokenWithoutALocaleKeepsTheStoredPreference(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct := f.newAccount(t)
	if changed, err := f.identity.SetPreferredLocale(ctx, acct, uitext.EN); err != nil || !changed {
		t.Fatalf("先存 en：changed=%v err=%v", changed, err)
	}
	if err := f.module.RegisterDeviceToken(ctx, acct, DeviceAppBuyer, "tok-2"); err != nil {
		t.Fatal(err)
	}
	if err := f.module.RegisterDeviceToken(uitext.WithLocale(ctx, uitext.ZhTW), acct, DeviceAppBuyer, "tok-2"); err != nil {
		t.Fatal(err)
	}
	if got, err := f.identity.PreferredLocale(ctx, acct); err != nil || got != uitext.EN {
		t.Fatalf("語系 = %q %v，沒帶語系的請求不得改成預設的 zh-TW", got, err)
	}
}

func TestAnnouncementPushIsDeliveredWithTheAnnouncementText(t *testing.T) {
	f := setupAnnounce(t, 0)
	acct := f.newAccount(t)
	mustExec(t, f.db, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ('tok', $1, 'BUYER', $2)`, acct, epoch)
	a := f.create(t, announce.CreateInput{Audiences: []string{"BUYER"}})
	f.drain(t)
	var id ids.DeliveryID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.deliveries WHERE intent_id = $1 AND account_id = $2`, a.ID, acct).Scan(&id); err != nil {
		t.Fatal(err)
	}
	push := fcm.NewFake(nil)
	svc := deliver.New(deliver.Deps{
		Logger: slog.New(slog.DiscardHandler),
		DB:     f.db, Checks: intake.Checks{Accounts: f.identity, Buyers: f.buyers, Stores: f.stores}, Contacts: &fakeContacts{m: map[ids.AccountID]identity.ContactEmail{}},
		Locales: f.identity, Registry: registry.Registry{}, Sources: f.inbox, Push: push, Mail: resend.NewFake(nil), Now: time.Now,
	})
	if err := svc.Deliver(context.Background(), id, false); err != nil {
		t.Fatal(err)
	}
	calls := push.Calls()
	if len(calls) != 1 || calls[0].Message.Title != a.Title || calls[0].Message.Body != a.Body || !slices.Equal(calls[0].Tokens, []string{"tok"}) {
		t.Fatalf("推播 = %+v，預期公告的標題與內文", calls)
	}
	if got := f.scan(t, `SELECT count(*) FROM notification.deliveries WHERE id = $1 AND status = 'SENT' AND locale = 'en'`, id); got != 1 {
		t.Fatal("公告的投遞紀錄要記為已送出、語系 en")
	}
}
