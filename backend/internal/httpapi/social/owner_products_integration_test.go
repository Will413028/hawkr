//go:build integration

package social

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/idempotency"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestOwnerWriteReplayFillsInTheProductThatWasMissingTheFirstTime(t *testing.T) {
	t.Parallel()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: idempotency.Schema, Dir: idempotency.Migrations()}))
	idem := idempotency.NewStore(idempotency.Deps{DB: d, Now: time.Now})
	products := &fakeProducts{err: errors.New("catalog down")}
	client := ownerClient(t, idem, products)
	requestID := uuidV4()

	first, err := client.CreatePost(t.Context(), createReq(requestID))
	if err != nil || first.Msg.GetPost().Product != nil {
		t.Fatalf("first = %v, %v", first, err)
	}
	products.err, products.cards = nil, map[ids.ProductID]ProductInfo{ids.From[ids.ProductID](uuid.UUID{15: 88}): {ID: ids.From[ids.ProductID](uuid.UUID{15: 88}), Currency: "TWD", Name: "茶"}}
	replay, err := client.CreatePost(t.Context(), createReq(requestID))
	if err != nil || replay.Msg.GetPost().GetId() != first.Msg.GetPost().GetId() || replay.Msg.GetPost().GetProduct().GetName() != "茶" {
		t.Fatalf("replay = %v, %v", replay, err)
	}
}
