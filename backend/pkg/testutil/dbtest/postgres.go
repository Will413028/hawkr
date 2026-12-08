package dbtest

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	image = "postgres:16-alpine"

	adminDB = "postgres"

	pgUser     = "test"
	pgPassword = "test"

	startupTimeout = 90 * time.Second
)

type Config struct {
	TemplateDB string

	MigrationsDir string
}

type Postgres struct {
	cfg Config

	mu        sync.Mutex
	instances map[string]*instance

	seq atomic.Int64
}

type instance struct {
	container *tcpostgres.PostgresContainer
	host      string
	port      string
	err       error
}

func New(cfg Config) *Postgres {
	return &Postgres{cfg: cfg, instances: map[string]*instance{}}
}

type DB struct {
	DSN string

	Host     string
	Port     string
	Name     string
	User     string
	Password string
}

func (p *Postgres) Clone(ctx context.Context, t *testing.T, excludeMigrations ...string) (DB, func()) {
	t.Helper()

	exclude := append([]string(nil), excludeMigrations...)
	sort.Strings(exclude)

	inst := p.start(ctx, t, exclude)
	name := fmt.Sprintf("test_%d", p.seq.Add(1))

	admin, err := pgx.Connect(ctx, p.dsn(inst, adminDB))
	if err != nil {
		t.Fatalf("connect to %s to clone the template database: %v", adminDB, err)
	}
	_, execErr := admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s",
		pgx.Identifier{name}.Sanitize(), pgx.Identifier{p.cfg.TemplateDB}.Sanitize()))
	closeErr := admin.Close(ctx)
	if execErr != nil {
		t.Fatalf("clone the migrated template database: %v", execErr)
	}
	if closeErr != nil {
		t.Fatalf("close the admin connection: %v", closeErr)
	}

	db := DB{
		DSN:      p.dsn(inst, name),
		Host:     inst.host,
		Port:     inst.port,
		Name:     name,
		User:     pgUser,
		Password: pgPassword,
	}

	drop := func() {
		dropCtx := context.Background()
		admin, err := pgx.Connect(dropCtx, p.dsn(inst, adminDB))
		if err != nil {
			t.Logf("drop %s: connect: %v", name, err)
			return
		}
		defer func() { _ = admin.Close(dropCtx) }()
		if _, err := admin.Exec(dropCtx, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)",
			pgx.Identifier{name}.Sanitize())); err != nil {
			t.Logf("drop %s: %v", name, err)
		}
	}
	return db, drop
}

func (p *Postgres) Close() {
	p.mu.Lock()
	live := make([]*tcpostgres.PostgresContainer, 0, len(p.instances))
	for _, inst := range p.instances {
		if inst.container != nil {
			live = append(live, inst.container)
		}
	}
	p.mu.Unlock()

	for _, c := range live {
		_ = c.Terminate(context.Background())
	}
}

func RunTests(m *testing.M, p *Postgres) {
	code := m.Run()
	p.Close()
	os.Exit(code)
}

func (p *Postgres) start(ctx context.Context, t *testing.T, exclude []string) *instance {
	t.Helper()

	key := strings.Join(exclude, "\x00")

	p.mu.Lock()
	defer p.mu.Unlock()
	if inst, ok := p.instances[key]; ok {
		if inst.err != nil {
			t.Fatalf("shared postgres container is unavailable: %v", inst.err)
		}
		return inst
	}

	scripts := p.scripts(t, exclude)

	var container *tcpostgres.PostgresContainer
	var startErr error
	for attempt := 1; attempt <= 2; attempt++ {
		container, startErr = runPostgres(ctx, p.cfg.TemplateDB, scripts)
		if startErr == nil {
			break
		}
		t.Logf("postgres container start attempt %d/2 failed: %v", attempt, startErr)
		if container != nil {
			_ = container.Terminate(ctx)
			container = nil
		}
	}

	inst := &instance{container: container, err: startErr}
	p.instances[key] = inst
	if startErr != nil {
		t.Fatalf("start shared postgres container: %v", startErr)
	}

	host, err := container.Host(ctx)
	if err != nil {
		inst.err = err
		t.Fatalf("read the container host: %v", err)
	}
	port, err := container.MappedPort(ctx, "5432/tcp")
	if err != nil {
		inst.err = err
		t.Fatalf("read the container port: %v", err)
	}

	inst.host = host
	inst.port = port.Port()
	return inst
}

func (p *Postgres) scripts(t *testing.T, exclude []string) []string {
	t.Helper()

	skip := make(map[string]bool, len(exclude))
	for _, name := range exclude {
		skip[name] = true
	}

	migDir, err := filepath.Abs(p.cfg.MigrationsDir)
	if err != nil {
		t.Fatalf("resolve %s: %v", p.cfg.MigrationsDir, err)
	}
	entries, err := os.ReadDir(migDir)
	if err != nil {
		t.Fatalf("read %s: %v", migDir, err)
	}
	var scripts []string
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".sql" && !skip[e.Name()] {
			scripts = append(scripts, filepath.Join(migDir, e.Name()))
		}
	}
	sort.Strings(scripts)
	if len(scripts) == 0 {
		t.Fatalf("no migration scripts found in %s", migDir)
	}
	return scripts
}

func runPostgres(ctx context.Context, templateDB string, scripts []string) (*tcpostgres.PostgresContainer, error) {
	return tcpostgres.Run(ctx, image,
		tcpostgres.WithDatabase(templateDB),
		tcpostgres.WithUsername(pgUser),
		tcpostgres.WithPassword(pgPassword),
		tcpostgres.WithInitScripts(scripts...),
		testcontainers.WithWaitStrategy(
			wait.ForAll(
				wait.ForLog("database system is ready to accept connections").
					WithOccurrence(2).
					WithStartupTimeout(startupTimeout),
				wait.ForListeningPort("5432/tcp"),
			),
		),
	)
}

func (p *Postgres) dsn(inst *instance, database string) string {
	return fmt.Sprintf("postgres://%s:%s@%s/%s?sslmode=disable",
		pgUser, pgPassword, net.JoinHostPort(inst.host, inst.port), database)
}
