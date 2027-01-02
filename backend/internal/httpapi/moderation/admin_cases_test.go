package moderation

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	modsharedpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminpb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/admin/moderation/v1/moderationv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type fakeWork struct {
	marked   moderation.MarkReportInput
	severity moderation.ChangeSeverityInput
	note     moderation.CreateCaseNoteInput
	notes    moderation.CaseNoteListInput
	notePage moderation.NotePage
	create   moderation.CreateCaseInquiryInput
	list     moderation.CaseInquiryListInput
	page     moderation.AdminInquiryPage
	reply    moderation.RecordCaseInquiryReplyInput
	withdraw moderation.WithdrawCaseInquiryInput
	err      error
	calls    int
}

func (f *fakeWork) MarkReport(_ context.Context, in moderation.MarkReportInput) (moderation.CaseDetail, error) {
	f.marked, f.calls = in, f.calls+1
	return moderation.CaseDetail{Case: moderation.Case{Version: 9}}, f.err
}

func (f *fakeWork) ChangeCaseSeverity(_ context.Context, in moderation.ChangeSeverityInput) (moderation.Case, error) {
	f.severity, f.calls = in, f.calls+1
	return moderation.Case{Version: 9}, f.err
}

func (f *fakeWork) CreateCaseNote(_ context.Context, in moderation.CreateCaseNoteInput) (moderation.GovernanceNote, error) {
	f.note, f.calls = in, f.calls+1
	return moderation.GovernanceNote{ID: uuid.NewV7(), AdminID: in.AdminID, Body: in.Body, CreatedAt: time.Now()}, f.err
}

func (f *fakeWork) CaseNotes(_ context.Context, in moderation.CaseNoteListInput) (moderation.NotePage, error) {
	f.notes = in
	return f.notePage, f.err
}

func (f *fakeWork) CreateCaseInquiry(_ context.Context, in moderation.CreateCaseInquiryInput) (moderation.CreateInquiryResult, error) {
	f.create, f.calls = in, f.calls+1
	return moderation.CreateInquiryResult{}, f.err
}

func (f *fakeWork) CaseInquiries(_ context.Context, in moderation.CaseInquiryListInput) (moderation.AdminInquiryPage, error) {
	f.list = in
	return f.page, f.err
}

func (f *fakeWork) RecordCaseInquiryReply(_ context.Context, in moderation.RecordCaseInquiryReplyInput) (moderation.RecordInquiryReplyResult, error) {
	f.reply, f.calls = in, f.calls+1
	return moderation.RecordInquiryReplyResult{AlreadyRecorded: true}, f.err
}

func (f *fakeWork) WithdrawCaseInquiry(_ context.Context, in moderation.WithdrawCaseInquiryInput) (moderation.WithdrawInquiryResult, error) {
	f.withdraw, f.calls = in, f.calls+1
	return moderation.WithdrawInquiryResult{AlreadyWithdrawn: true}, f.err
}

func TestCaseWorkFieldPathsExistInTheRequests(t *testing.T) {
	for name, c := range map[string]struct {
		paths rpc.FieldPaths
		req   interface{ ProtoReflect() protoreflect.Message }
	}{
		"mark":     {markReportPaths, &adminpb.MarkReportRequest{}},
		"severity": {changeSeverityPaths, &adminpb.ChangeCaseSeverityRequest{}},
		"note":     {createNotePaths, &adminpb.CreateCaseNoteRequest{}},
		"create":   {createInquiryPaths, &adminpb.CreateCaseInquiryRequest{}},
		"reply":    {recordInquiryReplyPaths, &adminpb.RecordCaseInquiryReplyRequest{}},
		"list":     {listPaths, &adminpb.ListCasesRequest{}},
	} {
		if missing := rpc.CheckFieldPaths(c.req.ProtoReflect().Descriptor(), c.paths); len(missing) > 0 {
			t.Errorf("%s：不存在的路徑 %v", name, missing)
		}
	}
}

func TestMarkReportSetsOrClearsTheMarkWithTheEtag(t *testing.T) {
	f := &fakeWork{}
	h := &Admin{work: f}
	id := ids.New[ids.ReportID](uuid.NewV7)
	mark := func(change *adminpb.MarkReportRequest) error {
		change.ReportId, change.Etag = id.String(), "4"
		_, err := h.MarkReport(adminCtx(idfixture.Admin(42)), connect.NewRequest(change))
		return err
	}
	if err := mark(&adminpb.MarkReportRequest{Change: &adminpb.MarkReportRequest_Mark{Mark: adminpb.ReportMark_REPORT_MARK_ABUSIVE}}); err != nil {
		t.Fatal(err)
	}
	if f.marked.ReportID != id || f.marked.Version != 4 || f.marked.Actor.AdminID != idfixture.Admin(42) || f.marked.Mark == nil || *f.marked.Mark != moderation.MarkAbusive {
		t.Fatalf("標記：%+v", f.marked)
	}
	if err := mark(&adminpb.MarkReportRequest{Change: &adminpb.MarkReportRequest_Clear{Clear: true}}); err != nil || f.marked.Mark != nil {
		t.Fatalf("清除：%v %+v", err, f.marked)
	}
	for name, change := range map[string]*adminpb.MarkReportRequest{
		"沒有 change":   {},
		"clear=false": {Change: &adminpb.MarkReportRequest_Clear{}},
	} {
		if err := mark(change); err != nil || f.marked.Mark == nil || *f.marked.Mark != "" {
			t.Fatalf("%s 要交給模組以不合法的標記回報，不當成清除：%v %+v", name, err, f.marked)
		}
	}
	calls := f.calls
	_, err := h.MarkReport(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.MarkReportRequest{ReportId: id.String(), Change: &adminpb.MarkReportRequest_Clear{Clear: true}}))
	wantInvalidArgument(t, err)
	if f.calls != calls {
		t.Fatal("沒有 etag 不能呼叫模組")
	}
}

func TestChangeCaseSeverityAndNotesUseTheCallingAdmin(t *testing.T) {
	cursor := &moderation.NoteCursor{CreatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), ID: uuid.NewV7()}
	f := &fakeWork{notePage: moderation.NotePage{Items: []moderation.GovernanceNote{{ID: uuid.NewV7(), AdminID: idfixture.Admin(7), Body: "改嚴重度"}}, Next: cursor}}
	h := &Admin{work: f}
	id := ids.New[ids.CaseID](uuid.NewV7)
	if _, err := h.ChangeCaseSeverity(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.ChangeCaseSeverityRequest{
		Id: id.String(), Severity: modsharedpb.ViolationSeverity_VIOLATION_SEVERITY_LOW, Note: "事實更清楚", Etag: "8",
	})); err != nil {
		t.Fatal(err)
	}
	if f.severity.CaseID != id || f.severity.Actor.AdminID != idfixture.Admin(42) || f.severity.Severity != policy.SeverityLow || f.severity.Note != "事實更清楚" || f.severity.Version != 8 {
		t.Fatalf("severity=%+v", f.severity)
	}
	calls := f.calls
	_, err := h.ChangeCaseSeverity(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.ChangeCaseSeverityRequest{Id: id.String(), Note: "原因"}))
	wantInvalidArgument(t, err)
	if f.calls != calls {
		t.Fatal("沒有 etag 不能呼叫模組")
	}
	created, err := h.CreateCaseNote(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateCaseNoteRequest{CaseId: id.String(), Note: &adminpb.GovernanceNote{Body: "補充", CreatedByAdminId: idfixture.Admin(1).String()}}))
	if err != nil || f.note.CaseID != id || f.note.AdminID != idfixture.Admin(42) || f.note.Body != "補充" || created.Msg.GetNote().GetCreatedByAdminId() != idfixture.Admin(42).String() {
		t.Fatalf("note=%+v err=%v", f.note, err)
	}
	req := &adminpb.ListCaseNotesRequest{CaseId: id.String(), PageSize: 2}
	got, err := h.ListCaseNotes(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	if err != nil || len(got.Msg.GetNotes()) != 1 || f.notes.CaseID != id || f.notes.PageSize != 2 {
		t.Fatalf("notes=%+v err=%v", f.notes, err)
	}
	req.PageToken = got.Msg.GetNextPageToken()
	if _, err := h.ListCaseNotes(adminCtx(idfixture.Admin(1)), connect.NewRequest(req)); err != nil || f.notes.After == nil || *f.notes.After != *cursor {
		t.Fatalf("after=%+v err=%v", f.notes.After, err)
	}
	req.CaseId = uuid.NewV7().String()
	_, err = h.ListCaseNotes(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	wantInvalidArgument(t, err)
}

func TestCreateCaseInquiryMapsTheInput(t *testing.T) {
	f := &fakeWork{}
	h := &Admin{work: f}
	caseID, requestID := ids.New[ids.CaseID](uuid.NewV7), uuid.NewV4()
	due := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	if _, err := h.CreateCaseInquiry(adminCtx(idfixture.Admin(42)), connect.NewRequest(&adminpb.CreateCaseInquiryRequest{
		CaseId: caseID.String(), Kind: adminpb.CaseInquiryKind_CASE_INQUIRY_KIND_EXPLANATION, Message: "請說明", DueTime: timestamppb.New(due), RequestId: requestID.String(),
	})); err != nil {
		t.Fatal(err)
	}
	in := f.create
	if in.CaseID != caseID || in.AdminID != idfixture.Admin(42) || in.Kind != moderation.InquiryKindExplanation || in.Message != "請說明" || in.DueAt == nil || !in.DueAt.Equal(due) || in.RequestID == nil || *in.RequestID != requestID {
		t.Fatalf("in=%+v", in)
	}
	calls := f.calls
	for name, r := range map[string]*adminpb.CreateCaseInquiryRequest{
		"case_id 不是 UUID":     {CaseId: "x", Message: "x"},
		"request_id 不是 UUID":  {CaseId: caseID.String(), Message: "x", RequestId: "x"},
		"request_id 是 UUIDv7": {CaseId: caseID.String(), Message: "x", RequestId: uuid.NewV7().String()},
	} {
		_, err := h.CreateCaseInquiry(adminCtx(idfixture.Admin(42)), connect.NewRequest(r))
		t.Run(name, func(t *testing.T) { wantInvalidArgument(t, err) })
	}
	if _, err := h.CreateCaseInquiry(context.Background(), connect.NewRequest(&adminpb.CreateCaseInquiryRequest{CaseId: caseID.String()})); err == nil || f.calls != calls {
		t.Fatal("格式不對或不是管理員的請求不得呼叫模組")
	}
}

func TestCaseInquiryListRecordAndWithdraw(t *testing.T) {
	cursor := &moderation.InquiryCursor{CreatedAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), ID: ids.New[ids.CaseInquiryID](uuid.NewV7)}
	f := &fakeWork{page: moderation.AdminInquiryPage{Items: []moderation.AdminInquiry{{}}, Next: cursor}}
	h := &Admin{work: f}
	caseID, id := ids.New[ids.CaseID](uuid.NewV7), ids.New[ids.CaseInquiryID](uuid.NewV7)
	req := &adminpb.ListCaseInquiriesRequest{CaseId: caseID.String(), PageSize: 2}
	got, err := h.ListCaseInquiries(adminCtx(idfixture.Admin(1)), connect.NewRequest(req))
	if err != nil || f.list.CaseID != caseID || f.list.PageSize != 2 || f.list.After != nil || len(got.Msg.GetInquiries()) != 1 {
		t.Fatalf("list=%+v err=%v", f.list, err)
	}
	req.PageToken = got.Msg.GetNextPageToken()
	if _, err := h.ListCaseInquiries(adminCtx(idfixture.Admin(1)), connect.NewRequest(req)); err != nil || f.list.After == nil || *f.list.After != *cursor {
		t.Fatalf("after=%+v err=%v", f.list.After, err)
	}
	changed := proto.Clone(req).(*adminpb.ListCaseInquiriesRequest)
	changed.CaseId = uuid.NewV7().String()
	_, err = h.ListCaseInquiries(adminCtx(idfixture.Admin(1)), connect.NewRequest(changed))
	wantInvalidArgument(t, err)

	received := time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)
	recorded, err := h.RecordCaseInquiryReply(adminCtx(idfixture.Admin(43)), connect.NewRequest(&adminpb.RecordCaseInquiryReplyRequest{
		Id: id.String(), Channel: adminpb.CaseInquiryReplyChannel_CASE_INQUIRY_REPLY_CHANNEL_EMAIL, ReceiveTime: timestamppb.New(received), Body: "回覆", EvidenceTokens: []string{"a", "b"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if in := f.reply; in.InquiryID != id || in.AdminID != idfixture.Admin(43) || in.Channel != moderation.InquiryChannelEmail || !in.ReceivedAt.Equal(received) || in.Body != "回覆" || !slices.Equal(in.EvidenceTokens, []string{"a", "b"}) || !recorded.Msg.GetAlreadyRecorded() {
		t.Fatalf("in=%+v", in)
	}
	withdrawn, err := h.WithdrawCaseInquiry(adminCtx(idfixture.Admin(44)), connect.NewRequest(&adminpb.WithdrawCaseInquiryRequest{Id: id.String()}))
	if err != nil || f.withdraw.InquiryID != id || f.withdraw.AdminID != idfixture.Admin(44) || !withdrawn.Msg.GetAlreadyWithdrawn() {
		t.Fatalf("withdraw=%+v err=%v", f.withdraw, err)
	}
	f.err = apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On("Body")
	call := rpc.NewInterceptor(slog.New(slog.DiscardHandler)).WrapUnary(func(ctx context.Context, _ connect.AnyRequest) (connect.AnyResponse, error) {
		return h.RecordCaseInquiryReply(ctx, connect.NewRequest(&adminpb.RecordCaseInquiryReplyRequest{Id: id.String()}))
	})
	_, err = call(adminCtx(idfixture.Admin(43)), fakeRequest{procedure: moderationv1connect.ModerationAdminServiceRecordCaseInquiryReplyProcedure, msg: &adminpb.RecordCaseInquiryReplyRequest{}})
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("err=%v", err)
	}
	for _, d := range ce.Details() {
		v, e := d.Value()
		if bad, ok := v.(*errdetails.BadRequest); e == nil && ok && bad.GetFieldViolations()[0].GetField() == "body" {
			return
		}
	}
	t.Fatalf("欄位錯誤要指到 body：%v", ce.Details())
}
