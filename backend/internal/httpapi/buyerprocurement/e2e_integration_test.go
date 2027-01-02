//go:build integration

package buyerprocurement

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/httpapi/httpapitest"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"connectrpc.com/connect"
	"github.com/riverqueue/river"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1/procurementv1connect"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func catID(n int) ids.CategoryID {
	return ids.MustParse[ids.CategoryID](fmt.Sprintf("00000000-0000-7000-8000-%012d", n))
}

func seedCategories(t *testing.T, d *db.DB) {
	t.Helper()
	if _, err := d.Pool().Exec(t.Context(), `DELETE FROM catalog.categories`); err != nil {
		t.Fatal(err)
	}
	insert := func(n int, parent *ids.CategoryID, name string) {
		t.Helper()
		if _, err := d.Pool().Exec(t.Context(), `INSERT INTO catalog.categories (id, parent_id, name, position) VALUES ($1, $2, jsonb_build_object('zh-TW', $3::text), $4)`, catID(n), parent, name, n); err != nil {
			t.Fatal(err)
		}
	}
	insert(1, nil, "葉菜")
	insert(2, nil, "水果")
	insert(3, nil, "加工品")
	insert(18, new(catID(1)), "帆布袋")
	insert(21, new(catID(2)), "蘋果")
	insert(22, new(catID(3)), "蘋果")
}

func newClient(t *testing.T, l *llm.Fake) procurementv1connect.BuyerProcurementAppServiceClient {
	t.Helper()
	d := pg.NewDB(t, httpapitest.Migrations()...)
	log := slog.New(slog.DiscardHandler)
	seedCategories(t, d)
	world := httpapitest.NewCatalogWorldWith(t, d, httpapitest.Options{Now: time.Now, Logger: log})
	stack := world.Stack
	storeID, seller := world.Store()
	input := world.Input(seller, "帆布袋", 100)
	input.CategoryID = catID(18)
	world.Active(storeID, seller, input)
	httpapitest.SeedBuyer(t, d, accountID, buyerID)
	httpapitest.SeedBuyer(t, d, idfixture.OffsetAccount(accountID, 1), idfixture.OffsetBuyer(buyerID, 1))
	serve := stack.Procurement
	worker := procurement.NewWorker(procurement.WorkerDeps{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}),
		DB:           d, Now: time.Now, Logger: log, Events: world.Bus, Jobs: stack.Queue, Sellers: stack.Seller, Orders: stack.Ordering,
		Entitlements: stack.Buyer, Media: stack.Media, Catalog: stack.Catalog, LLM: llm.NewFakeModel(l),
	})
	workers := river.NewWorkers()
	worker.AddWorkers(workers)
	jc, err := jobs.NewWorker(d, workers, map[string]int{river.QueueDefault: 5}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 2)
	go func() { _ = jc.Run(ctx); done <- struct{}{} }()
	go func() { _ = serve.RunHub(ctx); done <- struct{}{} }()
	t.Cleanup(func() {
		cancel()
		<-done
		<-done
	})
	return setup(t, serve)
}

func watch(t *testing.T, c procurementv1connect.BuyerProcurementAppServiceClient, runID string, account ids.AccountID) []*pb.WatchRunResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	st, err := c.WatchRun(ctx, as(connect.NewRequest(&pb.WatchRunRequest{RunId: runID}), account))
	if err != nil {
		t.Fatal(err)
	}
	var out []*pb.WatchRunResponse
	for st.Receive() {
		out = append(out, st.Msg())
	}
	if err := st.Err(); err != nil {
		t.Fatalf("WatchRun：%v（已收 %d 筆）", err, len(out))
	}
	return out
}

func finished(t *testing.T, evs []*pb.WatchRunResponse) *pb.RunFinished {
	t.Helper()
	if len(evs) == 0 || evs[len(evs)-1].GetFinished() == nil {
		t.Fatalf("串流沒有以 finished 結尾：%v", evs)
	}
	for _, e := range evs[:len(evs)-1] {
		if e.GetFinished() != nil {
			t.Fatalf("finished 之前不得有 finished：%v", evs)
		}
	}
	return evs[len(evs)-1].GetFinished()
}

func submit(t *testing.T, c procurementv1connect.BuyerProcurementAppServiceClient, requestID, clientID string) *pb.SubmitTurnResponse {
	t.Helper()
	res, err := c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{RequestId: requestID, Message: "我要20箱帆布袋送臺北", ClientRequestId: clientID}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}

const (
	ready    = `{"item":"帆布袋","unit":"BOX","quantity":20}`
	ambigous = `{"item":"蘋果"}`
	cid1     = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	cid2     = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	cid3     = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
)

func snapshot(t *testing.T, c procurementv1connect.BuyerProcurementAppServiceClient, conv string) *pb.GetRuntimeSnapshotResponse {
	t.Helper()
	res, err := c.GetRuntimeSnapshot(t.Context(), as(connect.NewRequest(&pb.GetRuntimeSnapshotRequest{ConversationId: conv}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	return res.Msg
}

func TestSubmitTurnThenWatchRunFinishesAndTheSnapshotReflectsIt(t *testing.T) {
	c := newClient(t, llm.NewFake().Reply(ready))
	sub := submit(t, c, "", cid1)
	if sub.GetRequestId() == "" || sub.GetConversationId() == "" || sub.GetRunId() == "" {
		t.Fatalf("SubmitTurn = %v", sub)
	}
	evs := watch(t, c, sub.GetRunId(), accountID)
	if f := finished(t, evs); f.GetStatus() != pb.RunStatus_RUN_STATUS_SUCCEEDED || f.GetFailureReason() != pb.RunFailureReason_RUN_FAILURE_REASON_UNSPECIFIED {
		t.Fatalf("finished = %v", f)
	}
	if evs[0].GetRunAccepted().GetRunId() != sub.GetRunId() {
		t.Errorf("第一筆要是 run_accepted：%v", evs[0])
	}
	var result *pb.TurnResult
	for _, e := range evs {
		if e.GetTurnResult() != nil {
			result = e.GetTurnResult()
		}
		if e.GetCursor() == "" || e.GetEventTime() == nil {
			t.Errorf("事件缺 cursor 或時間：%v", e)
		}
	}
	if result == nil || result.GetSlots().GetItem() != "帆布袋" || result.GetRunId() != sub.GetRunId() {
		t.Fatalf("turn_result = %v", result)
	}
	rest := watchFrom(t, c, sub.GetRunId(), evs[len(evs)-1].GetCursor())
	if len(rest) != 0 {
		t.Errorf("接續 = %v", rest)
	}
	again := submit(t, c, "", cid1)
	if again.GetRunId() != sub.GetRunId() || again.GetRequestId() != sub.GetRequestId() || again.GetConversationId() != sub.GetConversationId() {
		t.Errorf("重送 = %v，要回放 %v", again, sub)
	}

	answered, err := c.SubmitAnswer(t.Context(), as(connect.NewRequest(&pb.SubmitAnswerRequest{
		RequestId: sub.GetRequestId(), SlotKey: pb.SlotKey_SLOT_KEY_DELIVERY_ADDRESS, DeliveryArea: &pb.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"},
		ExpectedRevisionId: result.GetRevisionId(), ClientRequestId: cid3,
	}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	if got := answered.Msg.GetResult().GetSlots().GetDeliveryArea(); got.GetLocality() != "63000020" {
		t.Fatalf("delivery_area = %v", got)
	}

	snap := snapshot(t, c, sub.GetConversationId())
	if snap.GetStatus() != pb.RequestStatus_REQUEST_STATUS_REQUIREMENT_READY || snap.GetRequestId() != sub.GetRequestId() || snap.GetActiveRunId() != "" ||
		len(snap.GetRuns()) != 1 || snap.GetRuns()[0].GetStatus() != pb.RunStatus_RUN_STATUS_SUCCEEDED || !snap.GetRuns()[0].GetTerminal() ||
		snap.GetRuns()[0].GetLastCursor() != evs[len(evs)-1].GetCursor() || len(snap.GetMessages()) < 2 {
		t.Fatalf("快照 = %v", snap)
	}
	if _, err := c.GetRuntimeSnapshot(t.Context(), as(connect.NewRequest(&pb.GetRuntimeSnapshotRequest{ConversationId: sub.GetConversationId()}), idfixture.OffsetAccount(accountID, 1))); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("別的買家讀快照 = %v", err)
	}

	start, err := c.StartCandidateSearch(t.Context(), as(connect.NewRequest(&pb.StartCandidateSearchRequest{RequestId: sub.GetRequestId(), ClientRequestId: cid2}), accountID))
	if err != nil || start.Msg.GetRunId() == "" || start.Msg.GetCandidateSetId() == "" || start.Msg.GetRequestId() != sub.GetRequestId() {
		t.Fatalf("StartCandidateSearch = %v, %v", start, err)
	}
	sevs := watch(t, c, start.Msg.GetRunId(), accountID)
	if f := finished(t, sevs); f.GetStatus() != pb.RunStatus_RUN_STATUS_SUCCEEDED {
		t.Fatalf("搜尋 finished = %v", f)
	}
	if snap := snapshot(t, c, sub.GetConversationId()); snap.GetStatus() != pb.RequestStatus_REQUEST_STATUS_MATCHING || snap.GetRuns()[0].GetRunType() != pb.RunType_RUN_TYPE_CANDIDATE_SEARCH {
		t.Fatalf("搜尋之後的快照 = %v", snap)
	}
	if _, err := watchErr(t, c, sub.GetRunId(), idfixture.OffsetAccount(accountID, 1)); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("別的買家訂閱 = %v", err)
	}
}

func watchFrom(t *testing.T, c procurementv1connect.BuyerProcurementAppServiceClient, runID, cursor string) []*pb.WatchRunResponse {
	t.Helper()
	st, err := c.WatchRun(t.Context(), as(connect.NewRequest(&pb.WatchRunRequest{RunId: runID, Cursor: cursor}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	var out []*pb.WatchRunResponse
	for st.Receive() {
		out = append(out, st.Msg())
	}
	if err := st.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func watchErr(t *testing.T, c procurementv1connect.BuyerProcurementAppServiceClient, runID string, account ids.AccountID) ([]*pb.WatchRunResponse, error) {
	t.Helper()
	st, err := c.WatchRun(t.Context(), as(connect.NewRequest(&pb.WatchRunRequest{RunId: runID}), account))
	if err != nil {
		return nil, err
	}
	var out []*pb.WatchRunResponse
	for st.Receive() {
		out = append(out, st.Msg())
	}
	return out, st.Err()
}

func watchUntilTurnResult(t *testing.T, c procurementv1connect.BuyerProcurementAppServiceClient, runID string, account ids.AccountID) *pb.TurnResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	st, err := c.WatchRun(ctx, as(connect.NewRequest(&pb.WatchRunRequest{RunId: runID}), account))
	if err != nil {
		t.Fatal(err)
	}
	for st.Receive() {
		if r := st.Msg().GetTurnResult(); r != nil {
			return r
		}
		if st.Msg().GetFinished() != nil {
			t.Fatalf("要停在中斷，卻收到 finished：%v", st.Msg())
		}
	}
	t.Fatalf("串流結束前沒有 turn_result：%v", st.Err())
	return nil
}

func TestResumeRunAnswersTheClarificationThenWatchRunFinishes(t *testing.T) {
	c := newClient(t, llm.NewFake().Reply(ambigous))
	sub := submit(t, c, "", cid1)
	asked := watchUntilTurnResult(t, c, sub.GetRunId(), accountID)
	if asked == nil || asked.GetInterrupt().GetInterruptId() == "" || len(asked.GetQuestion().GetOptions()) == 0 {
		t.Fatalf("要停在中斷並帶選項：%v", asked)
	}
	snap := snapshot(t, c, sub.GetConversationId())
	oc := snap.GetOpenConfirmation()
	if oc.GetInterruptId() != asked.GetInterrupt().GetInterruptId() || oc.GetProcessing() || snap.GetRuns()[0].GetStatus() != pb.RunStatus_RUN_STATUS_WAITING_FOR_INPUT {
		t.Fatalf("等待回答的快照 = %v", snap)
	}

	_, err := c.ResumeRun(t.Context(), as(connect.NewRequest(&pb.ResumeRunRequest{InterruptId: oc.GetInterruptId(), ClientRequestId: cid2,
		Response: &pb.ResumeRunRequest_Clarification{Clarification: &pb.ClarificationResponse{OptionId: "nope"}}}), accountID))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("不在卡上的選項 = %v", err)
	}
	if got := violationFields(t, err); len(got) != 1 || got[0] != "clarification.option_id" {
		t.Fatalf("欄位路徑 = %v", got)
	}
	_, err = c.ResumeRun(t.Context(), as(connect.NewRequest(&pb.ResumeRunRequest{InterruptId: oc.GetInterruptId(), ClientRequestId: cid2,
		Response: &pb.ResumeRunRequest_Clarification{Clarification: &pb.ClarificationResponse{OptionId: "x", FreeText: "y"}}}), accountID))
	if got := violationFields(t, err); len(got) != 2 || got[0] != "clarification.option_id" || got[1] != "clarification.free_text" {
		t.Fatalf("兩個都給的欄位路徑 = %v", got)
	}
	_, err = c.ResumeRun(t.Context(), as(connect.NewRequest(&pb.ResumeRunRequest{InterruptId: oc.GetInterruptId(), ClientRequestId: cid2,
		Response: &pb.ResumeRunRequest_Clarification{Clarification: &pb.ClarificationResponse{OptionId: oc.GetQuestion().GetOptions()[0].GetOptionId()}}}), idfixture.OffsetAccount(accountID, 1)))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Fatalf("別的買家回答 = %v", err)
	}

	res, err := c.ResumeRun(t.Context(), as(connect.NewRequest(&pb.ResumeRunRequest{InterruptId: oc.GetInterruptId(), ClientRequestId: cid3,
		Response: &pb.ResumeRunRequest_Clarification{Clarification: &pb.ClarificationResponse{OptionId: oc.GetQuestion().GetOptions()[0].GetOptionId()}}}), accountID))
	if err != nil || res.Msg.GetRunId() == "" || res.Msg.GetRunId() == sub.GetRunId() || res.Msg.GetRunStatus() == pb.RunStatus_RUN_STATUS_UNSPECIFIED {
		t.Fatalf("ResumeRun = %v, %v", res, err)
	}
	aevs := watch(t, c, res.Msg.GetRunId(), accountID)
	if f := finished(t, aevs); f.GetStatus() != pb.RunStatus_RUN_STATUS_SUCCEEDED {
		t.Fatalf("回答 run finished = %v", f)
	}
	after := snapshot(t, c, sub.GetConversationId())
	if after.GetOpenConfirmation() != nil || after.GetActiveRunId() != "" {
		t.Fatalf("回答之後不得還有待答的中斷：%v", after)
	}
	for _, r := range after.GetRuns() {
		if r.GetStatus() != pb.RunStatus_RUN_STATUS_SUCCEEDED {
			t.Errorf("run %v 要都是 SUCCEEDED", r)
		}
	}
}

func TestCancelRunEndsTheStreamWithCancelled(t *testing.T) {
	l := llm.NewFake().Hang()
	c := newClient(t, l)
	sub := submit(t, c, "", cid1)
	select {
	case <-l.Started():
	case <-time.After(60 * time.Second):
		t.Fatal("run 沒有開始執行")
	}
	res, err := c.CancelRun(t.Context(), as(connect.NewRequest(&pb.CancelRunRequest{RunId: sub.GetRunId()}), accountID))
	if err != nil || res.Msg.GetCancelDisposition() != pb.CancelDisposition_CANCEL_DISPOSITION_REQUESTED || res.Msg.GetRunId() != sub.GetRunId() {
		t.Fatalf("CancelRun = %v, %v", res, err)
	}
	if f := finished(t, watch(t, c, sub.GetRunId(), accountID)); f.GetStatus() != pb.RunStatus_RUN_STATUS_CANCELLED {
		t.Fatalf("finished = %v", f)
	}
	again, err := c.CancelRun(t.Context(), as(connect.NewRequest(&pb.CancelRunRequest{RunId: sub.GetRunId()}), accountID))
	if err != nil || again.Msg.GetCancelDisposition() != pb.CancelDisposition_CANCEL_DISPOSITION_ALREADY_CANCELLED || again.Msg.GetRunStatus() != pb.RunStatus_RUN_STATUS_CANCELLED {
		t.Fatalf("再取消 = %v, %v", again, err)
	}
	if _, err := c.CancelRun(t.Context(), as(connect.NewRequest(&pb.CancelRunRequest{RunId: sub.GetRunId()}), idfixture.OffsetAccount(accountID, 1))); connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("別的買家取消 = %v", err)
	}
}

func TestSubmitTurnRejectsMessagesAndUnknownRequestsBeforeAnyRun(t *testing.T) {
	c := newClient(t, llm.NewFake().Reply(ready))
	long := make([]rune, 2001)
	for i := range long {
		long[i] = '蘋'
	}
	for name, msg := range map[string]string{"只有空白": "  \n ", "超過 2000 字元": string(long)} {
		_, err := c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{Message: msg, ClientRequestId: cid1}), accountID))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s：%v", name, err)
			continue
		}
		if got := violationFields(t, err); len(got) != 1 || got[0] != "message" {
			t.Errorf("%s：欄位 = %v", name, got)
		}
	}
	_, err := c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{RequestId: cid2, Message: "x", ClientRequestId: cid1}), accountID))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("不存在的需求 = %v", err)
	}
	sub := submit(t, c, "", cid3)
	_, err = c.SubmitTurn(t.Context(), as(connect.NewRequest(&pb.SubmitTurnRequest{RequestId: sub.GetRequestId(), Message: "x", ClientRequestId: cid2}), idfixture.OffsetAccount(accountID, 1)))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("別人的需求 = %v", err)
	}
}

func TestFollowUpSubmitTurnWithTheReturnedRequestIDSucceeds(t *testing.T) {
	c := newClient(t, llm.NewFake().Reply(ready))
	first := submit(t, c, "", cid1)
	if f := finished(t, watch(t, c, first.GetRunId(), accountID)); f.GetStatus() != pb.RunStatus_RUN_STATUS_SUCCEEDED {
		t.Fatalf("第一輪 finished = %v", f)
	}
	second := submit(t, c, first.GetRequestId(), cid2)
	if second.GetRequestId() != first.GetRequestId() || second.GetConversationId() != first.GetConversationId() || second.GetRunId() == first.GetRunId() {
		t.Fatalf("後續一輪 = %v，要同需求同對話、新的 run（第一輪 %v）", second, first)
	}
}
