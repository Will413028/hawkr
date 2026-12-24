package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/config"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

func devEnv(t *testing.T, extra map[string]string) map[string]string {
	t.Helper()
	return mergeEnv(baseRoleEnv(), map[string]string{"HAWKR_DEV": "1", "DEV_AUTH_KEY_FILE": writeDevKey(t)}, extra)
}

func TestServeConnectionsHaveLockAndStatementTimeouts(t *testing.T) {
	var got db.Config
	options := stubbedOptions(devEnv(t, nil))
	options.openDB = func(_ context.Context, c db.Config) (*db.DB, error) { got = c; return nil, errConfigAccepted }

	if _, err := buildServeApp(t.Context(), options); !errors.Is(err, errConfigAccepted) {
		t.Fatal(err)
	}

	if got.LockTimeout != 5*time.Second || got.StatementTimeout != 60*time.Second {
		t.Fatalf("lock = %s、statement = %s，預期 5s、1m0s", got.LockTimeout, got.StatementTimeout)
	}
}

func TestWorkerConnectionsLeaveTimeLimitsToTheJobs(t *testing.T) {
	var got db.Config
	options := stubbedOptions(devEnv(t, nil))
	options.openDB = func(_ context.Context, c db.Config) (*db.DB, error) { got = c; return nil, errConfigAccepted }

	if _, err := buildWorkerApp(t.Context(), options); !errors.Is(err, errConfigAccepted) {
		t.Fatal(err)
	}

	if got.LockTimeout != 0 || got.StatementTimeout != time.Hour || got.MaxConns != 17 {
		t.Fatalf("lock = %s、statement = %s、連線 = %d，預期不設、1h0m0s、17", got.LockTimeout, got.StatementTimeout, got.MaxConns)
	}
}

func TestWorkerRefusesAPoolSmallerThanItNeeds(t *testing.T) {
	_, err := buildWorkerApp(t.Context(), stubbedOptions(devEnv(t, map[string]string{"DB_MAX_CONNS": "16"})))
	if err == nil || !strings.Contains(err.Error(), "DB_MAX_CONNS=16") {
		t.Fatalf("err = %v，預期連線池小於 12 個併發槽加 River 的 5 條時啟動失敗", err)
	}
	if _, err := buildWorkerApp(t.Context(), stubbedOptions(devEnv(t, map[string]string{"DB_MAX_CONNS": "17"}))); !errors.Is(err, errConfigAccepted) {
		t.Fatalf("剛好夠用時要能啟動：%v", err)
	}
}

func TestMigrateAndOperatorCommandsHaveNoTimeouts(t *testing.T) {
	c := dbConfig(config.FromMap(map[string]string{"DATABASE_URL": "postgres://x"}))
	if c.LockTimeout != 0 || c.StatementTimeout != 0 {
		t.Fatalf("lock = %s、statement = %s，migration 可以跑很久，預期都不設", c.LockTimeout, c.StatementTimeout)
	}
}
