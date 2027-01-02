package moderation

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"
	"uuid"

	"google.golang.org/protobuf/encoding/protojson"

	modpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/internal/measurepb"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func inquiryFixture(state moderation.InquiryState) moderation.AdminInquiry {
	i := moderation.CaseInquiry{
		ID: ids.New[ids.CaseInquiryID](uuid.NewV7), CaseID: ids.New[ids.CaseID](uuid.NewV7), StoreID: idfixture.Store(12), Kind: moderation.InquiryKindRecords, Message: "請提供批次", CreatedAt: governanceNow, CreatedByAdminID: idfixture.Admin(7),
		DueAt: governanceNow.Add(moderation.InquiryDefaultDue),
	}
	switch state {
	case moderation.InquiryStateOpen:
	case moderation.InquiryStateReplied:
		i.Reply = &moderation.InquiryReply{
			Body: "已附上", Channel: moderation.InquiryChannelMessaging, ReceivedAt: governanceNow.Add(time.Hour), RecordedAt: governanceNow.Add(2 * time.Hour), RecordedByAdminID: idfixture.Admin(8),
			Evidence: []moderation.Evidence{{AssetID: secretAssets[0], ObjectKey: "key-secret-1", Position: 0}, {AssetID: secretAssets[1], ObjectKey: "key-secret-2", Position: 1}},
		}
	case moderation.InquiryStateWithdrawn:
		i.Withdrawn = &moderation.InquiryWithdrawal{At: governanceNow.Add(time.Hour), AdminID: idfixture.Admin(9), Cause: moderation.InquiryWithdrawCaseClosed}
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
	open := toCaseInquiry(inquiryFixture(moderation.InquiryStateOpen))
	if open.GetState() != modpb.CaseInquiryState_CASE_INQUIRY_STATE_OPEN ||
		!open.GetReplyDeadline().GetStartTime().AsTime().Equal(governanceNow) || !open.GetReplyDeadline().GetDueTime().AsTime().Equal(governanceNow.Add(moderation.InquiryDefaultDue)) || !open.GetCanRecordReply() || !open.GetCanWithdraw() || open.GetReply() != nil ||
		open.GetKind() != modpb.CaseInquiryKind_CASE_INQUIRY_KIND_RECORDS || open.GetStoreId() != idfixture.Store(12).String() || open.GetCreatedByAdminId() != idfixture.Admin(7).String() || open.GetMessage() != "請提供批次" {
		t.Fatalf("open=%v", open)
	}
	repliedFixture := inquiryFixture(moderation.InquiryStateReplied)
	replied := toCaseInquiry(repliedFixture)
	if replied.GetState() != modpb.CaseInquiryState_CASE_INQUIRY_STATE_REPLIED || replied.GetReplyDeadline() != nil || replied.GetCanRecordReply() || replied.GetCanWithdraw() ||
		replied.GetReply().GetChannel() != modpb.CaseInquiryReplyChannel_CASE_INQUIRY_REPLY_CHANNEL_MESSAGING || replied.GetReply().GetBody() != "已附上" ||
		replied.GetReply().GetRecordedByAdminId() != idfixture.Admin(8).String() || len(replied.GetReply().GetEvidence()) != 2 {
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
	withdrawn := toCaseInquiry(inquiryFixture(moderation.InquiryStateWithdrawn))
	if withdrawn.GetState() != modpb.CaseInquiryState_CASE_INQUIRY_STATE_WITHDRAWN || withdrawn.GetReplyDeadline() != nil || withdrawn.GetCanRecordReply() || withdrawn.GetCanWithdraw() ||
		withdrawn.GetWithdrawCause() != modpb.CaseInquiryWithdrawCause_CASE_INQUIRY_WITHDRAW_CAUSE_CASE_CLOSED || withdrawn.GetWithdrawnByAdminId() != idfixture.Admin(9).String() || withdrawn.GetWithdrawTime() == nil {
		t.Fatalf("withdrawn=%v", withdrawn)
	}
	raw := protojson.Format(withdrawn) + protojson.Format(replied)
	for _, b := range moderation.InquiryBlockValues() {
		if strings.Contains(raw, b.Text().String()) {
			t.Errorf("回應不得帶原因的句子 %q：%s", b.Text().String(), raw)
		}
	}
}

func TestInquiryEvidenceEndpointReadsByInquiryID(t *testing.T) {
	inquiry := uuid.NewV7()
	m := &evidenceModule{content: moderation.FileContent{Body: io.NopCloser(strings.NewReader("PDF")), ContentType: "application/pdf"}}
	path := "/api/files/admin/moderation/case_inquiries/" + inquiry.String() + "/evidence/1"
	rec := serveEvidence(m, slog.New(slog.DiscardHandler), adminCtx(idfixture.Admin(42)), path)
	if rec.Code != 200 || rec.Body.String() != "PDF" || m.in != (moderation.ReadEvidenceInput{AdminID: idfixture.Admin(42), Kind: moderation.EvidenceInquiry, RefID: inquiry, Position: 1}) {
		t.Fatalf("code=%d in=%+v", rec.Code, m.in)
	}
	if rec := serveEvidence(&evidenceModule{}, slog.New(slog.DiscardHandler), context.Background(), path); rec.Code != 401 {
		t.Fatalf("visitor code=%d", rec.Code)
	}
	for _, bad := range []string{"/api/files/admin/moderation/case_inquiries/x/evidence/0", "/api/files/admin/moderation/case_inquiries/" + inquiry.String() + "/evidence/-1"} {
		n := &evidenceModule{}
		if rec := serveEvidence(n, slog.New(slog.DiscardHandler), adminCtx(idfixture.Admin(42)), bad); rec.Code != 404 || n.calls != 0 {
			t.Fatalf("%s：code=%d", bad, rec.Code)
		}
	}
}

func TestAdminInquiryShowsWhoReplied(t *testing.T) {
	at := inquiryFixture(moderation.InquiryStateOpen).CreatedAt
	seller := moderation.AdminInquiry{CaseInquiry: inquiryFixture(moderation.InquiryStateOpen).CaseInquiry}
	seller.Reply = &moderation.InquiryReply{Body: "好", Channel: moderation.InquiryChannelSellerCenter, ReceivedAt: at, RecordedAt: at, RepliedByAccountID: idfixture.Account(9)}
	got := toCaseInquiry(seller).GetReply()
	if got.GetChannel() != modpb.CaseInquiryReplyChannel_CASE_INQUIRY_REPLY_CHANNEL_SELLER_CENTER || got.GetRepliedByAccountId() != idfixture.Account(9).String() || got.GetRecordedByAdminId() != "" {
		t.Fatalf("reply=%v", got)
	}
	admin := moderation.AdminInquiry{CaseInquiry: inquiryFixture(moderation.InquiryStateOpen).CaseInquiry}
	admin.Reply = &moderation.InquiryReply{Body: "好", Channel: moderation.InquiryChannelPhone, ReceivedAt: at, RecordedAt: at, RecordedByAdminID: idfixture.Admin(8)}
	got = toCaseInquiry(admin).GetReply()
	if got.GetRecordedByAdminId() != idfixture.Admin(8).String() || got.GetRepliedByAccountId() != "" {
		t.Fatalf("reply=%v", got)
	}
}

func TestAdminViolationOutputsRevokerActor(t *testing.T) {
	cause := moderation.MeasureSystemCauseContentMatch
	revokedAt := governanceNow
	reason := moderation.RevokeCascaded
	violation := moderation.Violation{
		ID: uuid.NewV7(), StoreID: idfixture.Store(12), AccountID: idfixture.Account(3), Category: policy.Fraud, Severity: moderation.SeverityHigh,
		Status: moderation.ViolationStatusRevoked, OriginMeasureID: ids.New[ids.MeasureID](uuid.NewV7), CreatedByAdminID: idfixture.Admin(7), CreatedAt: governanceNow,
		RevokedReason: &reason, RevokedBy: moderation.MeasureActor{SystemCause: &cause}, RevokedAt: &revokedAt,
	}
	root := ids.New[ids.MeasureID](uuid.NewV7)
	violation.RevokedCascadeFromMeasureID = &root
	out := measurepb.ToAdminViolation(violation)
	if out.GetRevokeReason() != modsharedpb.RevokeReason_REVOKE_REASON_CASCADED || out.GetRevokedBy().GetSystemCause() != modpb.MeasureSystemCause_MEASURE_SYSTEM_CAUSE_CONTENT_MATCH || out.GetRevokedCascadeFromMeasureId() != root.String() {
		t.Fatalf("revoked violation=%v", out)
	}
}
