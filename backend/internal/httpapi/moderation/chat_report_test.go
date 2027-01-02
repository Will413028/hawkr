package moderation

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"

	commonpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/common/v1"
	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	sellermod "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/errsentence"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var (
	callerBuyer = idfixture.Buyer(7)
	callerStore = idfixture.Store(11)
	otherBuyer  = idfixture.Buyer(99)
	otherStore  = idfixture.Store(12)
)

func chatReport(messageID uuid.UUID) *pb.SubmitReportRequest {
	return &pb.SubmitReportRequest{
		Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_CHAT_MESSAGE, Id: messageID.String()},
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_HARASSMENT,
	}
}

func chatEnv(t *testing.T, ids identities, store *sellermod.Store) (*env, *fakeReports) {
	t.Helper()
	r := &fakeReports{}
	return newEnvIdentities(t, r, &fakeStores{current: store}, ids), r
}

func messageIn(parties im.ConversationParties) (uuid.UUID, fakeMessages) {
	id := uuid.New()
	return id, fakeMessages{parties: map[uuid.UUID]im.ConversationParties{id: parties}}
}

func TestChatReportFromTheBuyerSideUsesTheBuyerIdentity(t *testing.T) {
	id, msgs := messageIn(im.ConversationParties{BuyerID: callerBuyer, StoreID: otherStore})
	e, r := chatEnv(t, identities{messages: msgs}, &sellermod.Store{StoreID: callerStore})
	if _, err := e.client.SubmitReport(context.Background(), signedIn(chatReport(id))); err != nil {
		t.Fatal(err)
	}
	if len(r.in) != 1 || r.in[0].ReporterBuyerID != callerBuyer || !r.in[0].ReporterStoreID.IsZero() {
		t.Fatalf("買家方的檢舉人：%+v", r.in)
	}
}

func TestChatReportFromTheStoreSideUsesTheCurrentStoreNotTheBuyer(t *testing.T) {
	id, msgs := messageIn(im.ConversationParties{BuyerID: otherBuyer, StoreID: callerStore})
	e, r := chatEnv(t, identities{messages: msgs}, &sellermod.Store{StoreID: callerStore})
	if _, err := e.client.SubmitReport(context.Background(), signedIn(chatReport(id))); err != nil {
		t.Fatal(err)
	}
	if len(r.in) != 1 || r.in[0].ReporterStoreID != callerStore || !r.in[0].ReporterBuyerID.IsZero() {
		t.Fatalf("店家方的檢舉人：%+v", r.in)
	}
	if r.in[0].Target != (moderation.Target{Kind: moderation.TargetChatMessage, ContentID: id}) {
		t.Fatalf("對象：%+v", r.in[0].Target)
	}
}

func TestChatReportByANonPartyIsNotFoundLikeAMissingMessageAndNeverReachesTheModule(t *testing.T) {
	id, msgs := messageIn(im.ConversationParties{BuyerID: otherBuyer, StoreID: otherStore})
	e, r := chatEnv(t, identities{messages: msgs}, &sellermod.Store{StoreID: callerStore})
	_, nonParty := e.client.SubmitReport(context.Background(), signedIn(chatReport(id)))
	_, missing := e.client.SubmitReport(context.Background(), signedIn(chatReport(uuid.New())))
	if connect.CodeOf(nonParty) != connect.CodeNotFound || connect.CodeOf(missing) != connect.CodeNotFound {
		t.Fatalf("非對話方 %v；不存在 %v", nonParty, missing)
	}
	if nonParty.Error() != missing.Error() || errsentence.Of(nonParty) != errsentence.Of(missing) {
		t.Fatalf("兩種 not_found 的訊息不同會洩漏訊息存在：%q vs %q", nonParty, missing)
	}
	if len(r.in) != 0 {
		t.Fatalf("不是對話方不該到模組：%+v", r.in)
	}
}

func TestChatReportByABuyerWithoutAStoreWhoIsNotAPartyIsNotFound(t *testing.T) {
	id, msgs := messageIn(im.ConversationParties{BuyerID: otherBuyer, StoreID: callerStore})
	e, r := chatEnv(t, identities{messages: msgs}, nil)
	if _, err := e.client.SubmitReport(context.Background(), signedIn(chatReport(id))); connect.CodeOf(err) != connect.CodeNotFound || len(r.in) != 0 {
		t.Fatalf("有買家、沒有店、不是對話方：%v %+v", err, r.in)
	}
}

func TestChatReportFromAnAccountWithoutABuyerIsAnInvariantFailure(t *testing.T) {
	id, msgs := messageIn(im.ConversationParties{BuyerID: otherBuyer, StoreID: callerStore})
	e, r := chatEnv(t, identities{buyers: fakeBuyers{missing: true}, messages: msgs}, &sellermod.Store{StoreID: callerStore})
	if _, err := e.client.SubmitReport(context.Background(), signedIn(chatReport(id))); connect.CodeOf(err) != connect.CodeInternal || len(r.in) != 0 {
		t.Fatalf("查無買家：%v %+v", err, r.in)
	}
}

func TestChatReportWhenTheCallerIsBothSidesIsAnInvariantFailure(t *testing.T) {
	id, msgs := messageIn(im.ConversationParties{BuyerID: callerBuyer, StoreID: callerStore})
	e, r := chatEnv(t, identities{messages: msgs}, &sellermod.Store{StoreID: callerStore})
	_, err := e.client.SubmitReport(context.Background(), signedIn(chatReport(id)))
	if connect.CodeOf(err) != connect.CodeInternal || len(r.in) != 0 {
		t.Fatalf("兩邊都是：%v %+v", err, r.in)
	}
	if !strings.Contains(e.logs.String(), "chat.same_account_conversation") {
		t.Fatalf("要記 error log：%s", e.logs.String())
	}
}

func TestNonChatReportsStillRequireTheBuyerIdentity(t *testing.T) {
	e, r := chatEnv(t, identities{buyers: fakeBuyers{missing: true}}, &sellermod.Store{StoreID: callerStore})
	_, err := e.client.SubmitReport(context.Background(), signedIn(&pb.SubmitReportRequest{
		Target:   &pb.ReportTarget{Kind: commonpb.SubjectKind_SUBJECT_KIND_COMMENT, Id: uuid.New().String()},
		Category: commonpb.PolicyCategory_POLICY_CATEGORY_SPAM,
	}))
	if connect.CodeOf(err) != connect.CodeInternal || len(r.in) != 0 {
		t.Fatalf("沒有買家身分的其他種類：%v %+v", err, r.in)
	}
}

func TestListMyStoreReportsReadsTheCurrentStoresReportsOnly(t *testing.T) {
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	id1, id2, msg := ids.From[ids.ReportID](uuid.UUID{1}), ids.From[ids.ReportID](uuid.UUID{2}), uuid.UUID{3}
	r := &fakeReports{page: moderation.ReportPage{
		Items: []moderation.ReportItem{{
			Report: moderation.Report{ID: id1, Category: policy.Harassment, Description: "辱罵", CreatedAt: at, Outcome: moderation.OutcomeNone},
			Target: moderation.Target{Kind: moderation.TargetChatMessage, ContentID: msg},
		}},
		Next: &moderation.ReportCursor{CreatedAt: at, ID: id2},
	}}
	e := newEnvIdentities(t, r, &fakeStores{current: &sellermod.Store{StoreID: callerStore}}, identities{})
	resp, err := e.client.ListMyStoreReports(context.Background(), signedIn(&pb.ListMyStoreReportsRequest{PageSize: 5}))
	if err != nil {
		t.Fatal(err)
	}
	if r.gotStore != callerStore || r.gotSize != 5 || !r.gotBuyer.IsZero() {
		t.Fatalf("要以呼叫者此刻的店讀：store=%s size=%d buyer=%s", r.gotStore, r.gotSize, r.gotBuyer)
	}
	got := resp.Msg.GetReports()
	if len(got) != 1 || got[0].GetId() != id1.String() || got[0].GetTarget().GetKind() != commonpb.SubjectKind_SUBJECT_KIND_CHAT_MESSAGE ||
		got[0].GetTarget().GetId() != msg.String() || got[0].GetDescription() != "辱罵" {
		t.Fatalf("回應：%v", resp.Msg)
	}
	token := resp.Msg.GetNextPageToken()
	if token == "" {
		t.Fatal("還有下一頁要給 token")
	}
	if _, err := e.client.ListMyStoreReports(context.Background(), signedIn(&pb.ListMyStoreReportsRequest{PageToken: token})); err != nil || r.gotAfter == nil || r.gotAfter.ID != id2 {
		t.Fatalf("游標：%v %+v", err, r.gotAfter)
	}
	other := newEnvIdentities(t, &fakeReports{}, &fakeStores{current: &sellermod.Store{StoreID: otherStore}}, identities{})
	if _, err := other.client.ListMyStoreReports(context.Background(), signedIn(&pb.ListMyStoreReportsRequest{PageToken: token})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("別家店的 token 不能沿用：%v", err)
	}
	if _, err := e.client.ListMyReports(context.Background(), signedIn(&pb.ListMyReportsRequest{PageToken: token})); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("別的方法的 token 不能沿用：%v", err)
	}
}

func TestListMyStoreReportsWithoutAStoreIsNotFound(t *testing.T) {
	r := &fakeReports{}
	e := newEnvIdentities(t, r, &fakeStores{}, identities{})
	if _, err := e.client.ListMyStoreReports(context.Background(), signedIn(&pb.ListMyStoreReportsRequest{})); connect.CodeOf(err) != connect.CodeNotFound || !r.gotStore.IsZero() {
		t.Fatalf("沒有店：%v store=%s", err, r.gotStore)
	}
}
