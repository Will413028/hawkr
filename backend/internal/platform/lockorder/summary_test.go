package lockorder

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSummaryRecordsTheModulesATransactionTouches(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "summary.jsonl")
	c := NewChecker()
	c.summary = newSummaryWriter(path)
	conn := new(int)
	for range 2 {
		c.observe(conn, "begin")
		c.txs[conn].byTest = false
		c.txs[conn].begin = "internal/modules/ordering/x.go:1"
		c.observe(conn, "-- name: LockStore :one\nSELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE")
		c.observe(conn, "UPDATE river.river_job SET state = 'x'")
		c.observe(conn, "-- name: AddOrder :exec\nINSERT INTO ordering.orders (order_id) VALUES ($1)")
		c.observe(conn, "SELECT 1 FROM buyer.buyers")
		c.observe(conn, "commit")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("彙總有 %d 行，預期相同的交易只寫一行：%s", len(lines), data)
	}
	var got txSummary
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatal(err)
	}
	if got.Begin != "internal/modules/ordering/x.go:1" || got.Outcome != "commit" {
		t.Errorf("交易 = %q %q", got.Begin, got.Outcome)
	}
	if len(got.Locks) != 1 || got.Locks[0].Schema != "seller" || got.Locks[0].Statement != "LockStore" {
		t.Errorf("鎖 = %+v，預期只有 seller.stores", got.Locks)
	}
	if len(got.Inserts) != 1 || got.Inserts[0].Schema != "ordering" || got.Inserts[0].Statement != "AddOrder" {
		t.Errorf("新增 = %+v，預期只有 ordering.orders", got.Inserts)
	}
}

func TestSummaryIsOffWithoutAPath(t *testing.T) {
	t.Parallel()
	if w := newSummaryWriter(""); w != nil {
		t.Fatalf("沒有路徑時不該輸出彙總：%+v", w)
	}
}
