package seller

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/seller/v1alpha1/sellerv1alpha1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	model "github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type inquiryModule struct {
	GovernanceModule
	create    moderation.CreateCaseInquiryInput
	list      moderation.CaseInquiryListInput
	reply     moderation.RecordCaseInquiryReplyInput
	withdraw  moderation.WithdrawCaseInquiryInput
	createRes moderation.CreateCaseInquiryResult
	page      moderation.AdminInquiryPage
	replyRes  moderation.RecordCaseInquiryReplyResult
	withRes   moderation.WithdrawCaseInquiryResult
	err       error
	calls     int
}

func (m *inquiryModule) CreateCaseInquiry(_ context.Context, in moderation.CreateCaseInquiryInput) (moderation.CreateCaseInquiryResult, error) {
	m.create, m.calls = in, m.calls+1
	return m.createRes, m.err
}

func (m *inquiryModule) CaseInquiries(_ context.Context, in moderation.CaseInquiryListInput) (moderation.AdminInquiryPage, error) {
	m.list = in
	return m.page, m.err
}

func (m *inquiryModule) RecordCaseInquiryReply(_ context.Context, in moderation.RecordCaseInquiryReplyInput) (moderation.RecordCaseInquiryReplyResult, error) {
	m.reply, m.calls = in, m.calls+1
	return m.replyRes, m.err
}

func (m *inquiryModule) WithdrawCaseInquiry(_ context.Context, in moderation.WithdrawCaseInquiryInput) (moderation.WithdrawCaseInquiryResult, error) {
	m.withdraw, m.calls = in, m.calls+1
	return m.withRes, m.err
}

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
		"CaseInquiryKind":          rpc.EnumMismatches[adminpb.CaseInquiryKind](moderation.InquiryKindValues()),
		"CaseInquiryState":         rpc.EnumMismatches[adminpb.CaseInquiryState](moderation.InquiryStateValues()),
		"CaseInquiryReplyChannel":  rpc.EnumMismatches[adminpb.CaseInquiryReplyChannel](moderation.InquiryReplyChannelValues()),
		"CaseInquiryWithdrawCause": rpc.EnumMismatches[adminpb.CaseInquiryWithdrawCause](moderation.InquiryWithdrawCauseValues()),
	} {
		if len(got) != 0 {
			t.Errorf("%s：%v", name, got)
		}
	}
}

func TestInquiryFieldPathsExistInTheRequests(t *testing.T) {
	for name, c := range map[string]struct {
		paths rpc.FieldPaths
		req   interface{ ProtoReflect() protoreflect.Message }
	}{
		"create": {createInquiryPaths, &adminpb.CreateCaseInquiryRequest{}},
		"reply":  {recordInquiryReplyPaths, &adminpb.RecordCaseInquiryReplyRequest{}},
	} {
		if missing := rpc.CheckFieldPaths(c.req.ProtoReflect().Descriptor(), c.paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
}

func TestCaseInquiryCarriesStateDueAndAvailabilityWithoutReasons(t *testing.T) {
	open := toCaseInquiry(inquiryFixture(moderation.InquiryStateOpen))
	if open.GetState() != adminpb.CaseInquiryState_CASE_INQUIRY_STATE_OPEN ||
		!open.GetReplyDeadline().GetStartTime().AsTime().Equal(governanceNow) || !open.GetReplyDeadline().GetDueTime().AsTime().Equal(governanceNow.Add(moderation.InquiryDefaultDue)) || !open.GetCanRecordReply() || !open.GetCanWithdraw() || open.GetReply() != nil ||
		open.GetKind() != adminpb.CaseInquiryKind_CASE_INQUIRY_KIND_RECORDS || open.GetStoreId() != "12" || open.GetCreatedByAdminId() != "7" || open.GetMessage() != "請提供批次" {
		t.Fatalf("open=%v", open)
	}
	repliedFixture := inquiryFixture(moderation.InquiryStateReplied)
	replied := toCaseInquiry(repliedFixture)
	if replied.GetState() != adminpb.CaseInquiryState_CASE_INQUIRY_STATE_REPLIED || replied.GetReplyDeadline() != nil || replied.GetCanRecordReply() || replied.GetCanWithdraw() ||
		replied.GetReply().GetChannel() != adminpb.CaseInquiryReplyChannel_CASE_INQUIRY_REPLY_CHANNEL_MESSAGING || replied.GetReply().GetBody() != "已附上" ||
		replied.GetReply().GetRecordedByAdminId() != "8" || len(replied.GetReply().GetEvidence()) != 2 {
		t.Fatalf("replied=%v", replied)
	}
	for n, e := range replied.GetReply().GetEvidence() {
		if want := "/api/files/admin/seller/case_inquiries/" + repliedFixture.ID.String() + "/evidence/" + string(rune('0'+n)); e.GetViewUri() != want || e.GetPosition() != int32(n) {
			t.Errorf("evidence[%d]=%v，預期 %s", n, e, want)
		}
	}
	if raw := protojson.Format(replied); leaksSecretAsset(raw) || strings.Contains(raw, "key-secret") {
		t.Fatalf("附件的 asset ID 與 object key 不得出現在回應：%s", raw)
	}
	withdrawn := toCaseInquiry(inquiryFixture(moderation.InquiryStateWithdrawn))
	if withdrawn.GetState() != adminpb.CaseInquiryState_CASE_INQUIRY_STATE_WITHDRAWN || withdrawn.GetReplyDeadline() != nil || withdrawn.GetCanRecordReply() || withdrawn.GetCanWithdraw() ||
		withdrawn.GetWithdrawCause() != adminpb.CaseInquiryWithdrawCause_CASE_INQUIRY_WITHDRAW_CAUSE_CASE_CLOSED || withdrawn.GetWithdrawnByAdminId() != "9" || withdrawn.GetWithdrawTime() == nil {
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

func TestCreateCaseInquiryUsesTheCallingAdminAndMapsTheInput(t *testing.T) {
	inquiry := inquiryFixture(moderation.InquiryStateOpen)
	m := &inquiryModule{createRes: moderation.CreateCaseInquiryResult{Inquiry: inquiry, Case: caseFixture(moderation.CaseFacts{})}}
	h := NewTestGovernance(t, m)
	caseID := uuid.NewV7()
	req := uuid.NewV4()
	due := governanceNow.Add(5 * 24 * time.Hour)
	got, err := h.CreateCaseInquiry(adminCtx(42), connect.NewRequest(&adminpb.CreateCaseInquiryRequest{
		CaseId: caseID.String(), Kind: adminpb.CaseInquiryKind_CASE_INQUIRY_KIND_EXPLANATION, Message: "請說明", DueTime: timestamppb.New(due), RequestId: req.String(),
	}))
	if err != nil {
		t.Fatal(err)
	}
	in := m.create
	if in.CaseID != caseID || in.AdminID != 42 || in.Kind != moderation.InquiryKindExplanation || in.Message != "請說明" || in.DueAt == nil || !in.DueAt.Equal(due) || in.RequestID == nil || *in.RequestID != req ||
		got.Msg.GetInquiry().GetId() != inquiry.ID.String() || got.Msg.GetCase() == nil {
		t.Fatalf("in=%+v", in)
	}
	if _, err := h.CreateCaseInquiry(adminCtx(42), connect.NewRequest(&adminpb.CreateCaseInquiryRequest{CaseId: caseID.String(), Kind: adminpb.CaseInquiryKind_CASE_INQUIRY_KIND_RECORDS, Message: "x"})); err != nil {
		t.Fatal(err)
	}
	if m.create.DueAt != nil || m.create.RequestID != nil {
		t.Fatalf("in=%+v", m.create)
	}
	calls := m.calls
	for name, r := range map[string]*adminpb.CreateCaseInquiryRequest{
		"case_id 不是 UUID":     {CaseId: "x", Kind: adminpb.CaseInquiryKind_CASE_INQUIRY_KIND_RECORDS, Message: "x"},
		"request_id 不是 UUID":  {CaseId: caseID.String(), Message: "x", RequestId: "x"},
		"request_id 是 UUIDv7": {CaseId: caseID.String(), Message: "x", RequestId: uuid.NewV7().String()},
	} {
		_, err := h.CreateCaseInquiry(adminCtx(42), connect.NewRequest(r))
		t.Run(name, func(t *testing.T) { wantInvalidArgument(t, err) })
	}
	if m.calls != calls {
		t.Fatal("格式不對的請求不得呼叫模組")
	}
	if _, err := h.CreateCaseInquiry(context.Background(), connect.NewRequest(&adminpb.CreateCaseInquiryRequest{CaseId: caseID.String()})); err == nil || m.calls != calls {
		t.Fatal("不是管理員不得呼叫模組")
	}
	for module, path := range map[string]string{"DueAt": "due_time", "Kind": "kind", "Message": "message", "RequestID": "request_id"} {
		m.err = apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On(module)
		var logs strings.Builder
		call := rpc.NewInterceptor(slog.New(slog.NewTextHandler(&logs, nil))).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
			return h.CreateCaseInquiry(ctx, connect.NewRequest(&adminpb.CreateCaseInquiryRequest{CaseId: caseID.String()}))
		})
		_, err := call(adminCtx(42), fakeRequest{procedure: sellerv1alpha1connect.SellerGovernanceAdminServiceCreateCaseInquiryProcedure, msg: &adminpb.CreateCaseInquiryRequest{}})
		if got := reportErrFields(t, err); !slices.Equal(got, []string{path}) || strings.Contains(logs.String(), "欄位沒有附給 client") {
			t.Errorf("%s：BadRequest 的欄位 %v，要 [%s]；log=%s", module, got, path, logs.String())
		}
	}
}

func TestListCaseInquiriesBindsThePageTokenToTheCase(t *testing.T) {
	cursor := &moderation.InquiryCursor{CreatedAt: governanceNow, ID: uuid.NewV7()}
	m := &inquiryModule{page: moderation.AdminInquiryPage{Items: []moderation.AdminInquiry{inquiryFixture(moderation.InquiryStateOpen)}, Next: cursor}}
	h := NewTestGovernance(t, m)
	caseID := uuid.NewV7()
	req := &adminpb.ListCaseInquiriesRequest{CaseId: caseID.String(), PageSize: 2}
	got, err := h.ListCaseInquiries(adminCtx(1), connect.NewRequest(req))
	if err != nil {
		t.Fatal(err)
	}
	if m.list.CaseID != caseID || m.list.PageSize != 2 || m.list.After != nil || len(got.Msg.GetInquiries()) != 1 || got.Msg.GetNextPageToken() == "" {
		t.Fatalf("list=%+v", m.list)
	}
	req.PageToken = got.Msg.GetNextPageToken()
	if _, err := h.ListCaseInquiries(adminCtx(1), connect.NewRequest(req)); err != nil || m.list.After == nil || *m.list.After != *cursor {
		t.Fatalf("after=%+v err=%v", m.list.After, err)
	}
	changed := proto.Clone(req).(*adminpb.ListCaseInquiriesRequest)
	changed.CaseId = uuid.NewV7().String()
	_, err = h.ListCaseInquiries(adminCtx(1), connect.NewRequest(changed))
	wantInvalidArgument(t, err)
	_, err = h.ListCaseInquiries(adminCtx(1), connect.NewRequest(&adminpb.ListCaseInquiriesRequest{CaseId: "x"}))
	wantInvalidArgument(t, err)
}

func TestRecordAndWithdrawInquiryUseTheCallingAdmin(t *testing.T) {
	inquiry := inquiryFixture(moderation.InquiryStateReplied)
	m := &inquiryModule{replyRes: moderation.RecordCaseInquiryReplyResult{Inquiry: inquiry, Case: caseFixture(moderation.CaseFacts{}), AlreadyRecorded: true}, withRes: moderation.WithdrawCaseInquiryResult{Inquiry: inquiry, Case: caseFixture(moderation.CaseFacts{}), AlreadyWithdrawn: true}}
	h := NewTestGovernance(t, m)
	id := uuid.NewV7()
	received := governanceNow.Add(-time.Hour)
	got, err := h.RecordCaseInquiryReply(adminCtx(43), connect.NewRequest(&adminpb.RecordCaseInquiryReplyRequest{
		Id: id.String(), Channel: adminpb.CaseInquiryReplyChannel_CASE_INQUIRY_REPLY_CHANNEL_EMAIL, ReceiveTime: timestamppb.New(received), Body: "回覆", EvidenceTokens: []string{"a", "b"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if in := m.reply; in.InquiryID != id || in.AdminID != 43 || in.Channel != moderation.InquiryChannelEmail || !in.ReceivedAt.Equal(received) || in.Body != "回覆" || !slices.Equal(in.EvidenceTokens, []string{"a", "b"}) || !got.Msg.GetAlreadyRecorded() {
		t.Fatalf("in=%+v", in)
	}
	if _, err := h.RecordCaseInquiryReply(adminCtx(43), connect.NewRequest(&adminpb.RecordCaseInquiryReplyRequest{Id: id.String()})); err != nil || !m.reply.ReceivedAt.IsZero() {
		t.Fatalf("沒帶收到的時間：in=%+v err=%v", m.reply, err)
	}
	w, err := h.WithdrawCaseInquiry(adminCtx(44), connect.NewRequest(&adminpb.WithdrawCaseInquiryRequest{Id: id.String()}))
	if err != nil || m.withdraw != (moderation.WithdrawCaseInquiryInput{InquiryID: id, AdminID: 44}) || !w.Msg.GetAlreadyWithdrawn() {
		t.Fatalf("withdraw=%+v err=%v", m.withdraw, err)
	}
	for _, r := range []func() error{
		func() error {
			_, err := h.RecordCaseInquiryReply(adminCtx(43), connect.NewRequest(&adminpb.RecordCaseInquiryReplyRequest{Id: "x"}))
			return err
		},
		func() error {
			_, err := h.WithdrawCaseInquiry(adminCtx(43), connect.NewRequest(&adminpb.WithdrawCaseInquiryRequest{Id: "x"}))
			return err
		},
	} {
		wantInvalidArgument(t, r())
	}
	localized := func(err error) []string {
		var ce *connect.Error
		if !errors.As(err, &ce) {
			t.Fatalf("不是 connect 錯誤：%v", err)
		}
		var out []string
		for _, d := range ce.Details() {
			v, e := d.Value()
			if e != nil {
				t.Fatal(e)
			}
			if lm, ok := v.(*errdetails.LocalizedMessage); ok {
				out = append(out, lm.GetMessage())
			}
		}
		return out
	}
	withdraw := func(err error) error {
		m.err = err
		call := rpc.NewInterceptor(slog.New(slog.DiscardHandler)).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
			return h.WithdrawCaseInquiry(ctx, connect.NewRequest(&adminpb.WithdrawCaseInquiryRequest{Id: id.String()}))
		})
		_, got := call(adminCtx(43), fakeRequest{procedure: sellerv1alpha1connect.SellerGovernanceAdminServiceWithdrawCaseInquiryProcedure})
		return got
	}
	if err := withdraw(apperr.ForUser(apperr.KindNotFound, uitext.TestMessage(uitext.ZhTW, "找不到這個案件。"))); connect.CodeOf(err) != connect.CodeNotFound || !slices.Equal(localized(err), []string{"找不到這個案件。"}) {
		t.Fatalf("有句子的 NotFound：localized=%v", localized(err))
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
	path := "/api/files/admin/seller/case_inquiries/" + inquiry.String() + "/evidence/1"
	rec := serveEvidence(m, nil, adminCtx(42), path)
	if rec.Code != 200 || rec.Body.String() != "PDF" || m.in != (moderation.ReadEvidenceInput{AdminID: 42, Kind: moderation.EvidenceInquiry, RefID: inquiry, Position: 1}) {
		t.Fatalf("code=%d in=%+v", rec.Code, m.in)
	}
	if rec := serveEvidence(&evidenceModule{}, nil, context.Background(), path); rec.Code != 401 {
		t.Fatalf("visitor code=%d", rec.Code)
	}
	for _, bad := range []string{"/api/files/admin/seller/case_inquiries/x/evidence/0", "/api/files/admin/seller/case_inquiries/" + inquiry.String() + "/evidence/-1"} {
		n := &evidenceModule{}
		if rec := serveEvidence(n, nil, adminCtx(42), bad); rec.Code != 404 || n.calls != 0 {
			t.Fatalf("%s：code=%d", bad, rec.Code)
		}
	}
}

func reportErrFields(t *testing.T, err error) []string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("不是 connect 錯誤：%v", err)
	}
	var out []string
	for _, d := range ce.Details() {
		v, e := d.Value()
		if e != nil {
			t.Fatal(e)
		}
		if br, ok := v.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				out = append(out, fv.GetField())
			}
		}
	}
	return out
}
