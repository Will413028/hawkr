//go:build integration

package moderation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
)

const reverseAction = "/test/ReverseHide"

func (f *fixture) reviewBy(t *testing.T, b buyer.Profile, storeID int64, rating int, content string, tokens ...string) review.Review {
	t.Helper()
	n := f.next() + 1000
	no := fmt.Sprintf("N%d", n)
	f.orders.mu.Lock()
	f.orders.byNo[no] = review.OrderForReview{
		OrderNo: no, BuyerID: b.BuyerID, StoreID: storeID, Status: review.OrderStatusCompleted, CompletedAt: f.clock().Add(-24 * time.Hour),
		Items: []review.OrderItem{{OrderItemID: n, ProductID: uuid.UUID{15: 77}, SkuName: "紅茶 100g", Price: 120, ImageKey: "order/img.jpg"}},
	}
	f.orders.mu.Unlock()
	r, err := f.review.Submit(context.Background(), review.SubmitInput{BuyerID: b.BuyerID, OrderNo: no, OrderItemID: n, Rating: rating, Content: content, StagedTokens: tokens})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (f *fixture) buyerProfile(t *testing.T) buyer.Profile {
	t.Helper()
	_, account := f.newBuyer(t)
	p, err := f.buyer.Profile(context.Background(), account)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func (f *fixture) seedChat(t *testing.T, buyerID, storeID int64, n, imageSeq int) (conv uuid.UUID, ids map[int64]uuid.UUID) {
	t.Helper()
	conv = uuid.NewV7()
	base := f.clock()
	f.exec(t, `INSERT INTO im.conversations (id, buyer_id, store_id, last_seq, last_message_at, created_at) VALUES ($1, $2, $3, $4, $5, $5)`,
		conv, buyerID, storeID, n, base.Add(time.Duration(n)*time.Second))
	ids = map[int64]uuid.UUID{}
	for seq := int64(1); seq <= int64(n); seq++ {
		id := uuid.NewV7()
		ids[seq] = id
		kind := "BUYER"
		if seq%2 == 0 {
			kind = "STORE"
		}
		at := base.Add(time.Duration(seq) * time.Second)
		if seq == int64(imageSeq) {
			var assetID uuid.UUID
			if err := f.db.InTx(context.Background(), func(ctx context.Context) error {
				a, err := f.media.Confirm(ctx, stagedUploader, f.stage(t), media.VisibilityPublic)
				assetID = a.ID
				return err
			}); err != nil {
				t.Fatal(err)
			}
			f.chatAsset = assetID
			f.exec(t, `INSERT INTO im.messages (id, conversation_id, seq, sender_kind, message_type, image_asset_id, image_object_key, created_at, request_id)
				VALUES ($1, $2, $3, $4, 'IMAGE', $6, 'chat/ctx.jpg', $5, gen_random_uuid())`, id, conv, seq, kind, at, assetID)
			continue
		}
		f.exec(t, `INSERT INTO im.messages (id, conversation_id, seq, sender_kind, message_type, content, created_at, request_id) VALUES ($1, $2, $3, $4, 'TEXT', $5, $6, gen_random_uuid())`,
			id, conv, seq, kind, fmt.Sprintf("m%d", seq), at)
	}
	return conv, ids
}

func (f *fixture) hideMessage(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := f.im.Hide(context.Background(), im.HideInput{MessageID: id, AdminID: 1, Category: string(policy.Spam), Text: "先隱藏", SourceRef: "test"}); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) openStoreChatCase(t *testing.T, messageID uuid.UUID, reporterStoreID int64) Case {
	t.Helper()
	return mustV[SubmitResult](t)(f.module.SubmitReport(context.Background(), SubmitInput{ReporterStoreID: reporterStoreID, Target: Target{Kind: TargetChatMessage, ContentID: messageID}, Category: policy.Harassment})).Case
}

func TestConcurrentChatReportsShareOneSnapshotAndMediaCopy(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	buyerID, _ := f.newBuyer(t)
	_, ids := f.seedChat(t, buyerID, storeID, 3, 2)
	input := SubmitInput{ReporterBuyerID: buyerID, Target: Target{Kind: TargetChatMessage, ContentID: ids[2]}, Category: policy.Harassment}
	start := make(chan struct{})
	type result struct {
		report SubmitResult
		err    error
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			<-start
			report, err := f.module.SubmitReport(context.Background(), input)
			results <- result{report: report, err: err}
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("並行檢舉應成功：first=%v second=%v", first.err, second.err)
	}
	if first.report.Report.ID != second.report.Report.ID || first.report.Report.EvidenceSnapshotID != second.report.Report.EvidenceSnapshotID {
		t.Fatalf("同一檢舉人的並行重送應重用案件與 owner snapshot：first=%+v second=%+v", first.report.Report, second.report.Report)
	}
	if n := f.count(t, `SELECT count(*) FROM im.evidence_snapshots WHERE content_kind = 'CHAT_MESSAGE' AND content_id = $1`, ids[2]); n != 1 {
		t.Fatalf("並行同版本檢舉只存一份 owner snapshot：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM media.asset_copy_requests WHERE source_asset_id = $1`, f.chatAsset); n != 1 {
		t.Fatalf("並行同版本檢舉只複製一次媒體：%d", n)
	}
}

func (f *fixture) cloneCase(t *testing.T, src Case) Case {
	t.Helper()
	ctx := context.Background()
	var reporterBuyerID, reporterStoreID int64
	var category, ownerKind string
	var snapshotID uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT coalesce(reporter_buyer_id, 0), coalesce(reporter_store_id, 0), category, evidence_owner_kind, evidence_snapshot_id
		FROM moderation.reports WHERE case_id = $1 ORDER BY created_at, id LIMIT 1`, src.ID).Scan(&reporterBuyerID, &reporterStoreID, &category, &ownerKind, &snapshotID); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewV7()
	now := f.clock()
	f.exec(t, `INSERT INTO moderation.cases (id, target_kind, content_id, opened_at) VALUES ($1, $2, $3, $4)`, id, src.Target.Kind, src.Target.ContentID, now)
	f.exec(t, `INSERT INTO moderation.reports (id, case_id, reporter_buyer_id, reporter_store_id, category, evidence_owner_kind, evidence_snapshot_id, created_at)
		VALUES ($1, $2, NULLIF($3::bigint, 0), NULLIF($4::bigint, 0), $5, $6, $7, $8)`, uuid.NewV7(), id, reporterBuyerID, reporterStoreID, category, ownerKind, snapshotID, now)
	return mustV[CaseDetail](t)(f.module.Case(ctx, id)).Case
}

func (f *fixture) reverse(id uuid.UUID) (CaseDetail, error) {
	return f.module.ReverseHide(context.Background(), ReverseInput{CaseID: id, Actor: adminaudit.Actor{AdminID: 9, Action: reverseAction}, Reason: "誤判"})
}

func (f *fixture) hidden(t *testing.T, party im.Party, conv uuid.UUID, seq int64) (hidden bool, text *string) {
	t.Helper()
	page := mustV[im.MessagePage](t)(f.im.ListMessages(context.Background(), conv, party, 0, 100))
	for _, m := range page.Items {
		if m.Seq == seq {
			return m.Hidden, m.Text
		}
	}
	t.Fatalf("對話裡沒有 seq %d", seq)
	return false, nil
}

// 8.1-1：檢舉 → 快照 → 隱藏 → 還原（評價）。公開讀取與統計隨隱藏消失、隨還原回來，隱藏與還原各登記一次評分待重算（review 的佇列序號加一）；案件維持結案、決定不改，撤銷紀錄與稽核在原案件旁。
func TestReviewReportHideAndReverse(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)
	author := f.buyerProfile(t)
	reporter, _ := f.newBuyer(t)
	r := f.reviewBy(t, author, storeID, 2, "不好吃", f.stage(t))
	if len(r.Images) != 1 {
		t.Fatalf("評價要有一張圖：%+v", r.Images)
	}

	res := f.submit(t, reporter, Target{Kind: TargetReview, ContentID: r.ID}, policy.Spam)
	rows := mustV[[]review.EvidenceSnapshot](t)(f.review.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{res.Report.EvidenceSnapshotID}))
	if len(rows) != 1 || rows[0].Kind != "REVIEW" {
		t.Fatalf("評價案件的 owner 快照：%+v", rows)
	}
	snap := rows[0]
	if snap.Content.Rating != 2 || snap.Content.Body != "不好吃" || snap.AuthorID != author.BuyerID || snap.StoreID != storeID ||
		len(snap.Content.Images) != 1 || snap.Content.Images[0].OriginalAssetID != r.Images[0].AssetID || snap.Content.Images[0].SecureAssetID == r.Images[0].AssetID {
		t.Fatalf("快照欄位：%+v", snap)
	}
	if got := f.count(t, `SELECT count(*) FROM media.asset_holds WHERE source = 'review.evidence_snapshot' AND source_id = $1 AND asset_id = $2`, snap.ID, snap.Content.Images[0].SecureAssetID); got != 1 {
		t.Fatalf("快照的圖片副本要被保全：%d", got)
	}

	const seqSQL = "SELECT coalesce(max(seq), 0) FROM review.rating_recompute_queue WHERE product_id = $1"
	before := f.count(t, seqSQL, r.ProductID)
	mustV[CaseDetail](t)(f.decide(t, res.Case, ActionHide, policy.Spam))
	if _, err := f.review.GetReview(ctx, r.ID, 0); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("隱藏後 GetReview：%v", err)
	}
	if st := mustV[review.ProductStats](t)(f.review.ProductStats(ctx, r.ProductID)); st.Count != 0 {
		t.Fatalf("隱藏後統計要不計：%+v", st)
	}
	if n := f.count(t, "SELECT count(*) FROM review.hides WHERE review_id = $1 AND source_ref = $2 AND restored_at IS NULL", r.ID, SourceRefPrefix+res.Case.ID.String()); n != 1 {
		t.Fatalf("隱藏紀錄 = %d", n)
	}
	if got := f.count(t, seqSQL, r.ProductID) - before; got != 1 {
		t.Fatalf("隱藏登記了 %d 次評分待重算", got)
	}

	before = f.count(t, seqSQL, r.ProductID)
	d := mustV[CaseDetail](t)(f.reverse(res.Case.ID))
	if d.Case.ClosedAt == nil || d.Case.Decision == nil || *d.Case.Decision != DecisionViolation || d.Case.Action == nil || *d.Case.Action != ActionHide {
		t.Fatalf("撤銷不改決定、案件維持結案：%+v", d.Case)
	}
	if d.Case.Reversal == nil || d.Case.Reversal.AdminID != 9 || d.Case.Reversal.Reason != "誤判" || d.Case.Reversal.At.IsZero() {
		t.Fatalf("撤銷紀錄：%+v", d.Case.Reversal)
	}
	if got := mustV[review.Review](t)(f.review.GetReview(ctx, r.ID, 0)); got.ID != r.ID {
		t.Fatalf("還原後 GetReview：%+v", got)
	}
	if st := mustV[review.ProductStats](t)(f.review.ProductStats(ctx, r.ProductID)); st.Count != 1 {
		t.Fatalf("還原後統計要回復：%+v", st)
	}
	if n := f.count(t, "SELECT count(*) FROM review.hides WHERE review_id = $1 AND restored_at IS NOT NULL AND restored_by = 9", r.ID); n != 1 {
		t.Fatalf("還原留列：%d", n)
	}
	if got := f.count(t, seqSQL, r.ProductID) - before; got != 1 {
		t.Fatalf("還原登記了 %d 次評分待重算", got)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND closed_at IS NOT NULL AND reversed_at IS NOT NULL AND reversed_by_admin_id = 9 AND reverse_reason = '誤判'", res.Case.ID); n != 1 {
		t.Fatal("cases 的 reversed_* 要有值")
	}
	if n := f.count(t, "SELECT count(*) FROM adminaudit.records WHERE action = $1 AND target_type = 'moderation_case' AND target_id = $2 AND admin_id = 9", reverseAction, res.Case.ID.String()); n != 1 {
		t.Fatalf("稽核紀錄 = %d", n)
	}

	if _, err := f.reverse(res.Case.ID); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("撤銷兩次：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM adminaudit.records WHERE action = $1 AND target_id = $2", reverseAction, res.Case.ID.String()); n != 1 {
		t.Fatalf("失敗的撤銷不留稽核：%d", n)
	}
}

// ReverseHide 只對處置是 HIDE 的已結案案件：進行中、WARN、不違規都是 FailedPrecondition；不存在是 NotFound；缺案件、原因空白是 InvalidInput。
func TestReverseHideRequiresAClosedHideCase(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	open := f.openCase(t, commentTarget(w.comment))
	if _, err := f.reverse(open.ID); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("進行中的案件：%v", err)
	}
	warn := f.openCase(t, Target{Kind: TargetComment, ContentID: f.comment(t, w.post.ID, w.author, "另一則").ID})
	mustV[CaseDetail](t)(f.decide(t, warn, ActionWarn, policy.Harassment))
	if _, err := f.reverse(warn.ID); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("WARN 案件：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND reversed_at IS NOT NULL", warn.ID); n != 0 {
		t.Fatal("WARN 案件不得有撤銷")
	}
	dismissed := f.openCase(t, Target{Kind: TargetComment, ContentID: f.comment(t, w.post.ID, w.author, "第三則").ID})
	mustV[CaseDetail](t)(f.module.DecideCase(context.Background(), DecideInput{CaseID: dismissed.ID, Version: dismissed.Version, Actor: adminaudit.Actor{AdminID: 9, Action: "/test/Decide"}, Decision: DecisionNoViolation}))
	if _, err := f.reverse(dismissed.ID); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("不違規的案件：%v", err)
	}
	if _, err := f.reverse(uuid.NewV7()); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的案件：%v", err)
	}
	for name, in := range map[string]ReverseInput{
		"沒有案件": {Actor: adminaudit.Actor{AdminID: 9, Action: reverseAction}, Reason: "x"},
		"原因空白": {CaseID: open.ID, Actor: adminaudit.Actor{AdminID: 9, Action: reverseAction}, Reason: " "},
	} {
		if _, err := f.module.ReverseHide(context.Background(), in); kindOf(err) != apperr.KindInvalidInput {
			t.Errorf("%s：%v", name, err)
		}
	}
}

// 撤銷社群留言的隱藏：同一個入口也還原 social（W1 讓社群內容一併受惠）。
func TestReverseHideRestoresACommentAndRecordsTheReversal(t *testing.T) {
	t.Parallel()
	f := setup(t)
	w := f.world(t)
	c := f.openCase(t, commentTarget(w.comment))
	mustV[CaseDetail](t)(f.decide(t, c, ActionHide, policy.Spam))
	if f.readable(t, social.TargetComment, w.comment.ID) {
		t.Fatal("留言要被隱藏")
	}
	d := mustV[CaseDetail](t)(f.reverse(c.ID))
	if !f.readable(t, social.TargetComment, w.comment.ID) {
		t.Fatal("撤銷後留言要看得到")
	}
	if d.Case.ClosedAt == nil || d.Case.Reversal == nil {
		t.Fatalf("%+v", d.Case)
	}
	if n := f.count(t, "SELECT count(*) FROM social.hides WHERE comment_id = $1 AND restored_at IS NOT NULL", w.comment.ID); n != 1 {
		t.Fatalf("social 的還原留列：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM adminaudit.records WHERE action = $1 AND target_id = $2 AND detail->>'restored' = 'true'", reverseAction, c.ID.String()); n != 1 {
		t.Fatalf("實際還原時稽核要記 restored=true：%d", n)
	}
}

// 8.1-2（檢舉面）：快照的 Context 恰好前 5、後 5、不含被檢舉的那則；被隱藏的前文是墓碑，隱藏的內容不進快照；前後文的圖片一併被證據保全；
// 店家寫的訊息在買家單方檢舉下 HIDE 仍是 FailedPrecondition（W2 在 A6-4c）。
func TestChatReportFreezesContextWindow(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)
	reporter, _ := f.newBuyer(t)
	conv, ids := f.seedChat(t, reporter, storeID, 14, 9)
	f.hideMessage(t, ids[3])

	res := f.submit(t, reporter, Target{Kind: TargetChatMessage, ContentID: ids[6]}, policy.Harassment)
	rows := mustV[[]im.EvidenceSnapshot](t)(f.im.EvidenceSnapshotsByIDs(ctx, []uuid.UUID{res.Report.EvidenceSnapshotID}))
	if len(rows) != 1 || rows[0].ContentID != ids[6] {
		t.Fatalf("聊天案件的 owner 快照：%+v", rows)
	}
	snap := rows[0]
	c := snap.Content
	if snap.AuthorKind != "STORE" || snap.AuthorID != storeID || snap.StoreID != storeID || c.Seq != 6 || c.Body != "m6" || c.ConversationID != conv {
		t.Fatalf("被檢舉的訊息：%+v", c)
	}
	var seqs []int64
	for _, m := range c.Context {
		seqs = append(seqs, m.Seq)
	}
	want := []int64{1, 2, 3, 4, 5, 7, 8, 9, 10, 11}
	if fmt.Sprint(seqs) != fmt.Sprint(want) {
		t.Fatalf("前後文 seq = %v，預期 %v（前 5、後 5、不含被檢舉的）", seqs, want)
	}
	for _, m := range c.Context {
		switch m.Seq {
		case 3:
			if !m.Hidden || m.Body != "" || len(m.Images) != 0 {
				t.Fatalf("被隱藏的前文要是墓碑：%+v", m)
			}
		case 9:
			if m.Type != "IMAGE" || len(m.Images) != 1 || m.Images[0].OriginalAssetID != f.chatAsset || m.Images[0].SecureAssetID == f.chatAsset {
				t.Fatalf("圖片訊息：%+v", m)
			}
		default:
			if m.Body != fmt.Sprintf("m%d", m.Seq) || m.Hidden {
				t.Fatalf("一般訊息：%+v", m)
			}
		}
	}
	if strings.Contains(fmt.Sprintf("%+v", c.Context), "m3") {
		t.Fatalf("被隱藏的前文內容不得出現在快照前後文：%+v", c.Context)
	}
	var raw string
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT content FROM im.evidence_snapshots WHERE id = $1", res.Report.EvidenceSnapshotID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, `"m3"`) {
		t.Fatal("被隱藏的訊息內容不得寫進證據快照")
	}
	if n := f.count(t, `SELECT count(*) FROM media.asset_holds WHERE source = 'im.evidence_snapshot' AND source_id = $1 AND asset_id = $2`, snap.ID, c.Context[7].Images[0].SecureAssetID); n != 1 {
		t.Fatalf("前後文的 secure 圖片副本要被保全：%d", n)
	}

	if _, err := f.decide(t, res.Case, ActionHide, policy.Harassment); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("店家寫的聊天訊息 HIDE：%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM im.hides WHERE message_id = $1", ids[6]); n != 0 {
		t.Fatalf("失敗的處置不留隱藏：%d", n)
	}
}

// 8.1-2（處置面）：買家寄的聊天訊息（案件直接建立）HIDE → 讀取路徑回墓碑、對話預覽 Hidden 且不帶文字（ID1）→ 撤銷 → 內容與預覽回來；HIDE 只走 im，不走 review。
func TestChatHideAndReverseThroughIM(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)
	b, _ := f.newBuyer(t)
	conv, ids := f.seedChat(t, b, storeID, 7, 0)
	party := im.Party{Kind: im.PartyBuyer, BuyerID: b}
	c := f.openStoreChatCase(t, ids[7], storeID)

	mustV[CaseDetail](t)(f.decide(t, c, ActionHide, policy.Spam))
	if n := f.count(t, "SELECT count(*) FROM im.hides WHERE message_id = $1 AND source_ref = $2 AND restored_at IS NULL AND admin_id = 9", ids[7], SourceRefPrefix+c.ID.String()); n != 1 {
		t.Fatalf("im 的隱藏紀錄 = %d", n)
	}
	if hidden, text := f.hidden(t, party, conv, 7); !hidden || text != nil {
		t.Fatalf("ListMessages 要回墓碑：hidden=%v text=%v", hidden, text)
	}
	after := mustV[im.MessagePage](t)(f.im.MessagesAfter(ctx, conv, party, 6, 10))
	if len(after.Items) != 1 || !after.Items[0].Hidden || after.Items[0].Text != nil {
		t.Fatalf("MessagesAfter 要回墓碑：%+v", after.Items)
	}
	convs := mustV[im.ConversationPage](t)(f.im.ListConversations(ctx, party, nil, 10))
	if len(convs.Items) != 1 || !convs.Items[0].Preview.Hidden || convs.Items[0].Preview.Text != nil {
		t.Fatalf("對話預覽要是 Hidden 且不帶文字：%+v", convs.Items)
	}

	mustV[CaseDetail](t)(f.reverse(c.ID))
	if hidden, text := f.hidden(t, party, conv, 7); hidden || text == nil || *text != "m7" {
		t.Fatalf("還原後訊息要回來：hidden=%v text=%v", hidden, text)
	}
	convs = mustV[im.ConversationPage](t)(f.im.ListConversations(ctx, party, nil, 10))
	if convs.Items[0].Preview.Hidden || convs.Items[0].Preview.Text == nil || *convs.Items[0].Preview.Text != "m7" {
		t.Fatalf("還原後預覽回到內容：%+v", convs.Items[0].Preview)
	}
	if n := f.count(t, "SELECT count(*) FROM im.hides WHERE message_id = $1 AND restored_at IS NOT NULL AND restored_by = 9", ids[7]); n != 1 {
		t.Fatalf("還原留列：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND closed_at IS NOT NULL AND reversed_at IS NOT NULL", c.ID); n != 1 {
		t.Fatal("案件維持結案並記下撤銷")
	}
}

// 8.1-3：非對話方檢舉訊息 → NotFound；檢舉已隱藏的訊息 → NotFound；檢舉自己的訊息或評價 → InvalidInput；評價被隱藏後不能再被檢舉。
func TestReportAuthorizationForChatAndReview(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)
	party, _ := f.newBuyer(t)
	stranger, _ := f.newBuyer(t)
	_, ids := f.seedChat(t, party, storeID, 6, 0)
	submit := func(reporter int64, kind TargetKind, id uuid.UUID) error {
		_, err := f.module.SubmitReport(ctx, SubmitInput{ReporterBuyerID: reporter, Target: Target{Kind: kind, ContentID: id}, Category: policy.Harassment})
		return err
	}
	if err := submit(stranger, TargetChatMessage, ids[2]); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("非對話方：%v", err)
	}
	if err := submit(party, TargetChatMessage, ids[1]); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("檢舉自己的訊息：%v", err)
	}
	f.hideMessage(t, ids[5])
	if err := submit(party, TargetChatMessage, ids[5]); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("已隱藏的訊息：%v", err)
	}
	if err := submit(party, TargetChatMessage, uuid.NewV7()); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的訊息：%v", err)
	}
	if err := submit(party, TargetChatMessage, ids[2]); err != nil {
		t.Fatalf("對話方檢舉店家寫的訊息：%v", err)
	}

	author := f.buyerProfile(t)
	r := f.reviewBy(t, author, storeID, 1, "很差")
	if err := submit(author.BuyerID, TargetReview, r.ID); kindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("檢舉自己的評價：%v", err)
	}
	if err := submit(stranger, TargetReview, uuid.NewV7()); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("不存在的評價：%v", err)
	}
	if _, err := f.review.Hide(ctx, review.HideInput{ReviewID: r.ID, Category: string(policy.Spam), Text: "先隱藏", SourceRef: "test", AdminID: 1}); err != nil {
		t.Fatal(err)
	}
	if err := submit(stranger, TargetReview, r.ID); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("已隱藏的評價：%v", err)
	}
	r2 := f.reviewBy(t, f.buyerProfile(t), storeID, 2, "普通")
	blocker, _ := f.newBuyer(t)
	if err := submit(blocker, TargetReview, r2.ID); err != nil {
		t.Fatalf("未封鎖時可檢舉：%v", err)
	}
	r3 := f.reviewBy(t, f.buyerProfile(t), storeID, 2, "普通")
	mustV[bool](t)(f.buyer.BlockBuyer(ctx, blocker, r3.BuyerID))
	if err := submit(blocker, TargetReview, r3.ID); kindOf(err) != apperr.KindNotFound {
		t.Fatalf("觀看者封鎖評價作者後不可檢舉（同 GetReview 的可讀規則）：%v", err)
	}
}

// 8.1-4：評價已被刪帳清除後 HIDE → 成功、沒有隱藏紀錄（對齊 TestHideOfDeletedBuyerContentSucceedsWithoutCallingSocial）；作者取自快照。
func TestHideOfAPurgedReviewSucceedsWithoutAHideRecord(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	author := f.buyerProfile(t)
	reporter, _ := f.newBuyer(t)
	r := f.reviewBy(t, author, storeID, 3, "普通")
	c := f.submit(t, reporter, Target{Kind: TargetReview, ContentID: r.ID}, policy.Spam).Case
	f.exec(t, "DELETE FROM review.reviews WHERE id = $1", r.ID)

	d := mustV[CaseDetail](t)(f.decide(t, c, ActionHide, policy.Spam))
	if d.Case.ClosedAt == nil || d.Case.Decision == nil || *d.Case.Decision != DecisionViolation {
		t.Fatalf("案件要結為違規：%+v", d.Case)
	}
	if n := f.count(t, "SELECT count(*) FROM review.hides"); n != 0 {
		t.Fatalf("評價已清除不寫隱藏，卻有 %d 筆", n)
	}
}

// 8.1-5：作者已關閉（買家 CLOSED、評價作者刪帳中）時 HIDE 仍成功：隱藏與還原不取擁有者的守門。
func TestHideWorksWhileTheAuthorIsDeactivated(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	storeID, _ := f.exposableStore(t)

	closed := int64(900000 + f.next())
	f.exec(t, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at)
		OVERRIDING SYSTEM VALUE VALUES ($1, $2, 'CLOSED', 'b', now(), now(), now())`, closed, 1000000+closed)
	_, ids := f.seedChat(t, closed, storeID, 3, 0)
	c := f.openStoreChatCase(t, ids[3], storeID)
	mustV[CaseDetail](t)(f.decide(t, c, ActionHide, policy.Spam))
	if n := f.count(t, "SELECT count(*) FROM im.hides WHERE message_id = $1 AND restored_at IS NULL", ids[3]); n != 1 {
		t.Fatalf("已關閉的買家寄的訊息仍要被隱藏：%d", n)
	}
	mustV[CaseDetail](t)(f.reverse(c.ID))
	if n := f.count(t, "SELECT count(*) FROM im.hides WHERE message_id = $1 AND restored_at IS NOT NULL", ids[3]); n != 1 {
		t.Fatalf("已關閉的買家寄的訊息仍要能還原：%d", n)
	}

	author := f.buyerProfile(t)
	reporter, _ := f.newBuyer(t)
	r := f.reviewBy(t, author, storeID, 2, "待刪帳")
	rc := f.submit(t, reporter, Target{Kind: TargetReview, ContentID: r.ID}, policy.Spam).Case
	if err := f.buyer.BeginDeletion(ctx, author.BuyerID); err != nil {
		t.Fatal(err)
	}
	mustV[CaseDetail](t)(f.decide(t, rc, ActionHide, policy.Spam))
	if n := f.count(t, "SELECT count(*) FROM review.hides WHERE review_id = $1 AND restored_at IS NULL", r.ID); n != 1 {
		t.Fatalf("刪帳中的作者的評價仍要被隱藏：%d", n)
	}
}

// 買家寄的聊天訊息與評價的 WARN、BAN 走作者（取自快照）：聊天案件的作者是店家時 WARN 回 FailedPrecondition，買家作者時警告記在 social。
func TestChatAndReviewWarnUseTheFrozenAuthor(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	reporter, _ := f.newBuyer(t)
	b, _ := f.newBuyer(t)
	_, ids := f.seedChat(t, reporter, storeID, 6, 0)
	storeCase := f.submit(t, reporter, Target{Kind: TargetChatMessage, ContentID: ids[2]}, policy.Harassment).Case
	if _, err := f.decide(t, storeCase, ActionWarn, policy.Harassment); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("店家寫的訊息不能警告買家：%v", err)
	}
	_, ids2 := f.seedChat(t, b, storeID, 3, 0)
	c := f.openStoreChatCase(t, ids2[3], storeID)
	mustV[CaseDetail](t)(f.decide(t, c, ActionWarn, policy.Harassment))
	if n := f.count(t, "SELECT count(*) FROM social.sanctions WHERE buyer_id = $1 AND source_ref = $2", b, SourceRefPrefix+c.ID.String()); n != 1 {
		t.Fatalf("警告紀錄 = %d", n)
	}
}

// 8.1-6：同一則訊息上 Decide（HIDE）、im 的抹除、同對話的 Send 並行，各跑 N 次：沒有死鎖，鎖序檢查器（testdb）沒有違規；不假設先後。
func TestHideRacesWithEraseAndSendWithoutDeadlock(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	const rounds = 8
	for i := range rounds {
		b, _ := f.newBuyer(t)
		_, ids := f.seedChat(t, b, storeID, 3, 0)
		c := f.openStoreChatCase(t, ids[3], storeID)
		errs := make([]error, 3)
		var wg sync.WaitGroup
		ops := []func() error{
			func() error { _, err := f.decide(t, c, ActionHide, policy.Spam); return err },
			func() error { return f.im.ErasePartyMessages(context.Background(), im.PartyBuyer, b) },
			func() error {
				_, err := f.im.Send(context.Background(), im.SendInput{RequestID: uuid.NewV4(), Sender: im.Party{Kind: im.PartyBuyer, BuyerID: b}, CounterpartID: storeID, Type: im.TypeText, Text: "並行送出"})
				return err
			},
		}
		for j, op := range ops {
			wg.Add(1)
			go func() {
				defer wg.Done()
				errs[j] = op()
			}()
		}
		wg.Wait()
		for j, err := range errs {
			var pgErr *pgconn.PgError
			switch {
			case err == nil:
			case errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001"):
				t.Errorf("第 %d 輪操作 %d 死鎖或序列化失敗：%v", i, j, err)
			case j != 2 && err != nil:
				t.Errorf("第 %d 輪操作 %d 失敗：%v", i, j, err)
			case apperr.KindOf(err) == apperr.KindInternal:
				t.Errorf("第 %d 輪的 Send 回了內部錯誤：%v", i, err)
			}
		}
		if n := f.count(t, "SELECT count(*) FROM im.hides WHERE message_id = $1 AND restored_at IS NULL", ids[3]); n != 1 {
			t.Errorf("第 %d 輪：HIDE 成功後訊息要有一筆未還原的隱藏：%d", i, n)
		}
	}
}

// 撤銷時內容已被清除（評價刪除）：同 Hide 的規則視為成功，撤銷仍記在案件上。殺死的變異：ReverseHide 在擁有者回 NotFound 時回錯。
func TestReverseHideOfAPurgedReviewStillRecordsTheReversal(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	author := f.buyerProfile(t)
	reporter, _ := f.newBuyer(t)
	r := f.reviewBy(t, author, storeID, 3, "普通")
	c := f.submit(t, reporter, Target{Kind: TargetReview, ContentID: r.ID}, policy.Spam).Case
	mustV[CaseDetail](t)(f.decide(t, c, ActionHide, policy.Spam))
	f.exec(t, "DELETE FROM review.reviews WHERE id = $1", r.ID)

	d, err := f.reverse(c.ID)
	if err != nil {
		t.Fatalf("內容已清除的撤銷要成功：%v", err)
	}
	if d.Case.Reversal == nil || d.Case.ClosedAt == nil {
		t.Fatalf("案件維持結案並記下撤銷：%+v", d.Case)
	}
	if n := f.count(t, "SELECT count(*) FROM adminaudit.records WHERE action = $1 AND target_id = $2 AND detail->>'restored' = 'false'", reverseAction, c.ID.String()); n != 1 {
		t.Fatalf("內容已清除時稽核要記 restored=false：%d", n)
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND reversed_at IS NOT NULL AND reversed_by_admin_id = 9", c.ID); n != 1 {
		t.Fatalf("reversed_* 要寫入：%d", n)
	}
}

// 冪等的 Hide 讓後到的案件沿用先到案件的那一筆：撤銷後到的案件不能還原別案的隱藏（FailedPrecondition，內容仍隱藏），撤銷先到的案件才還原。
// 殺死的變異：Restore 忽略 source_ref（B 的撤銷會還原 A 的隱藏）。
func TestReverseOfALaterCaseDoesNotRestoreAnEarlierCasesHide(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	b, _ := f.newBuyer(t)
	conv, ids := f.seedChat(t, b, storeID, 7, 0)
	party := im.Party{Kind: im.PartyBuyer, BuyerID: b}
	a := f.openStoreChatCase(t, ids[7], storeID)
	mustV[CaseDetail](t)(f.decide(t, a, ActionHide, policy.Spam))
	bc := f.cloneCase(t, a)
	mustV[CaseDetail](t)(f.decide(t, bc, ActionHide, policy.Spam))

	if _, err := f.reverse(bc.ID); kindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("後到案件的撤銷：%v", err)
	}
	if hidden, _ := f.hidden(t, party, conv, 7); !hidden {
		t.Fatal("別案的隱藏不能被還原")
	}
	if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND reversed_at IS NOT NULL", bc.ID); n != 0 {
		t.Fatal("失敗的撤銷不能留下紀錄")
	}
	mustV[CaseDetail](t)(f.reverse(a.ID))
	if hidden, _ := f.hidden(t, party, conv, 7); hidden {
		t.Fatal("撤銷先到的案件要還原")
	}
}

// 第二個案件沿用第一個案件的隱藏（冪等 Hide）後，撤銷第二個回 FailedPrecondition、內容仍隱藏、不留紀錄；撤銷第一個才還原。
// 殺死的變異：review／social 的 Restore 忽略 source_ref。
func TestReverseOfALaterCaseDoesNotRestoreAnEarlierCasesHideForReviewAndComment(t *testing.T) {
	t.Parallel()
	f := setup(t)
	storeID, _ := f.exposableStore(t)
	author := f.buyerProfile(t)
	r := f.reviewBy(t, author, storeID, 3, "普通")
	w := f.world(t)
	cases := []struct {
		name    string
		target  Target
		visible func() bool
	}{
		{"review", Target{Kind: TargetReview, ContentID: r.ID}, func() bool {
			_, err := f.review.GetReview(context.Background(), r.ID, 0)
			return err == nil
		}},
		{"comment", commentTarget(w.comment), func() bool { return f.readable(t, social.TargetComment, w.comment.ID) }},
	}
	for _, tc := range cases {
		a := f.openCase(t, tc.target)
		mustV[CaseDetail](t)(f.decide(t, a, ActionHide, policy.Spam))
		b := f.cloneCase(t, a)
		mustV[CaseDetail](t)(f.decide(t, b, ActionHide, policy.Spam))
		if _, err := f.reverse(b.ID); kindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("%s：後到案件的撤銷：%v", tc.name, err)
		}
		if tc.visible() {
			t.Fatalf("%s：別案的隱藏不能被還原", tc.name)
		}
		if n := f.count(t, "SELECT count(*) FROM moderation.cases WHERE id = $1 AND reversed_at IS NOT NULL", b.ID); n != 0 {
			t.Fatalf("%s：失敗的撤銷不能留下紀錄", tc.name)
		}
		mustV[CaseDetail](t)(f.reverse(a.ID))
		if !tc.visible() {
			t.Fatalf("%s：撤銷先到的案件要還原", tc.name)
		}
	}
}
