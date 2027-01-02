package buyerprocurement

import (
	"testing"
	"time"

	"uuid"

	"connectrpc.com/connect"

	pb "github.com/Will413028/hawkr/backend/internal/httpapi/gen/hawkr/procurement/v1"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestReadAndConversationMethodsReturnNotFoundForAnotherBuyer(t *testing.T) {
	c := setup(t, &fakeModule{})
	other := idfixture.OffsetAccount(accountID, 1)
	id := ownedRun.String()
	calls := map[string]func() error{
		"GetSnapshot": func() error {
			_, err := c.GetSnapshot(t.Context(), as(connect.NewRequest(&pb.GetSnapshotRequest{RequestId: id}), other))
			return err
		},
		"GetConversationMessages": func() error {
			_, err := c.GetConversationMessages(t.Context(), as(connect.NewRequest(&pb.GetConversationMessagesRequest{ConversationId: id}), other))
			return err
		},
		"RenameConversation": func() error {
			_, err := c.RenameConversation(t.Context(), as(connect.NewRequest(&pb.RenameConversationRequest{ConversationId: id, Title: "x", ClientRequestId: goodID}), other))
			return err
		},
		"DeleteConversation": func() error {
			_, err := c.DeleteConversation(t.Context(), as(connect.NewRequest(&pb.DeleteConversationRequest{ConversationId: id, ClientRequestId: goodID}), other))
			return err
		},
		"GetCandidateSearch": func() error {
			_, err := c.GetCandidateSearch(t.Context(), as(connect.NewRequest(&pb.GetCandidateSearchRequest{RequestId: id, RunId: id}), other))
			return err
		},
	}
	for name, call := range calls {
		if got := connect.CodeOf(call()); got != connect.CodeNotFound {
			t.Errorf("%s：別的買家 = %v，要 NOT_FOUND", name, got)
		}
	}
}

func TestListConversationsPassesPagingAndMapsViolations(t *testing.T) {
	now := time.Date(2026, 11, 23, 1, 2, 3, 0, time.UTC)
	m := &fakeModule{page: procurement.ConversationPage{
		Conversations: []procurement.ConversationSummary{{ID: ids.From[ids.ProcurementConversationID](ownedRun), Title: "蘋果｜台北市", LastMessagePreview: "好的", UpdateTime: now}}, NextPageToken: "next",
	}}
	c := setup(t, m)
	res, err := c.ListConversations(t.Context(), as(connect.NewRequest(&pb.ListConversationsRequest{PageSize: 7, PageToken: "tok"}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg
	if len(got.GetConversations()) != 1 || got.GetConversations()[0].GetId() != ownedRun.String() || got.GetConversations()[0].GetTitle() != "蘋果｜台北市" ||
		got.GetConversations()[0].GetLastMessagePreview() != "好的" || !got.GetConversations()[0].GetUpdateTime().AsTime().Equal(now) || got.GetNextPageToken() != "next" {
		t.Errorf("列表 = %v", got)
	}
	if m.pageSizes[0] != 7 || m.pageTokens[0] != "tok" {
		t.Errorf("傳給模組的分頁 = %v %v", m.pageSizes, m.pageTokens)
	}
	m.listErr = apperr.DeveloperOnly(apperr.KindInvalidInput, "bad page token").On("page_token")
	_, err = c.ListConversations(t.Context(), as(connect.NewRequest(&pb.ListConversationsRequest{PageToken: "bad"}), accountID))
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("壞 token = %v", err)
	}
	if f := violationFields(t, err); len(f) != 1 || f[0] != "page_token" {
		t.Errorf("欄位 = %v", f)
	}
}

func TestRenameAndDeleteValidateTheIdempotencyKeyAndMapTitleViolations(t *testing.T) {
	m := &fakeModule{}
	c := setup(t, m)
	id := ownedRun.String()
	_, err := c.RenameConversation(t.Context(), as(connect.NewRequest(&pb.RenameConversationRequest{ConversationId: id, Title: "x"}), accountID))
	if f := violationFields(t, err); len(f) != 1 || f[0] != "client_request_id" {
		t.Errorf("缺 client_request_id = %v", f)
	}
	_, err = c.DeleteConversation(t.Context(), as(connect.NewRequest(&pb.DeleteConversationRequest{ConversationId: id}), accountID))
	if f := violationFields(t, err); len(f) != 1 || f[0] != "client_request_id" {
		t.Errorf("刪除缺 client_request_id = %v", f)
	}
	m.renameErr = apperr.DeveloperOnly(apperr.KindInvalidInput, "title is too long").On("title")
	_, err = c.RenameConversation(t.Context(), as(connect.NewRequest(&pb.RenameConversationRequest{ConversationId: id, Title: "x", ClientRequestId: goodID}), accountID))
	if f := violationFields(t, err); len(f) != 1 || f[0] != "title" {
		t.Errorf("標題違規 = %v", f)
	}
	m.renameErr = nil
	if _, err := c.RenameConversation(t.Context(), as(connect.NewRequest(&pb.RenameConversationRequest{ConversationId: id, Title: "新名字", ClientRequestId: goodID}), accountID)); err != nil || m.renamed[len(m.renamed)-1] != "新名字" {
		t.Errorf("改名 = %v %v", err, m.renamed)
	}
	if _, err := c.DeleteConversation(t.Context(), as(connect.NewRequest(&pb.DeleteConversationRequest{ConversationId: id, ClientRequestId: goodID}), accountID)); err != nil || m.deleted != 1 {
		t.Errorf("刪除 = %v %d", err, m.deleted)
	}
}

func TestGetSnapshotMapsEveryFieldAndRejectsUnspecified(t *testing.T) {
	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	item, qty := "蘋果", int32(3)
	date := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	active := ownedRun
	m := &fakeModule{requestSnapshot: procurement.RequestSnapshot{
		RequestID: ids.From[ids.ProcurementRequestID](ownedRun), RevisionID: ids.From[ids.RequestRevisionID](ownedRun), Status: "CLARIFYING",
		Slots: procurement.RequirementSlots{Item: &item, Quantity: &qty, DeliveryArea: &procurement.DeliveryArea{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020"}, DeliveryDate: &date,
			ItemResolution: &procurement.ItemResolution{Kind: "CATEGORY_CONFIRMED", Label: "蘋果", DisplayValue: "蘋果"}},
		MissingRequired: []procurement.SlotKey{"UNIT"},
		Runs:            []procurement.RunSummary{{RunID: ids.From[ids.AgentRunID](ownedRun), RunType: "TURN", Status: "RUNNING", LastCursor: "2"}},
		ActiveRunID:     ids.FromPtr[ids.AgentRunID](&active),
		PublishedRfq:    &procurement.PublishedRfq{PublicationID: ids.From[ids.RfqPublicationID](ownedRun), Version: 1, PublishTime: now, SellerFacingHash: "abc"},
	}}
	c := setup(t, m)
	res, err := c.GetSnapshot(t.Context(), as(connect.NewRequest(&pb.GetSnapshotRequest{RequestId: ownedRun.String()}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	s := res.Msg
	d := s.GetSlots().GetDeliveryDate()
	if s.GetRevisionId() != ownedRun.String() || s.GetStatus() != pb.RequestStatus_REQUEST_STATUS_CLARIFYING || s.GetSlots().GetItem() != "蘋果" || s.GetSlots().GetQuantity() != 3 ||
		s.GetSlots().GetDeliveryArea().GetRegionCode() != "TW" || s.GetSlots().GetDeliveryArea().GetAdministrativeArea() != "63000" || s.GetSlots().GetDeliveryArea().GetLocality() != "63000020" || d.GetYear() != 2026 || d.GetMonth() != 12 || d.GetDay() != 1 ||
		s.GetSlots().GetItemResolution().GetKind() != pb.ItemResolutionKind_ITEM_RESOLUTION_KIND_CATEGORY_CONFIRMED ||
		len(s.GetMissingRequired()) != 1 || s.GetMissingRequired()[0] != pb.SlotKey_SLOT_KEY_UNIT ||
		s.GetActiveRunId() != active.String() || s.GetRuns()[0].GetStatus() != pb.RunStatus_RUN_STATUS_RUNNING ||
		s.GetPublishedRfq().GetSellerFacingHash() != "abc" || s.GetOpenConfirmation() != nil || s.GetBuyerCurrencyCode() != "TWD" {
		t.Fatalf("快照 = %v", s)
	}
	m.requestSnapshot.Status = ""
	_, err = c.GetSnapshot(t.Context(), as(connect.NewRequest(&pb.GetSnapshotRequest{RequestId: ownedRun.String()}), accountID))
	if connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("空的需求狀態 = %v，要 INTERNAL", err)
	}
}

func TestGetCandidateSearchAssemblesStoreCardsAndFacts(t *testing.T) {
	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	cand := func(store ids.StoreID, selected bool) procurement.Candidate {
		return procurement.Candidate{
			ID: ids.New[ids.CandidateID](uuid.NewV7), StoreID: store, Selected: selected, FactsAsOf: now,
			MatchedFacts:      []procurement.MatchedFact{{SlotKey: "ITEM", Label: "品項"}},
			UnverifiableFacts: []procurement.UnverifiableFact{{SlotKey: "QUANTITY", Description: "請確認數量 3"}},
		}
	}
	m := &fakeModule{search: procurement.CandidateSearch{
		RequestID: ids.From[ids.ProcurementRequestID](ownedRun), RunID: ids.From[ids.AgentRunID](ownedRun), CandidateSetID: ids.From[ids.CandidateSetID](ownedRun), Status: "SUCCEEDED",
		Candidates: []procurement.Candidate{cand(idfixture.Store(900), true), cand(idfixture.Store(901), false)},
	}}
	c := setup(t, m)
	req := func() *connect.Request[pb.GetCandidateSearchRequest] {
		return as(connect.NewRequest(&pb.GetCandidateSearchRequest{RequestId: ownedRun.String(), RunId: ownedRun.String()}), accountID)
	}
	res, err := c.GetCandidateSearch(t.Context(), req())
	if err != nil {
		t.Fatal(err)
	}
	got := res.Msg
	if got.GetStatus() != pb.RunStatus_RUN_STATUS_SUCCEEDED || got.GetFailureReason() != pb.RunFailureReason_RUN_FAILURE_REASON_UNSPECIFIED || len(got.GetCandidates()) != 2 {
		t.Fatalf("成功 = %v", got)
	}
	first, second := got.GetCandidates()[0], got.GetCandidates()[1]
	if first.GetStore().GetName() != "店"+idfixture.Store(900).String() || !first.GetSelected() || first.GetMatchedFacts()[0].GetSlotKey() != pb.SlotKey_SLOT_KEY_ITEM ||
		first.GetUnverifiableFacts()[0].GetDescription() != "請確認數量 3" || !first.GetFactsTime().AsTime().Equal(now) {
		t.Errorf("候選 = %v", first)
	}
	if second.GetStore().GetName() != "店"+idfixture.Store(901).String() || second.GetSelected() {
		t.Errorf("第二個候選 = %v", second)
	}
	m.search.Candidates = append(m.search.Candidates, cand(idfixture.Store(404), false))
	if _, err := c.GetCandidateSearch(t.Context(), req()); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("候選的店沒有店家卡片 = %v，要 INTERNAL（搜尋只收曾公開過的店）", err)
	}

	m.search = procurement.CandidateSearch{RequestID: ids.From[ids.ProcurementRequestID](ownedRun), RunID: ids.From[ids.AgentRunID](ownedRun), CandidateSetID: ids.From[ids.CandidateSetID](ownedRun), Status: "QUEUED"}
	res, err = c.GetCandidateSearch(t.Context(), req())
	if err != nil || res.Msg.GetStatus() != pb.RunStatus_RUN_STATUS_QUEUED || len(res.Msg.GetCandidates()) != 0 || res.Msg.GetCandidateSetId() != ownedRun.String() {
		t.Errorf("QUEUED = %v %v", res, err)
	}
	m.search = procurement.CandidateSearch{RequestID: ids.From[ids.ProcurementRequestID](ownedRun), RunID: ids.From[ids.AgentRunID](ownedRun), CandidateSetID: ids.From[ids.CandidateSetID](ownedRun), Status: "FAILED", FailureReason: "SEARCH_FAILED"}
	res, err = c.GetCandidateSearch(t.Context(), req())
	if err != nil || res.Msg.GetFailureReason() != pb.RunFailureReason_RUN_FAILURE_REASON_SEARCH_FAILED || len(res.Msg.GetCandidates()) != 0 {
		t.Errorf("FAILED = %v %v", res, err)
	}
	m.search.FailureReason = "NOT_A_REASON"
	if _, err := c.GetCandidateSearch(t.Context(), req()); connect.CodeOf(err) != connect.CodeInternal {
		t.Errorf("不認得的失敗原因 = %v，要 INTERNAL", err)
	}
}

func TestSlotsCarryTheBudgetAsMoneyWithItsStoredCurrency(t *testing.T) {
	budget, currency := int64(30), "TWD"
	got, err := slotsToProto(procurement.RequirementSlots{BudgetPerUnit: &budget, BudgetCurrency: &currency})
	if err != nil || got.GetBudgetPerUnit().GetCurrencyCode() != "TWD" || got.GetBudgetPerUnit().GetUnits() != 30 || got.GetBudgetPerUnit().GetNanos() != 0 {
		t.Fatalf("預算 = %v、%v", got.GetBudgetPerUnit(), err)
	}
	none, err := slotsToProto(procurement.RequirementSlots{})
	if err != nil || none.GetBudgetPerUnit() != nil {
		t.Fatalf("沒有預算就不回 Money：%v、%v", none.GetBudgetPerUnit(), err)
	}
	if _, err := slotsToProto(procurement.RequirementSlots{BudgetPerUnit: &budget}); err == nil {
		t.Fatal("有預算沒有幣別要回錯誤，不把空幣別當有效值")
	}
	bad := "JPY"
	if _, err := slotsToProto(procurement.RequirementSlots{BudgetPerUnit: &budget, BudgetCurrency: &bad}); err == nil {
		t.Fatal("表外幣別要回錯誤")
	}
}

func TestGetSnapshotMapsThePendingQuestion(t *testing.T) {
	m := &fakeModule{requestSnapshot: procurement.RequestSnapshot{
		RequestID: ids.From[ids.ProcurementRequestID](ownedRun), RevisionID: ids.From[ids.RequestRevisionID](ownedRun), Status: "CLARIFYING",
		PendingQuestion: &procurement.ClarifyQuestion{SlotKey: "DELIVERY_ADDRESS", Prompt: "送到哪裡", CanSkip: true, AllowFreeText: true,
			Options: []procurement.QuestionOption{{OptionID: "o1", Label: "A"}}, UnitOptions: []procurement.QuestionOption{{OptionID: "u1", Label: "kg"}}},
	}}
	c := setup(t, m)
	get := func() *pb.GetSnapshotResponse {
		t.Helper()
		res, err := c.GetSnapshot(t.Context(), as(connect.NewRequest(&pb.GetSnapshotRequest{RequestId: ownedRun.String()}), accountID))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg
	}
	q := get().GetPendingQuestion()
	if q.GetSlotKey() != pb.SlotKey_SLOT_KEY_DELIVERY_ADDRESS || q.GetPrompt() != "送到哪裡" || !q.GetCanSkip() || !q.GetAllowFreeText() ||
		len(q.GetOptions()) != 1 || q.GetOptions()[0].GetOptionId() != "o1" || len(q.GetUnitOptions()) != 1 || q.GetUnitOptions()[0].GetLabel() != "kg" {
		t.Fatalf("pending_question = %v", q)
	}
	m.requestSnapshot.PendingQuestion = nil
	if got := get().GetPendingQuestion(); got != nil {
		t.Fatalf("沒有待答問題時不設：%v", got)
	}
}

func TestGetSnapshotReturnsReferenceImageURLsAndKeepsRemovedOnes(t *testing.T) {
	kept, removed := ids.New[ids.ReferenceImageID](uuid.NewV7), ids.New[ids.ReferenceImageID](uuid.NewV7)
	c := setup(t, &fakeModule{requestSnapshot: procurement.RequestSnapshot{
		RequestID: ids.From[ids.ProcurementRequestID](ownedRun), RevisionID: ids.From[ids.RequestRevisionID](ownedRun), Status: "CLARIFYING",
		Slots: procurement.RequirementSlots{ReferenceImages: []procurement.ReferenceImage{{ID: kept, ObjectKey: "public/a.jpg"}, {ID: removed}}},
	}})
	res, err := c.GetSnapshot(t.Context(), as(connect.NewRequest(&pb.GetSnapshotRequest{RequestId: ownedRun.String()}), accountID))
	if err != nil {
		t.Fatal(err)
	}
	images := res.Msg.GetSlots().GetReferenceImages()
	if len(images) != 2 || images[0].GetReferenceImageId() != kept.String() || images[0].GetImage().GetUriTemplate() != "https://media.example.com/i/{preset}/public/a.jpg" ||
		images[1].GetReferenceImageId() != removed.String() || images[1].GetImage() != nil {
		t.Fatalf("參考圖 = %v", images)
	}
}
