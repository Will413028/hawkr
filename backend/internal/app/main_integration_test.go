//go:build integration

package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/revalidate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func migratedURL(t *testing.T) string {
	t.Helper()
	return pg.NewURL(t, testdb.Jobs(), testdb.Migrations(migrations()...))
}

func TestMigrateIsRepeatableAgainstARealDatabase(t *testing.T) {
	t.Setenv("DATABASE_URL", pg.NewURL(t))

	if err := run(context.Background(), []string{"migrate"}); err != nil {
		t.Fatalf("migrate：%v", err)
	}
	if err := run(context.Background(), []string{"migrate"}); err != nil {
		t.Fatalf("第二次 migrate：%v", err)
	}
}

func TestEveryModuleStaysInsideItsOwnSchema(t *testing.T) {
	for _, m := range migrations() {
		t.Run(m.Name, func(t *testing.T) {
			d := pg.NewDB(t)
			if err := migrate.Apply(context.Background(), d, []migrate.Module{m}); err != nil {
				t.Fatalf("單獨套用 %s 的 migration 失敗（是否參照了別的模組？）：%v", m.Name, err)
			}
			if err := migrate.HasOwnSchema(context.Background(), d, m.Name); err != nil {
				t.Fatal(err)
			}
			foreign, err := migrate.ForeignObjects(context.Background(), d, m.Name)
			if err != nil {
				t.Fatal(err)
			}
			for _, o := range foreign {
				t.Errorf("%s 的 migration 在自己的 schema 以外建立了 %s", m.Name, o)
			}
		})
	}
}

func TestSchemaFileMatchesMigrations(t *testing.T) {
	ctx := context.Background()
	for _, m := range migrations() {
		t.Run(m.Name, func(t *testing.T) {
			fromMigrations := pg.NewDB(t)
			if err := migrate.Apply(ctx, fromMigrations, []migrate.Module{m}); err != nil {
				t.Fatal(err)
			}
			fromSchema := pg.NewDB(t)
			if err := migrate.InstallExtensions(ctx, fromSchema); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"schema.sql", "objects.sql"} {
				sql, err := os.ReadFile(filepath.Join("..", "..", sourceDir(m.Name), "db", name))
				if name == "objects.sql" && os.IsNotExist(err) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				if _, err := fromSchema.Pool().Exec(ctx, string(sql)); err != nil {
					t.Fatalf("%s 無法套用：%v", name, err)
				}
			}
			foreign, err := migrate.ForeignObjects(ctx, fromSchema, m.Name)
			if err != nil {
				t.Fatal(err)
			}
			for _, o := range foreign {
				t.Errorf("%s 的 schema.sql 或 objects.sql 在自己的 schema 以外建立了 %s", m.Name, o)
			}
			want, err := migrate.DescribeSchema(ctx, fromSchema, m.Name)
			if err != nil {
				t.Fatal(err)
			}
			got, err := migrate.DescribeSchema(ctx, fromMigrations, m.Name)
			if err != nil {
				t.Fatal(err)
			}
			if want == "" {
				t.Fatal("schema.sql 沒有建立任何東西，比對沒有意義")
			}
			broken, err := migrate.FunctionsBreakingRule6(ctx, fromMigrations, m.Name)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range broken {
				t.Errorf("%s.%s（單體規則 6：函式一律 BEGIN ATOMIC、回傳型別不用表的整列）", m.Name, f)
			}
			if got != want {
				t.Errorf("migrations 與 schema.sql＋objects.sql 不一致；改完 schema.sql 要在模組的 db/ 跑 atlas migrate diff，改 objects.sql 要以 atlas migrate new 手寫 migration。\nschema.sql＋objects.sql：\n%s\n\nmigrations：\n%s", want, got)
			}
		})
	}
}

func TestPubContractsMatchMigrations(t *testing.T) {
	ctx := context.Background()
	checked := 0
	for _, m := range migrations() {
		path := filepath.Join("..", "..", sourceDir(m.Name), "db", "pub.sql")
		contract, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		checked++
		t.Run(m.Name, func(t *testing.T) {
			fromMigrations := pg.NewDB(t)
			if err := migrate.Apply(ctx, fromMigrations, []migrate.Module{m}); err != nil {
				t.Fatal(err)
			}
			fromContract := pg.NewDB(t)
			if _, err := fromContract.Pool().Exec(ctx, string(contract)); err != nil {
				t.Fatalf("pub.sql 無法套用：%v", err)
			}
			want, err := migrate.DescribePub(ctx, fromContract, m.Name)
			if err != nil {
				t.Fatal(err)
			}
			got, err := migrate.DescribePub(ctx, fromMigrations, m.Name)
			if err != nil {
				t.Fatal(err)
			}
			if want == "" {
				t.Fatal("pub.sql 沒有宣告任何 pub_*，比對沒有意義")
			}
			if got != want {
				t.Errorf("%s 的 pub.sql 與 migration 套用後的 pub_* 不一致；改 pub_* 時同一次變更內更新 pub.sql 與所有消費端。\npub.sql：\n%s\n\nmigrations：\n%s", m.Name, want, got)
			}
		})
	}
	if checked == 0 {
		t.Fatal("沒有任何模組有 pub.sql（seller 發布 pub_exposable_stores），檢查範圍不對")
	}
}

func TestWorkerRunsQueuedJobs(t *testing.T) {
	got := make(chan []string, 1)
	website := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var body revalidate.Args
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		got <- body.Tags
	}))
	defer website.Close()

	url := migratedURL(t)
	t.Setenv("DATABASE_URL", url)
	t.Setenv("WEB_REVALIDATE_BASE_URL", website.URL)
	t.Setenv("WEB_REVALIDATE_SECRET", "test")
	t.Setenv("KYC_HASH_KEYS", "test1:dGVzdC1reWMtaGFzaC1obWFjLWtleS0wMDAwMDAwMDE=")
	t.Setenv("SMS_SENDER", "log")
	t.Setenv("RABBITMQ_URL", "amqp://guest:guest@127.0.0.1:1/")
	setMediaEnv(t, "dev1:ZGV2LW9ubHktbWVkaWEta2VrLTAwMDAwMDAwMDAwMDA=")
	t.Setenv("ORDER_SERVICE_ADDR", "127.0.0.1:1")
	t.Setenv("INVOICE_SERVICE_ADDR", "127.0.0.1:1")
	t.Setenv("DEV_AUTH_KEY_FILE", writeDevKey(t))
	t.Setenv("MEDIA_ORIGIN", "http://localhost:8787")
	ctx := context.Background()

	d, err := db.Open(ctx, db.Config{URL: url, ConnectRetryBudget: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	postID := uuid.MustParse("01998a3c-7d2e-7b10-8c4f-3a5e6d7f8091")
	if err := jc.Enqueue(ctx, revalidate.Args{Tags: []string{revalidate.PostTag(postID)}}, nil); err != nil {
		t.Fatal(err)
	}

	workerCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- run(workerCtx, []string{"worker"}) }()
	select {
	case tags := <-got:
		if len(tags) != 1 || tags[0] != revalidate.PostTag(postID) {
			t.Errorf("tags = %v", tags)
		}
	case err := <-done:
		t.Fatalf("worker 提早結束：%v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("30 秒內 worker 沒有執行 job")
	}
	stop()
	if err := <-done; err != nil {
		t.Fatalf("worker 停止時回傳 %v", err)
	}
}

var platformDirs = map[string]string{inbox.Schema: "internal/platform/inbox", idempotency.Schema: "internal/platform/idempotency", adminaudit.Schema: "internal/platform/adminaudit", bizcalendar.Schema: "internal/platform/bizcalendar", preservation.Schema: "internal/platform/preservation", contentmatch.Schema: "internal/platform/contentmatch"}

func sourceDir(name string) string {
	if dir, ok := platformDirs[name]; ok {
		return dir
	}
	return "internal/modules/" + name
}
