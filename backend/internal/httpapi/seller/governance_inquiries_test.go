package seller

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1alpha1"
	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
)

func inquiryFixture(state moderation.InquiryState) moderation.AdminInquiry {
	i := moderation.CaseInquiry{
		ID: uuid.NewV7(), CaseID: uuid.NewV7(), StoreID: 12, Kind: moderation.InquiryKindRecords, Message: "請提供批次", CreatedAt: governanceNow, CreatedByAdminID: 7,
		DueAt: governanceNow.Add(moderation.InquiryDefaultDue),
	}
	switch state {
	case moderation.InquiryStateOpen:
	case moderation.InquiryStateReplied:
		i.Reply = &moderation.InquiryReply{
			Body: "已附上", Channel: moderation.InquiryChannelMessaging, ReceivedAt: governanceNow.Add(time.Hour), RecordedAt: governanceNow.Add(2 * time.Hour), RecordedByAdminID: 8,
			Evidence: []moderation.Evidence{{AssetID: secretAssets[0], ObjectKey: "key-secret-1", Position: 0}, {AssetID: secretAssets[1], ObjectKey: "key-secret-2", Position: 1}},
		}
	case moderation.InquiryStateWithdrawn:
		i.Withdrawn = &moderation.InquiryWithdrawal{At: governanceNow.Add(time.Hour), AdminID: 9, Cause: moderation.InquiryWithdrawCaseClosed}
	}
	return moderation.AdminInquiry{CaseInquiry: i, Availability: i.Availability()}
}

func TestInquiryEnumsMatchTheModule(t *testing.T) {
	for name, got := range map[string][]string{
		"CaseInquiryKind":          rpc.EnumMismatches[modpb.CaseInquiryKind](moderation.InquiryKindValues()),
		"CaseInquiryState":         rpc.EnumMismatches[modpb.CaseInquiryState](moderation.InquiryStateValues()),
		"CaseInquiryReplyChannel":  rpc.EnumMismatches[modpb.CaseInquiryReplyChannel](moderation.InquiryReplyChannelValues()),
		"CaseInquiryWithdrawCause": rpc.EnumMismatches[modpb.CaseInquiryWithdrawCause](moderation.InquiryWithdrawCauseValues()),
	} {
		if len(got) != 0 {
			t.Errorf("%s：%v", name, got)
		}
	}
}

func TestCaseInquiryCarriesStateDueAndAvailabilityWithoutReasons(t *testing.T) {
	open := ToCaseInquiry(inquiryFixture(moderation.InquiryStateOpen))
	if open.GetState() != modpb.CaseInquiryState_CASE_INQUIRY_STATE_OPEN ||
		!open.GetReplyDeadline().GetStartTime().AsTime().Equal(governanceNow) || !open.GetReplyDeadline().GetDueTime().AsTime().Equal(governanceNow.Add(moderation.InquiryDefaultDue)) || !open.GetCanRecordReply() || !open.GetCanWithdraw() || open.GetReply() != nil ||
		open.GetKind() != modpb.CaseInquiryKind_CASE_INQUIRY_KIND_RECORDS || open.GetStoreId() != "12" || open.GetCreatedByAdminId() != "7" || open.GetMessage() != "請提供批次" {
		t.Fatalf("open=%v", open)
	}
	repliedFixture := inquiryFixture(moderation.InquiryStateReplied)
	replied := ToCaseInquiry(repliedFixture)
	if replied.GetState() != modpb.CaseInquiryState_CASE_INQUIRY_STATE_REPLIED || replied.GetReplyDeadline() != nil || replied.GetCanRecordReply() || replied.GetCanWithdraw() ||
		replied.GetReply().GetChannel() != modpb.CaseInquiryReplyChannel_CASE_INQUIRY_REPLY_CHANNEL_MESSAGING || replied.GetReply().GetBody() != "已附上" ||
		replied.GetReply().GetRecordedByAdminId() != "8" || len(replied.GetReply().GetEvidence()) != 2 {
		t.Fatalf("replied=%v", replied)
	}
	for n, e := range replied.GetReply().GetEvidence() {
		if want := "/api/files/admin/moderation/case_inquiries/" + repliedFixture.ID.String() + "/evidence/" + string(rune('0'+n)); e.GetViewUri() != want || e.GetPosition() != int32(n) {
			t.Errorf("evidence[%d]=%v，預期 %s", n, e, want)
		}
	}
	if raw := protojson.Format(replied); leaksSecretAsset(raw) || strings.Contains(raw, "key-secret") {
		t.Fatalf("附件的 asset ID 與 object key 不得出現在回應：%s", raw)
	}
	withdrawn := ToCaseInquiry(inquiryFixture(moderation.InquiryStateWithdrawn))
	if withdrawn.GetState() != modpb.CaseInquiryState_CASE_INQUIRY_STATE_WITHDRAWN || withdrawn.GetReplyDeadline() != nil || withdrawn.GetCanRecordReply() || withdrawn.GetCanWithdraw() ||
		withdrawn.GetWithdrawCause() != modpb.CaseInquiryWithdrawCause_CASE_INQUIRY_WITHDRAW_CAUSE_CASE_CLOSED || withdrawn.GetWithdrawnByAdminId() != "9" || withdrawn.GetWithdrawTime() == nil {
		t.Fatalf("withdrawn=%v", withdrawn)
	}
	raw := protojson.Format(withdrawn) + protojson.Format(replied)
	for _, b := range moderation.InquiryBlockValues() {
		if strings.Contains(raw, b.Text().String()) {
			t.Errorf("回應不得帶原因的句子 %q：%s", b.Text().String(), raw)
		}
	}
}

func TestCaseCarriesTheAwaitingSellerFacts(t *testing.T) {
	id := uuid.NewV7()
	waiting := caseFixture(moderation.CaseFacts{Case: moderation.StoreCase{OpenInquiryID: &id}})
	got := toCase(waiting)
	if !got.GetAwaitingSeller() || got.GetOpenInquiryId() != id.String() || got.GetCanCreateInquiry() || !got.GetCanDecide() {
		t.Fatalf("waiting=%v", got)
	}
	idle := toCase(caseFixture(moderation.CaseFacts{}))
	if idle.GetAwaitingSeller() || idle.GetOpenInquiryId() != "" || !idle.GetCanCreateInquiry() {
		t.Fatalf("idle=%v", idle)
	}
	closedAt := governanceNow.Add(time.Hour)
	reason := moderation.CaseClosedDecided
	closed := toCase(caseFixture(moderation.CaseFacts{Case: moderation.StoreCase{ClosedAt: &closedAt, CloseReason: &reason}}))
	if closed.GetAwaitingSeller() || closed.GetCanCreateInquiry() {
		t.Fatalf("closed=%v", closed)
	}
	purged := toCase(caseFixture(moderation.CaseFacts{StorePurged: true}))
	if purged.GetCanCreateInquiry() {
		t.Fatalf("店家個資已清除：%v", purged)
	}
}

func TestListCasesAwaitingSellerReachesTheModuleAndBindsThePageToken(t *testing.T) {
	cursor := &moderation.StoreCaseCursor{OpenedAt: governanceNow, ID: uuid.NewV7()}
	c := caseFixture(moderation.CaseFacts{})
	m := &governanceModule{casePage: moderation.AdminCasePage{Items: []moderation.AdminCase{c}, Next: cursor}}
	h := NewTestGovernance(t, m)
	req := &adminpb.ListCasesRequest{AwaitingSeller: true, PageSize: 2}
	got, err := h.ListCases(adminCtx(1), connect.NewRequest(req))
	if err != nil || !m.caseList.AwaitingSeller {
		t.Fatalf("in=%+v err=%v", m.caseList, err)
	}
	req.PageToken = got.Msg.GetNextPageToken()
	if _, err := h.ListCases(adminCtx(1), connect.NewRequest(req)); err != nil || m.caseList.After == nil {
		t.Fatalf("after=%+v err=%v", m.caseList.After, err)
	}
	changed := proto.Clone(req).(*adminpb.ListCasesRequest)
	changed.AwaitingSeller = false
	_, err = h.ListCases(adminCtx(1), connect.NewRequest(changed))
	wantInvalidArgument(t, err)
}

func TestInquiryEvidenceEndpointReadsByInquiryID(t *testing.T) {
	inquiry := uuid.NewV7()
	m := &evidenceModule{content: model.FileContent{Body: io.NopCloser(strings.NewReader("PDF")), ContentType: "application/pdf"}}
	path := "/api/files/admin/moderation/case_inquiries/" + inquiry.String() + "/evidence/1"
	rec := serveEvidence(m, nil, adminCtx(42), path)
	if rec.Code != 200 || rec.Body.String() != "PDF" || m.in != (moderation.ReadEvidenceInput{AdminID: 42, Kind: moderation.EvidenceInquiry, RefID: inquiry, Position: 1}) {
		t.Fatalf("code=%d in=%+v", rec.Code, m.in)
	}
	if rec := serveEvidence(&evidenceModule{}, nil, context.Background(), path); rec.Code != 401 {
		t.Fatalf("visitor code=%d", rec.Code)
	}
	for _, bad := range []string{"/api/files/admin/moderation/case_inquiries/x/evidence/0", "/api/files/admin/moderation/case_inquiries/" + inquiry.String() + "/evidence/-1"} {
		n := &evidenceModule{}
		if rec := serveEvidence(n, nil, adminCtx(42), bad); rec.Code != 404 || n.calls != 0 {
			t.Fatalf("%s：code=%d", bad, rec.Code)
		}
	}
}
