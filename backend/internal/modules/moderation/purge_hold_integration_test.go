//go:build integration

package moderation

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type purgeStop struct {
	f       *fixture
	storeID ids.StoreID
	key     int64
	unlock  func()
}

var purgeStopKeys atomic.Int64

type purgeHold struct {
	stops []*purgeStop
	done  chan struct{}
	n     int
	err   error
}

func (f *fixture) newPurgeStop(t *testing.T, storeID ids.StoreID) *purgeStop {
	t.Helper()
	ctx := context.Background()
	stop := &purgeStop{f: f, storeID: storeID, key: purgeStopKeys.Add(1)}
	f.exec(t, `CREATE OR REPLACE FUNCTION public.wait_for_test() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN PERFORM pg_advisory_xact_lock(TG_ARGV[0]::bigint); RETURN NEW; END $$`)
	conn, err := f.db.Pool().Acquire(ctx)
	must(t, err)
	_, err = conn.Exec(ctx, "SELECT pg_advisory_lock($1)", stop.key)
	must(t, err)
	held := true
	stop.unlock = func() {
		if !held {
			return
		}
		held = false
		_, err := conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", stop.key)
		conn.Release()
		if err != nil {
			t.Errorf("放行清理：%v", err)
		}
	}
	t.Cleanup(stop.unlock)
	return stop
}

func (f *fixture) stopPurgeAt(t *testing.T, column string, storeID ids.StoreID) *purgeStop {
	t.Helper()
	stop := f.newPurgeStop(t, storeID)
	f.exec(t, fmt.Sprintf(`CREATE TRIGGER "hold_purge_%s" BEFORE UPDATE ON seller.stores FOR EACH ROW
		WHEN (OLD.store_id = '%s' AND OLD.%s IS NULL AND NEW.%s IS NOT NULL) EXECUTE FUNCTION public.wait_for_test(%d)`, storeID, storeID, column, column, stop.key))
	return stop
}

func (f *fixture) startHeldPurge(t *testing.T, stops ...*purgeStop) *purgeHold {
	t.Helper()
	h := &purgeHold{stops: stops, done: make(chan struct{})}
	go func() {
		defer close(h.done)
		h.n, h.err = f.seller.PurgePII(context.Background())
	}()
	t.Cleanup(func() {
		for _, stop := range stops {
			stop.unlock()
		}
		<-h.done
	})
	h.waitStopped(t, stops[0])
	return h
}

func (h *purgeHold) waitStopped(t *testing.T, stop *purgeStop) {
	t.Helper()
	f := stop.f
	deadline := time.After(20 * time.Second)
	for f.countRows(t, `SELECT count(*) FROM pg_locks l JOIN pg_database d ON d.oid = l.database
		WHERE d.datname = current_database() AND l.locktype = 'advisory' AND l.objid = $1::bigint::oid AND NOT l.granted`, stop.key) == 0 {
		select {
		case <-h.done:
			t.Fatalf("清理沒有停在店家 %s（n=%d err=%v）", stop.storeID, h.n, h.err)
		case <-deadline:
			t.Fatal("清理沒有到達停住的位置")
		case <-time.After(20 * time.Millisecond):
		}
	}
	if f.countRows(t, "SELECT count(*) FROM (SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE SKIP LOCKED) s", stop.storeID) != 0 {
		t.Fatalf("清理停住時要鎖住店家 %s", stop.storeID)
	}
}

func (f *fixture) holdPurgeAtRetirement(t *testing.T, storeID ids.StoreID) *purgeHold {
	t.Helper()
	return f.startHeldPurge(t, f.stopPurgeAt(t, "retired_at", storeID))
}

func (f *fixture) holdPurgeAtHashExpiry(t *testing.T, storeID ids.StoreID) *purgeHold {
	t.Helper()
	stop := f.newPurgeStop(t, storeID)
	f.exec(t, fmt.Sprintf(`CREATE TRIGGER "hold_purge_%s" BEFORE DELETE ON seller.account_identity_hashes FOR EACH ROW
		WHEN (OLD.source_store_id = '%s') EXECUTE FUNCTION public.wait_for_test(%d)`, storeID, storeID, stop.key))
	return f.startHeldPurge(t, stop)
}

func (f *fixture) holdPurgeAtPIIPurge(t *testing.T, storeID ids.StoreID) *purgeHold {
	t.Helper()
	return f.startHeldPurge(t, f.stopPurgeAt(t, "pii_purged_at", storeID))
}

func (h *purgeHold) release(t *testing.T) {
	t.Helper()
	for _, stop := range h.stops {
		stop.unlock()
	}
	select {
	case <-h.done:
	case <-time.After(20 * time.Second):
		t.Fatal("清理沒有結束")
	}
	must(t, h.err)
}

func (f *fixture) waitBlocked(t *testing.T, done <-chan struct{}) bool {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case <-done:
			return false
		case <-deadline:
			t.Fatal("等不到被擋住，也等不到結束")
		case <-time.After(20 * time.Millisecond):
			if f.countRows(t, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND wait_event <> 'advisory'") > 0 {
				return true
			}
		}
	}
}
