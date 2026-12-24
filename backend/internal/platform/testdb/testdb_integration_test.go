//go:build integration

package testdb_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func atlasModule(name string, files map[string]string) migrate.Module {
	names := make([]string, 0, len(files))
	fsys := fstest.MapFS{}
	for n, body := range files {
		names = append(names, n)
		fsys[n] = &fstest.MapFile{Data: []byte(body)}
	}
	sort.Strings(names)
	running := sha256.New()
	hashes := make([]string, len(names))
	for i, n := range names {
		running.Write([]byte(n))
		running.Write([]byte(files[n]))
		hashes[i] = base64.StdEncoding.EncodeToString(running.Sum(nil))
	}
	total := sha256.New()
	for i, n := range names {
		total.Write([]byte(n))
		total.Write([]byte(hashes[i]))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "h1:%s\n", base64.StdEncoding.EncodeToString(total.Sum(nil)))
	for i, n := range names {
		fmt.Fprintf(&b, "%s h1:%s\n", n, hashes[i])
	}
	fsys["atlas.sum"] = &fstest.MapFile{Data: []byte(b.String())}
	return migrate.Module{Name: name, Dir: fsys}
}

const (
	v1 = "CREATE SCHEMA shop;\nCREATE TABLE shop.items (id bigint PRIMARY KEY);"
	v2 = "ALTER TABLE shop.items ADD COLUMN name text NOT NULL DEFAULT '';"
)

func count(t *testing.T, d *db.DB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestEachDatabaseIsAnIsolatedCopyOfTheTemplate(t *testing.T) {
	t.Parallel()
	step := testdb.Migrations(atlasModule("shop", map[string]string{"001_init.sql": v1}))
	a, b := pg.NewDB(t, step), pg.NewDB(t, step)
	if _, err := a.Pool().Exec(context.Background(), "INSERT INTO shop.items (id) VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, b, "SELECT count(*) FROM shop.items"); n != 0 {
		t.Fatalf("另一份 database 看到了 %d 列", n)
	}
	if n := count(t, b, "SELECT count(*) FROM platform.schema_migrations WHERE module = 'shop'"); n != 1 {
		t.Fatalf("複本的 migration 紀錄 = %d 列，預期 1", n)
	}
	name, err := testdb.TemplateName(step)
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, a, "SELECT count(*) FROM pg_database WHERE datname = $1 AND datistemplate AND NOT datallowconn", name); n != 1 {
		t.Fatalf("template %s 沒有標成只能複製、不能連線", name)
	}
}

func TestChangedMigrationsBuildANewTemplate(t *testing.T) {
	t.Parallel()
	const tables = "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'shop' AND table_name = $1 AND column_name = $2"
	if n := count(t, pg.NewDB(t, testdb.Migrations(atlasModule("shop", map[string]string{"001_init.sql": v1}))), tables, "items", "id"); n != 1 {
		t.Fatal("原本的 migration 應該有 shop.items")
	}
	edited := strings.Replace(v1, "shop.items", "shop.itemz", 1)
	if n := count(t, pg.NewDB(t, testdb.Migrations(atlasModule("shop", map[string]string{"001_init.sql": edited}))), tables, "itemz", "id"); n != 1 {
		t.Fatal("改過內容的 migration 拿到了舊的 template")
	}
	added := testdb.Migrations(atlasModule("shop", map[string]string{"001_init.sql": v1, "002_add_name.sql": v2}))
	if n := count(t, pg.NewDB(t, added), tables, "items", "name"); n != 1 {
		t.Fatal("多一個檔案的 migration 拿到了舊的 template")
	}
}

func TestConcurrentFirstUseBuildsTheTemplateOnce(t *testing.T) {
	t.Parallel()
	step := testdb.Migrations(atlasModule("shop", map[string]string{"001_init.sql": v1, "002_add_name.sql": v2, "003_more.sql": "CREATE TABLE shop.more (id int);"}))
	for i := range 8 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			d := pg.NewDB(t, step)
			if n := count(t, d, "SELECT count(*) FROM platform.schema_migrations WHERE module = 'shop'"); n != 3 {
				t.Fatalf("migration 紀錄 = %d 列，預期 3", n)
			}
		})
	}
}

func TestNoStepsGivesAnEmptyDatabase(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t)
	if n := count(t, d, "SELECT count(*) FROM pg_namespace WHERE nspname IN ('platform', 'river', 'shop')"); n != 0 {
		t.Fatalf("空的 database 有 %d 個 schema", n)
	}
}

func TestTemplateBuildAcrossProcessesIsSerializedByAdvisoryLock(t *testing.T) {
	t.Parallel()
	step := testdb.Migrations(atlasModule("shop", map[string]string{"001_init.sql": v1, "002_add_name.sql": v2, "003_cross.sql": fmt.Sprintf("CREATE TABLE shop.cross_process_%d (id int);", time.Now().UnixNano())}))
	for i := range 6 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			d := pg.Peer().NewDB(t, step)
			if n := count(t, d, "SELECT count(*) FROM platform.schema_migrations WHERE module = 'shop'"); n != 3 {
				t.Fatalf("migration 紀錄 = %d 列，預期 3", n)
			}
		})
	}
	t.Cleanup(func() {
		name, err := testdb.TemplateName(step)
		if err != nil {
			t.Error(err)
			return
		}
		conn, err := pgx.Connect(context.Background(), pg.AdminURL())
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close(context.Background()) }()
		var n int
		if err := conn.QueryRow(context.Background(), "SELECT count(*) FROM pg_database WHERE datname = $1 AND datistemplate", name).Scan(&n); err != nil || n != 1 {
			t.Errorf("template 應該恰好一個且已標記：n=%d err=%v", n, err)
		}
	})
}

func TestHalfBuiltTemplateIsRebuilt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	step := testdb.Migrations(atlasModule("shop", map[string]string{"001_init.sql": v1, "002_half.sql": fmt.Sprintf("CREATE TABLE shop.half_%d (id int);", time.Now().UnixNano())}))
	name, err := testdb.TemplateName(step)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, pg.AdminURL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	d := pg.Peer().NewDB(t, step)
	if n := count(t, d, "SELECT count(*) FROM platform.schema_migrations WHERE module = 'shop'"); n != 2 {
		t.Fatalf("重建後的 migration 紀錄 = %d 列，預期 2", n)
	}
	var isTemplate bool
	if err := conn.QueryRow(ctx, "SELECT datistemplate FROM pg_database WHERE datname = $1", name).Scan(&isTemplate); err != nil || !isTemplate {
		t.Fatalf("重建後應該是 template：%v %v", isTemplate, err)
	}
}

func TestStartRetriesOnceWhenTheSharedContainerVanishes(t *testing.T) {
	ctx := context.Background()
	calls := 0
	srv, err := testdb.StartWith(ctx, func(ctx context.Context, img string, opts ...testcontainers.ContainerCustomizer) (*tcpostgres.PostgresContainer, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("container 已被 Ryuk 回收")
		}
		return testdb.RealRun(ctx, img, opts...)
	})
	if err != nil || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
	srv.Close()

	calls = 0
	_, err = testdb.StartWith(ctx, func(context.Context, string, ...testcontainers.ContainerCustomizer) (*tcpostgres.PostgresContainer, error) {
		calls++
		return nil, errors.New("docker 壞了")
	})
	if err == nil || calls != 2 {
		t.Fatalf("兩次都失敗應該回錯誤且只試兩次：calls=%d err=%v", calls, err)
	}
}

func TestNewDBReportsATransactionThatLocksALowerModuleAfterAHigherOne(t *testing.T) {
	t.Parallel()
	var got []string
	t.Run("transactions", func(t *testing.T) {
		d := pg.NewDBReporting(t, func(args ...any) { got = append(got, fmt.Sprint(args...)) })
		ctx := context.Background()
		for _, sql := range []string{
			"CREATE SCHEMA identity",
			"CREATE SCHEMA seller",
			"CREATE TABLE identity.accounts (id int PRIMARY KEY, n int NOT NULL DEFAULT 0)",
			"CREATE TABLE seller.stores (id int PRIMARY KEY, n int NOT NULL DEFAULT 0)",
			"INSERT INTO identity.accounts (id) VALUES (1)",
			"INSERT INTO seller.stores (id) VALUES (1)",
		} {
			if _, err := d.Conn(ctx).Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
		}
		run := func(first, second string) {
			t.Helper()
			err := d.InTx(ctx, func(ctx context.Context) error {
				if _, err := d.Conn(ctx).Exec(ctx, first); err != nil {
					return err
				}
				_, err := d.Conn(ctx).Exec(ctx, second)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		run("SELECT 1 FROM identity.accounts WHERE id = 1 FOR UPDATE", "UPDATE seller.stores SET n = n + 1 WHERE id = 1")
		run("SELECT 1 FROM seller.stores WHERE id = 1 FOR UPDATE", "UPDATE identity.accounts SET n = n + 1 WHERE id = 1")
	})
	if len(got) != 1 {
		t.Fatalf("reports = %q，預期只有倒序的那一個 transaction", got)
	}
	if !strings.Contains(got[0], "先鎖 seller.stores（FOR UPDATE") || !strings.Contains(got[0], "再等 identity.accounts（UPDATE") {
		t.Fatalf("report = %q", got[0])
	}
}

func TestNewDBReportsADeadlockThatTheRetryHides(t *testing.T) {
	t.Parallel()
	var got []string
	t.Run("deadlock", func(t *testing.T) {
		d := pg.NewDBReporting(t, func(args ...any) { got = append(got, fmt.Sprint(args...)) })
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if _, err := d.Conn(ctx).Exec(ctx, "CREATE TABLE public.pairs (id int PRIMARY KEY, n int NOT NULL); INSERT INTO public.pairs VALUES (1, 0), (2, 0)"); err != nil {
			t.Fatal(err)
		}
		held := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
		done := make(chan error, 2)
		for i, order := range [2][2]int{{1, 2}, {2, 1}} {
			first := true
			go func() {
				done <- d.InTx(ctx, func(ctx context.Context) error {
					if _, err := d.Conn(ctx).Exec(ctx, "UPDATE public.pairs SET n = n + 1 WHERE id = $1", order[0]); err != nil {
						return err
					}
					if first {
						first = false
						close(held[i])
					}
					select {
					case <-held[1-i]:
					case <-ctx.Done():
						return ctx.Err()
					}
					_, err := d.Conn(ctx).Exec(ctx, "UPDATE public.pairs SET n = n + 1 WHERE id = $1", order[1])
					return err
				})
			}()
		}
		for range 2 {
			if err := <-done; err != nil {
				t.Errorf("重試後兩邊都要成功：%v", err)
			}
		}
	})
	if len(got) == 0 || !strings.Contains(got[0], "發生死結") {
		t.Fatalf("reports = %q，預期報出死結", got)
	}
}
