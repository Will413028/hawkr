//go:build integration

package procurement

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

func TestSubmitAnswerTakesOnlyTheBuyersOwnAddress(t *testing.T) {
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: "media", Dir: media.Migrations()},
		migrate.Module{Name: "preservation", Dir: preservation.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "procurement", Dir: Migrations()},
	))
	const mine, other = int64(61), int64(62)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO buyer.buyers (buyer_id, account_id, display_name, created_at, updated_at)
		OVERRIDING SYSTEM VALUE SELECT g, 1000 + g, 'b', now(), now() FROM unnest($1::bigint[]) AS g`, []int64{mine, other}); err != nil {
		t.Fatal(err)
	}
	address := func(owner int64) (addressID int64) {
		if err := d.Pool().QueryRow(ctx, `INSERT INTO buyer.shipping_addresses (buyer_id, receiver_name, receiver_phone, region_code, postal_code,
			administrative_area, locality, address_line1, is_default, created_at, updated_at)
			VALUES ($1, '收件人甲', '0912345678', 'TW', '110', '63000', '63000020', '秘密路一段99號', false, $2, $2) RETURNING address_id`, owner, epoch).Scan(&addressID); err != nil {
			t.Fatal(err)
		}
		return addressID
	}
	own, theirs := address(mine), address(other)

	buyerID := mine
	request, revision := id(), id()
	q := store.New(d.Pool())
	if err := q.InsertRequest(ctx, store.InsertRequestParams{ID: request, BuyerID: &buyerID, Now: epoch}); err != nil {
		t.Fatal(err)
	}
	if n, err := q.InsertRevision(ctx, store.InsertRevisionParams{ID: revision, RequestID: request, BuyerID: &buyerID, RevisionNo: 1, Item: ptr("外套"), Now: epoch}); err != nil || n != 1 {
		t.Fatalf("InsertRevision n=%d err=%v", n, err)
	}
	if err := q.InsertConversation(ctx, store.InsertConversationParams{ID: id(), BuyerID: mine, RequestID: request, Now: epoch}); err != nil {
		t.Fatal(err)
	}
	m := New(Deps{
		DB: d, Now: func() time.Time { return epoch }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Jobs: &fakeJobs{}, Events: events.NewBus(),
		Addresses: buyer.New(buyer.Deps{DB: d, Now: time.Now, Events: events.NewBus()}),
	})
	answer := func(addressID int64) error {
		_, err := m.SubmitAnswer(ctx, SubmitAnswerInput{
			BuyerID: mine, RequestID: request, Slot: "DELIVERY_ADDRESS", AddressID: addressID,
			ExpectedRevisionID: revision, ClientRequestID: uuid.NewV4(), Locale: uitext.ZhTW,
		})
		return err
	}
	for name, addressID := range map[string]int64{"別人的": theirs, "不存在的": theirs + 100} {
		if err := answer(addressID); apperr.KindOf(err) != apperr.KindNotFound {
			t.Fatalf("%s地址 = %v，要 NOT_FOUND", name, err)
		}
	}
	if n := count(ctx, t, d, "request_ship_tos", "true"); n != 0 {
		t.Fatalf("被拒絕的回答寫了 %d 列快照", n)
	}
	if err := answer(own); err != nil {
		t.Fatal(err)
	}
	if n := count(ctx, t, d, "request_ship_tos", "request_id = $1 AND receiver_name = '收件人甲'", request); n != 1 {
		t.Fatalf("本人的地址要寫一列快照，實際 %d", n)
	}
}

func TestGetSnapshotReturnsTheQuestionStillWaitingForAnAnswer(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	const mine = int64(71)
	buyerID := int64(mine)
	request, revision, conversation := id(), id(), id()
	q := store.New(d.Pool())
	if err := q.InsertRequest(ctx, store.InsertRequestParams{ID: request, BuyerID: &buyerID, Now: epoch}); err != nil {
		t.Fatal(err)
	}
	if n, err := q.InsertRevision(ctx, store.InsertRevisionParams{ID: revision, RequestID: request, BuyerID: &buyerID, RevisionNo: 1, Item: ptr("外套"), Now: epoch}); err != nil || n != 1 {
		t.Fatalf("InsertRevision n=%d err=%v", n, err)
	}
	if err := q.InsertConversation(ctx, store.InsertConversationParams{ID: conversation, BuyerID: mine, RequestID: request, Now: epoch}); err != nil {
		t.Fatal(err)
	}
	pending := func() *ClarifyQuestion {
		t.Helper()
		s, err := m.GetSnapshot(ctx, mine, request)
		if err != nil {
			t.Fatal(err)
		}
		return s.PendingQuestion
	}
	if got := pending(); got != nil {
		t.Fatalf("還沒有任何輪次：%+v", got)
	}
	raw, err := m.SubmitAnswer(ctx, SubmitAnswerInput{
		BuyerID: mine, RequestID: request, Slot: "QUANTITY", FreeText: "3", UnitOptionID: "unit-kg",
		ExpectedRevisionID: revision, ClientRequestID: uuid.NewV4(), Locale: uitext.ZhTW,
	})
	if err != nil {
		t.Fatal(err)
	}
	var result struct {
		Question struct {
			SlotKey string `json:"slotKey"`
			Prompt  string `json:"prompt"`
		} `json:"question"`
	}
	if err := json.Unmarshal(raw, &result); err != nil || result.Question.SlotKey == "" {
		t.Fatalf("回答後要有下一個問題：%v %s", err, raw)
	}
	got := pending()
	if got == nil || "SLOT_KEY_"+string(got.SlotKey) != result.Question.SlotKey || got.Prompt != result.Question.Prompt {
		t.Fatalf("待答問題 = %+v，要 %+v", got, result.Question)
	}

	run := id()
	if n, err := q.InsertRun(ctx, store.InsertRunParams{ID: run, BuyerID: mine, RequestID: request, ConversationID: &conversation, RunType: "TURN", ClientRequestID: id(), QuotaPeriodStart: &epoch, Now: epoch}); err != nil || n != 1 {
		t.Fatalf("InsertRun n=%d err=%v", n, err)
	}
	if got := pending(); got != nil {
		t.Fatalf("有進行中的 run 不回問題：%+v", got)
	}
	ask(ctx, t, d, chain{run: run})
	s, err := m.GetSnapshot(ctx, mine, request)
	if err != nil {
		t.Fatal(err)
	}
	if s.OpenConfirmation == nil || s.PendingQuestion != nil {
		t.Fatalf("有待回覆的中斷不回問題：%+v／%+v", s.OpenConfirmation, s.PendingQuestion)
	}
	if _, err := d.Pool().Exec(ctx, `DELETE FROM procurement.agent_runs WHERE id = $1`, run); err != nil {
		t.Fatal(err)
	}
	if pending() == nil {
		t.Fatal("run 不在了要回到原本的問題")
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE procurement.turns SET turn_result = jsonb_set(turn_result::jsonb, '{question,slotKey}', '"SLOT_KEY_ITEM_DISAMBIGUATION"') WHERE request_id = $1`, request); err != nil {
		t.Fatal(err)
	}
	if got := pending(); got != nil {
		t.Fatalf("中斷已取消的分類問題只有 ResumeRun 能回答，不得再回：%+v", got)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE procurement.turns SET turn_result = jsonb_set(turn_result::jsonb, '{question,slotKey}', to_jsonb($2::text)) WHERE request_id = $1`, request, result.Question.SlotKey); err != nil {
		t.Fatal(err)
	}

	if n, err := q.SupersedeActiveRevision(ctx, store.SupersedeActiveRevisionParams{RequestID: request, BuyerID: &buyerID}); err != nil || n != 1 {
		t.Fatalf("SupersedeActiveRevision n=%d err=%v", n, err)
	}
	if n, err := q.InsertRevision(ctx, store.InsertRevisionParams{ID: id(), RequestID: request, BuyerID: &buyerID, RevisionNo: 3, Item: ptr("外套"), Now: epoch}); err != nil || n != 1 {
		t.Fatalf("InsertRevision n=%d err=%v", n, err)
	}
	if got := pending(); got != nil {
		t.Fatalf("修訂換了而沒有新的輪次，舊問題不得再回：%+v", got)
	}
}

func TestBuyerDeletedErasesShipToDetailsAndKeepsTheRevision(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	published := seed(ctx, t, q, 41, true)
	draft := seed(ctx, t, q, 41, false)
	bystander := seed(ctx, t, q, 42, true)

	type coarse struct {
		Region, Area, Locality string
		ShipTo                 uuid.UUID
	}
	revisionOf := func(c chain) coarse {
		rows, err := d.Pool().Query(ctx, `SELECT region_code, administrative_area, locality, ship_to_id FROM procurement.request_revisions WHERE id = $1`, c.revision)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[coarse])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	before := revisionOf(published)

	m := New(Deps{DB: d, Now: func() time.Time { return epoch }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Events: events.NewBus()})
	if err := d.InTx(ctx, func(ctx context.Context) error { return m.OnBuyerDeleted(ctx, buyer.BuyerDeleted{BuyerID: 41}) }); err != nil {
		t.Fatal(err)
	}

	erased := `receiver_name IS NULL AND receiver_phone IS NULL AND postal_code IS NULL AND address_line1 IS NULL AND address_line2 IS NULL AND erased_at = $2`
	if n := count(ctx, t, d, "request_ship_tos", "request_id = $1 AND "+erased, published.request, epoch); n != 1 {
		t.Fatalf("已發布需求的收件明細要清除並記時間，實際 %d 列", n)
	}
	if after := revisionOf(published); after != before {
		t.Fatalf("修訂列與粗粒度地區要保留：%+v -> %+v", before, after)
	}
	if n := count(ctx, t, d, "request_ship_tos", "request_id = $1", draft.request); n != 0 {
		t.Fatalf("未發布需求的收件明細要隨需求刪除，還剩 %d 列", n)
	}
	if n := count(ctx, t, d, "request_ship_tos", "request_id = $1 AND erased_at IS NULL AND receiver_name IS NOT NULL", bystander.request); n != 1 {
		t.Fatalf("別的買家的明細不得動到，實際 %d 列", n)
	}
}
