//go:build integration

package moderation

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func (f *fixture) sellerReply(t *testing.T, accountID ids.AccountID, inquiryID ids.CaseInquiryID, body string, names ...string) (SellerInquiry, error) {
	t.Helper()
	return f.module.ReplyToInquiry(context.Background(), ReplyToInquiryInput{
		AccountID: accountID, InquiryID: inquiryID, Body: body, EvidenceTokens: f.secureFiles(t, sellerfixture.Uploader{AccountID: accountID}, names...),
	})
}

func (f *fixture) sellerList(t *testing.T, accountID ids.AccountID, state *InquiryState) SellerInquiryPage {
	t.Helper()
	var out SellerInquiryPage
	var after *InquiryCursor
	for {
		page, err := f.module.AccountInquiries(context.Background(), AccountInquiryListInput{AccountID: accountID, PageSize: 2, State: state, After: after})
		must(t, err)
		out.Items = append(out.Items, page.Items...)
		out.PendingReplyCount = page.PendingReplyCount
		if page.Next == nil {
			return out
		}
		after = page.Next
	}
}

func TestSellerCannotReadOrReplyToAnotherStoresInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	mineCase, theirs := f.foodCase(t), f.foodCase(t)
	owner, stranger := mineCase.account, theirs.account
	i := f.mustInquire(t, mineCase.ID).Inquiry
	f.mustInquire(t, theirs.ID)

	_, err := f.module.AccountInquiry(ctx, stranger, i.ID)
	wantKind(t, err, apperr.KindNotFound)
	_, err = f.module.AccountInquiry(ctx, owner, ids.New[ids.CaseInquiryID](uuid.NewV7))
	wantKind(t, err, apperr.KindNotFound)
	strangerToken := f.secureFiles(t, sellerfixture.Uploader{AccountID: stranger}, "doc")[0]
	strangerAsset := sellerfixture.AssetIDOfToken(t, f.db, strangerToken)
	_, err = f.module.ReplyToInquiry(ctx, ReplyToInquiryInput{AccountID: stranger, InquiryID: i.ID, Body: "不是我的店", EvidenceTokens: []string{strangerToken}})
	wantKind(t, err, apperr.KindNotFound)
	f.wantAsset(t, strangerAsset, "STAGED")
	if f.countRows(t, "SELECT count(*) FROM moderation.case_inquiries WHERE reply_received_at IS NOT NULL") != 0 {
		t.Fatal("別人的回覆寫入了")
	}
	mine := f.sellerList(t, owner, nil)
	if len(mine.Items) != 1 || mine.Items[0].ID != i.ID || mine.PendingReplyCount != 1 {
		t.Fatalf("list=%+v", mine)
	}
	got, err := f.module.AccountInquiry(ctx, owner, i.ID)
	must(t, err)
	if got.ID != i.ID || !got.CanReply || got.Message != i.Message {
		t.Fatalf("get=%+v", got)
	}
	for _, id := range []ids.AccountID{ids.AccountID{}} {
		if _, err := f.module.AccountInquiry(ctx, id, i.ID); err == nil {
			t.Fatalf("帳號 %s 不該讀得到", id)
		}
	}
}

func TestSellerReplyEndsTheInquiryAndIsVisibleToAdmin(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	owner := c.account
	i := f.mustInquire(t, c.ID).Inquiry
	before := f.caseNow(t, c.ID)
	f.advance(2 * time.Hour)

	for name, tt := range map[string]struct {
		body   string
		tokens []string
		field  string
	}{
		"內容是空白":  {"  ", nil, "Body"},
		"內容太長":   {strings.Repeat("字", 4001), nil, "Body"},
		"附件超過 5": {"x", []string{"a", "b", "c", "d", "e", "f"}, "EvidenceTokens"},
	} {
		_, err := f.sellerReply(t, owner, i.ID, tt.body, tt.tokens...)
		if fields := invalidFields(t, err); !slices.Equal(fields, []string{tt.field}) {
			t.Errorf("%s：欄位=%v err=%v", name, fields, err)
		}
	}
	if f.countRows(t, "SELECT count(*) FROM moderation.case_inquiries WHERE reply_received_at IS NOT NULL") != 0 {
		t.Fatal("不合法的輸入寫入了")
	}

	got, err := f.sellerReply(t, owner, i.ID, "  已附上進貨單  ", "doc1", "doc2")
	must(t, err)
	r := got.Reply
	if got.State() != InquiryStateReplied || got.CanReply || got.AttachmentCount != 2 || r == nil || r.Body != "已附上進貨單" || r.Channel != InquiryChannelSellerCenter ||
		r.RepliedByAccountID != owner || r.RecordedByAdminID != idfixture.Admin(0) || !r.ReceivedAt.Equal(f.clock()) || !r.RecordedAt.Equal(f.clock()) || len(r.Evidence) != 0 {
		t.Fatalf("reply=%+v", got)
	}
	if n := f.activeEvidenceAssets(t, i.ID); n != 2 {
		t.Fatalf("有效的附件資產=%d", n)
	}
	after := f.caseNow(t, c.ID)
	if after.Version != before.Version+1 || after.AwaitingSeller {
		t.Fatalf("case=%+v", after)
	}
	if n := f.countRows(t, "SELECT count(*) FROM moderation.evidence_accesses"); n != 0 {
		t.Fatalf("賣家自己上傳的附件不寫 evidence_accesses：%d", n)
	}

	view := f.inquiriesOf(t, c.ID)[0]
	if view.Reply == nil || view.Reply.Channel != InquiryChannelSellerCenter || view.Reply.RepliedByAccountID != owner || view.Reply.RecordedByAdminID != idfixture.Admin(0) || len(view.Reply.Evidence) != 2 {
		t.Fatalf("admin view=%+v", view.Reply)
	}

	f.advance(time.Hour)
	_, err = f.sellerReply(t, owner, i.ID, "再回一次")
	wantBlocked(t, err, "這筆詢問已經回覆過")
	if f.countRows(t, "SELECT count(*) FROM moderation.case_inquiries WHERE reply_body = '再回一次'") != 0 {
		t.Fatal("第二次回覆寫入了")
	}
	rec, err := f.reply(t, i.ID, f.clock())
	must(t, err)
	if !rec.AlreadyRecorded || rec.Inquiry.Reply.RepliedByAccountID != owner {
		t.Fatalf("rec=%+v", rec.Inquiry.Reply)
	}
	again, err := f.module.AccountInquiry(ctx, owner, i.ID)
	must(t, err)
	if again.Reply.Body != "已附上進貨單" || again.AttachmentCount != 2 {
		t.Fatalf("again=%+v", again)
	}
}

func TestSellerSeesTheAdminRecordedReplyAndAdminCannotPickTheSellerCenterChannel(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	owner := c.account
	i := f.mustInquire(t, c.ID).Inquiry
	_, err := f.module.RecordCaseInquiryReply(ctx, RecordCaseInquiryReplyInput{InquiryID: i.ID, AdminID: inquiryRecorder, Action: inquiryAction, Channel: InquiryChannelSellerCenter, ReceivedAt: f.clock(), Body: "x"})
	if fields := invalidFields(t, err); !slices.Equal(fields, []string{"Channel"}) {
		t.Fatalf("fields=%v err=%v", fields, err)
	}
	_, err = f.reply(t, i.ID, f.clock(), f.secureFiles(t, sellerfixture.Uploader{AdminID: inquiryRecorder}, "e0")...)
	must(t, err)
	got, err := f.module.AccountInquiry(ctx, owner, i.ID)
	must(t, err)
	if got.State() != InquiryStateReplied || got.CanReply || got.Reply.Channel != InquiryChannelPhone || got.AttachmentCount != 1 || len(got.Reply.Evidence) != 0 {
		t.Fatalf("get=%+v", got)
	}
	_, err = f.sellerReply(t, owner, i.ID, "補充")
	wantBlocked(t, err, "這筆詢問已經回覆過")
}

func TestSellerCannotReplyToAWithdrawnInquiry(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	owner := c.account
	i := f.mustInquire(t, c.ID).Inquiry
	_, err := f.withdraw(t, i.ID)
	must(t, err)
	lateToken := f.secureFiles(t, sellerfixture.Uploader{AccountID: owner}, "doc")[0]
	lateAsset := sellerfixture.AssetIDOfToken(t, f.db, lateToken)
	_, err = f.module.ReplyToInquiry(ctx, ReplyToInquiryInput{AccountID: owner, InquiryID: i.ID, Body: "太晚了", EvidenceTokens: []string{lateToken}})
	wantBlocked(t, err, "這筆詢問已撤回")
	f.wantAsset(t, lateAsset, "STAGED")
	got, err := f.module.AccountInquiry(ctx, owner, i.ID)
	must(t, err)
	if got.State() != InquiryStateWithdrawn || got.CanReply || got.Withdrawn == nil {
		t.Fatalf("get=%+v", got)
	}
	if page := f.sellerList(t, owner, nil); page.PendingReplyCount != 0 || len(page.Items) != 1 {
		t.Fatalf("page=%+v", page)
	}
}

func TestSellerCanReplyAfterTheDeadlineAndAfterTheStoreClosed(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	c := f.foodCase(t)
	owner := c.account
	i := f.mustInquire(t, c.ID).Inquiry
	f.advance(i.DueAt.Add(48 * time.Hour).Sub(f.clock()))
	if page := f.sellerList(t, owner, nil); page.PendingReplyCount != 1 || !page.Items[0].CanReply {
		t.Fatalf("逾期仍算待回覆：%+v", page)
	}
	_, err := sellerfixture.Close(ctx, f.db, f.seller, owner)
	must(t, err)
	if page := f.sellerList(t, owner, nil); len(page.Items) != 1 || !page.Items[0].CanReply || page.PendingReplyCount != 1 {
		t.Fatalf("關店後仍讀得到：%+v", page)
	}
	got, err := f.sellerReply(t, owner, i.ID, "逾期且關店後回覆")
	must(t, err)
	if got.State() != InquiryStateReplied || !got.Reply.ReceivedAt.Equal(f.clock()) {
		t.Fatalf("got=%+v", got)
	}
}

func TestSellerInquiryListIsNewestFirstFilteredAndCounted(t *testing.T) {
	t.Parallel()
	f := setup(t)
	ctx := context.Background()
	mine := f.foodCase(t)
	owner := mine.account
	f.mustInquire(t, f.foodCase(t).ID)
	var list []ids.CaseInquiryID
	for n := range 4 {
		f.advance(time.Hour)
		id := mine.ID
		if n > 0 {
			id = f.reportTarget(t, productTarget(f.listedProduct(t, mine.storeID, fmt.Sprintf("商品%d", n))), policy.Counterfeit).Case.ID
		}
		list = append(list, f.mustInquire(t, id).Inquiry.ID)
	}
	_, err := f.sellerReply(t, owner, list[0], "回覆")
	must(t, err)
	_, err = f.withdraw(t, list[1])
	must(t, err)

	all := f.sellerList(t, owner, nil)
	got := make([]ids.CaseInquiryID, len(all.Items))
	for n, it := range all.Items {
		got[n] = it.ID
	}
	if want := []ids.CaseInquiryID{list[3], list[2], list[1], list[0]}; !slices.Equal(got, want) || all.PendingReplyCount != 2 {
		t.Fatalf("got=%v pending=%d", got, all.PendingReplyCount)
	}
	for state, want := range map[InquiryState][]ids.CaseInquiryID{
		InquiryStateOpen: {list[3], list[2]}, InquiryStateReplied: {list[0]}, InquiryStateWithdrawn: {list[1]},
	} {
		page := f.sellerList(t, owner, &state)
		var have []ids.CaseInquiryID
		for _, it := range page.Items {
			have = append(have, it.ID)
		}
		if !slices.Equal(have, want) || page.PendingReplyCount != 2 {
			t.Errorf("%s：have=%v want=%v pending=%d", state, have, want, page.PendingReplyCount)
		}
	}
	bad := InquiryState("DONE")
	_, err = f.module.AccountInquiries(ctx, AccountInquiryListInput{AccountID: owner, State: &bad})
	wantKind(t, err, apperr.KindInvalidInput)
}
