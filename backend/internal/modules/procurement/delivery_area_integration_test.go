//go:build integration

package procurement

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestProcurementStoresNoRecipientDetails(t *testing.T) {
	d := newDB(t)
	rows, err := d.Pool().Query(context.Background(), `SELECT table_name || '.' || column_name FROM information_schema.columns
		WHERE table_schema = 'procurement' AND column_name ~ '(receiver|recipient_name|phone|postal|address|ship_to|street)' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("procurement 不該有收件人、電話、地址明細欄位：%v", got)
	}
}

func TestGetSnapshotReturnsTheQuestionStillWaitingForAnAnswer(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	var mine = idfixture.Buyer(71)
	buyerID := mine
	request, revision, conversation := ids.New[ids.ProcurementRequestID](id), ids.New[ids.RequestRevisionID](id), ids.New[ids.ProcurementConversationID](id)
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
		BuyerID: mine, RequestID: request, Slot: "QUANTITY", FreeText: "3", UnitOptionID: "unit-piece",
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

	run := ids.New[ids.AgentRunID](id)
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
	if n, err := q.InsertRevision(ctx, store.InsertRevisionParams{ID: ids.New[ids.RequestRevisionID](id), RequestID: request, BuyerID: &buyerID, RevisionNo: 3, Item: ptr("外套"), Now: epoch}); err != nil || n != 1 {
		t.Fatalf("InsertRevision n=%d err=%v", n, err)
	}
	if got := pending(); got != nil {
		t.Fatalf("修訂換了而沒有新的輪次，舊問題不得再回：%+v", got)
	}
}

func TestErasingABuyerWaitsForAPublishingRequestBeforeTouchingItsConversation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d := newDB(t)
	c := seed(ctx, t, store.New(d.Pool()), idfixture.Buyer(41), true)
	m := newModule(ports{Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return epoch }}), DB: d, Now: func() time.Time { return epoch }, Logger: slog.New(slog.DiscardHandler), Events: events.NewBus(), Media: mediatest.NewFake(), Parties: testParties(), Buyers: openBuyers{}})
	deleted := make(chan error, 1)
	err := d.InTx(ctx, func(tx context.Context) error {
		if _, err := d.Conn(tx).Exec(tx, `SELECT 1 FROM procurement.request_revisions WHERE id = $1 FOR UPDATE`, c.revision); err != nil {
			return err
		}
		go func() {
			deleted <- m.retention.Erase(ctx, idfixture.Buyer(41))
		}()
		for {
			var waiting int
			if err := d.Pool().QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&waiting); err != nil {
				return err
			}
			if waiting > 0 {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		_, err := d.Conn(tx).Exec(tx, `SELECT 1 FROM procurement.conversations WHERE id = $1 FOR SHARE NOWAIT`, c.conversation)
		return err
	})
	if err != nil {
		t.Fatalf("發布持有修訂時，刪除帳號不能先鎖對話：%v", err)
	}
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
}

func TestErasingABuyerClearsTheAcceptanceDigestAndKeepsTheArea(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	published := seed(ctx, t, q, idfixture.Buyer(41), true)
	bystander := seed(ctx, t, q, idfixture.Buyer(42), true)

	type area struct{ Region, Area, Locality string }
	areaOf := func(c chain) area {
		rows, err := d.Pool().Query(ctx, `SELECT region_code, administrative_area, locality FROM procurement.request_revisions WHERE id = $1`, c.revision)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[area])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	before := areaOf(published)

	m := newModule(ports{Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return epoch }}), DB: d, Now: func() time.Time { return epoch }, Logger: slog.New(slog.DiscardHandler), Events: events.NewBus(), Media: mediatest.NewFake(), Parties: testParties(), Buyers: openBuyers{}})
	if err := m.retention.Erase(ctx, idfixture.Buyer(41)); err != nil {
		t.Fatal(err)
	}

	if n := count(ctx, t, d, "buyer_quote_acceptances", "id = $1 AND buyer_id IS NULL AND request_hash IS NULL", published.acceptance); n != 1 {
		t.Fatalf("已匿名的接受單要清掉請求摘要，實際 %d 列", n)
	}
	if after := areaOf(published); after != before {
		t.Fatalf("修訂列與地區要保留：%+v -> %+v", before, after)
	}
	if n := count(ctx, t, d, "buyer_quote_acceptances", "id = $1 AND buyer_id = '00000000-0000-7000-800b-00000000002a' AND request_hash IS NOT NULL", bystander.acceptance); n != 1 {
		t.Fatalf("別的買家的接受單不得動到，實際 %d 列", n)
	}
}
