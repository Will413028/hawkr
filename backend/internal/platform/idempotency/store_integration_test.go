//go:build integration

package idempotency_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

var errBusiness = errors.New("業務錯誤")

type codec struct{}

func (codec) Keep(err error) bool { return errors.Is(err, errBusiness) }

func (codec) Encode(err error) ([]byte, error) { return []byte(err.Error()), nil }

func (codec) Classify(error) (string, string) { return "failed_precondition", "BUSINESS_RULE" }

type fixture struct {
	db    *db.DB
	store *idempotency.Store
	now   time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{db: pg.NewDB(t, testdb.Migrations(migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()})), now: time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC)}
	f.store = idempotency.NewStore(idempotency.Deps{DB: f.db, Now: func() time.Time { return f.now }})
	f.exec(t, `CREATE TABLE public.writes (id INT NOT NULL, CONSTRAINT writes_id_key UNIQUE (id) DEFERRABLE INITIALLY DEFERRED)`)
	return f
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.db.Pool().Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func hash(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func key() idempotency.Key {
	return idempotency.Key{StoreID: idfixture.Store(9), Method: "/hawkr.catalog.v1alpha1.SellerCatalogAppService/AdjustStock", RequestID: uuid.NewV4()}
}

func (f *fixture) write(id int, out []byte, err error) func(ctx context.Context) ([]byte, error) {
	return func(ctx context.Context) ([]byte, error) {
		if _, xerr := f.db.Conn(ctx).Exec(ctx, `INSERT INTO public.writes (id) VALUES ($1)`, id); xerr != nil {
			return nil, xerr
		}
		return out, err
	}
}

func TestSuccessIsStoredWithTheWriteAndReplayedWithoutRunningAgain(t *testing.T) {
	f := setup(t)
	k := key()
	res, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, []byte("first"), nil))
	if err != nil || res.Replayed || string(res.Response) != "first" {
		t.Fatalf("第一次 = %+v %v", res, err)
	}
	ran := false
	res, err = f.store.Run(context.Background(), k, hash("a"), codec{}, func(context.Context) ([]byte, error) { ran = true; return []byte("second"), nil })
	if err != nil || !res.Replayed || string(res.Response) != "first" || ran {
		t.Fatalf("重送 = %+v %v ran=%v，預期回第一次的回應、不再執行", res, err, ran)
	}
	if n := f.count(t, `SELECT count(*) FROM public.writes`); n != 1 {
		t.Fatalf("寫入 %d 列，預期 1", n)
	}
}

func TestDifferentContentUnderTheSameKeyIsRejected(t *testing.T) {
	f := setup(t)
	k := key()
	if _, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, []byte("first"), nil)); err != nil {
		t.Fatal(err)
	}
	ran := false
	_, err := f.store.Run(context.Background(), k, hash("b"), codec{}, func(context.Context) ([]byte, error) { ran = true; return nil, nil })
	if !errors.Is(err, idempotency.ErrKeyReused) || ran {
		t.Fatalf("同鍵不同內容 = %v ran=%v，預期 ErrKeyReused 且不執行", err, ran)
	}
	other := k
	other.Method = "/hawkr.catalog.v1alpha1.SellerCatalogAppService/SetStock"
	if res, err := f.store.Run(context.Background(), other, hash("b"), codec{}, f.write(2, []byte("other"), nil)); err != nil || res.Replayed {
		t.Fatalf("同一個 request_id 用在別的方法 = %+v %v，預期各自獨立", res, err)
	}
}

func TestBusinessErrorIsStoredButItsWritesAreRolledBack(t *testing.T) {
	f := setup(t)
	k := key()
	res, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, nil, errBusiness))
	if !errors.Is(err, errBusiness) || string(res.Error) != errBusiness.Error() {
		t.Fatalf("業務錯誤 = %+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM public.writes`); n != 0 {
		t.Fatalf("業務錯誤留下 %d 列寫入，預期退回", n)
	}
	res, err = f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, []byte("ok"), nil))
	if err != nil || !res.Replayed || string(res.Error) != errBusiness.Error() || res.Response != nil {
		t.Fatalf("重送 = %+v %v，預期重播第一次的業務錯誤", res, err)
	}
	if res.ErrorKind != "failed_precondition" || res.ErrorReason != "BUSINESS_RULE" {
		t.Fatalf("重送的錯誤種類與原因 = %q %q，預期紀錄存下的 failed_precondition BUSINESS_RULE", res.ErrorKind, res.ErrorReason)
	}
}

func TestValidationAndInternalErrorsAreNotStored(t *testing.T) {
	f := setup(t)
	k := key()
	boom := errors.New("內部錯誤")
	if _, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, nil, boom)); !errors.Is(err, boom) {
		t.Fatalf("內部錯誤 = %v", err)
	}
	if n := f.count(t, `SELECT count(*) FROM idempotency.store_requests`); n != 0 {
		t.Fatalf("內部錯誤留下 %d 列冪等紀錄", n)
	}
	res, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, []byte("retried"), nil))
	if err != nil || res.Replayed || string(res.Response) != "retried" {
		t.Fatalf("重試 = %+v %v，預期重新執行", res, err)
	}
}

func TestTheRecordCommitsWithTheWriteOrNotAtAll(t *testing.T) {
	f := setup(t)
	f.exec(t, `INSERT INTO public.writes (id) VALUES (1)`)
	k := key()
	if _, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, []byte("first"), nil)); err == nil {
		t.Fatal("延後的唯一限制在 commit 時失敗，Run 應回錯誤")
	}
	if n := f.count(t, `SELECT count(*) FROM idempotency.store_requests`); n != 0 {
		t.Fatalf("寫入沒有 commit，冪等紀錄卻留下 %d 列", n)
	}
	res, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(2, []byte("retried"), nil))
	if err != nil || res.Replayed || string(res.Response) != "retried" {
		t.Fatalf("重試 = %+v %v，預期重新執行", res, err)
	}
}

func TestAConcurrentRequestWithTheSameKeyIsInProgress(t *testing.T) {
	f := setup(t)
	k := key()
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := f.store.Run(context.Background(), k, hash("a"), codec{}, func(ctx context.Context) ([]byte, error) {
			close(entered)
			<-release
			return f.write(1, []byte("first"), nil)(ctx)
		})
		done <- err
	}()
	<-entered
	ran := false
	_, err := f.store.Run(context.Background(), k, hash("a"), codec{}, func(context.Context) ([]byte, error) { ran = true; return nil, nil })
	close(release)
	if !errors.Is(err, idempotency.ErrInProgress) || ran {
		t.Fatalf("處理中的同鍵請求 = %v ran=%v，預期 ErrInProgress 且不執行", err, ran)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	res, err := f.store.Run(context.Background(), k, hash("a"), codec{}, func(context.Context) ([]byte, error) { ran = true; return nil, nil })
	if err != nil || !res.Replayed || string(res.Response) != "first" || ran {
		t.Fatalf("第一個完成後重送 = %+v %v", res, err)
	}
}

func TestExpiredRecordsArePurgedAndTheKeyRunsAgain(t *testing.T) {
	f := setup(t)
	k := key()
	if _, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, []byte("first"), nil)); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(idempotency.Retention - time.Second)
	if n, err := f.store.Purge(context.Background()); err != nil || n != 0 {
		t.Fatalf("未到期就清除 %d 列 %v", n, err)
	}
	f.now = f.now.Add(time.Second)
	res, err := f.store.Run(context.Background(), k, hash("b"), codec{}, f.write(2, []byte("again"), nil))
	if err != nil || res.Replayed || string(res.Response) != "again" {
		t.Fatalf("到期後同鍵 = %+v %v，預期重新執行", res, err)
	}
	f.now = f.now.Add(idempotency.Retention)
	if n, err := f.store.Purge(context.Background()); err != nil || n != 1 {
		t.Fatalf("到期清除 %d 列 %v，預期 1", n, err)
	}
}

func TestRunMustStartTheTransaction(t *testing.T) {
	f := setup(t)
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.store.Run(ctx, key(), hash("a"), codec{}, f.write(1, []byte("x"), nil))
		return err
	})
	if err == nil {
		t.Fatal("在別人的 transaction 裡呼叫 Run 應回錯誤")
	}
}

func TestWithoutTxWritesOutsideTheCallersTransaction(t *testing.T) {
	f := setup(t)
	rollback := errors.New("rollback")
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		if _, err := f.db.Conn(db.WithoutTx(ctx)).Exec(ctx, `INSERT INTO public.writes (id) VALUES (7)`); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM public.writes WHERE id = 7`); n != 1 {
		t.Fatalf("WithoutTx 的寫入跟著外層 rollback：%d 列", n)
	}
}

func TestAStoredResultFoundOnRerunCarriesNoErrorFromTheFailedAttempt(t *testing.T) {
	f := setup(t)
	k := key()
	testdb.BetweenAttempts(t, f.db, "idempotency.store_requests", "40001", func() {
		if _, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(1, []byte("winner"), nil)); err != nil {
			t.Error(err)
		}
	})

	res, err := f.store.Run(context.Background(), k, hash("a"), codec{}, f.write(2, nil, errBusiness))

	if err != nil || !res.Replayed || string(res.Response) != "winner" {
		t.Fatalf("Run = %+v, %v；預期重播別人存下的結果、不附第一次的錯誤", res, err)
	}
}
