package buyerprocurement

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"uuid"

	"connectrpc.com/connect"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1/procurementv1connect"
	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

const (
	goodID = "11111111-1111-4111-8111-111111111111"
)

var (
	accountID = idfixture.Account(7)
	buyerID   = idfixture.Buyer(4242)
)

var ownedRun = uuid.MustParse("22222222-2222-4222-8222-222222222222")

var testAccess = map[string]rpc.Access{
	"/hawkr.procurement.v1.BuyerProcurementAppService/AcceptSellerQuote":       {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/CancelRun":               {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/DeleteConversation":      {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/DeleteShortlistEntry":    {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/ExecuteRfqPublication":   {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/GetCandidateSearch":      {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/GetConversationMessages": {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/GetRuntimeSnapshot":      {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/GetSnapshot":             {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/ListConversations":       {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/ListSellerResponses":     {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/PreviewQuoteCheckout":    {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/PreviewRfqPrice":         {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/PreviewRfqPublication":   {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/PutShortlistEntry":       {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/RenameConversation":      {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/ResumeRun":               {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/Rewind":                  {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/StartCandidateSearch":    {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/SubmitAnswer":            {Identities: rpc.CallerAccount | rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/SubmitTurn":              {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/ToggleSelection":         {Identities: rpc.CallerBuyer},
	"/hawkr.procurement.v1.BuyerProcurementAppService/WatchRun":                {Identities: rpc.CallerBuyer},
}

type buyerLookup struct{}

func (buyerLookup) CurrentBuyerID(_ context.Context, account ids.AccountID) (ids.BuyerID, error) {
	switch account {
	case accountID:
		return buyerID, nil
	case idfixture.OffsetAccount(accountID, 1):
		return idfixture.OffsetBuyer(buyerID, 1), nil
	}
	return ids.BuyerID{}, errors.New("沒有買家")
}

type fakeModule struct {
	submitted []procurement.SubmitTurnInput
	submitErr error
	resumeErr error
	searchErr error
	toggleErr error
	toggles   []procurement.ToggleSelectionInput
	answers   []procurement.SubmitAnswerInput
	rewinds   []procurement.RewindInput
	directErr error
	events    []procurement.RunEvent
	delivered int
	released  bool
	snapshot  procurement.RuntimeSnapshot
	outcome   procurement.CancelRunOutcome

	requestSnapshot procurement.RequestSnapshot
	messages        procurement.ConversationMessages
	page            procurement.ConversationPage
	search          procurement.CandidateSearch
	pageSizes       []int32
	pageTokens      []string
	renamed         []string
	deleted         int
	listErr         error
	renameErr       error

	rfq rfqFake

	quote quoteFake
}

func (f *fakeModule) SubmitTurn(_ context.Context, in procurement.SubmitTurnInput) (procurement.TurnSubmitted, error) {
	f.submitted = append(f.submitted, in)
	if f.submitErr != nil {
		return procurement.TurnSubmitted{}, f.submitErr
	}
	return procurement.TurnSubmitted{RequestID: ids.From[ids.ProcurementRequestID](ownedRun), ConversationID: ids.From[ids.ProcurementConversationID](ownedRun), RunID: ids.From[ids.AgentRunID](ownedRun)}, nil
}

func (f *fakeModule) WatchRun(_ context.Context, buyer ids.BuyerID, runID ids.AgentRunID, _ string) (iter.Seq2[procurement.RunEvent, error], error) {
	if buyer != buyerID || runID != ids.From[ids.AgentRunID](ownedRun) {
		return nil, apperr.DeveloperOnly(apperr.KindNotFound, "run not found")
	}
	return func(yield func(procurement.RunEvent, error) bool) {
		defer func() { f.released = true }()
		for _, e := range f.events {
			f.delivered++
			if !yield(e, nil) {
				return
			}
		}
	}, nil
}

func (f *fakeModule) CancelRun(_ context.Context, buyer ids.BuyerID, runID ids.AgentRunID) (procurement.CancelRunOutcome, error) {
	if buyer != buyerID || runID != ids.From[ids.AgentRunID](ownedRun) {
		return procurement.CancelRunOutcome{}, apperr.DeveloperOnly(apperr.KindNotFound, "run not found")
	}
	return f.outcome, nil
}

func (f *fakeModule) ResumeRun(context.Context, procurement.ResumeRunInput) (procurement.ResumeRunResult, error) {
	if f.resumeErr != nil {
		return procurement.ResumeRunResult{}, f.resumeErr
	}
	return procurement.ResumeRunResult{RunID: ids.From[ids.AgentRunID](ownedRun), Status: "QUEUED"}, nil
}

func (f *fakeModule) StartCandidateSearch(context.Context, procurement.StartCandidateSearchInput) (procurement.CandidateSearchStarted, error) {
	if f.searchErr != nil {
		return procurement.CandidateSearchStarted{}, f.searchErr
	}
	return procurement.CandidateSearchStarted{RunID: ids.From[ids.AgentRunID](ownedRun), CandidateSetID: ids.From[ids.CandidateSetID](ownedRun), Status: "QUEUED"}, nil
}

func (f *fakeModule) ToggleSelection(_ context.Context, in procurement.ToggleSelectionInput) error {
	f.toggles = append(f.toggles, in)
	return f.toggleErr
}

const storedTurnResult = `{"requestId":"r","conversationId":"c","revisionId":"v","slots":{"item":"蘋果"},"reply":"好的","question":{"slotKey":"SLOT_KEY_DELIVERY_ADDRESS","prompt":"送到哪裡","canSkip":false},"textFallback":"好的","messageId":"m","createTime":"2026-11-23T00:00:00Z"}`

func (f *fakeModule) SubmitAnswer(_ context.Context, in procurement.SubmitAnswerInput) ([]byte, error) {
	f.answers = append(f.answers, in)
	if f.directErr != nil {
		return nil, f.directErr
	}
	return []byte(storedTurnResult), nil
}

func (f *fakeModule) Rewind(_ context.Context, in procurement.RewindInput) ([]byte, error) {
	f.rewinds = append(f.rewinds, in)
	if f.directErr != nil {
		return nil, f.directErr
	}
	return []byte(storedTurnResult), nil
}

func (f *fakeModule) GetRuntimeSnapshot(_ context.Context, buyer ids.BuyerID, conv ids.ProcurementConversationID) (procurement.RuntimeSnapshot, error) {
	if buyer != buyerID || conv != ids.From[ids.ProcurementConversationID](ownedRun) {
		return procurement.RuntimeSnapshot{}, apperr.DeveloperOnly(apperr.KindNotFound, "conversation not found")
	}
	return f.snapshot, nil
}

type cardStub struct{}

func (cardStub) StoreCards(_ context.Context, ids []ids.StoreID) ([]seller.StoreCard, error) {
	var out []seller.StoreCard
	for _, id := range ids {
		if id == idfixture.Store(404) {
			continue
		}
		name := fmt.Sprintf("店%s", id)
		out = append(out, seller.StoreCard{StoreID: id, StoreCode: idfixture.Number(id.UUID()) + 1000, Name: &name, Status: seller.CardOpen})
	}
	return out, nil
}

func setup(t *testing.T, m Module) procurementv1connect.BuyerProcurementAppServiceClient {
	t.Helper()
	images, err := rpc.NewImages("https://media.example.com")
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(m, rpc.NewCaller(buyerLookup{}, nil), cardStub{}, images, "pk_test_quote", slog.New(slog.DiscardHandler))
	path, h := procurementv1connect.NewBuyerProcurementAppServiceHandler(app, connect.WithInterceptors(rpc.NewInterceptor(slog.New(slog.DiscardHandler)), rpc.NewAccessInterceptor(testAccess)))
	mux := http.NewServeMux()
	mux.Handle(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v := r.Header.Get("X-Test-Account"); v != "" {
			acct := ids.From[ids.AccountID](uuid.MustParse(v))
			r = r.WithContext(rpc.WithPrincipal(r.Context(), identity.Principal{Kind: identity.PrincipalAccount, AccountID: acct}))
		}
		h.ServeHTTP(w, r)
	}))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return procurementv1connect.NewBuyerProcurementAppServiceClient(srv.Client(), srv.URL)
}

func as[T any](req *connect.Request[T], account ids.AccountID) *connect.Request[T] {
	req.Header().Set("X-Test-Account", account.String())
	return req
}

func violationFields(t *testing.T, err error) []string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("不是 connect 錯誤：%v", err)
	}
	var fields []string
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		if br, ok := v.(*errdetails.BadRequest); ok {
			for _, fv := range br.GetFieldViolations() {
				fields = append(fields, fv.GetField())
			}
		}
	}
	return fields
}

func reasonOf(t *testing.T, err error) string {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) {
		t.Fatalf("不是 connect 錯誤：%v", err)
	}
	for _, d := range ce.Details() {
		v, derr := d.Value()
		if derr != nil {
			t.Fatal(derr)
		}
		if info, ok := v.(*errdetails.ErrorInfo); ok {
			return info.GetReason()
		}
	}
	return ""
}

func TestRequestsWithoutAnAccountAreUnauthenticated(t *testing.T) {
	c := setup(t, &fakeModule{})
	_, err := c.SubmitTurn(t.Context(), connect.NewRequest(&pb.SubmitTurnRequest{Message: "x", ClientRequestId: goodID}))
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("SubmitTurn 未登入 = %v", err)
	}
	_, err = c.CancelRun(t.Context(), connect.NewRequest(&pb.CancelRunRequest{RunId: ownedRun.String()}))
	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("CancelRun 未登入 = %v", err)
	}
}

func TestSubmitTurnValidatesAtTheEntryAndNamesTheField(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	for name, tc := range map[string]struct {
		req   *pb.SubmitTurnRequest
		field string
	}{
		"空訊息":                         {&pb.SubmitTurnRequest{ClientRequestId: goodID}, "message"},
		"沒有 client_request_id":        {&pb.SubmitTurnRequest{Message: "x"}, "client_request_id"},
		"client_request_id 不是 UUIDv4": {&pb.SubmitTurnRequest{Message: "x", ClientRequestId: "abc"}, "client_request_id"},
		"request_id 不是 UUIDv4":        {&pb.SubmitTurnRequest{Message: "x", ClientRequestId: goodID, RequestId: "abc"}, "request_id"},
	} {
		_, err := c.SubmitTurn(t.Context(), as(connect.NewRequest(tc.req), accountID))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：%v，要 INVALID_ARGUMENT", name, err)
			continue
		}
		if got := violationFields(t, err); len(got) != 1 || got[0] != tc.field {
			t.Errorf("%s：欄位 = %v，要 [%s]", name, got, tc.field)
		}
	}
	if len(m.submitted) != 0 {
		t.Fatalf("被拒絕的請求不得到達模組：%+v", m.submitted)
	}
}

func TestSubmitTurnPassesTheBuyerAndMapsModuleErrors(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	res, err := c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{Message: "要蘋果", ClientRequestId: goodID}), accountID))
	if err != nil || res.Msg.GetRunId() != ownedRun.String() || res.Msg.GetConversationId() == "" || res.Msg.GetRequestId() == "" {
		t.Fatalf("回應 = %v, %v", res, err)
	}
	if len(m.submitted) != 1 || m.submitted[0].BuyerID != buyerID || m.submitted[0].RequestID != nil || m.submitted[0].Message != "要蘋果" {
		t.Fatalf("模組收到 %+v，要買家 %s 而不是帳號 %s", m.submitted, buyerID, accountID)
	}

	m.submitErr = apperr.DeveloperOnly(apperr.KindInvalidInput, "message is too long").On("Message")
	_, err = c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{Message: "x", ClientRequestId: goodID}), accountID))
	if got := violationFields(t, err); len(got) != 1 || got[0] != "message" {
		t.Errorf("模組的 Message 欄位違規 = %v，要 [message]", got)
	}
	m.submitErr = apperr.DeveloperOnly(apperr.KindInvalidInput, "client_request_id reused with different content").On("client_request_id")
	_, err = c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{Message: "x", ClientRequestId: goodID}), accountID))
	if got := violationFields(t, err); len(got) != 1 || got[0] != "client_request_id" {
		t.Errorf("重送內容不同 = %v，要 [client_request_id]", got)
	}
	m.submitErr = apperr.DeveloperOnly(apperr.KindFailedPrecondition, "run in progress").WithReason(apperr.ReasonProcurementRunInProgress)
	_, err = c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{Message: "x", ClientRequestId: goodID}), accountID))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || reasonOf(t, err) != apperr.ReasonProcurementRunInProgress.String() {
		t.Errorf("同需求進行中 = %v", err)
	}
	m.submitErr = apperr.DeveloperOnly(apperr.KindNotFound, "requirement not found")
	_, err = c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{Message: "x", ClientRequestId: goodID, RequestId: goodID}), accountID))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("別人的需求 = %v，要 NOT_FOUND", err)
	}
}

func TestResumeRunMapsNestedAnswerFieldPaths(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	req := func() *pb.ResumeRunRequest {
		return &pb.ResumeRunRequest{InterruptId: ownedRun.String(), ClientRequestId: goodID, Response: &pb.ResumeRunRequest_Clarification{Clarification: &pb.ClarificationResponse{OptionId: "a"}}}
	}
	for name, tc := range map[string]struct {
		fields []string
		want   []string
	}{
		"兩個都要":  {[]string{"OptionID", "FreeText"}, []string{"clarification.option_id", "clarification.free_text"}},
		"只有文字":  {[]string{"FreeText"}, []string{"clarification.free_text"}},
		"選項不在卡": {[]string{"OptionID"}, []string{"clarification.option_id"}},
	} {
		m.resumeErr = apperr.DeveloperOnly(apperr.KindInvalidInput, "answer rejected").On(tc.fields...)
		_, err := c.ResumeRun(t.Context(), as(connect.NewRequest(req()), accountID))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("%s：%v", name, err)
		}
		got := violationFields(t, err)
		if fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("%s：路徑 = %v，要 %v", name, got, tc.want)
		}
	}
	m.resumeErr = nil
	res, err := c.ResumeRun(t.Context(), as(connect.NewRequest(req()), accountID))
	if err != nil || res.Msg.GetRunId() != ownedRun.String() || res.Msg.GetRunStatus() != pb.RunStatus_RUN_STATUS_QUEUED {
		t.Fatalf("ResumeRun = %v, %v", res, err)
	}
	_, err = c.ResumeRun(t.Context(), as(connect.NewRequest(&pb.ResumeRunRequest{InterruptId: ownedRun.String(), ClientRequestId: goodID}), accountID))
	if got := violationFields(t, err); len(got) != 1 || got[0] != "clarification" {
		t.Errorf("沒有回答 = %v，要 [clarification]", got)
	}
}

func TestOtherBuyersGetNotFound(t *testing.T) {
	c := setup(t, &fakeModule{})
	other := idfixture.OffsetAccount(accountID, 1)
	_, err := c.CancelRun(t.Context(), as(connect.NewRequest(&pb.CancelRunRequest{RunId: ownedRun.String()}), other))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("CancelRun = %v", err)
	}
	_, err = c.GetRuntimeSnapshot(t.Context(), as(connect.NewRequest(&pb.GetRuntimeSnapshotRequest{ConversationId: ownedRun.String()}), other))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("GetRuntimeSnapshot = %v", err)
	}
	st, err := c.WatchRun(t.Context(), as(connect.NewRequest(&pb.WatchRunRequest{RunId: ownedRun.String()}), other))
	if err == nil {
		for st.Receive() {
		}
		err = st.Err()
	}
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("WatchRun = %v", err)
	}
}

func TestWatchRunConvertsPayloadsAndEndsWithFinished(t *testing.T) {
	at := time.Date(2026, 11, 23, 1, 2, 3, 0, time.UTC)
	m := &fakeModule{events: []procurement.RunEvent{
		{Cursor: "1", OccurredAt: at, Payload: []byte(`{"runAccepted":{"runId":"r","conversationId":"c"}}`)},
		{Cursor: "2", OccurredAt: at, Payload: []byte(`{"finished":{"status":"RUN_STATUS_FAILED","failureReason":"RUN_FAILURE_REASON_MODEL_UNAVAILABLE"}}`)},
	}}
	c := setup(t, m)
	st, err := c.WatchRun(t.Context(), as(connect.NewRequest(&pb.WatchRunRequest{RunId: ownedRun.String()}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	var got []*pb.WatchRunResponse
	for st.Receive() {
		got = append(got, st.Msg())
	}
	if st.Err() != nil || len(got) != 2 {
		t.Fatalf("frames = %v, %v", got, st.Err())
	}
	if got[0].GetRunAccepted().GetConversationId() != "c" || got[0].GetCursor() != "1" || !got[0].GetEventTime().AsTime().Equal(at) {
		t.Errorf("第一筆 = %v", got[0])
	}
	f := got[1].GetFinished()
	if f.GetStatus() != pb.RunStatus_RUN_STATUS_FAILED || f.GetFailureReason() != pb.RunFailureReason_RUN_FAILURE_REASON_MODEL_UNAVAILABLE || got[1].GetCursor() != "2" {
		t.Errorf("finished = %v", got[1])
	}
}

func TestWatchRunClosesTheStreamWhenAnEventCannotBeSent(t *testing.T) {
	m := &fakeModule{events: []procurement.RunEvent{
		{Cursor: "1", Payload: []byte(`nope`)},
		{Cursor: "2", Payload: []byte(`{"runAccepted":{"runId":"r","conversationId":"c"}}`)},
	}}
	c := setup(t, m)
	st, err := c.WatchRun(t.Context(), as(connect.NewRequest(&pb.WatchRunRequest{RunId: ownedRun.String()}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	for st.Receive() {
		t.Errorf("無法轉換的事件之後不能再送：%v", st.Msg())
	}
	if st.Err() == nil {
		t.Error("事件無法送出時要回錯誤")
	}
	if !m.released || m.delivered != 1 {
		t.Errorf("串流沒有結束：released = %v，讀了 %d 筆", m.released, m.delivered)
	}
}

func TestEventToProtoRejectsUnknownOrEmptyPayloads(t *testing.T) {
	for name, payload := range map[string]string{
		"不認得的欄位":  `{"finished":{"status":"RUN_STATUS_FAILED","localizedMessage":"x"}}`,
		"沒有事件":    `{}`,
		"不是 JSON": `nope`,
	} {
		if _, err := eventToProto(procurement.RunEvent{Cursor: "1", Payload: []byte(payload)}); err == nil {
			t.Errorf("%s：要回錯誤", name)
		}
	}
}

func TestCancelRunMapsOutcome(t *testing.T) {
	m := &fakeModule{outcome: procurement.CancelRunOutcome{Status: "CANCEL_REQUESTED", Disposition: procurement.CancelDispositionRequested}}
	c := setup(t, m)
	res, err := c.CancelRun(t.Context(), as(connect.NewRequest(&pb.CancelRunRequest{RunId: ownedRun.String()}), accountID))
	if err != nil || res.Msg.GetRunStatus() != pb.RunStatus_RUN_STATUS_CANCEL_REQUESTED || res.Msg.GetCancelDisposition() != pb.CancelDisposition_CANCEL_DISPOSITION_REQUESTED {
		t.Fatalf("CancelRun = %v, %v", res, err)
	}
	m.outcome = procurement.CancelRunOutcome{}
	_, err = c.CancelRun(t.Context(), as(connect.NewRequest(&pb.CancelRunRequest{RunId: ownedRun.String()}), accountID))
	if connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("空的狀態不能當有效值傳出去：%v", err)
	}
	_, err = c.CancelRun(t.Context(), as(connect.NewRequest(&pb.CancelRunRequest{RunId: "x"}), accountID))
	if got := violationFields(t, err); len(got) != 1 || got[0] != "run_id" {
		t.Errorf("run_id 格式 = %v", got)
	}
}

func TestStartCandidateSearchMapsErrorsAndResult(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	res, err := c.StartCandidateSearch(t.Context(), as(connect.NewRequest(&pb.StartCandidateSearchRequest{RequestId: ownedRun.String(), ClientRequestId: goodID}), accountID))
	if err != nil || res.Msg.GetRunId() != ownedRun.String() || res.Msg.GetCandidateSetId() == "" || res.Msg.GetStatus() != pb.RunStatus_RUN_STATUS_QUEUED {
		t.Fatalf("結果 = %v, %v", res, err)
	}
	m.searchErr = apperr.DeveloperOnly(apperr.KindInvalidInput, "content differs").On("client_request_id")
	_, err = c.StartCandidateSearch(t.Context(), as(connect.NewRequest(&pb.StartCandidateSearchRequest{RequestId: ownedRun.String(), ClientRequestId: goodID}), accountID))
	if got := violationFields(t, err); len(got) != 1 || got[0] != "client_request_id" {
		t.Errorf("欄位 = %v", got)
	}
	m.searchErr = apperr.DeveloperOnly(apperr.KindFailedPrecondition, "requirement not ready").WithReason(apperr.ReasonRequirementNotReady)
	_, err = c.StartCandidateSearch(t.Context(), as(connect.NewRequest(&pb.StartCandidateSearchRequest{RequestId: ownedRun.String(), ClientRequestId: goodID}), accountID))
	if connect.CodeOf(err) != connect.CodeFailedPrecondition || reasonOf(t, err) != apperr.ReasonRequirementNotReady.String() {
		t.Errorf("需求未齊備 = %v", err)
	}
}

func TestSnapshotMapsEveryFieldAndRejectsUnspecified(t *testing.T) {
	active := ids.From[ids.AgentRunID](ownedRun)
	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	m := &fakeModule{snapshot: procurement.RuntimeSnapshot{
		ConversationID: ids.From[ids.ProcurementConversationID](ownedRun), RequestID: ids.From[ids.ProcurementRequestID](ownedRun), Status: "CLARIFYING", Title: "蘋果",
		Messages: []procurement.ConversationMessage{{ID: ownedRun, Role: "USER", Text: "要蘋果", CreateTime: now,
			RecordedThisTurn: []procurement.RecordedField{{Key: "ITEM", Label: "品項", Value: "蘋果"}}}},
		Runs:        []procurement.RunSummary{{RunID: ids.From[ids.AgentRunID](ownedRun), RunType: "TURN", Status: "WAITING_FOR_INPUT", LastCursor: "3"}},
		ActiveRunID: &active,
		OpenConfirmation: &procurement.OpenConfirmation{InterruptID: ids.From[ids.AgentInterruptID](ownedRun), Kind: "CLARIFICATION", Processing: true,
			Question: procurement.ClarifyQuestion{SlotKey: "ITEM_DISAMBIGUATION", Prompt: "哪一種？", AllowFreeText: true,
				Options: []procurement.QuestionOption{{OptionID: "o1", Label: "A"}}, UnitOptions: []procurement.QuestionOption{{OptionID: "u1", Label: "kg"}}}},
		PublishedRfq: &procurement.PublishedRfq{PublicationID: ids.From[ids.RfqPublicationID](ownedRun), Version: 2, PublishTime: now, RecipientCount: 3, QueuedCount: 2},
	}}
	c := setup(t, m)
	res, err := c.GetRuntimeSnapshot(t.Context(), as(connect.NewRequest(&pb.GetRuntimeSnapshotRequest{ConversationId: ownedRun.String()}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	s := res.Msg
	q := s.GetOpenConfirmation().GetQuestion()
	if s.GetStatus() != pb.RequestStatus_REQUEST_STATUS_CLARIFYING || s.GetTitle() != "蘋果" || s.GetActiveRunId() != active.String() ||
		s.GetMessages()[0].GetRole() != pb.ConversationRole_CONVERSATION_ROLE_USER || s.GetMessages()[0].GetRecordedThisTurn()[0].GetKey() != pb.SlotKey_SLOT_KEY_ITEM ||
		s.GetRuns()[0].GetRunType() != pb.RunType_RUN_TYPE_TURN || s.GetRuns()[0].GetLastCursor() != "3" || s.GetRuns()[0].GetStatus() != pb.RunStatus_RUN_STATUS_WAITING_FOR_INPUT ||
		!s.GetOpenConfirmation().GetProcessing() || s.GetOpenConfirmation().GetKind() != pb.InterruptKind_INTERRUPT_KIND_CLARIFICATION ||
		q.GetSlotKey() != pb.SlotKey_SLOT_KEY_ITEM_DISAMBIGUATION || !q.GetAllowFreeText() || q.GetOptions()[0].GetOptionId() != "o1" || q.GetUnitOptions()[0].GetLabel() != "kg" ||
		s.GetPublishedRfq().GetVersion() != "2" || s.GetPublishedRfq().GetRecipientCount() != 3 || s.GetPublishedRfq().GetQueuedCount() != 2 {
		t.Fatalf("快照 = %v", s)
	}
	m.snapshot.Status = ""
	_, err = c.GetRuntimeSnapshot(t.Context(), as(connect.NewRequest(&pb.GetRuntimeSnapshotRequest{ConversationId: ownedRun.String()}), accountID))
	if connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("空的需求狀態 = %v，要 INTERNAL", err)
	}
}

func TestFieldPathsExistInTheRequestMessages(t *testing.T) {
	for name, tc := range map[string]struct {
		paths rpc.FieldPaths
		miss  []string
	}{
		"submit": {submitPaths, rpc.CheckFieldPaths((&pb.SubmitTurnRequest{}).ProtoReflect().Descriptor(), submitPaths)},
		"search": {searchPaths, rpc.CheckFieldPaths((&pb.StartCandidateSearchRequest{}).ProtoReflect().Descriptor(), searchPaths)},
		"resume": {resumePaths, rpc.CheckFieldPaths((&pb.ResumeRunRequest{}).ProtoReflect().Descriptor(), resumePaths)},
		"watch":  {watchPaths, rpc.CheckFieldPaths((&pb.WatchRunRequest{}).ProtoReflect().Descriptor(), watchPaths)},
		"list":   {listPaths, rpc.CheckFieldPaths((&pb.ListConversationsRequest{}).ProtoReflect().Descriptor(), listPaths)},
		"rename": {renamePaths, rpc.CheckFieldPaths((&pb.RenameConversationRequest{}).ProtoReflect().Descriptor(), renamePaths)},
	} {
		if len(tc.miss) != 0 {
			t.Errorf("%s：請求訊息沒有這些路徑：%v", name, tc.miss)
		}
	}
}

func TestSubmitTurnAcceptsAServerIssuedUUIDv7RequestID(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	id := uuid.NewV7()
	if _, err := c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{Message: "x", ClientRequestId: goodID, RequestId: id.String()}), accountID)); err != nil {
		t.Fatalf("UUIDv7 的 request_id = %v，要通過", err)
	}
	if len(m.submitted) != 1 || m.submitted[0].RequestID == nil || *m.submitted[0].RequestID != ids.From[ids.ProcurementRequestID](id) {
		t.Fatalf("模組收到 %+v，要帶 request_id %s", m.submitted, id)
	}
}

func owned(buyer ids.BuyerID, id interface{ UUID() uuid.UUID }, what string) error {
	if buyer != buyerID || id.UUID() != ownedRun {
		return apperr.DeveloperOnly(apperr.KindNotFound, "not found: "+what)
	}
	return nil
}

func (f *fakeModule) GetSnapshot(_ context.Context, buyer ids.BuyerID, id ids.ProcurementRequestID) (procurement.RequestSnapshot, error) {
	if err := owned(buyer, id, "requirement"); err != nil {
		return procurement.RequestSnapshot{}, err
	}
	return f.requestSnapshot, nil
}

func (f *fakeModule) GetConversationMessages(_ context.Context, buyer ids.BuyerID, id ids.ProcurementConversationID) (procurement.ConversationMessages, error) {
	if err := owned(buyer, id, "conversation"); err != nil {
		return procurement.ConversationMessages{}, err
	}
	return f.messages, nil
}

func (f *fakeModule) ListConversations(_ context.Context, _ ids.BuyerID, size int32, token string) (procurement.ConversationPage, error) {
	f.pageSizes, f.pageTokens = append(f.pageSizes, size), append(f.pageTokens, token)
	return f.page, f.listErr
}

func (f *fakeModule) RenameConversation(_ context.Context, buyer ids.BuyerID, id ids.ProcurementConversationID, title string) error {
	if err := owned(buyer, id, "conversation"); err != nil {
		return err
	}
	f.renamed = append(f.renamed, title)
	return f.renameErr
}

func (f *fakeModule) DeleteConversation(_ context.Context, buyer ids.BuyerID, id ids.ProcurementConversationID) error {
	if err := owned(buyer, id, "conversation"); err != nil {
		return err
	}
	f.deleted++
	return nil
}

func (f *fakeModule) GetCandidateSearch(_ context.Context, buyer ids.BuyerID, request ids.ProcurementRequestID, run ids.AgentRunID, _ uitext.Locale) (procurement.CandidateSearch, error) {
	if buyer != buyerID || request.UUID() != ownedRun || run.UUID() != ownedRun {
		return procurement.CandidateSearch{}, apperr.DeveloperOnly(apperr.KindNotFound, "candidate search not found")
	}
	return f.search, nil
}

func TestToggleSelectionValidatesIDsAndNamesTheField(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	for name, tc := range map[string]struct {
		req   *pb.ToggleSelectionRequest
		field string
	}{
		"沒有 request_id":        {&pb.ToggleSelectionRequest{CandidateSetId: goodID, CandidateId: goodID}, "request_id"},
		"candidate_set_id 不合法": {&pb.ToggleSelectionRequest{RequestId: goodID, CandidateSetId: "abc", CandidateId: goodID}, "candidate_set_id"},
		"沒有 candidate_id":      {&pb.ToggleSelectionRequest{RequestId: goodID, CandidateSetId: goodID}, "candidate_id"},
	} {
		_, err := c.ToggleSelection(t.Context(), as(connect.NewRequest(tc.req), accountID))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：%v，要 INVALID_ARGUMENT", name, err)
			continue
		}
		if got := violationFields(t, err); len(got) != 1 || got[0] != tc.field {
			t.Errorf("%s：欄位 = %v，要 [%s]", name, got, tc.field)
		}
	}
	if len(m.toggles) != 0 {
		t.Fatalf("被拒絕的請求不得到達模組：%+v", m.toggles)
	}
}

func TestToggleSelectionPassesTheBuyerAndTargetStateAndMapsErrors(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	req := &pb.ToggleSelectionRequest{RequestId: goodID, CandidateSetId: goodID, CandidateId: goodID, Selected: true}
	res, err := c.ToggleSelection(t.Context(), as(connect.NewRequest(req), accountID))
	if err != nil || res.Msg.GetRequestId() != goodID || res.Msg.GetCandidateSetId() != goodID || res.Msg.GetCandidateId() != goodID || !res.Msg.GetSelected() {
		t.Fatalf("回應 = %v, %v", res, err)
	}
	if len(m.toggles) != 1 || m.toggles[0].BuyerID != buyerID || !m.toggles[0].Selected || m.toggles[0].RequestID.String() != goodID {
		t.Fatalf("模組收到 %+v", m.toggles)
	}
	m.toggleErr = apperr.DeveloperOnly(apperr.KindVersionConflict, "stale").WithMetadata("conflictTarget", "candidate_set")
	_, err = c.ToggleSelection(t.Context(), as(connect.NewRequest(req), accountID))
	if connect.CodeOf(err) != connect.CodeAborted || reasonOf(t, err) != apperr.ReasonVersionConflict.String() {
		t.Errorf("過時的候選集 = %v，要 ABORTED／VERSION_CONFLICT", err)
	}
	m.toggleErr = apperr.DeveloperOnly(apperr.KindNotFound, "not found")
	_, err = c.ToggleSelection(t.Context(), as(connect.NewRequest(req), accountID))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("別人的需求 = %v，要 NOT_FOUND", err)
	}
}

func TestSubmitAnswerAndRewindValidateAtTheEntryAndNameTheField(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	slot := pb.SlotKey_SLOT_KEY_DELIVERY_ADDRESS
	for name, tc := range map[string]struct {
		req   *pb.SubmitAnswerRequest
		field string
	}{
		"沒有 request_id":            {&pb.SubmitAnswerRequest{SlotKey: slot, ExpectedRevisionId: goodID, ClientRequestId: goodID}, "request_id"},
		"沒有 slot_key":              {&pb.SubmitAnswerRequest{RequestId: goodID, ExpectedRevisionId: goodID, ClientRequestId: goodID}, "slot_key"},
		"expected_revision_id 不合法": {&pb.SubmitAnswerRequest{RequestId: goodID, SlotKey: slot, ExpectedRevisionId: "abc", ClientRequestId: goodID}, "expected_revision_id"},
		"沒有 expected_revision_id":  {&pb.SubmitAnswerRequest{RequestId: goodID, SlotKey: slot, ClientRequestId: goodID}, "expected_revision_id"},
		"client_request_id 不是 v4":  {&pb.SubmitAnswerRequest{RequestId: goodID, SlotKey: slot, ExpectedRevisionId: goodID, ClientRequestId: "abc"}, "client_request_id"},
	} {
		_, err := c.SubmitAnswer(t.Context(), as(connect.NewRequest(tc.req), accountID))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("SubmitAnswer %s：%v，要 INVALID_ARGUMENT", name, err)
			continue
		}
		if got := violationFields(t, err); len(got) != 1 || got[0] != tc.field {
			t.Errorf("SubmitAnswer %s：欄位 = %v，要 [%s]", name, got, tc.field)
		}
		rw := &pb.RewindRequest{RequestId: tc.req.GetRequestId(), SlotKey: tc.req.GetSlotKey(), ExpectedRevisionId: tc.req.GetExpectedRevisionId(), ClientRequestId: tc.req.GetClientRequestId()}
		_, err = c.Rewind(t.Context(), as(connect.NewRequest(rw), accountID))
		if got := violationFields(t, err); len(got) != 1 || got[0] != tc.field {
			t.Errorf("Rewind %s：欄位 = %v，要 [%s]", name, got, tc.field)
		}
	}
	if len(m.answers)+len(m.rewinds) != 0 {
		t.Fatalf("被拒絕的請求不得到達模組：%+v %+v", m.answers, m.rewinds)
	}
}

func TestSubmitAnswerPassesTheDeliveryArea(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	if _, err := c.SubmitAnswer(t.Context(), as(connect.NewRequest(&pb.SubmitAnswerRequest{
		RequestId: goodID, SlotKey: pb.SlotKey_SLOT_KEY_DELIVERY_ADDRESS, ExpectedRevisionId: goodID, ClientRequestId: goodID,
		DeliveryArea: &pb.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"},
	}), accountID)); err != nil {
		t.Fatal(err)
	}
	want := procurement.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"}
	if len(m.answers) != 1 || m.answers[0].DeliveryArea == nil || *m.answers[0].DeliveryArea != want || m.answers[0].Slot != "DELIVERY_ADDRESS" {
		t.Fatalf("answers = %+v", m.answers)
	}
}

func TestSubmitAnswerAndRewindPassTheCallerAndReturnTheStoredTurnResult(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	res, err := c.SubmitAnswer(t.Context(), as(connect.NewRequest(&pb.SubmitAnswerRequest{
		RequestId: goodID, SlotKey: pb.SlotKey_SLOT_KEY_QUANTITY, FreeText: "20", UnitOptionId: "unit-box", ExpectedRevisionId: goodID, ClientRequestId: goodID,
	}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	r := res.Msg.GetResult()
	if r.GetReply() != "好的" || r.GetSlots().GetItem() != "蘋果" || r.GetQuestion().GetSlotKey() != pb.SlotKey_SLOT_KEY_DELIVERY_ADDRESS {
		t.Fatalf("結果 = %v", r)
	}
	if len(m.answers) != 1 || m.answers[0].BuyerID != buyerID || m.answers[0].Slot != "QUANTITY" || m.answers[0].FreeText != "20" || m.answers[0].UnitOptionID != "unit-box" || m.answers[0].ExpectedRevisionID.String() != goodID {
		t.Fatalf("模組收到 %+v", m.answers)
	}
	rw, err := c.Rewind(t.Context(), as(connect.NewRequest(&pb.RewindRequest{RequestId: goodID, SlotKey: pb.SlotKey_SLOT_KEY_UNIT, ExpectedRevisionId: goodID, ClientRequestId: goodID}), accountID))
	if err != nil || rw.Msg.GetResult().GetReply() != "好的" {
		t.Fatalf("Rewind = %v %v", rw, err)
	}
	if len(m.rewinds) != 1 || m.rewinds[0].BuyerID != buyerID || m.rewinds[0].Slot != "UNIT" {
		t.Fatalf("模組收到 %+v", m.rewinds)
	}
}

func TestSubmitAnswerAndRewindMapModuleErrors(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	answer := &pb.SubmitAnswerRequest{RequestId: goodID, SlotKey: pb.SlotKey_SLOT_KEY_ITEM, FreeText: "蘋果", ExpectedRevisionId: goodID, ClientRequestId: goodID}
	rewind := &pb.RewindRequest{RequestId: goodID, SlotKey: pb.SlotKey_SLOT_KEY_ITEM, ExpectedRevisionId: goodID, ClientRequestId: goodID}
	for name, tc := range map[string]struct {
		err    error
		code   connect.Code
		reason string
		fields []string
	}{
		"品項文字對不到唯一分類": {apperr.DeveloperOnly(apperr.KindInvalidInput, "send a regular message instead").On("FreeText"), connect.CodeInvalidArgument, "", []string{"free_text"}},
		"選項不在問題上":     {apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On("OptionID"), connect.CodeInvalidArgument, "", []string{"option_id"}},
		"單位選項":        {apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On("UnitOptionID"), connect.CodeInvalidArgument, "", []string{"unit_option_id"}},
		"略過":          {apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On("Skip"), connect.CodeInvalidArgument, "", []string{"skip"}},
		"欄位不能用":       {apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On("SlotKey"), connect.CodeInvalidArgument, "", []string{"slot_key"}},
		"重送內容不同":      {apperr.DeveloperOnly(apperr.KindInvalidInput, "x").On("client_request_id"), connect.CodeInvalidArgument, "", []string{"client_request_id"}},
		"版本過時":        {apperr.DeveloperOnly(apperr.KindVersionConflict, "stale").WithMetadata("conflictTarget", "request_revision"), connect.CodeAborted, apperr.ReasonVersionConflict.String(), nil},
		"待回覆的中斷":      {apperr.DeveloperOnly(apperr.KindFailedPrecondition, "approval pending").WithReason(apperr.ReasonApprovalPending), connect.CodeFailedPrecondition, apperr.ReasonApprovalPending.String(), nil},
		"進行中的 run":    {apperr.DeveloperOnly(apperr.KindFailedPrecondition, "run in progress").WithReason(apperr.ReasonProcurementRunInProgress), connect.CodeFailedPrecondition, apperr.ReasonProcurementRunInProgress.String(), nil},
		"沒有可倒回的內容":    {apperr.DeveloperOnly(apperr.KindFailedPrecondition, "nothing to rewind"), connect.CodeFailedPrecondition, "", nil},
		"別人的需求":       {apperr.DeveloperOnly(apperr.KindNotFound, "not found"), connect.CodeNotFound, "", nil},
	} {
		m.directErr = tc.err
		_, errA := c.SubmitAnswer(t.Context(), as(connect.NewRequest(answer), accountID))
		_, errR := c.Rewind(t.Context(), as(connect.NewRequest(rewind), accountID))
		for rpcName, err := range map[string]error{"SubmitAnswer": errA, "Rewind": errR} {
			if connect.CodeOf(err) != tc.code || reasonOf(t, err) != tc.reason {
				t.Errorf("%s %s：%v，要 %v／%q", rpcName, name, err, tc.code, tc.reason)
			}
			if len(tc.fields) > 0 && (rpcName == "SubmitAnswer" || tc.fields[0] == "slot_key" || tc.fields[0] == "client_request_id") {
				if got := violationFields(t, err); fmt.Sprint(got) != fmt.Sprint(tc.fields) {
					t.Errorf("%s %s：欄位 = %v，要 %v", rpcName, name, got, tc.fields)
				}
			}
		}
	}
}

func (f *fakeModule) ReferenceImages(_ context.Context, _ ids.BuyerID, ids []ids.ReferenceImageID) ([]procurement.ReferenceImage, error) {
	out := make([]procurement.ReferenceImage, len(ids))
	for i, id := range ids {
		out[i] = procurement.ReferenceImage{ID: id}
	}
	return out, nil
}
