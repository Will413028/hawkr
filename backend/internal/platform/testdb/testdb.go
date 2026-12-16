package testdb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/lockorder"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
)

const Image = "postgres:18-alpine"

const ExternalURLEnv = "HAWKR_TESTDB_URL"

const templateFormat = "2"

const sellerStoreIDSequenceStart int64 = 1_000_000_000_000

const testPoolConns = 10

const adminConnsPerTest = 3

func maxConnections() string {
	n := runtime.NumCPU()
	return strconv.Itoa(max(100, n*n*(testPoolConns+adminConnsPerTest)+50))
}

var dbSeq atomic.Int64

type Server struct {
	container *tcpostgres.PostgresContainer
	shared    bool
	adminURL  string

	mu        sync.Mutex
	templates map[string]*template
}

type template struct {
	once sync.Once
	err  error
}

type runFunc func(ctx context.Context, img string, opts ...testcontainers.ContainerCustomizer) (*tcpostgres.PostgresContainer, error)

func Start(ctx context.Context) (*Server, error) {
	return start(ctx, tcpostgres.Run, os.Getenv(ExternalURLEnv))
}

func start(ctx context.Context, run runFunc, externalURL string) (*Server, error) {
	if u := externalURL; u != "" {
		probe, err := pgx.Connect(ctx, u)
		if err != nil {
			return nil, fmt.Errorf("testdb：probe external Postgres：%w", err)
		}
		_ = probe.Close(ctx)
		return &Server{adminURL: u, templates: map[string]*template{}}, nil
	}
	srv, err := startOnce(ctx, run)
	if err != nil && !testcontainers.ReadConfig().RyukDisabled {
		srv, err = startOnce(ctx, run)
	}
	return srv, err
}

func startOnce(ctx context.Context, run runFunc) (*Server, error) {
	shared := !testcontainers.ReadConfig().RyukDisabled
	opts := []testcontainers.ContainerCustomizer{
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		testcontainers.WithCmdArgs("-c", "max_connections="+maxConnections()),
		testcontainers.WithLabels(map[string]string{"hawkr.testdb": "1"}),
		testcontainers.WithWaitStrategy(
			wait.ForAll(
				wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second),
				wait.ForListeningPort("5432/tcp"),
			),
		),
	}
	if shared {
		opts = append(opts, testcontainers.WithReuseByName("hawkr-testdb-"+testcontainers.SessionID()[:16]))
	}
	c, err := run(ctx, Image, opts...)
	if err != nil {
		return nil, fmt.Errorf("testdb：起 container：%w", err)
	}
	u, err := c.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		if !shared {
			_ = c.Terminate(context.Background())
		}
		return nil, fmt.Errorf("testdb：取得連線字串：%w", err)
	}
	probe, err := pgx.Connect(ctx, u)
	if err != nil {
		if !shared {
			_ = c.Terminate(context.Background())
		}
		return nil, fmt.Errorf("testdb：連到 container：%w", err)
	}
	_ = probe.Close(ctx)
	return &Server{container: c, shared: shared, adminURL: u, templates: map[string]*template{}}, nil
}

func (s *Server) Close() {
	if s.container != nil && !s.shared {
		_ = s.container.Terminate(context.Background())
	}
}

func Main(m *testing.M, s **Server) {
	srv, err := Start(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	*s = srv
	code := m.Run()
	srv.Close()
	os.Exit(code)
}

type Step struct {
	key   string
	err   error
	apply func(context.Context, *db.DB) error
}

func Migrations(mods ...migrate.Module) Step {
	h := sha256.New()
	hasSeller := false
	for _, m := range mods {
		if m.Name == "seller" {
			hasSeller = true
		}
		h.Write(fmt.Appendf(nil, "module %q\n", m.Name))
		err := fs.WalkDir(m.Dir, ".", func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() {
				return err
			}
			b, err := fs.ReadFile(m.Dir, p)
			if err != nil {
				return err
			}
			h.Write(fmt.Appendf(nil, "file %q %d\n", p, len(b)))
			h.Write(b)
			return nil
		})
		if err != nil {
			return Step{err: fmt.Errorf("testdb：讀取 %s 的 migration：%w", m.Name, err)}
		}
	}
	return Step{
		key: "migrate " + hex.EncodeToString(h.Sum(nil)),
		apply: func(ctx context.Context, d *db.DB) error {
			if err := migrate.Apply(ctx, d, mods); err != nil {
				return err
			}
			if hasSeller {
				query := fmt.Sprintf("ALTER SEQUENCE seller.stores_store_id_seq RESTART WITH %d", sellerStoreIDSequenceStart)
				if _, err := d.Pool().Exec(ctx, query); err != nil {
					return fmt.Errorf("testdb：移動 seller.stores identity sequence：%w", err)
				}
			}
			return nil
		},
	}
}

func Jobs() Step {
	return Step{key: "river " + riverVersion(), apply: jobs.Migrate}
}

func riverVersion() string {
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range bi.Deps {
			if dep.Path == "github.com/riverqueue/river" {
				return dep.Version + " " + dep.Sum
			}
		}
	}
	return "unknown"
}

func (s *Server) NewURL(t *testing.T, steps ...Step) string {
	t.Helper()
	ctx := context.Background()
	tpl, err := s.template(ctx, steps)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("t_%d_%d", os.Getpid(), dbSeq.Add(1))

	admin, err := pgx.Connect(ctx, s.adminURL)
	if err != nil {
		t.Fatalf("testdb：連到 admin database：%v", err)
	}
	defer func() {
		if err := admin.Close(ctx); err != nil {
			t.Errorf("testdb：關閉 admin database 連線：%v", err)
		}
	}()
	create := "CREATE DATABASE " + pgx.Identifier{name}.Sanitize()
	if tpl != "" {
		create += " TEMPLATE " + pgx.Identifier{tpl}.Sanitize()
	}
	if _, err := admin.Exec(ctx, create); err != nil {
		t.Fatalf("testdb：建立 database：%v", err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(ctx, s.adminURL)
		if err != nil {
			t.Errorf("testdb：清理時連到 admin database：%v", err)
			return
		}
		defer func() {
			if err := c.Close(ctx); err != nil {
				t.Errorf("testdb：關閉清理用連線：%v", err)
			}
		}()
		if _, err := c.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("testdb：刪除 database：%v", err)
		}
	})
	u, err := s.urlFor(name)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func (s *Server) NewDB(t *testing.T, steps ...Step) *db.DB {
	d, _ := s.NewDBWithChecker(t, steps...)
	return d
}

func (s *Server) NewDBWithChecker(t *testing.T, steps ...Step) (*db.DB, *lockorder.Checker) {
	t.Helper()
	return s.newDB(t, t.Error, steps...)
}

func (s *Server) newDB(t *testing.T, report func(...any), steps ...Step) (*db.DB, *lockorder.Checker) {
	t.Helper()
	chk := lockorder.NewChecker()
	t.Cleanup(func() {
		for _, err := range chk.Errors() {
			report(err)
		}
		for _, v := range chk.Violations() {
			report(v)
		}
	})
	d, err := db.Open(context.Background(), db.Config{URL: s.NewURL(t, steps...), MaxConns: testPoolConns, ConnectRetryBudget: 10 * time.Second, Tracer: chk})
	if err != nil {
		t.Fatalf("testdb：連到測試 database：%v", err)
	}
	t.Cleanup(d.Close)
	return d, chk
}

func (s *Server) urlFor(name string) (string, error) {
	u, err := url.Parse(s.adminURL)
	if err != nil {
		return "", fmt.Errorf("testdb：解析連線字串：%w", err)
	}
	u.Path = "/" + name
	return u.String(), nil
}

func TemplateName(steps ...Step) (string, error) {
	if len(steps) == 0 {
		return "", nil
	}
	keys := make([]string, len(steps))
	for i, st := range steps {
		if st.err != nil {
			return "", st.err
		}
		if st.apply == nil {
			return "", errors.New("testdb：Step 要用 Migrations 或 Jobs 建立")
		}
		keys[i] = st.key
	}
	sum := sha256.Sum256([]byte(templateFormat + "\n" + strings.Join(keys, "\n")))
	return "tpl_" + hex.EncodeToString(sum[:12]), nil
}

func (s *Server) template(ctx context.Context, steps []Step) (string, error) {
	name, err := TemplateName(steps...)
	if err != nil || name == "" {
		return name, err
	}
	s.mu.Lock()
	tp, ok := s.templates[name]
	if !ok {
		tp = &template{}
		s.templates[name] = tp
	}
	s.mu.Unlock()
	tp.once.Do(func() { tp.err = s.buildTemplate(ctx, name, steps) })
	return name, tp.err
}

func (s *Server) buildTemplate(ctx context.Context, name string, steps []Step) (err error) {
	admin, err := pgx.Connect(ctx, s.adminURL)
	if err != nil {
		return fmt.Errorf("testdb：連到 admin database：%w", err)
	}
	defer func() { err = errors.Join(err, admin.Close(context.WithoutCancel(ctx))) }()

	if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock(hashtextextended($1, 0))", name); err != nil {
		return fmt.Errorf("testdb：取得 template 的 advisory lock：%w", err)
	}

	var isTemplate bool
	switch err := admin.QueryRow(ctx, "SELECT datistemplate FROM pg_database WHERE datname = $1", name).Scan(&isTemplate); {
	case err == nil && isTemplate:
		return nil
	case err == nil:
		if _, err := admin.Exec(ctx, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			return fmt.Errorf("testdb：刪除沒建完的 template：%w", err)
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("testdb：查詢 template：%w", err)
	}

	ident := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		return fmt.Errorf("testdb：建立 template：%w", err)
	}
	u, err := s.urlFor(name)
	if err != nil {
		return err
	}
	d, err := db.Open(ctx, db.Config{URL: u, ConnectRetryBudget: 10 * time.Second})
	if err != nil {
		return fmt.Errorf("testdb：連到 template：%w", err)
	}
	for _, st := range steps {
		if err := st.apply(ctx, d); err != nil {
			d.Close()
			return fmt.Errorf("testdb：建立 template（%s）：%w", st.key, err)
		}
	}
	d.Close()
	if _, err := admin.Exec(ctx, "ALTER DATABASE "+ident+" WITH IS_TEMPLATE true ALLOW_CONNECTIONS false"); err != nil {
		return fmt.Errorf("testdb：標記 template：%w", err)
	}
	return nil
}

const StressEnv = "HAWKR_STRESS_TESTS"

func RequireStress(t *testing.T) {
	t.Helper()
	if os.Getenv(StressEnv) != "1" {
		t.Skipf("壓力測試；設 %s=1 才執行", StressEnv)
	}
}
