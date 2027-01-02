//go:build integration

package purge_test

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/im/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

type ownStores struct{}

func (ownStores) Store(_ context.Context, id ids.StoreID) (seller.Store, error) {
	return seller.Store{StoreID: id, AccountID: idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(1000)).UUID()))}, nil
}

type ownBuyers struct{}

func (ownBuyers) AccountIDByBuyerID(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
	return idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(2000)))), nil
}

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestEraseBatchCountsNothingWhenTheRerunFindsTheMessagesErased(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "im", Dir: im.Migrations()},
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
	))
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	exec := func(sql string, args ...any) {
		if _, err := d.Conn(ctx).Exec(ctx, sql, args...); err != nil {
			t.Error(err)
		}
	}
	conversation := uuid.NewV7()
	exec("INSERT INTO im.conversations (id, buyer_id, store_id, last_seq, last_message_at, created_at) VALUES ($1, '00000000-0000-7000-800b-000000000007', '00000000-0000-7000-800c-000000000008', 1, $2, $2)", conversation, now)
	exec("INSERT INTO im.messages (id, conversation_id, seq, sender_kind, request_id, message_type, content, created_at) VALUES ($1, $2, 1, 'BUYER', $3, 'TEXT', '哈囉', $4)", uuid.NewV7(), conversation, uuid.NewV7(), now)
	s := purge.New(purge.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return now }}), DB: d, Media: mediatest.NewFake(), Buyers: ownBuyers{}, Stores: ownStores{}, Parties: partyfixture.Each(ownBuyers{}.AccountIDByBuyerID, func(_ context.Context, id ids.StoreID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(1000)).UUID())), nil
	}), Now: func() time.Time { return now }})
	testdb.BetweenAttempts(t, d, "im.messages", "40001", func() {
		if n, err := s.EraseBatchForTest(ctx, model.PartyBuyer, idfixture.Buyer(7).UUID()); err != nil || n != 1 {
			t.Errorf("另一個 worker 應抹除這一則：%d %v", n, err)
		}
	})

	n, err := s.EraseBatchForTest(ctx, model.PartyBuyer, idfixture.Buyer(7).UUID())
	if err != nil {
		t.Fatal(err)
	}

	if n != 0 {
		t.Fatalf("提交的那一次沒有抹除任何訊息，回報 %d", n)
	}
}
