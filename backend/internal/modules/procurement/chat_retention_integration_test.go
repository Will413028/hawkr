//go:build integration

package procurement

import (
	"context"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/turn"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const chatDays = 90

func exec(ctx context.Context, t *testing.T, d *db.DB, sql string, args ...any) {
	t.Helper()
	if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}

func unfinishedPreview(ctx context.Context, t *testing.T, d *db.DB, c chain) {
	t.Helper()
	b := c.buyer
	n, err := store.New(d.Conn(ctx)).InsertApproval(ctx, store.InsertApprovalParams{
		ID: ids.New[ids.PublicationApprovalID](id), BuyerID: &b, RequestID: c.request, RequestRevisionID: c.revision, Currency: "TWD", RangeLowerAmount: 400, RangeUpperAmount: 600, BuyerNote: "草稿備註", CandidateSetID: c.candidateSet,
		SchemaVersion: "v3", ClientRequestID: id(), Now: epoch, ExpiresAt: epoch.Add(time.Hour), ResponseDeadline: epoch.AddDate(0, 0, 30),
	})
	if err != nil || n != 1 {
		t.Fatalf("InsertApproval = %d, %v", n, err)
	}
}

func seedFinished(ctx context.Context, t *testing.T, d *db.DB, buyerID ids.BuyerID, published bool) chain {
	t.Helper()
	c := seed(ctx, t, store.New(d.Conn(ctx)), buyerID, published)
	exec(ctx, t, d, `UPDATE procurement.agent_runs SET status = 'SUCCEEDED', completed_at = $2 WHERE id = $1`, c.run, epoch)
	return c
}

func textRows(ctx context.Context, t *testing.T, d *db.DB, c chain) map[string]int {
	t.Helper()
	return map[string]int{
		"turns":            count(ctx, t, d, "turns", "request_id = $1", c.request),
		"agent_runs":       count(ctx, t, d, "agent_runs", "request_id = $1", c.request),
		"agent_run_inputs": count(ctx, t, d, "agent_run_inputs", "run_id = $1", c.run),
	}
}

func wantTextRows(ctx context.Context, t *testing.T, d *db.DB, c chain, want int, what string) {
	t.Helper()
	for table, n := range textRows(ctx, t, d, c) {
		if n != want {
			t.Errorf("%s：%s 有 %d 列，要 %d", what, table, n, want)
		}
	}
}

func setTitle(ctx context.Context, t *testing.T, d *db.DB, c chain) {
	t.Helper()
	exec(ctx, t, d, `UPDATE procurement.conversations SET title = '外套', last_message_preview = '好的' WHERE id = $1`, c.conversation)
}

func TestDeletingAPublishedConversationErasesItsTextAndKeepsTheRecord(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	mine, other := seedFinished(ctx, t, d, idfixture.Buyer(7), true), seedFinished(ctx, t, d, idfixture.Buyer(8), true)
	setTitle(ctx, t, d, mine)
	setTitle(ctx, t, d, other)
	unfinishedPreview(ctx, t, d, mine)
	unfinishedPreview(ctx, t, d, other)
	for range 2 {
		if err := m.DeleteConversation(ctx, idfixture.Buyer(7), mine.conversation); err != nil {
			t.Fatal(err)
		}
		wantTextRows(ctx, t, d, mine, 0, "刪除後")
		if n := count(ctx, t, d, "conversations", "id = $1 AND title = ''", mine.conversation); n != 1 {
			t.Error("標題沒有清空")
		}
		if n := count(ctx, t, d, "conversations", "id = $1 AND last_message_preview = ''", mine.conversation); n != 1 {
			t.Error("預覽沒有清空")
		}
		if n := count(ctx, t, d, "conversations", "id = $1 AND deleted_at IS NOT NULL", mine.conversation); n != 1 {
			t.Error("已發布的需求要留下已刪除的對話列")
		}
		for table, where := range map[string]uuid.UUID{"requests": mine.request.UUID(), "rfq_publications": mine.publication.UUID(), "seller_responses": mine.sellerResponse.UUID(), "buyer_quote_acceptances": mine.acceptance.UUID(), "request_revisions": mine.revision.UUID()} {
			if n := count(ctx, t, d, table, "id = $1", where); n != 1 {
				t.Errorf("%s 要保留，有 %d 列", table, n)
			}
		}
		if n := count(ctx, t, d, "rfq_publication_approvals", "request_id = $1 AND id <> $2", mine.request, mine.approval); n != 0 {
			t.Errorf("沒執行的發布預覽還有 %d 列", n)
		}
		if n := count(ctx, t, d, "rfq_publication_approvals", "id = $1", mine.approval); n != 1 {
			t.Errorf("執行過的發布預覽要保留，有 %d 列", n)
		}
		if n := count(ctx, t, d, "rfq_publication_approvals", "request_id = $1", other.request); n != 2 {
			t.Errorf("別的買家的發布預覽有 %d 列，要 2", n)
		}
		wantTextRows(ctx, t, d, other, 1, "別的買家")
	}
}

func TestDeletingAnUnpublishedConversationRemovesTheWholeRequest(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	mine, other := seedFinished(ctx, t, d, idfixture.Buyer(7), false), seedFinished(ctx, t, d, idfixture.Buyer(8), false)
	unfinishedPreview(ctx, t, d, mine)
	if err := m.DeleteConversation(ctx, idfixture.Buyer(7), mine.conversation); err != nil {
		t.Fatal(err)
	}
	wantTextRows(ctx, t, d, mine, 0, "刪除後")
	for _, table := range []string{"request_revisions", "conversations", "rfq_publication_approvals", "candidate_sets"} {
		if n := count(ctx, t, d, table, "request_id = $1", mine.request); n != 0 {
			t.Errorf("%s 還有 %d 列", table, n)
		}
	}
	if n := count(ctx, t, d, "requests", "id = $1", mine.request); n != 0 {
		t.Error("未發布的需求要整筆刪除")
	}
	wantTextRows(ctx, t, d, other, 1, "別的買家")
	wantKind(t, "重送已整筆刪除的對話", m.DeleteConversation(ctx, idfixture.Buyer(7), mine.conversation), apperr.KindNotFound)
}

func expire(ctx context.Context, t *testing.T, m *Module) {
	t.Helper()
	after := retention.ExpiryCursor{}
	for {
		next, err := m.retention.ExpirePage(ctx, after)
		if err != nil {
			t.Fatal(err)
		}
		if next == nil {
			return
		}
		after = *next
	}
}

func idle(ctx context.Context, t *testing.T, d *db.DB, c chain, lastActivity time.Time) {
	t.Helper()
	exec(ctx, t, d, `UPDATE procurement.conversations SET created_at = $2, updated_at = $2 WHERE id = $1`, c.conversation, lastActivity)
	exec(ctx, t, d, `UPDATE procurement.agent_runs SET created_at = $2 WHERE request_id = $1`, c.request, lastActivity)
	exec(ctx, t, d, `UPDATE procurement.rfq_publications SET published_at = $2 WHERE request_id = $1`, c.request, lastActivity)
	exec(ctx, t, d, `UPDATE procurement.buyer_quote_acceptances SET created_at = $2 WHERE request_id = $1`, c.request, lastActivity)
	exec(ctx, t, d, `UPDATE procurement.seller_responses SET updated_at = $2 WHERE request_id = $1`, c.request, lastActivity)
}

func expired(ctx context.Context, t *testing.T, d *db.DB, c chain) bool {
	t.Helper()
	return count(ctx, t, d, "turns", "request_id = $1", c.request) == 0
}

func TestConversationsExpireNinetyDaysAfterTheLastActivity(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	edge := epoch.AddDate(0, 0, -chatDays)
	due, early := seedFinished(ctx, t, d, idfixture.Buyer(7), false), seedFinished(ctx, t, d, idfixture.Buyer(8), false)
	active, sent := seedFinished(ctx, t, d, idfixture.Buyer(9), false), seedFinished(ctx, t, d, idfixture.Buyer(10), false)
	idle(ctx, t, d, due, edge)
	idle(ctx, t, d, early, edge.Add(time.Second))
	idle(ctx, t, d, active, edge.AddDate(-1, 0, 0))
	exec(ctx, t, d, `UPDATE procurement.conversations SET updated_at = $2 WHERE id = $1`, active.conversation, epoch)
	idle(ctx, t, d, sent, edge.AddDate(-1, 0, 0))
	exec(ctx, t, d, `UPDATE procurement.agent_runs SET created_at = $2 WHERE id = $1`, sent.run, epoch)
	expire(ctx, t, m)
	if err := m.retention.ExpireConversation(ctx, idfixture.Buyer(9), active.conversation); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]struct {
		c    chain
		gone bool
	}{"滿 90 天": {due, true}, "差一秒": {early, false}, "建立很久但剛有活動": {active, false}, "剛送出新訊息": {sent, false}} {
		if got := expired(ctx, t, d, want.c); got != want.gone {
			t.Errorf("%s：清除 = %v，要 %v", name, got, want.gone)
		}
	}
}

func settled(ctx context.Context, t *testing.T, d *db.DB, buyerID ids.BuyerID) chain {
	t.Helper()
	c := seedFinished(ctx, t, d, buyerID, true)
	idle(ctx, t, d, c, epoch.AddDate(0, 0, -chatDays-1))
	exec(ctx, t, d, `UPDATE procurement.rfq_publication_approvals SET response_deadline = $2 WHERE id = $1`, c.approval, epoch.AddDate(0, 0, -1))
	exec(ctx, t, d, `UPDATE procurement.buyer_quote_acceptances SET order_data_cleared_at = $2, request_hash = NULL WHERE id = $1`, c.acceptance, epoch)
	return c
}

func addQuote(ctx context.Context, t *testing.T, q *store.Queries, c chain, validUntil time.Time) {
	t.Helper()
	if _, err := q.InsertSellerResponseVersion(ctx, store.InsertSellerResponseVersionParams{
		ID: ids.New[ids.SellerResponseVersionID](id), SellerResponseID: c.sellerResponse, Version: 1, ResponseType: "MANUAL_QUOTE", OfferedQuantity: 3, Currency: "TWD",
		GoodsAmount: 1000, ShippingAmount: 100, TotalAmount: 1100, HandlingDays: 3, ValidUntil: validUntil, PublicationVersion: 1, ClientRequestID: id(), Now: epoch,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestOpenDealsPostponeConversationExpiry(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	cases := []struct {
		name    string
		hold    func(c chain)
		release func(c chain)
	}{
		{
			"詢價回覆期限是今天",
			func(c chain) {
				exec(ctx, t, d, `UPDATE procurement.rfq_publication_approvals SET response_deadline = $2 WHERE id = $1`, c.approval, epoch)
			},
			func(c chain) {
				exec(ctx, t, d, `UPDATE procurement.rfq_publication_approvals SET response_deadline = $2 WHERE id = $1`, c.approval, epoch.AddDate(0, 0, -1))
			},
		},
		{
			"報價仍有效",
			func(c chain) {
				addQuote(ctx, t, store.New(d.Conn(ctx)), c, epoch)
				exec(ctx, t, d, `UPDATE procurement.seller_responses SET latest_version = 1 WHERE id = $1`, c.sellerResponse)
			},
			func(c chain) {
				exec(ctx, t, d, `UPDATE procurement.seller_response_versions SET valid_until = $2 WHERE seller_response_id = $1`, c.sellerResponse, epoch.Add(-time.Second))
			},
		},
		{
			"接受單的訂單個資未清除",
			func(c chain) {
				exec(ctx, t, d, `UPDATE procurement.buyer_quote_acceptances SET order_data_cleared_at = NULL, request_hash = $2 WHERE id = $1`, c.acceptance, make([]byte, 32))
			},
			func(c chain) {
				exec(ctx, t, d, `UPDATE procurement.buyer_quote_acceptances SET order_data_cleared_at = $2, request_hash = NULL WHERE id = $1`, c.acceptance, epoch)
			},
		},
	}
	for i, tc := range cases {
		c := settled(ctx, t, d, idfixture.Buyer(int64(20+i)))
		tc.hold(c)
		expire(ctx, t, m)
		if expired(ctx, t, d, c) {
			t.Errorf("%s：條件成立時不得到期", tc.name)
			continue
		}
		tc.release(c)
		expire(ctx, t, m)
		if !expired(ctx, t, d, c) {
			t.Errorf("%s：條件解除後要到期", tc.name)
		}
		if n := count(ctx, t, d, "conversations", "id = $1 AND deleted_at IS NOT NULL AND title = ''", c.conversation); n != 1 {
			t.Errorf("%s：已發布的需求到期後要留下清空的對話列", tc.name)
		}
	}
}

func TestExpiryRechecksUnderTheLockBeforeErasing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	m, d := runtimeModule(t)
	c := settled(ctx, t, d, idfixture.Buyer(7))
	writing, err := d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = writing.Rollback(context.Background()) }()
	if _, err := writing.Exec(ctx, `SELECT 1 FROM procurement.conversations WHERE id = $1 FOR SHARE`, c.conversation); err != nil {
		t.Fatal(err)
	}
	addQuote(ctx, t, store.New(writing), c, epoch.AddDate(0, 0, 7))
	if _, err := writing.Exec(ctx, `UPDATE procurement.seller_responses SET latest_version = 1 WHERE id = $1`, c.sellerResponse); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- m.retention.ExpireConversation(ctx, idfixture.Buyer(7), c.conversation) }()
	for count(ctx, t, d, "conversations", "EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock')") == 0 {
		select {
		case err := <-done:
			t.Fatalf("到期清除沒有等賣家寫入的交易：%v", err)
		case <-ctx.Done():
			t.Fatal("逾時：沒有卡在鎖上")
		case <-time.After(5 * time.Millisecond):
		}
	}
	if err := writing.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if expired(ctx, t, d, c) {
		t.Fatal("等鎖期間出現有效報價，仍被清除")
	}
	if n := count(ctx, t, d, "conversations", "id = $1 AND deleted_at IS NULL", c.conversation); n != 1 {
		t.Fatal("對話不得被標為刪除")
	}
}

func TestExpiryClearsEveryPageAndOneFailureDoesNotBlockTheRest(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	old := epoch.AddDate(0, 0, -chatDays-1)
	var first ids.ProcurementConversationID
	for i := range retention.SweepPageSize + 3 {
		conv := newConversation(ctx, t, d, idfixture.Buyer(int64(100+i)), old.Add(time.Duration(i)*time.Second))
		if i == 0 {
			first = conv
		}
	}
	var request ids.ProcurementRequestID
	if err := d.Pool().QueryRow(ctx, `SELECT request_id FROM procurement.conversations WHERE id = $1`, first).Scan(&request); err != nil {
		t.Fatal(err)
	}
	exec(ctx, t, d, `CREATE FUNCTION procurement.refuse_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$`)
	exec(ctx, t, d, `CREATE TRIGGER refuse_delete BEFORE DELETE ON procurement.requests FOR EACH ROW WHEN (OLD.id = '`+request.String()+`') EXECUTE FUNCTION procurement.refuse_delete()`)
	after, failures := retention.ExpiryCursor{}, 0
	for {
		next, err := m.retention.ExpirePage(ctx, after)
		if err != nil {
			failures++
		}
		if next == nil {
			break
		}
		after = *next
	}
	if failures != 1 {
		t.Errorf("有錯誤的頁數 = %d，要 1", failures)
	}
	if n := count(ctx, t, d, "conversations", "true"); n != 1 {
		t.Fatalf("一筆失敗後剩 %d 段對話，要只剩失敗的那一段", n)
	}
	exec(ctx, t, d, `DROP TRIGGER refuse_delete ON procurement.requests`)
	expire(ctx, t, m)
	if n := count(ctx, t, d, "conversations", "true"); n != 0 {
		t.Fatalf("下次重試後還剩 %d 段對話", n)
	}
}

func TestRecentDealActivityPostponesConversationExpiry(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	opened, recent := epoch.AddDate(0, 0, -92), epoch.AddDate(0, 0, -7)
	cases := []struct {
		name string
		act  func(c chain, at time.Time)
	}{
		{"第 85 天發布", func(c chain, at time.Time) {
			exec(ctx, t, d, `UPDATE procurement.rfq_publications SET published_at = $2 WHERE id = $1`, c.publication, at)
		}},
		{"選候選", func(c chain, at time.Time) {
			exec(ctx, t, d, `UPDATE procurement.candidates SET selected = TRUE, selected_at = $2 WHERE id = $1`, c.candidate, at)
		}},
		{"加入比較", func(c chain, at time.Time) {
			exec(ctx, t, d, `INSERT INTO procurement.buyer_shortlist_entries (id, request_id, seller_response_id, seller_response_version, created_at, updated_at)
				VALUES ($1, $2, $3, 1, $4, $4) ON CONFLICT (request_id, seller_response_id) DO UPDATE SET updated_at = EXCLUDED.updated_at`, id(), c.request, c.sellerResponse, at)
		}},
		{"接受報價", func(c chain, at time.Time) {
			exec(ctx, t, d, `UPDATE procurement.buyer_quote_acceptances SET created_at = $2 WHERE id = $1`, c.acceptance, at)
		}},
		{"賣家回覆", func(c chain, at time.Time) {
			exec(ctx, t, d, `UPDATE procurement.seller_responses SET updated_at = $2 WHERE id = $1`, c.sellerResponse, at)
		}},
	}
	for i, tc := range cases {
		c := settled(ctx, t, d, idfixture.Buyer(int64(40+i)))
		idle(ctx, t, d, c, opened)
		tc.act(c, recent)
		expire(ctx, t, m)
		if expired(ctx, t, d, c) {
			t.Errorf("%s：最近有活動不得到期", tc.name)
			continue
		}
		tc.act(c, opened)
		expire(ctx, t, m)
		if !expired(ctx, t, d, c) {
			t.Errorf("%s：活動也滿 90 天後要到期", tc.name)
		}
	}
}

func TestPurgingRemovesTheTextOfRevisionsNoSellerReceived(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	paths := []struct {
		name  string
		purge func(c chain) error
	}{
		{"刪對話", func(c chain) error { return m.DeleteConversation(ctx, c.buyer, c.conversation) }},
		{"刪帳號", func(c chain) error {
			return m.retention.Erase(ctx, c.buyer)
		}},
	}
	for i, tc := range paths {
		c := seedFinished(ctx, t, d, idfixture.Buyer(int64(60+i)), true)
		first, second, fourth, abandoned := ids.New[ids.RequestRevisionID](id), ids.New[ids.RequestRevisionID](id), ids.New[ids.RequestRevisionID](id), ids.New[ids.RequestRevisionID](id)
		add := func(revision ids.RequestRevisionID, no int, parent *ids.RequestRevisionID, status, text string) {
			exec(ctx, t, d, `INSERT INTO procurement.request_revisions (id, request_id, revision_no, parent_revision_id, status, item, item_resolution_kind, item_resolution_label, spec, created_at)
				VALUES ($1, $2, $3, $4, $5, $6::text, 'BUYER_DESCRIBED', $6::text, $6::text, $7)`, revision, c.request, no, parent, status, text, epoch)
		}
		exec(ctx, t, d, `UPDATE procurement.request_revisions SET revision_no = 3, status = 'SUPERSEDED', item = '外套', spec = '送出的規格' WHERE id = $1`, c.revision)
		add(first, 1, nil, "SUPERSEDED", "第一版 0912345678")
		add(second, 2, &first, "SUPERSEDED", "第二版 0912345678")
		exec(ctx, t, d, `UPDATE procurement.request_revisions SET parent_revision_id = $2 WHERE id = $1`, c.revision, second)
		add(abandoned, 5, &second, "SUPERSEDED", "放棄的版本")
		add(fourth, 4, &c.revision, "ACTIVE", "第四版 0912345678")
		if err := tc.purge(c); err != nil {
			t.Fatal(err)
		}
		for _, revision := range []ids.RequestRevisionID{first, second, fourth} {
			if n := count(ctx, t, d, "request_revisions", "id = $1 AND item IS NULL AND item_resolution_label IS NULL AND spec IS NULL", revision); n != 1 {
				t.Errorf("%s：沒送出的版本 %s 還有文字", tc.name, revision)
			}
		}
		if n := count(ctx, t, d, "request_revisions", "id = $1", abandoned); n != 0 {
			t.Errorf("%s：沒有任何東西引用的版本要刪除", tc.name)
		}
		if n := count(ctx, t, d, "request_revisions", "id = $1 AND item = '外套' AND spec = '送出的規格'", c.revision); n != 1 {
			t.Errorf("%s：送給賣家的版本要保留", tc.name)
		}
	}
}

type fixedQuota struct{}

func (fixedQuota) TurnQuota(context.Context, ids.BuyerID) (turn.Quota, error) {
	return turn.Quota{Limit: 5, PeriodStart: epoch, PeriodEnd: epoch.AddDate(0, 1, 0)}, nil
}

type openBuyers struct{}

func (openBuyers) RequireNotClosed(context.Context, ids.BuyerID) error { return nil }

func (openBuyers) RequireActive(context.Context, ids.BuyerID) error { return nil }

func (openBuyers) LockActive(context.Context, ids.BuyerID) error { return nil }

func (openBuyers) RequireUnrestricted(context.Context, ids.BuyerID) error { return nil }

func TestResendingASubmitAfterItsConversationWasDeletedCreatesNothing(t *testing.T) {
	ctx := context.Background()
	m, d := runtimeModule(t)
	submitter := turn.Submitter{Submitter: m.submitter, Quota: fixedQuota{}, Buyers: openBuyers{}}
	in := turn.SubmitInput{BuyerID: idfixture.Buyer(7), Message: "我要三件外套", ClientRequestID: id(), Locale: uitext.ZhTW}
	out, err := submitter.Submit(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.DeleteConversation(ctx, idfixture.Buyer(7), out.ConversationID); err != nil {
		t.Fatal(err)
	}
	_, err = submitter.Submit(ctx, in)
	wantKind(t, "刪除後重送", err, apperr.KindNotFound)
	if requests, used := count(ctx, t, d, "requests", "buyer_id = '00000000-0000-7000-800b-000000000007'"), count(ctx, t, d, "usage", "buyer_id = '00000000-0000-7000-800b-000000000007' AND used = 1"); requests != 0 || used != 1 {
		t.Fatalf("重送建出 %d 張需求、額度只扣一次 = %d", requests, used)
	}

	exec(ctx, t, d, `UPDATE procurement.deleted_run_keys SET deleted_at = $1`, epoch.Add(-23*time.Hour))
	expire(ctx, t, m)
	if n := count(ctx, t, d, "deleted_run_keys", "buyer_id = '00000000-0000-7000-800b-000000000007'"); n != 1 {
		t.Fatalf("24 小時內的送出鍵要保留，有 %d 列", n)
	}
	exec(ctx, t, d, `UPDATE procurement.deleted_run_keys SET deleted_at = $1`, epoch.Add(-25*time.Hour))
	expire(ctx, t, m)
	if n := count(ctx, t, d, "deleted_run_keys", "buyer_id = '00000000-0000-7000-800b-000000000007'"); n != 0 {
		t.Fatalf("超過 24 小時的送出鍵要刪除，還有 %d 列", n)
	}
}
