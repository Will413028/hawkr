//go:build integration

package viewerkey_test

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/viewerkey"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fixture struct {
	db    *db.DB
	store *viewerkey.Store
	mu    sync.Mutex
	now   time.Time
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		db:  pg.NewDB(t, testdb.Migrations(migrate.Module{Name: viewerkey.Schema, Dir: viewerkey.Migrations()})),
		now: time.Date(2026, 10, 23, 15, 59, 0, 0, time.UTC),
	}
	f.store = viewerkey.NewStore(viewerkey.Deps{DB: f.db, Now: f.clock})
	return f
}

func (f *fixture) clock() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fixture) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func (f *fixture) key(t *testing.T) viewerkey.Key {
	t.Helper()
	k, err := f.store.Key(context.Background(), viewerkey.PurposePostView, "p1", viewerkey.Visitor{IP: "203.0.113.7", UserAgent: "Mozilla/5.0"})
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func (f *fixture) salts(t *testing.T) []string {
	t.Helper()
	var out []string
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT coalesce(array_agg(salt_day::text ORDER BY salt_day), '{}') FROM viewerkey.daily_salts`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestConcurrentFirstWritesConvergeOnOneSalt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	visitor := viewerkey.Visitor{AccountID: idfixture.Account(7)}
	var first, second viewerkey.Key
	written := make(chan struct{})
	release := make(chan struct{})
	firstDone := make(chan error, 1)
	secondDone := make(chan error, 1)
	var once sync.Once
	go func() {
		firstDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			var err error
			first, err = f.store.Key(ctx, viewerkey.PurposePostView, "p1", visitor)
			once.Do(func() { close(written) })
			<-release
			return err
		})
	}()
	<-written
	go func() {
		secondDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			var err error
			second, err = f.store.Key(ctx, viewerkey.PurposePostView, "p1", visitor)
			return err
		})
	}()
	deadline := time.Now().Add(10 * time.Second)
	for blocked := 0; blocked == 0; {
		if err := f.db.Pool().QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			close(release)
			t.Fatal("第二個寫入沒有等第一個的交易")
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	if err := <-firstDone; err != nil {
		t.Fatal(err)
	}
	if err := <-secondDone; err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Sum, second.Sum) {
		t.Fatal("並行的第一次寫入沒有收斂到同一把 salt")
	}
	if got := f.salts(t); len(got) != 1 {
		t.Fatalf("一天一把 salt：%v", got)
	}
}

func TestPurgeDropsSaltsBeforeTodayAndNeverRecreatesThem(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	first := f.key(t)
	if n, err := f.store.Purge(ctx); err != nil || n != 0 {
		t.Fatalf("今天的 salt 不刪：%d %v", n, err)
	}
	if !bytes.Equal(f.key(t).Sum, first.Sum) {
		t.Fatal("同一個台北日同一把 salt")
	}
	f.advance(2 * time.Minute)
	second := f.key(t)
	if second.Day.Equal(first.Day) || bytes.Equal(second.Sum, first.Sum) {
		t.Fatalf("換日換 salt：%v %v", first.Day, second.Day)
	}
	if got := f.salts(t); len(got) != 2 {
		t.Fatalf("清除前兩把：%v", got)
	}
	if n, err := f.store.Purge(ctx); err != nil || n != 1 {
		t.Fatalf("只刪早於今天的：%d %v", n, err)
	}
	f.key(t)
	if got := f.salts(t); len(got) != 1 || got[0] != "2026-10-24" {
		t.Fatalf("過期的 salt 刪掉後不再產生：%v", got)
	}
}
