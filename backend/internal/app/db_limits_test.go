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

func TestWorkerJobsAndRiverUseSeparateConnectionLimits(t *testing.T) {
	work, coordinator, err := workerDBConfigs(config.FromMap(map[string]string{"DATABASE_URL": "postgres://x"}), map[string]int{"a": 10, "b": 2})
	if err != nil {
		t.Fatal(err)
	}
	if work.MaxConns != 12 || work.LockTimeout != 5*time.Second || work.StatementTimeout != 60*time.Second {
		t.Fatalf("job 的連線池 = %+v，預期 12 條、5s、1m0s", work)
	}
	if coordinator.MaxConns != riverMaxConns || coordinator.LockTimeout != 0 || coordinator.StatementTimeout != 0 {
		t.Fatalf("River 的連線池 = %+v，預期 %d 條而且沒有逾時：逾時會讓索引重建留下殘檔", coordinator, riverMaxConns)
	}
}

func TestWorkerOpensOnePoolForJobsAndOneForRiver(t *testing.T) {
	var opened []db.Config
	options := stubbedOptions(devEnv(t, nil))
	options.openDB = func(_ context.Context, c db.Config) (*db.DB, error) {
		opened = append(opened, c)
		if len(opened) == 2 {
			return nil, errConfigAccepted
		}
		return nil, nil
	}

	if _, err := buildWorkerApp(t.Context(), options); !errors.Is(err, errConfigAccepted) {
		t.Fatal(err)
	}

	if len(opened) != 2 || opened[0].LockTimeout != servingLockTimeout || opened[1].LockTimeout != 0 {
		t.Fatalf("開的連線池 = %+v", opened)
	}
}

func TestWorkerRefusesAPoolSmallerThanItsSlots(t *testing.T) {
	_, err := buildWorkerApp(t.Context(), stubbedOptions(devEnv(t, map[string]string{"DB_MAX_CONNS": "11"})))
	if err == nil || !strings.Contains(err.Error(), "DB_MAX_CONNS=11") {
		t.Fatalf("err = %v，預期連線池小於 12 個併發槽時啟動失敗", err)
	}
	if _, err := buildWorkerApp(t.Context(), stubbedOptions(devEnv(t, map[string]string{"DB_MAX_CONNS": "12"}))); !errors.Is(err, errConfigAccepted) {
		t.Fatalf("剛好等於併發槽數時要能啟動：%v", err)
	}
}

func TestMigrateAndOperatorCommandsHaveNoTimeouts(t *testing.T) {
	c := dbConfig(config.FromMap(map[string]string{"DATABASE_URL": "postgres://x"}))
	if c.LockTimeout != 0 || c.StatementTimeout != 0 {
		t.Fatalf("lock = %s、statement = %s，migration 可以跑很久，預期都不設", c.LockTimeout, c.StatementTimeout)
	}
}
