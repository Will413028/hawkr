//go:build integration

package run_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestALateRunOfADepartedBuyerIsCancelledBeforeItStarts(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	var buyer = idfixture.Buyer(7)
	id, err := run.Submitter{DB: d, Ledger: ledger(d, now), Jobs: &recordingJobs{}}.Submit(ctx, input(buyer, seedRequest(ctx, t, d, buyer), 5))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at) OVERRIDING SYSTEM VALUE VALUES ($1::bigint, ('00000000-0000-7000-800a-' || lpad(to_hex($1::int + 1000), 12, '0'))::uuid, 'CLOSED', '買家', now(), now(), now())`, buyer); err != nil {
		t.Fatal(err)
	}
	executed := 0
	disp := run.Dispatcher{Logger: slog.New(slog.DiscardHandler), DB: d, Ledger: ledger(d, now), Executors: turnOnly(funcExecutor(func(context.Context, store.ProcurementAgentRun) error { executed++; return nil }))}
	if err := disp.Run(ctx, run.RunArgs{RunID: id}); err != nil {
		t.Fatal(err)
	}
	if executed != 0 {
		t.Fatalf("已離開買家的 run 不該執行（不呼叫模型），執行了 %d 次", executed)
	}
	r, err := store.New(d.Conn(ctx)).GetRun(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if r.Status != run.StatusCancelled {
		t.Fatalf("晚建立的 run 要走到終態，狀態 %s", r.Status)
	}
	if n := used(ctx, t, d, buyer); n != 1 {
		t.Fatalf("取消不退額度，已用 %d", n)
	}
}
