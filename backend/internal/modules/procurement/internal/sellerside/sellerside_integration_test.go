//go:build integration

package sellerside_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/run"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/sellerside"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAnotherStoreAndAnUninvitedStoreSeeNothingAndCannotWrite(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	if _, err := svc.Get(ctx, outsider, f.publication); err == nil {
		t.Fatal("沒被邀請的店讀得到詢價")
	} else {
		wantKind(t, err, apperr.KindNotFound)
	}
	_, err := svc.Get(ctx, invitedStore, ids.New[ids.RfqPublicationID](uuid.NewV7))
	wantKind(t, err, apperr.KindNotFound)
	page, err := svc.List(ctx, outsider, 0, "")
	must(t, err)
	if len(page.Items) != 0 {
		t.Fatalf("沒被邀請的店列得到 %d 筆", len(page.Items))
	}
	_, err = svc.Submit(ctx, f.submitIn(outsider, uuid.NewV7(), "", f.validQuote()))
	wantKind(t, err, apperr.KindNotFound)
	_, err = svc.Decline(ctx, outsider, f.publication, "")
	wantKind(t, err, apperr.KindNotFound)
	if n := f.count("procurement.seller_responses"); n != 0 {
		t.Fatalf("被擋下的寫入不該留下回價列：%d", n)
	}
}

func TestStoreCannotTouchAnotherStoresResponse(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	mine := f.submit(invitedStore, "", f.validQuote())
	svc := f.service()
	if _, err := svc.Withdraw(ctx, otherInvitedStore, f.publication, mine.ResponseID, "1", ""); err == nil {
		t.Fatal("別家的回價被撤回")
	} else {
		wantKind(t, err, apperr.KindNotFound)
	}
	other := f.submit(otherInvitedStore, "", f.validQuote())
	_, err := svc.Withdraw(ctx, otherInvitedStore, f.publication, mine.ResponseID, "1", "")
	wantKind(t, err, apperr.KindNotFound)
	d, err := svc.Get(ctx, otherInvitedStore, f.publication)
	must(t, err)
	if d.Latest == nil || d.Latest.ResponseID != other.ResponseID || d.Latest.ResponseID == mine.ResponseID {
		t.Fatalf("Get 只能含自己的回價：%+v", d.Latest)
	}
}

func TestReadsCreateNoRows(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	if _, err := f.service().Get(ctx, invitedStore, f.publication); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service().List(ctx, invitedStore, 0, ""); err != nil {
		t.Fatal(err)
	}
	if n := f.count("procurement.seller_responses"); n != 0 {
		t.Fatalf("讀取建了 %d 列回價身分列", n)
	}
}

func TestGetReturnsTheSellerFacingContentAndSummary(t *testing.T) {
	f := newFixture(t)
	d, err := f.service().Get(t.Context(), invitedStore, f.publication)
	must(t, err)
	if d.Summary.PublicationID != f.publication || d.Summary.Version != 1 || d.Summary.SellerFacingHash != f.hash {
		t.Fatalf("摘要 = %+v", d.Summary)
	}
	p := d.Payload
	if p.Item != "帆布袋" || p.Unit == nil || p.LowerBoundAmount != 100 || p.UpperBoundAmount != 200 || d.Acceptance != nil || d.Latest != nil {
		t.Fatalf("內容 = %+v", d)
	}
	if p.DeliveryArea != (model.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"}) {
		t.Fatalf("送達地區 = %+v", p.DeliveryArea)
	}
	page, err := f.service().List(t.Context(), invitedStore, 0, "")
	must(t, err)
	read, err := json.Marshal([]any{d, page})
	must(t, err)
	for _, detail := range []string{"收件人甲", "0912345678", "秘密路一段99號", "秘密樓層7F"} {
		if strings.Contains(string(read), detail) {
			t.Errorf("賣家讀到收件明細 %q：%s", detail, read)
		}
	}
}

func TestBuyerDeletedKeepsTheInviteReadableButClosesWrites(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.submit(invitedStore, "", f.validQuote())
	must(t, f.leave(ctx, f.buyer))
	svc := f.service()
	d, err := svc.Get(ctx, invitedStore, f.publication)
	must(t, err)
	if d.Payload.Item != "帆布袋" || d.Latest == nil || d.Summary.SellerFacingHash != f.hash {
		t.Fatalf("買家刪除後被邀請的店要讀得到完整內容：%+v", d)
	}
	page, err := svc.List(ctx, invitedStore, 0, "")
	must(t, err)
	if d.WriteClosedReason != model.WriteClosedRequesterDeleted {
		t.Fatalf("買家停用後不能再回價，原因 %q", d.WriteClosedReason)
	}
	if len(page.Items) != 1 || page.Items[0].WriteClosedReason != model.WriteClosedRequesterDeleted {
		t.Fatalf("買家刪除後清單 %+v", page.Items)
	}
	_, err = svc.Get(ctx, outsider, f.publication)
	wantKind(t, err, apperr.KindNotFound)
	_, err = svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "1", f.validQuote()))
	wantClosed(t, err, apperr.ReasonRfqRequesterDeleted)
	_, err = svc.Withdraw(ctx, invitedStore, f.publication, d.Latest.ResponseID, "1", "")
	wantClosed(t, err, apperr.ReasonRfqRequesterDeleted)
	if _, err := f.d.Pool().Exec(ctx, "UPDATE procurement.rfq_publications SET buyer_id = NULL WHERE id = $1", f.publication); err != nil {
		t.Fatal(err)
	}
	if d, err := svc.Get(ctx, invitedStore, f.publication); err != nil || d.Payload.Item != "帆布袋" {
		t.Fatalf("買家資料清除後被邀請的店仍要讀得到內容：%+v, %v", d, err)
	} else if d.WriteClosedReason != model.WriteClosedRequesterDeleted {
		t.Fatalf("匿名化的詢價者照舊視為離開，原因 %q", d.WriteClosedReason)
	}
	if _, err := f.d.Pool().Exec(ctx, "UPDATE procurement.rfq_publications SET buyer_id = $2 WHERE id = $1", f.publication, f.buyer); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Decline(ctx, invitedStore, f.publication, "CLOSED"); err != nil {
		t.Fatalf("買家刪除後仍可婉拒：%v", err)
	}
}

func TestListPagesByPublishTimeNewestFirst(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	second := f.sibling(idfixture.Buyer(2), start.Add(time.Minute))
	third := f.sibling(idfixture.Buyer(3), start.Add(2*time.Minute))
	f.submit(invitedStore, "", f.validQuote())
	svc := f.service()
	first, err := svc.List(ctx, invitedStore, 2, "")
	must(t, err)
	if len(first.Items) != 2 || first.Items[0].Summary.PublicationID != third.publication || first.Items[1].Summary.PublicationID != second.publication || first.NextPageToken == "" {
		t.Fatalf("第一頁 = %+v", first.Items)
	}
	if first.Items[0].LatestResponseStatus != nil || first.Items[1].LatestResponseStatus != nil {
		t.Fatalf("沒回價的詢價沒有回價狀態 = %+v", first.Items)
	}
	rest, err := svc.List(ctx, invitedStore, 2, first.NextPageToken)
	must(t, err)
	if len(rest.Items) != 1 || rest.Items[0].Summary.PublicationID != f.publication || rest.NextPageToken != "" {
		t.Fatalf("第二頁 = %+v", rest.Items)
	}
	if st := rest.Items[0].LatestResponseStatus; st == nil || *st != model.ResponseActive {
		t.Fatalf("已送出的詢價狀態 = %v", st)
	}
	_, err = svc.List(ctx, invitedStore, -1, "")
	wantKind(t, err, apperr.KindInvalidInput)
	_, err = svc.List(ctx, invitedStore, 0, "not-a-token")
	wantKind(t, err, apperr.KindInvalidInput)
}

func TestSubmitCreatesAnImmutableVersionWhoseHashMatchesTheBuyersList(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	days := int32(30)
	promised := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	q := f.validQuote()
	q.HandlingDays, q.PromisedDeliveryDate, q.OfferedQuantity = &days, &promised, 12
	v := f.submit(invitedStore, "", q)
	if v.Version != 1 || v.Replayed || v.Status != model.ResponseActive || v.SupersededByVersion != 0 || v.Quote.Currency != "TWD" || v.Quote.OfferedQuantity != 12 ||
		v.Quote.HandlingDays != 30 || !v.SubmittedAt.Equal(start) || !v.Quote.ValidUntil.Equal(start.AddDate(0, 0, 7)) ||
		v.Quote.PromisedDeliveryDate == nil || !v.Quote.PromisedDeliveryDate.Equal(promised) {
		t.Fatalf("送出結果 = %+v", v)
	}
	page, err := f.buyerQuotes().List(ctx, quote.ListInput{BuyerID: f.buyer, RequestID: f.request, PublicationID: f.publication})
	must(t, err)
	if len(page.Responses) != 1 || page.Responses[0].PayloadHash != v.PayloadHash {
		t.Fatalf("買家端列出的 payload_hash %+v 要等於賣家送出時回的 %s", page.Responses, v.PayloadHash)
	}
	d, err := f.service().Get(ctx, invitedStore, f.publication)
	must(t, err)
	if d.Latest == nil || d.Latest.PayloadHash != v.PayloadHash || d.Latest.Version != 1 {
		t.Fatalf("Get 的 latest = %+v", d.Latest)
	}
	if !v.OutsideRange {
		t.Error("貨款 1000、數量 12 件，區間 1200 到 2400，要標示在區間外")
	}
}

func TestSubmitOutsideRangeIsFlaggedFromTheApprovalRange(t *testing.T) {
	f := newFixture(t)
	q := f.validQuote()
	q.OfferedQuantity = 3
	q.GoodsAmount, q.TotalAmount = 100, 150
	v := f.submit(invitedStore, "", q)
	if !v.OutsideRange {
		t.Fatalf("貨款 100 低於 3 件的區間 300 到 600：%+v", v)
	}
	q.GoodsAmount, q.TotalAmount = 400, 450
	if v2 := f.submit(invitedStore, "1", q); v2.OutsideRange {
		t.Fatalf("貨款 400 在區間內：%+v", v2)
	}
}

func TestSellersSeeTheSpecAndTheExactMatchRequirement(t *testing.T) {
	f := newFixture(t)
	f.revise(func(p *store.InsertRevisionParams) { p.Spec = ptr("米白 40×35 公分") })
	f.exactMatch = true
	publication, _ := f.publish()
	d, err := f.service().Get(t.Context(), invitedStore, publication)
	must(t, err)
	if d.Payload.Spec != "米白 40×35 公分" || !d.Payload.ExactMatchRequired {
		t.Fatalf("賣家內容 = %+v", d.Payload)
	}
}

func TestSubmitReplayReturnsTheFirstVersionBeforeAnyOtherCheck(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	cid := uuid.NewV7()
	in := f.submitIn(invitedStore, cid, "", f.validQuote())
	first, err := svc.Submit(ctx, in)
	must(t, err)
	again, err := svc.Submit(ctx, in)
	must(t, err)
	if !again.Replayed || again.Version != 1 || again.ResponseID != first.ResponseID || again.PayloadHash != first.PayloadHash {
		t.Fatalf("重送 = %+v", again)
	}
	if n := f.count("procurement.seller_response_versions"); n != 1 {
		t.Fatalf("重送不該多一個版本：%d", n)
	}
	if _, err := svc.Decline(ctx, invitedStore, f.publication, ""); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(30 * 24 * time.Hour)
	f.exec(`UPDATE procurement.rfq_publications SET buyer_id = NULL WHERE id = $1`, f.publication)
	replayed, err := svc.Submit(ctx, in)
	must(t, err)
	if !replayed.Replayed || replayed.Version != 1 || replayed.Status != model.ResponseExpired {
		t.Fatalf("婉拒與過期之後的重送 = %+v", replayed)
	}
}

func TestSubmitReplayWithDifferentExpectedFieldsIsRejected(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	cid := uuid.NewV7()
	in := f.submitIn(invitedStore, cid, "", f.validQuote())
	_, err := svc.Submit(ctx, in)
	must(t, err)
	for name, mutate := range map[string]func(*sellerside.SubmitInput){
		"expected_publication_version":        func(i *sellerside.SubmitInput) { i.ExpectedPublicationVersion = "2" },
		"expected_seller_facing_payload_hash": func(i *sellerside.SubmitInput) { i.ExpectedSellerFacingHash = "stale" },
		"expected_seller_response_version":    func(i *sellerside.SubmitInput) { i.ExpectedResponseVersion = "1" },
	} {
		changed := in
		mutate(&changed)
		_, err := svc.Submit(ctx, changed)
		wantKind(t, err, apperr.KindInvalidInput)
		if msg := err.Error(); !strings.Contains(msg, "client_request_id") {
			t.Errorf("%s：要指向 client_request_id：%v", name, err)
		}
	}
	if n := f.count("procurement.seller_response_versions"); n != 1 {
		t.Fatalf("不同的重送不該建版本：%d", n)
	}
}

func TestListPageTokensAreBoundToTheirList(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	if _, err := svc.List(ctx, invitedStore, 0, quote.EncodeToken(quote.TokenSellerResponses, f.now, ids.New[ids.SellerResponseID](uuid.NewV7))); err == nil {
		t.Fatal("買家回價列表的 token 不能給賣家的詢價列表用")
	} else {
		wantKind(t, err, apperr.KindInvalidInput)
	}
	f.sibling(idfixture.OffsetBuyer(buyerID, 1), f.now.Add(time.Hour))
	first, err := svc.List(ctx, invitedStore, 1, "")
	must(t, err)
	if first.NextPageToken == "" {
		t.Fatal("要有下一頁")
	}
	_, err = f.buyerQuotes().List(ctx, quote.ListInput{BuyerID: f.buyer, RequestID: f.request, PublicationID: f.publication, PageToken: first.NextPageToken})
	wantKind(t, err, apperr.KindInvalidInput)
}

func TestSubmitReplayWithDifferentContentIsRejected(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cid := uuid.NewV7()
	_, err := f.service().Submit(ctx, f.submitIn(invitedStore, cid, "", f.validQuote()))
	must(t, err)
	changed := f.validQuote()
	changed.GoodsAmount, changed.TotalAmount = 1001, 1051
	_, err = f.service().Submit(ctx, f.submitIn(invitedStore, cid, "", changed))
	wantKind(t, err, apperr.KindInvalidInput)
	if n := f.count("procurement.seller_response_versions"); n != 1 {
		t.Fatalf("內容不同的重送不該建版本：%d", n)
	}
	changed = f.validQuote()
	changed.SpecNote = "另一份規格"
	_, err = f.service().Submit(ctx, f.submitIn(invitedStore, cid, "", changed))
	wantKind(t, err, apperr.KindInvalidInput)
	changed = f.validQuote()
	changed.ValidDays = 14
	_, err = f.service().Submit(ctx, f.submitIn(invitedStore, cid, "", changed))
	wantKind(t, err, apperr.KindInvalidInput)
}

func TestSubmitVersionAndPublicationChecks(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	in := f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote())
	bad := in
	bad.ExpectedSellerFacingHash = "stale"
	_, err := svc.Submit(ctx, bad)
	wantConflict(t, err, quote.TargetPublication)
	bad = in
	bad.ExpectedPublicationVersion = "2"
	_, err = svc.Submit(ctx, bad)
	wantConflict(t, err, quote.TargetPublication)
	bad = in
	bad.ExpectedResponseVersion = "1"
	_, err = svc.Submit(ctx, bad)
	wantConflict(t, err, quote.TargetSellerResponse)
	if _, err := svc.Submit(ctx, in); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote()))
	wantConflict(t, err, quote.TargetSellerResponse)
	v2, err := svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "1", f.validQuote()))
	must(t, err)
	if v2.Version != 2 {
		t.Fatalf("第二版 = %+v", v2)
	}
	_, err = svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "1", f.validQuote()))
	wantConflict(t, err, quote.TargetSellerResponse)
	d, err := svc.Get(ctx, invitedStore, f.publication)
	must(t, err)
	if d.Latest == nil || d.Latest.Version != 2 {
		t.Fatalf("目前版本 = %+v", d.Latest)
	}
	if n := f.count("procurement.seller_response_versions"); n != 2 {
		t.Fatalf("版本數 = %d", n)
	}
}

func TestSubmitValidatesTheQuote(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	cases := map[string]func(*model.QuoteInput){
		"金額恆等式不成立":    func(q *model.QuoteInput) { q.TotalAmount = 1 },
		"規格說明 1001 字": func(q *model.QuoteInput) { q.SpecNote = strings.Repeat("字", 1001) },
		"有效天數不在清單":    func(q *model.QuoteInput) { q.ValidDays = 15 },
		"缺少數量":        func(q *model.QuoteInput) { q.OfferedQuantity = 0 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			q := f.validQuote()
			mutate(&q)
			_, err := f.service().Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", q))
			wantKind(t, err, apperr.KindInvalidInput)
		})
	}
	if n := f.count("procurement.seller_response_versions"); n != 0 {
		t.Fatalf("驗證失敗的送出留下 %d 個版本", n)
	}
	longNote := f.validQuote()
	longNote.SpecNote = strings.Repeat("字", 1000)
	if _, err := f.service().Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", longNote)); err != nil {
		t.Fatalf("1000 字的規格說明要通過：%v", err)
	}
}

func TestEveryWriteBlockConditionClosesSubmitAndAllButTheDeadlineCloseWithdraw(t *testing.T) {
	type blocker struct {
		name   string
		reason apperr.Reason
		closed string
		apply  func(f *fixture)
	}
	blockers := []blocker{
		{"賣家已婉拒", apperr.ReasonRfqDeclinedBySeller, model.WriteClosedDeclined, func(f *fixture) {
			if _, err := f.service().Decline(context.Background(), invitedStore, f.publication, "NO"); err != nil {
				f.t.Fatal(err)
			}
		}},
		{"需求有進行中的成交", apperr.ReasonRfqCheckoutAlreadyActive, model.WriteClosedActiveAcceptance, func(f *fixture) {
			r := f.submit(otherInvitedStore, "", f.validQuote())
			if _, err := f.buyerQuotes().Accept(context.Background(), quote.AcceptInput{
				BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ResponseID: r.ResponseID, ExpectedVersion: 1, ExpectedSellerFacingHash: f.hash, Recipient: recipient(),
			}); err != nil {
				f.t.Fatal(err)
			}
		}},
		{"買家已刪除", apperr.ReasonRfqRequesterDeleted, model.WriteClosedRequesterDeleted, func(f *fixture) {
			f.exec(`UPDATE procurement.rfq_publications SET buyer_id = NULL WHERE id = $1`, f.publication)
		}},
		{"回價期限已過", apperr.ReasonRfqResponseDeadlinePassed, model.WriteClosedDeadlinePassed, func(f *fixture) {
			f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-22'`)
		}},
		{"買家已結束詢價", apperr.ReasonRfqRequestClosed, model.WriteClosedRequestClosed, func(f *fixture) { f.closeConversation() }},
	}
	for _, b := range blockers {
		t.Run(b.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()
			mine := f.submit(invitedStore, "", f.validQuote())
			b.apply(f)
			svc := f.service()
			d, err := svc.Get(ctx, invitedStore, f.publication)
			must(t, err)
			f.hash = d.Summary.SellerFacingHash
			_, err = svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "1", f.validQuote()))
			wantClosed(t, err, b.reason)
			_, err = svc.Withdraw(ctx, invitedStore, f.publication, mine.ResponseID, "1", "")
			if b.closed == model.WriteClosedDeadlinePassed {
				must(t, err)
			} else {
				wantClosed(t, err, b.reason)
			}
			if n := f.count("procurement.seller_response_versions WHERE seller_response_id = $1", mine.ResponseID); n != 1 {
				t.Fatalf("被擋下的寫入留下版本：%d", n)
			}
			got, err := svc.Get(ctx, invitedStore, f.publication)
			if err != nil || got.Latest == nil {
				t.Fatalf("停止寫入後讀取照常：%v", err)
			}
			if got.WriteClosedReason != b.closed {
				t.Fatalf("詳情的停止寫入原因 = %q，預期 %q", got.WriteClosedReason, b.closed)
			}
			page, err := svc.List(ctx, invitedStore, 0, "")
			if err != nil || len(page.Items) != 1 || page.Items[0].WriteClosedReason != b.closed {
				t.Fatalf("清單的停止寫入原因：%v、%+v", err, page.Items)
			}
		})
	}
}

func TestWhenSeveralCausesHoldTheFirstInPriorityOrderWins(t *testing.T) {
	declined := func(f *fixture) {
		f.exec(`INSERT INTO procurement.seller_responses (id, publication_id, request_id, store_id, write_closed_at, write_closed_reason, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, 'DECLINED', $5, $5)
			ON CONFLICT (publication_id, store_id) DO UPDATE SET write_closed_at = $5, write_closed_reason = 'DECLINED'`, uuid.NewV7(), f.publication, f.request, invitedStore, start)
	}
	deleted := func(f *fixture) {
		f.exec(`UPDATE procurement.rfq_publications SET buyer_id = NULL WHERE id = $1`, f.publication)
	}
	deadline := func(f *fixture) {
		f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-22'`)
	}
	active := func(f *fixture) {
		r := f.submit(otherInvitedStore, "", f.validQuote())
		if _, err := f.buyerQuotes().Accept(context.Background(), quote.AcceptInput{
			BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ResponseID: r.ResponseID, ExpectedVersion: 1, ExpectedSellerFacingHash: f.hash, Recipient: recipient(),
		}); err != nil {
			f.t.Fatal(err)
		}
	}
	closed := func(f *fixture) { f.closeConversation() }
	changed := func(f *fixture) {
		f.revise(func(p *store.InsertRevisionParams) { p.Locality = ptr("63000030") })
	}
	cases := []struct {
		name   string
		apply  []func(*fixture)
		reason apperr.Reason
		closed string
	}{
		{"只有期限已過", []func(*fixture){deadline}, apperr.ReasonRfqResponseDeadlinePassed, model.WriteClosedDeadlinePassed},
		{"婉拒與買家已刪除", []func(*fixture){deleted, declined}, apperr.ReasonRfqDeclinedBySeller, model.WriteClosedDeclined},
		{"婉拒與期限已過", []func(*fixture){deadline, declined}, apperr.ReasonRfqDeclinedBySeller, model.WriteClosedDeclined},
		{"婉拒與進行中的成交", []func(*fixture){active, declined}, apperr.ReasonRfqDeclinedBySeller, model.WriteClosedDeclined},
		{"買家已刪除與期限已過", []func(*fixture){deadline, deleted}, apperr.ReasonRfqRequesterDeleted, model.WriteClosedRequesterDeleted},
		{"買家已刪除與進行中的成交", []func(*fixture){active, deleted}, apperr.ReasonRfqRequesterDeleted, model.WriteClosedRequesterDeleted},
		{"期限已過與進行中的成交", []func(*fixture){active, deadline}, apperr.ReasonRfqCheckoutAlreadyActive, model.WriteClosedActiveAcceptance},
		{"期限已過與需求已改變", []func(*fixture){changed, deadline}, apperr.ReasonRfqRequestChanged, model.WriteClosedRequestChanged},
		{"婉拒與買家已結束", []func(*fixture){closed, declined}, apperr.ReasonRfqDeclinedBySeller, model.WriteClosedDeclined},
		{"買家已刪除與買家已結束", []func(*fixture){closed, deleted}, apperr.ReasonRfqRequesterDeleted, model.WriteClosedRequesterDeleted},
		{"買家已結束與期限已過", []func(*fixture){deadline, closed}, apperr.ReasonRfqRequestClosed, model.WriteClosedRequestClosed},
		{"買家已結束與進行中的成交", []func(*fixture){active, closed}, apperr.ReasonRfqRequestClosed, model.WriteClosedRequestClosed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()
			for _, apply := range c.apply {
				apply(f)
			}
			svc := f.service()
			f.hash = f.currentHash()
			_, err := svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote()))
			wantClosed(t, err, c.reason)
			d, err := svc.Get(ctx, invitedStore, f.publication)
			must(t, err)
			if d.WriteClosedReason != c.closed {
				t.Fatalf("詳情的停止寫入原因 = %q，預期 %q", d.WriteClosedReason, c.closed)
			}
			page, err := svc.List(ctx, invitedStore, 0, "")
			must(t, err)
			if len(page.Items) != 1 || page.Items[0].WriteClosedReason != c.closed {
				t.Fatalf("清單的停止寫入原因：%+v", page.Items)
			}
		})
	}
}

func TestAWritableInviteReportsNoClosureReason(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	d, err := f.service().Get(ctx, invitedStore, f.publication)
	must(t, err)
	page, err := f.service().List(ctx, invitedStore, 0, "")
	must(t, err)
	if d.WriteClosedReason != "" || len(page.Items) != 1 || page.Items[0].WriteClosedReason != "" {
		t.Fatalf("可寫入的邀請不該有停止寫入原因：%q、%+v", d.WriteClosedReason, page.Items)
	}
}

func TestADeadlineOfTodayStillAllowsWritesAndAFailedOrderReopensThem(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-23'`)
	d, err := f.service().Get(ctx, invitedStore, f.publication)
	must(t, err)
	f.hash = d.Summary.SellerFacingHash
	mine := f.submit(otherInvitedStore, "", f.validQuote())
	a, err := f.buyerQuotes().Accept(ctx, quote.AcceptInput{BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ResponseID: mine.ResponseID, ExpectedVersion: 1, ExpectedSellerFacingHash: f.hash, Recipient: recipient()})
	must(t, err)
	_, err = f.service().Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote()))
	wantClosed(t, err, apperr.ReasonRfqCheckoutAlreadyActive)
	must(f.t, f.buyerQuotes().OnOrderCancelled(context.Background(), ordering.OrderCancelled{OrderNo: a.OrderNo}))
	if _, err := f.service().Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote())); err != nil {
		t.Fatalf("建單失敗後賣家要能再寫入：%v", err)
	}
}

func TestWithdrawIsATargetStateMethod(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	_, err := svc.Withdraw(ctx, invitedStore, f.publication, ids.New[ids.SellerResponseID](uuid.NewV7), "1", "")
	wantKind(t, err, apperr.KindNotFound)
	r := f.submit(invitedStore, "", f.validQuote())
	_, err = svc.Withdraw(ctx, invitedStore, f.publication, r.ResponseID, "", "")
	wantKind(t, err, apperr.KindInvalidInput)
	_, err = svc.Withdraw(ctx, invitedStore, f.publication, r.ResponseID, "1", strings.Repeat("a", 65))
	wantKind(t, err, apperr.KindInvalidInput)
	_, err = svc.Withdraw(ctx, invitedStore, f.publication, r.ResponseID, "2", "")
	wantConflict(t, err, quote.TargetSellerResponse)
	c, err := svc.Withdraw(ctx, invitedStore, f.publication, r.ResponseID, "1", "  PRICE_CHANGED ")
	must(t, err)
	if c.WithdrawnVersion != 1 || c.LatestVersion != 1 || c.WriteClosedAt != nil || c.ResponseID != r.ResponseID {
		t.Fatalf("結案狀態 = %+v", c)
	}
	var code string
	var at time.Time
	must(t, f.d.Pool().QueryRow(ctx, `SELECT withdrawn_reason_code, withdrawn_at FROM procurement.seller_responses WHERE id = $1`, r.ResponseID).Scan(&code, &at))
	if code != "PRICE_CHANGED" {
		t.Fatalf("原因代碼 = %q", code)
	}
	f.now = f.now.Add(time.Hour)
	again, err := svc.Withdraw(ctx, invitedStore, f.publication, r.ResponseID, "1", "OTHER")
	must(t, err)
	var code2 string
	var at2 time.Time
	must(t, f.d.Pool().QueryRow(ctx, `SELECT withdrawn_reason_code, withdrawn_at FROM procurement.seller_responses WHERE id = $1`, r.ResponseID).Scan(&code2, &at2))
	if !reflect.DeepEqual(again, c) || code2 != code || !at2.Equal(at) {
		t.Fatalf("重複撤回要原樣回第一次的結果：%+v %q %v", again, code2, at2)
	}
	d, err := svc.Get(ctx, invitedStore, f.publication)
	must(t, err)
	if d.Latest == nil || d.Latest.Status != model.ResponseWithdrawn {
		t.Fatalf("撤回後的狀態 = %+v", d.Latest)
	}
	v2 := f.submit(invitedStore, "1", f.validQuote())
	if v2.Version != 2 || v2.Status != model.ResponseActive {
		t.Fatalf("撤回後重新報價 = %+v", v2)
	}
}

func TestDeclineIsIdempotentAndKeepsTheFirstClosure(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	r := f.submit(invitedStore, "", f.validQuote())
	c, err := svc.Decline(ctx, invitedStore, f.publication, " BUSY ")
	must(t, err)
	if c.WriteClosedAt == nil || c.WriteClosedReason != "DECLINED" || c.ResponseID != r.ResponseID || c.LatestVersion != 1 {
		t.Fatalf("結案狀態 = %+v", c)
	}
	f.now = f.now.Add(time.Hour)
	again, err := svc.Decline(ctx, invitedStore, f.publication, "OTHER")
	must(t, err)
	if again.ResponseID != c.ResponseID || again.PublicationID != c.PublicationID || again.LatestVersion != c.LatestVersion ||
		again.WithdrawnVersion != c.WithdrawnVersion || again.WriteClosedReason != c.WriteClosedReason ||
		again.WriteClosedAt == nil || !again.WriteClosedAt.Equal(*c.WriteClosedAt) {
		t.Fatalf("重複婉拒要回第一次的結果：%+v 與 %+v", again, c)
	}
	var code string
	must(t, f.d.Pool().QueryRow(ctx, `SELECT write_closed_reason_code FROM procurement.seller_responses WHERE id = $1`, r.ResponseID).Scan(&code))
	if code != "BUSY" {
		t.Fatalf("要保留第一次的原因：%q", code)
	}
	_, err = svc.Decline(ctx, invitedStore, f.publication, strings.Repeat("a", 65))
	wantKind(t, err, apperr.KindInvalidInput)
	page, err := f.buyerQuotes().List(ctx, quote.ListInput{BuyerID: f.buyer, RequestID: f.request, PublicationID: f.publication})
	must(t, err)
	if len(page.Responses) != 1 || page.Responses[0].Acceptability != model.AcceptabilityIneligible {
		t.Fatalf("婉拒後買家端 = %+v", page.Responses)
	}
	d, err := svc.Decline(ctx, otherInvitedStore, f.publication, "")
	must(t, err)
	var n int
	must(t, f.d.Pool().QueryRow(ctx, `SELECT count(*) FROM procurement.seller_responses WHERE id = $1 AND write_closed_reason_code IS NULL`, d.ResponseID).Scan(&n))
	if n != 1 {
		t.Fatal("沒填原因要存 NULL")
	}
}

func TestSuspendedAndRetiredStoresAreRefused(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	f.stores.set(true, false)
	_, err := svc.List(ctx, invitedStore, 0, "")
	wantKind(t, err, apperr.KindPermissionDenied)
	_, err = svc.Get(ctx, invitedStore, f.publication)
	wantKind(t, err, apperr.KindPermissionDenied)
	_, err = svc.Withdraw(ctx, invitedStore, f.publication, ids.New[ids.SellerResponseID](uuid.NewV7), "1", "")
	wantKind(t, err, apperr.KindPermissionDenied)
	_, err = svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote()))
	wantKind(t, err, apperr.KindPermissionDenied)
	_, err = svc.Decline(ctx, invitedStore, f.publication, "")
	wantKind(t, err, apperr.KindPermissionDenied)
	f.stores.set(false, true)
	_, err = svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote()))
	wantKind(t, err, apperr.KindNotFound)
	if n := f.count("procurement.seller_responses"); n != 0 {
		t.Fatalf("被拒絕的寫入留下 %d 列", n)
	}
}

func TestSubmitAndAcceptSerializeOnTheResponseRow(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	first := f.submit(invitedStore, "", f.validQuote())
	var wg sync.WaitGroup
	var submitErr, acceptErr error
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, submitErr = f.service().Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "1", f.validQuote()))
	}()
	go func() {
		defer wg.Done()
		_, acceptErr = f.buyerQuotes().Accept(ctx, quote.AcceptInput{
			BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ResponseID: first.ResponseID, ExpectedVersion: 1, ExpectedSellerFacingHash: f.hash, Recipient: recipient(),
		})
	}()
	wg.Wait()
	versions := f.count("procurement.seller_response_versions")
	accepts := f.count("procurement.buyer_quote_acceptances")
	switch {
	case submitErr == nil && acceptErr != nil:
		wantConflict(t, acceptErr, quote.TargetSellerResponse)
		if versions != 2 || accepts != 0 {
			t.Fatalf("賣家先改價：版本 %d、接受單 %d", versions, accepts)
		}
	case submitErr != nil && acceptErr == nil:
		wantClosed(t, submitErr, apperr.ReasonRfqCheckoutAlreadyActive)
		if versions != 1 || accepts != 1 {
			t.Fatalf("買家先接受：版本 %d、接受單 %d", versions, accepts)
		}
	default:
		t.Fatalf("兩邊要恰好一個成功：送出 %v、接受 %v", submitErr, acceptErr)
	}
}

func TestABuyerLeavingAfterTheSellerCheckDoesNotWaitAndTheQuoteStands(t *testing.T) {
	f := newFixture(t)
	svc := f.service()
	clocks := 0
	svc.Now = func() time.Time {
		clocks++
		if clocks == 2 {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := f.d.InTx(ctx, func(ctx context.Context) error {
				if err := f.leave(ctx, f.buyer); err != nil {
					return err
				}
				return f.stopper().StopBuyer(ctx, f.buyer)
			}); err != nil {
				t.Errorf("買家離開的交易不該等賣家的寫入：%v", err)
			}
		}
		return f.now
	}
	v, err := svc.Submit(t.Context(), f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote()))
	must(t, err)
	if clocks < 2 || v.Version != 1 {
		t.Fatalf("檢查通過後的回價要成立：clocks %d、版本 %d", clocks, v.Version)
	}
	d, err := f.service().Get(t.Context(), invitedStore, f.publication)
	must(t, err)
	if d.WriteClosedReason != model.WriteClosedRequesterDeleted {
		t.Fatalf("提交後賣家端要看到詢價者已離開，原因 %q", d.WriteClosedReason)
	}
	_, err = f.service().Submit(t.Context(), f.submitIn(invitedStore, uuid.NewV7(), "1", f.validQuote()))
	wantClosed(t, err, apperr.ReasonRfqRequesterDeleted)
}

func TestAnRfqPublishedAfterItsBuyerLeftCannotBeQuoted(t *testing.T) {
	f := newFixture(t)
	var gone = idfixture.Buyer(77)
	must(t, f.leave(t.Context(), gone))
	late := f.sibling(gone, f.now)
	d, err := f.service().Get(t.Context(), invitedStore, late.publication)
	must(t, err)
	if d.WriteClosedReason != model.WriteClosedRequesterDeleted {
		t.Fatalf("晚寫入的詢價要看得出詢價者已離開，原因 %q", d.WriteClosedReason)
	}
	_, err = f.service().Submit(t.Context(), late.submitIn(invitedStore, uuid.NewV7(), "", late.validQuote()))
	wantClosed(t, err, apperr.ReasonRfqRequesterDeleted)
}

func (f *fixture) closeConversation() {
	f.t.Helper()
	f.exec(`UPDATE procurement.conversations SET deleted_at = $2, updated_at = $2 WHERE request_id = $1`, f.request, f.now)
}

func (f *fixture) waitsOnLock(table string, done <-chan error) {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for f.count("pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock' AND query ILIKE $1", "%"+table+"%") == 0 {
		select {
		case err := <-done:
			f.t.Fatalf("鎖還沒放開就完成了：%v", err)
		default:
		}
		if time.Now().After(deadline) {
			f.t.Fatalf("沒有在 %s 上等鎖", table)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestSubmitWaitsForAConcurrentConversationDeletionAndThenRejects(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	deleting, err := f.d.Pool().Begin(ctx)
	must(t, err)
	defer func() { _ = deleting.Rollback(context.Background()) }()
	_, err = deleting.Exec(ctx, `UPDATE procurement.conversations SET deleted_at = $2 WHERE request_id = $1`, f.request, f.now)
	must(t, err)
	done := make(chan error, 1)
	in := f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote())
	go func() {
		_, err := f.service().Submit(ctx, in)
		done <- err
	}()
	f.waitsOnLock("conversations", done)
	must(t, deleting.Commit(ctx))
	wantClosed(t, <-done, apperr.ReasonRfqRequestClosed)
	if n := f.count("procurement.seller_response_versions"); n != 0 {
		t.Fatalf("被擋下的寫入留下版本：%d", n)
	}
}

func TestSellerWritesReadTheClockAfterLockingTheConversation(t *testing.T) {
	for name, write := range map[string]func(ctx context.Context, f *fixture, svc sellerside.Service) error{
		"送出": func(ctx context.Context, f *fixture, svc sellerside.Service) error {
			_, err := svc.Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "", f.validQuote()))
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			ctx := t.Context()
			f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-23'`)
			f.hash = f.currentHash()
			f.exec(`INSERT INTO procurement.seller_responses (id, publication_id, request_id, store_id, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $5)`,
				uuid.NewV7(), f.publication, f.request, invitedStore, f.now)
			var clock atomic.Pointer[time.Time]
			clock.Store(&f.now)
			svc := f.service()
			svc.Now = func() time.Time { return *clock.Load() }
			holder, err := f.d.Pool().Begin(ctx)
			must(t, err)
			defer func() { _ = holder.Rollback(context.Background()) }()
			_, err = holder.Exec(ctx, `SELECT 1 FROM procurement.conversations WHERE request_id = $1 FOR NO KEY UPDATE`, f.request)
			must(t, err)
			done := make(chan error, 1)
			go func() { done <- write(ctx, f, svc) }()
			f.waitsOnLock("conversations", done)
			after := time.Date(2026, 11, 23, 16, 0, 0, 0, time.UTC)
			clock.Store(&after)
			must(t, holder.Commit(ctx))
			wantClosed(t, <-done, apperr.ReasonRfqResponseDeadlinePassed)
		})
	}
}

func (f *fixture) currentHash() string {
	f.t.Helper()
	d, err := f.service().Get(context.Background(), invitedStore, f.publication)
	must(f.t, err)
	return d.Summary.SellerFacingHash
}

func TestSubmitCountsTheValidityFromTheSubmissionTime(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-25'`)
	f.hash = f.currentHash()
	f.now = start.Add(25 * time.Hour)
	version := ""
	for i, days := range []int32{7, 14, 30, 60, 90} {
		q := f.validQuote()
		q.ValidDays = days
		v := f.submit(invitedStore, version, q)
		if want := f.now.AddDate(0, 0, int(days)); !v.Quote.ValidUntil.Equal(want) {
			t.Fatalf("有效 %d 天 = %v，要 %v", days, v.Quote.ValidUntil, want)
		}
		version = sellerside.FormatVersion(int32(i + 1))
	}
	for _, days := range []int32{0, -7, 1, 15, 91} {
		q := f.validQuote()
		q.ValidDays = days
		_, err := f.service().Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), version, q))
		var ae *apperr.Error
		if !errors.As(err, &ae) || len(ae.FieldViolations()) != 1 || ae.FieldViolations()[0].Field != "ValidDays" {
			t.Fatalf("有效 %d 天要指向 ValidDays：%v", days, err)
		}
	}
}

func TestWithdrawStaysPossibleAfterTheResponseDeadline(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-23'`)
	f.hash = f.currentHash()
	v := f.submit(invitedStore, "", f.validQuote())
	f.now = start.Add(48 * time.Hour)
	_, err := f.service().Submit(ctx, f.submitIn(invitedStore, uuid.NewV7(), "1", f.validQuote()))
	wantClosed(t, err, apperr.ReasonRfqResponseDeadlinePassed)
	c, err := f.service().Withdraw(ctx, invitedStore, f.publication, v.ResponseID, "1", "")
	must(t, err)
	if c.WithdrawnVersion != 1 {
		t.Fatalf("撤回結果 = %+v", c)
	}
}

func TestAnAcceptedQuoteCannotBeWithdrawnAfterTheDeadline(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-23'`)
	f.hash = f.currentHash()
	v := f.submit(invitedStore, "", f.validQuote())
	_, err := f.buyerQuotes().Accept(ctx, quote.AcceptInput{BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ResponseID: v.ResponseID, ExpectedVersion: 1, ExpectedSellerFacingHash: f.hash, Recipient: recipient()})
	must(t, err)
	f.now = start.Add(48 * time.Hour)
	_, err = f.service().Withdraw(ctx, invitedStore, f.publication, v.ResponseID, "1", "")
	wantClosed(t, err, apperr.ReasonRfqCheckoutAlreadyActive)
}

func TestAfterTheDeadlineAnotherStoresAcceptanceStillClosesWithdraw(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-23'`)
	f.hash = f.currentHash()
	mine := f.submit(invitedStore, "", f.validQuote())
	theirs := f.submit(otherInvitedStore, "", f.validQuote())
	_, err := f.buyerQuotes().Accept(ctx, quote.AcceptInput{BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ResponseID: theirs.ResponseID, ExpectedVersion: 1, ExpectedSellerFacingHash: f.hash, Recipient: recipient()})
	must(t, err)
	f.now = start.Add(48 * time.Hour)
	_, err = f.service().Withdraw(ctx, invitedStore, f.publication, mine.ResponseID, "1", "")
	wantClosed(t, err, apperr.ReasonRfqCheckoutAlreadyActive)
	if list, detail := f.sellerReasons(); list != model.WriteClosedActiveAcceptance || detail != model.WriteClosedActiveAcceptance {
		t.Fatalf("清單 %q、詳情 %q", list, detail)
	}
}

func TestAfterTheDeadlineAChangedRequestIsReportedAndWithdrawStaysPossible(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	f.exec(`UPDATE procurement.rfq_publication_approvals SET response_deadline = DATE '2026-11-23'`)
	f.hash = f.currentHash()
	mine := f.submit(invitedStore, "", f.validQuote())
	f.revise(func(p *store.InsertRevisionParams) { p.Locality = ptr("63000030") })
	f.now = start.Add(48 * time.Hour)
	if list, detail := f.sellerReasons(); list != model.WriteClosedRequestChanged || detail != model.WriteClosedRequestChanged {
		t.Fatalf("清單 %q、詳情 %q", list, detail)
	}
	_, err := f.service().Withdraw(ctx, invitedStore, f.publication, mine.ResponseID, "1", "")
	must(t, err)
}

func TestOnlyTheAcceptedStoreSeesItsAcceptanceUntilTheOrderIsCancelled(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	svc := f.service()
	f.submit(invitedStore, "", f.validQuote())
	mine := f.submit(invitedStore, "1", f.validQuote())
	f.submit(otherInvitedStore, "", f.validQuote())
	a, err := f.buyerQuotes().Accept(ctx, quote.AcceptInput{BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ResponseID: mine.ResponseID, ExpectedVersion: 2, ExpectedSellerFacingHash: f.hash, Recipient: recipient()})
	must(t, err)
	acceptanceOf := func(store ids.StoreID) (detail, listed *model.SellerAcceptance) {
		d, err := svc.Get(ctx, store, f.publication)
		must(t, err)
		page, err := svc.List(ctx, store, 0, "")
		must(t, err)
		if len(page.Items) != 1 {
			t.Fatalf("清單 = %+v", page.Items)
		}
		return d.Acceptance, page.Items[0].Acceptance
	}
	want := &model.SellerAcceptance{OrderNo: a.OrderNo, Version: 2}
	if detail, listed := acceptanceOf(invitedStore); !reflect.DeepEqual(detail, want) || !reflect.DeepEqual(listed, want) {
		t.Fatalf("成交的店要看得到訂單編號與版本：詳情 %+v、清單 %+v", detail, listed)
	}
	if detail, listed := acceptanceOf(otherInvitedStore); detail != nil || listed != nil {
		t.Fatalf("別家成交不能帶出任何資訊：詳情 %+v、清單 %+v", detail, listed)
	}
	must(t, f.buyerQuotes().OnOrderCancelled(ctx, ordering.OrderCancelled{OrderNo: a.OrderNo}))
	if detail, listed := acceptanceOf(invitedStore); detail != nil || listed != nil {
		t.Fatalf("訂單取消後不再帶出：詳情 %+v、清單 %+v", detail, listed)
	}
}

type acceptedJobs struct{}

func (acceptedJobs) Enqueue(context.Context, river.JobArgs, *river.InsertOpts) error { return nil }

func (f *fixture) stopper() *retention.Service {
	return retention.New(retention.Deps{
		Logger:       slog.New(slog.DiscardHandler),
		Preservation: preservation.New(preservation.Deps{DB: f.d, Now: func() time.Time { return f.now }}),
		Parties:      partyfixture.DB(f.d), DB: f.d, Media: mediatest.NewFake(), Jobs: acceptedJobs{}, Canceller: run.Canceller{DB: f.d}, Now: func() time.Time { return f.now },
	})
}
