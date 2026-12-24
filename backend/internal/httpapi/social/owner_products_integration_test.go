//go:build integration

package social

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestOwnerWriteWhoseProductLookupFailsLeavesNoIdempotencyRow(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()}))
	idem := idempotency.NewStore(idempotency.Deps{DB: d, Now: time.Now})
	products := &fakeProducts{err: errors.New("catalog down")}
	client := ownerClient(t, idem, products)
	requestID := uuidV4()
	rows := func() (n int) {
		if err := d.Pool().QueryRow(context.Background(), "SELECT count(*) FROM idempotency.store_requests").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	_, err := client.CreatePost(t.Context(), createReq(requestID))

	if connect.CodeOf(err) != connect.CodeInternal || rows() != 0 {
		t.Fatalf("err = %v, idempotency rows = %d", err, rows())
	}
	products.err, products.cards = nil, map[uuid.UUID]ProductInfo{{15: 88}: {ID: uuid.UUID{15: 88}, Currency: "TWD", Name: "茶"}}
	resp, err := client.CreatePost(t.Context(), createReq(requestID))
	if err != nil || resp.Msg.GetPost().GetProduct().GetName() != "茶" || rows() != 1 {
		t.Fatalf("同一個 request_id 要能重做：%v, %v, rows = %d", resp, err, rows())
	}
}
