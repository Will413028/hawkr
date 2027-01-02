//go:build integration

package procurement

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func newDB(t *testing.T) *db.DB {
	t.Helper()
	return pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "buyer", Dir: buyer.Migrations()}), testdb.Migrations(migrate.Module{Name: "procurement", Dir: Migrations()}),
		testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
}

func testParties() retention.PartyAccounts {
	return partyfixture.Each(func(_ context.Context, id ids.BuyerID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.Offset(id.UUID(), int64(1000)))), nil
	}, func(_ context.Context, id ids.StoreID) (ids.AccountID, error) {
		return idfixture.Account(idfixture.Number(idfixture.OffsetStore(id, int64(2000)).UUID())), nil
	})
}

var epoch = time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)

func id() uuid.UUID {
	return uuid.NewV7()
}

func ptr[T any](v T) *T { return &v }

type chain struct {
	buyer                   ids.BuyerID
	request                 ids.ProcurementRequestID
	revision                ids.RequestRevisionID
	conversation            ids.ProcurementConversationID
	turn                    ids.TurnID
	candidateSet            ids.CandidateSetID
	candidate               ids.CandidateID
	approval                ids.PublicationApprovalID
	publication             ids.RfqPublicationID
	invite                  ids.PublicationInviteID
	sellerResponse          ids.SellerResponseID
	run                     ids.AgentRunID
	acceptance              ids.QuoteAcceptanceID
	acceptanceClientRequest uuid.UUID
}

var storeID = idfixture.Store(900)

func seed(ctx context.Context, t *testing.T, q *store.Queries, buyerID ids.BuyerID, published bool) chain {
	t.Helper()
	c := chain{buyer: buyerID, request: ids.New[ids.ProcurementRequestID](id), revision: ids.New[ids.RequestRevisionID](id), conversation: ids.New[ids.ProcurementConversationID](id), turn: ids.New[ids.TurnID](id), candidateSet: ids.New[ids.CandidateSetID](id), candidate: ids.New[ids.CandidateID](id),
		run: ids.New[ids.AgentRunID](id), acceptanceClientRequest: id()}
	must := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s：%v", what, err)
		}
	}
	rows := func(what string, n int64, err error) {
		t.Helper()
		must(what, err)
		if n != 1 {
			t.Fatalf("%s：影響 %d 列，要 1", what, n)
		}
	}
	must("InsertRequest", q.InsertRequest(ctx, store.InsertRequestParams{ID: c.request, BuyerID: &buyerID, Now: epoch}))
	n0, err0 := q.InsertRevision(ctx, store.InsertRevisionParams{
		ID: c.revision, RequestID: c.request, BuyerID: &buyerID, RevisionNo: 1, Item: ptr("外套"), Quantity: ptr(int32(3)), Unit: ptr("PIECE"),
		BudgetPerUnit: ptr(int64(500)), Currency: ptr("TWD"), RegionCode: ptr("TW"), AdministrativeArea: ptr("63000"), Locality: ptr("63000020"), DeliveryDate: ptr(epoch), Now: epoch,
	})
	rows("InsertRevision", n0, err0)
	must("InsertConversation", q.InsertConversation(ctx, store.InsertConversationParams{ID: c.conversation, BuyerID: buyerID, RequestID: c.request, Now: epoch}))
	n, err := q.InsertTurn(ctx, store.InsertTurnParams{
		ID: c.turn, RequestID: c.request, ConversationID: c.conversation, BuyerID: buyerID, ResultRevisionID: c.revision, Source: "LLM_EXTRACT",
		BuyerMessage: "我要三件外套", AssistantReply: "好的", Steps: []byte("[]"), RecordedThisTurn: []byte("[]"), OptionalStreak: 2, SkippedSlots: []string{"SPEC"}, TurnResult: []byte("{}"), ClientRequestID: id(), Now: epoch,
	})
	rows("InsertTurn", n, err)
	must("InsertCandidateSet", q.InsertCandidateSet(ctx, store.InsertCandidateSetParams{ID: c.candidateSet, RequestID: c.request, RequestRevisionID: c.revision, BuyerID: buyerID.UUID(), Now: epoch}))
	must("InsertCandidate", q.InsertCandidate(ctx, store.InsertCandidateParams{
		ID: c.candidate, CandidateSetID: c.candidateSet, StoreID: storeID, SourceID: "p1", Rank: 1, Now: epoch,
	}))
	must("InsertRun", func() error {
		n, err := q.InsertRun(ctx, store.InsertRunParams{ID: c.run, BuyerID: buyerID, RequestID: c.request, ConversationID: &c.conversation, RunType: "TURN", ClientRequestID: id(), QuotaPeriodStart: &epoch, Now: epoch})
		if err == nil && n != 1 {
			err = errors.New("InsertRun 沒有寫入")
		}
		return err
	}())
	must("InsertRunInput", q.InsertRunInput(ctx, store.InsertRunInputParams{RunID: c.run, BuyerMessage: "我要三件外套", Locale: "ZH_TW", Now: epoch}))
	if _, err := q.ConsumeUsage(ctx, store.ConsumeUsageParams{BuyerID: buyerID, PeriodStart: epoch, Now: epoch, QuotaLimit: 5}); err != nil {
		t.Fatalf("ConsumeUsage：%v", err)
	}
	if !published {
		return c
	}
	c.approval, c.publication, c.invite, c.sellerResponse, c.acceptance = ids.New[ids.PublicationApprovalID](id), ids.New[ids.RfqPublicationID](id), ids.New[ids.PublicationInviteID](id), ids.New[ids.SellerResponseID](id), ids.From[ids.QuoteAcceptanceID](id())
	n, err = q.InsertApproval(ctx, store.InsertApprovalParams{
		ID: c.approval, BuyerID: &buyerID, RequestID: c.request, RequestRevisionID: c.revision, Currency: "TWD", RangeLowerAmount: 400, RangeUpperAmount: 600, BuyerNote: "請盡快", CandidateSetID: c.candidateSet,
		SchemaVersion: "v3", ClientRequestID: id(), Now: epoch, ExpiresAt: epoch.Add(time.Hour), ResponseDeadline: epoch.AddDate(0, 0, 30),
	})
	rows("InsertApproval", n, err)
	must("InsertApprovalRecipient", q.InsertApprovalRecipient(ctx, store.InsertApprovalRecipientParams{ApprovalID: c.approval, Position: 0, StoreID: storeID}))
	claimed, err := q.ClaimApprovalForExecute(ctx, store.ClaimApprovalForExecuteParams{ID: c.approval, Version: 1, BuyerID: &buyerID, Now: epoch})
	must("ClaimApprovalForExecute", err)
	n, err = q.MarkApprovalSucceeded(ctx, store.MarkApprovalSucceededParams{ID: c.approval, Version: claimed.Version, Now: epoch})
	rows("MarkApprovalSucceeded", n, err)
	n, err = q.InsertPublication(ctx, store.InsertPublicationParams{ID: c.publication, BuyerID: &buyerID, RequestID: c.request, RequestRevisionID: c.revision, ApprovalID: c.approval, ApprovalVersion: 1, SchemaVersion: "v3", ClientRequestID: id(), Now: epoch})
	rows("InsertPublication", n, err)
	must("InsertInvite", q.InsertInvite(ctx, store.InsertInviteParams{ID: c.invite, PublicationID: c.publication, Position: 0, StoreID: storeID, Now: epoch}))
	must("InsertSellerResponse", q.InsertSellerResponse(ctx, store.InsertSellerResponseParams{ID: c.sellerResponse, PublicationID: c.publication, RequestID: c.request, StoreID: storeID, Now: epoch}))
	n, err = q.InsertAcceptance(ctx, acceptanceParams(c, buyerID, c.acceptance, c.acceptanceClientRequest))
	rows("InsertAcceptance", n, err)
	return c
}

func acceptanceParams(c chain, buyerID ids.BuyerID, acceptanceID ids.QuoteAcceptanceID, clientRequest uuid.UUID) store.InsertAcceptanceParams {
	return store.InsertAcceptanceParams{
		ID: acceptanceID, BuyerID: &buyerID, RequestID: c.request, PublicationID: c.publication, SellerResponseID: c.sellerResponse, SellerResponseVersion: 1,
		SellerResponsePayloadHash: "h1", SellerFacingHash: "h2", StoreID: storeID, Currency: "TWD", GoodsAmount: 1000, ShippingAmount: 100,
		AcceptedDealPrice: 1100, ClientRequestID: clientRequest, RequestHash: make([]byte, 32), OrderNo: "O-" + acceptanceID.String(), PaymentDeadline: epoch, Now: epoch,
	}
}

func count(ctx context.Context, t *testing.T, d *db.DB, table, where string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Pool().QueryRow(ctx, "SELECT count(*) FROM procurement."+table+" WHERE "+where, args...).Scan(&n); err != nil {
		t.Fatalf("count %s：%v", table, err)
	}
	return n
}

func TestStoreQueriesRoundTrip(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(11), true)

	req, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: c.request, BuyerID: &c.buyer})
	if err != nil || req.Status != "CLARIFYING" {
		t.Fatalf("GetRequestForBuyer = %+v, %v", req, err)
	}
	other := idfixture.Buyer(12)
	if _, err := q.GetRequestForBuyer(ctx, store.GetRequestForBuyerParams{ID: c.request, BuyerID: &other}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("別的買家讀不到：%v", err)
	}
	if n, err := q.SetRequestStatus(ctx, store.SetRequestStatusParams{ID: c.request, BuyerID: &c.buyer, FromStatus: "CLARIFYING", Status: "REQUIREMENT_READY", Now: epoch}); err != nil || n != 1 {
		t.Fatalf("SetRequestStatus n=%d err=%v", n, err)
	}
	if n, _ := q.SetRequestStatus(ctx, store.SetRequestStatusParams{ID: c.request, BuyerID: &c.buyer, FromStatus: "CLARIFYING", Status: "MATCHING", Now: epoch}); n != 0 {
		t.Fatalf("目前狀態不是 from_status 時不得轉移（條件式 UPDATE）：n=%d", n)
	}

	next, err := q.NextRevisionNo(ctx, store.NextRevisionNoParams{RequestID: c.request, BuyerID: &c.buyer})
	if err != nil || next != 2 {
		t.Fatalf("NextRevisionNo = %d, %v", next, err)
	}
	rev2 := ids.New[ids.RequestRevisionID](id)
	if n, err := q.SupersedeActiveRevision(ctx, store.SupersedeActiveRevisionParams{RequestID: c.request, BuyerID: &c.buyer}); err != nil || n != 1 {
		t.Fatalf("SupersedeActiveRevision n=%d err=%v", n, err)
	}
	if n, err := q.InsertRevision(ctx, store.InsertRevisionParams{ID: rev2, RequestID: c.request, BuyerID: &c.buyer, RevisionNo: next, ParentRevisionID: &c.revision, Item: ptr("夾克"), Now: epoch}); err != nil || n != 1 {
		t.Fatalf("InsertRevision n=%d err=%v", n, err)
	}
	active, err := q.GetActiveRevision(ctx, store.GetActiveRevisionParams{RequestID: c.request, BuyerID: &c.buyer})
	if err != nil || active.ID != rev2 || active.Item == nil || *active.Item != "夾克" {
		t.Fatalf("GetActiveRevision = %+v, %v", active, err)
	}
	if got, err := q.GetRevision(ctx, store.GetRevisionParams{ID: c.revision, RequestID: c.request, BuyerID: &c.buyer}); err != nil || got.Status != "SUPERSEDED" {
		t.Fatalf("GetRevision = %+v, %v", got, err)
	}
	if revs, err := q.ListRevisions(ctx, store.ListRevisionsParams{RequestID: c.request, BuyerID: &c.buyer}); err != nil || len(revs) != 2 || revs[0].RevisionNo != 1 {
		t.Fatalf("ListRevisions = %d, %v", len(revs), err)
	}
	if _, err := q.InsertRevision(ctx, store.InsertRevisionParams{ID: ids.New[ids.RequestRevisionID](id), RequestID: c.request, BuyerID: &c.buyer, RevisionNo: 3, Now: epoch}); err == nil {
		t.Fatal("同一張需求寫入第二個 ACTIVE 版本要失敗")
	}

	conv, err := q.GetConversationForBuyer(ctx, store.GetConversationForBuyerParams{ID: c.conversation, BuyerID: c.buyer})
	if err != nil || conv.TitleSource != "AUTO" {
		t.Fatalf("GetConversationForBuyer = %+v, %v", conv, err)
	}
	if err := q.SetConversationPreview(ctx, store.SetConversationPreviewParams{ID: c.conversation, BuyerID: c.buyer, Preview: "我要三件外套", Now: epoch}); err != nil {
		t.Fatal(err)
	}
	if n, err := q.RenameConversation(ctx, store.RenameConversationParams{ID: c.conversation, BuyerID: c.buyer, Title: "外套詢價", Now: epoch}); err != nil || n != 1 {
		t.Fatalf("RenameConversation n=%d err=%v", n, err)
	}
	list, err := q.ListConversations(ctx, store.ListConversationsParams{BuyerID: c.buyer, PageSize: 10})
	if err != nil || len(list) != 1 || list[0].Title != "外套詢價" || list[0].TitleSource != "USER" {
		t.Fatalf("ListConversations = %+v, %v", list, err)
	}
	if n, err := q.SoftDeleteConversation(ctx, store.SoftDeleteConversationParams{ID: c.conversation, BuyerID: c.buyer, Now: &epoch}); err != nil || n != 1 {
		t.Fatalf("SoftDeleteConversation n=%d err=%v", n, err)
	}
	if n, _ := q.SoftDeleteConversation(ctx, store.SoftDeleteConversationParams{ID: c.conversation, BuyerID: c.buyer, Now: &epoch}); n != 0 {
		t.Fatal("已刪除的對話再刪是目標狀態：不再更新")
	}
	if list, _ := q.ListConversations(ctx, store.ListConversationsParams{BuyerID: c.buyer, PageSize: 10}); len(list) != 0 {
		t.Fatal("軟刪除的對話不在清單裡")
	}
	if got := count(ctx, t, d, "requests", "id = $1", c.request); got != 1 {
		t.Fatal("刪對話不刪需求")
	}

	turns, err := q.ListTurnsByRequest(ctx, store.ListTurnsByRequestParams{RequestID: c.request, BuyerID: c.buyer})
	if err != nil || len(turns) != 1 {
		t.Fatalf("ListTurnsByRequest = %d, %v", len(turns), err)
	}
	if turns[0].OptionalStreak != 2 || len(turns[0].SkippedSlots) != 1 || turns[0].SkippedSlots[0] != "SPEC" {
		t.Fatalf("optional progress = %d %v, want 2 [SPEC]", turns[0].OptionalStreak, turns[0].SkippedSlots)
	}
	dup, err := q.InsertTurn(ctx, store.InsertTurnParams{
		ID: ids.New[ids.TurnID](id), RequestID: c.request, ConversationID: c.conversation, BuyerID: c.buyer, ResultRevisionID: rev2, Source: "ANSWER",
		Steps: []byte("[]"), RecordedThisTurn: []byte("[]"), SkippedSlots: []string{}, TurnResult: []byte("{}"), ClientRequestID: turns[0].ClientRequestID, Now: epoch,
	})
	if err != nil || dup != 0 {
		t.Fatalf("重送的 InsertTurn n=%d err=%v", dup, err)
	}
	nilSkipID := id()
	if n, err := q.InsertTurn(ctx, store.InsertTurnParams{
		ID: ids.New[ids.TurnID](id), RequestID: c.request, ConversationID: c.conversation, BuyerID: c.buyer, ResultRevisionID: rev2, Source: "ANSWER",
		Steps: []byte("[]"), RecordedThisTurn: []byte("[]"), SkippedSlots: nil, TurnResult: []byte("{}"), ClientRequestID: nilSkipID, Now: epoch,
	}); err != nil || n != 1 {
		t.Fatalf("nil SkippedSlots 的 InsertTurn 要存成空陣列，n=%d err=%v", n, err)
	}
	if got, err := q.GetTurnByClientRequest(ctx, store.GetTurnByClientRequestParams{BuyerID: c.buyer, ClientRequestID: nilSkipID}); err != nil || got.SkippedSlots == nil || len(got.SkippedSlots) != 0 {
		t.Fatalf("nil SkippedSlots 讀回 = %v, %v, want 空陣列", got.SkippedSlots, err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE procurement.turns SET skipped_slots = ARRAY['QUANTITY'] WHERE id = $1`, c.turn); err == nil {
		t.Fatal("skipped_slots 只允許 SPEC、BUDGET_PER_UNIT：QUANTITY 要被 CHECK 擋下")
	}
	if got, err := q.GetTurnByClientRequest(ctx, store.GetTurnByClientRequestParams{BuyerID: c.buyer, ClientRequestID: turns[0].ClientRequestID}); err != nil || got.ID != c.turn {
		t.Fatalf("GetTurnByClientRequest = %+v, %v", got, err)
	}

	if _, err := q.GetCandidateSetForBuyer(ctx, store.GetCandidateSetForBuyerParams{ID: c.candidateSet, RequestID: c.request, BuyerID: c.buyer.UUID()}); err != nil {
		t.Fatal(err)
	}
	if n, err := q.SetCandidateSelected(ctx, store.SetCandidateSelectedParams{Selected: true, Now: epoch, ID: c.candidate, CandidateSetID: c.candidateSet, RequestID: c.request, BuyerID: c.buyer.UUID()}); err != nil || n != 1 {
		t.Fatalf("SetCandidateSelected n=%d err=%v", n, err)
	}
	cands, err := q.ListCandidates(ctx, store.ListCandidatesParams{CandidateSetID: c.candidateSet, BuyerID: c.buyer.UUID()})
	if err != nil || len(cands) != 1 || !cands[0].Selected || cands[0].SelectedAt == nil {
		t.Fatalf("ListCandidates = %+v, %v", cands, err)
	}
	if n, _ := q.SetCandidateSelected(ctx, store.SetCandidateSelectedParams{Selected: false, ID: c.candidate, CandidateSetID: c.candidateSet, RequestID: c.request, BuyerID: idfixture.Buyer(999).UUID()}); n != 0 {
		t.Fatal("別的買家不能切換選取")
	}
	if n, err := q.SetCandidateSelected(ctx, store.SetCandidateSelectedParams{Selected: false, ID: c.candidate, CandidateSetID: c.candidateSet, RequestID: c.request, BuyerID: c.buyer.UUID()}); err != nil || n != 1 {
		t.Fatalf("取消選取 n=%d err=%v", n, err)
	}
	if cands, _ := q.ListCandidates(ctx, store.ListCandidatesParams{CandidateSetID: c.candidateSet, BuyerID: c.buyer.UUID()}); cands[0].Selected || cands[0].SelectedAt != nil {
		t.Fatal("取消選取後 selected_at 要清掉")
	}

	appr, err := q.GetApproval(ctx, store.GetApprovalParams{ID: c.approval, RequestID: c.request, BuyerID: &c.buyer})
	if err != nil || appr.State != "SUCCEEDED" || appr.Version != 3 || appr.BuyerNote != "請盡快" || appr.RangeLowerAmount != 400 || appr.RangeUpperAmount != 600 || appr.CandidateSetID != c.candidateSet {
		t.Fatalf("GetApproval = %+v, %v", appr, err)
	}
	if got, err := q.GetApprovalByClientRequest(ctx, store.GetApprovalByClientRequestParams{BuyerID: &c.buyer, ClientRequestID: appr.ClientRequestID}); err != nil || got.ID != c.approval {
		t.Fatalf("GetApprovalByClientRequest = %+v, %v", got, err)
	}
	if _, err := q.ClaimApprovalForExecute(ctx, store.ClaimApprovalForExecuteParams{ID: c.approval, Version: 1, BuyerID: &c.buyer, Now: epoch}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("已執行過的核准不能再 claim：%v", err)
	}
	if rs, err := q.ListApprovalRecipients(ctx, store.ListApprovalRecipientsParams{ApprovalID: c.approval, BuyerID: &c.buyer}); err != nil || len(rs) != 1 || rs[0].StoreID != storeID {
		t.Fatalf("ListApprovalRecipients = %+v, %v", rs, err)
	}
	pub, err := q.GetPublication(ctx, store.GetPublicationParams{ID: c.publication, BuyerID: &c.buyer})
	if err != nil || pub.State != "PUBLISHED" {
		t.Fatalf("GetPublication = %+v, %v", pub, err)
	}
	if got, err := q.GetPublicationByClientRequest(ctx, store.GetPublicationByClientRequestParams{BuyerID: &c.buyer, ClientRequestID: pub.ClientRequestID}); err != nil || got.ID != c.publication {
		t.Fatalf("GetPublicationByClientRequest = %+v, %v", got, err)
	}
	if dup, err := q.InsertPublication(ctx, store.InsertPublicationParams{ID: ids.New[ids.RfqPublicationID](id), BuyerID: &c.buyer, RequestID: c.request, RequestRevisionID: c.revision, ApprovalID: c.approval, ApprovalVersion: 1, SchemaVersion: "v3", ClientRequestID: id(), Now: epoch}); err != nil || dup != 0 {
		t.Fatalf("同一個核准只能發布一次：n=%d err=%v", dup, err)
	}
	otherBuyer := idfixture.Buyer(999)
	if _, err := q.GetActiveRevision(ctx, store.GetActiveRevisionParams{RequestID: c.request, BuyerID: &otherBuyer}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("別的買家不能讀現行版本：%v", err)
	}
	if _, err := q.GetRevision(ctx, store.GetRevisionParams{ID: c.revision, RequestID: c.request, BuyerID: &otherBuyer}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("別的買家不能讀版本：%v", err)
	}
	if revs, err := q.ListRevisions(ctx, store.ListRevisionsParams{RequestID: c.request, BuyerID: &otherBuyer}); err != nil || len(revs) != 0 {
		t.Fatalf("別的買家列不到版本：%d, %v", len(revs), err)
	}
	if n, _ := q.SupersedeActiveRevision(ctx, store.SupersedeActiveRevisionParams{RequestID: c.request, BuyerID: &otherBuyer}); n != 0 {
		t.Fatal("別的買家不能把版本轉成 SUPERSEDED")
	}
	if cs, err := q.ListCandidates(ctx, store.ListCandidatesParams{CandidateSetID: c.candidateSet, BuyerID: otherBuyer.UUID()}); err != nil || len(cs) != 0 {
		t.Fatalf("別的買家列不到候選：%d, %v", len(cs), err)
	}
	if rs, err := q.ListApprovalRecipients(ctx, store.ListApprovalRecipientsParams{ApprovalID: c.approval, BuyerID: &otherBuyer}); err != nil || len(rs) != 0 {
		t.Fatalf("別的買家列不到收件店：%d, %v", len(rs), err)
	}
	if _, err := q.GetPublication(ctx, store.GetPublicationParams{ID: c.publication, BuyerID: &otherBuyer}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("別的買家不能讀發布：%v", err)
	}
	if is, err := q.ListInvites(ctx, store.ListInvitesParams{PublicationID: c.publication, BuyerID: &otherBuyer}); err != nil || len(is) != 0 {
		t.Fatalf("別的買家列不到邀請：%d, %v", len(is), err)
	}
	if _, err := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: c.request, BuyerID: &otherBuyer}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("別的買家不能讀 live 接受單：%v", err)
	}
	if _, err := q.GetRunInput(ctx, store.GetRunInputParams{RunID: c.run, BuyerID: otherBuyer}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("別的買家不能讀 run 輸入：%v", err)
	}
	if _, err := q.GetCandidateSetForBuyer(ctx, store.GetCandidateSetForBuyerParams{ID: c.candidateSet, RequestID: c.request, BuyerID: otherBuyer.UUID()}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("別的買家不能讀候選集：%v", err)
	}
	if _, err := q.NextRevisionNo(ctx, store.NextRevisionNoParams{RequestID: c.request, BuyerID: &otherBuyer}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("別的買家取不到下一個版本號（要 ErrNoRows，不是聚合補出的 1）：%v", err)
	}
	if n, err := q.InsertRevision(ctx, store.InsertRevisionParams{ID: ids.New[ids.RequestRevisionID](id), RequestID: c.request, BuyerID: &otherBuyer, RevisionNo: 99, Now: epoch}); err != nil || n != 0 {
		t.Fatalf("別的買家不能對別人的需求寫版本：n=%d err=%v", n, err)
	}
	expiredApproval := ids.New[ids.PublicationApprovalID](id)
	if n, err := q.InsertApproval(ctx, store.InsertApprovalParams{
		ID: expiredApproval, BuyerID: &c.buyer, RequestID: c.request, RequestRevisionID: c.revision, Currency: "TWD", RangeLowerAmount: 1, RangeUpperAmount: 2, CandidateSetID: c.candidateSet,
		SchemaVersion: "v3", ClientRequestID: id(), Now: epoch, ExpiresAt: epoch.Add(time.Hour),
	}); err != nil || n != 1 {
		t.Fatalf("InsertApproval（過期測試）n=%d err=%v", n, err)
	}
	if _, err := q.ClaimApprovalForExecute(ctx, store.ClaimApprovalForExecuteParams{ID: expiredApproval, Version: 1, BuyerID: &c.buyer, Now: epoch.Add(2 * time.Hour)}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("過期的核准不能 claim：%v", err)
	}
	invites, err := q.ListInvites(ctx, store.ListInvitesParams{PublicationID: c.publication, BuyerID: &c.buyer})
	if err != nil || len(invites) != 1 {
		t.Fatalf("ListInvites = %+v, %v", invites, err)
	}
	if got, err := q.GetSellerResponse(ctx, store.GetSellerResponseParams{PublicationID: c.publication, StoreID: storeID}); err != nil || got.ID != c.sellerResponse || got.LatestVersion != 0 {
		t.Fatalf("GetSellerResponse = %+v, %v", got, err)
	}

	if dup, err := q.InsertAcceptance(ctx, acceptanceParams(c, c.buyer, ids.From[ids.QuoteAcceptanceID](id()), c.acceptanceClientRequest)); err != nil || dup != 0 {
		t.Fatalf("重送的 InsertAcceptance n=%d err=%v", dup, err)
	}
	if got, err := q.GetAcceptanceByClientRequest(ctx, store.GetAcceptanceByClientRequestParams{BuyerID: &c.buyer, ClientRequestID: c.acceptanceClientRequest}); err != nil || got.ID != c.acceptance {
		t.Fatalf("GetAcceptanceByClientRequest = %+v, %v", got, err)
	}
	if got, err := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: c.request, BuyerID: &c.buyer}); err != nil || got.ID != c.acceptance {
		t.Fatalf("GetLiveAcceptance = %+v, %v", got, err)
	}
	run, err := q.GetRunForBuyer(ctx, store.GetRunForBuyerParams{ID: c.run, BuyerID: c.buyer})
	if err != nil || run.Status != "QUEUED" || run.RunType != "TURN" {
		t.Fatalf("GetRunForBuyer = %+v, %v", run, err)
	}
	if dup, err := q.InsertRun(ctx, store.InsertRunParams{ID: ids.New[ids.AgentRunID](id), BuyerID: c.buyer, RequestID: c.request, RunType: "TURN", ClientRequestID: run.ClientRequestID, QuotaPeriodStart: &epoch, Now: epoch}); err != nil || dup != 0 {
		t.Fatalf("run 的冪等鍵：n=%d err=%v", dup, err)
	}
	if in, err := q.GetRunInput(ctx, store.GetRunInputParams{RunID: c.run, BuyerID: c.buyer}); err != nil || in.BuyerMessage != "我要三件外套" {
		t.Fatalf("GetRunInput = %+v, %v", in, err)
	}
	if used, err := q.GetUsage(ctx, store.GetUsageParams{BuyerID: c.buyer, PeriodStart: epoch}); err != nil || used != 1 {
		t.Fatalf("GetUsage = %d, %v", used, err)
	}
}

func TestLiveLockOnlyBlocksActiveAcceptances(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(21), true)

	second := id()
	if n, err := q.InsertAcceptance(ctx, acceptanceParams(c, c.buyer, ids.From[ids.QuoteAcceptanceID](second), id())); err != nil || n != 0 {
		t.Fatalf("已有 ACTIVE 接受單時第二份要被擋：n=%d err=%v", n, err)
	}
	if n, err := q.CancelAcceptanceByOrderNo(ctx, store.CancelAcceptanceByOrderNoParams{OrderNo: "O-" + c.acceptance.String(), Now: epoch}); err != nil || n != 1 {
		t.Fatalf("CancelAcceptanceByOrderNo n=%d err=%v", n, err)
	}
	if n, err := q.CancelAcceptanceByOrderNo(ctx, store.CancelAcceptanceByOrderNoParams{OrderNo: "O-" + c.acceptance.String(), Now: epoch}); err != nil || n != 0 {
		t.Fatalf("已取消的接受單不再更新 n=%d err=%v", n, err)
	}
	if _, err := q.GetLiveAcceptance(ctx, store.GetLiveAcceptanceParams{RequestID: c.request, BuyerID: &c.buyer}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("訂單取消後沒有 live 接受單：%v", err)
	}
	if n, err := q.InsertAcceptance(ctx, acceptanceParams(c, c.buyer, ids.From[ids.QuoteAcceptanceID](second), id())); err != nil || n != 1 {
		t.Fatalf("解除鎖後買家可以再接受：n=%d err=%v", n, err)
	}
	for _, bad := range []string{"ORDER_FAILED", "EXPIRED", "PAYMENT_FINALIZED"} {
		if _, err := d.Pool().Exec(ctx, `UPDATE procurement.buyer_quote_acceptances SET state = $1 WHERE id = $2`, bad, second); err == nil {
			t.Errorf("state %s 沒有寫入者，CHECK 應該擋下", bad)
		}
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE procurement.rfq_publications SET state = 'CANCELLED' WHERE id = $1`, c.publication); err == nil {
		t.Error("publication state CANCELLED 沒有寫入者，CHECK 應該擋下")
	}
}

func TestCandidatesHaveNoStoreNameColumns(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	rows, err := d.Pool().Query(ctx, `SELECT column_name FROM information_schema.columns WHERE table_schema = 'procurement' AND table_name = 'candidates' ORDER BY ordinal_position`)
	if err != nil {
		t.Fatal(err)
	}
	cols, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"id", "candidate_set_id", "store_id", "source_id", "rank", "selected", "selected_at", "created_at"}
	if !slices.Equal(cols, want) {
		t.Fatalf("candidates 的欄位 = %v，要 %v（沒有 display_name、seller_name、logo_key、store_code、lane、prospect_id）", cols, want)
	}
}

func TestUsageCounterIsConditional(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	consume := func(limit int32) (int32, error) {
		return q.ConsumeUsage(ctx, store.ConsumeUsageParams{BuyerID: idfixture.Buyer(31), PeriodStart: epoch, Now: epoch, QuotaLimit: limit})
	}
	for want := int32(1); want <= 2; want++ {
		if got, err := consume(2); err != nil || got != want {
			t.Fatalf("第 %d 次 = %d, %v", want, got, err)
		}
	}
	if _, err := consume(2); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("達上限要拒絕（0 列）：%v", err)
	}
	if n, err := q.RefundUsage(ctx, store.RefundUsageParams{BuyerID: idfixture.Buyer(31), PeriodStart: epoch, Now: epoch}); err != nil || n != 1 {
		t.Fatalf("RefundUsage n=%d err=%v", n, err)
	}
	if got, err := consume(2); err != nil || got != 2 {
		t.Fatalf("退回後可再用：%d, %v", got, err)
	}
	if _, err := consume(0); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("上限 0 不得扣：%v", err)
	}
	if n, _ := q.RefundUsage(ctx, store.RefundUsageParams{BuyerID: idfixture.Buyer(32), PeriodStart: epoch, Now: epoch}); n != 0 {
		t.Fatal("沒有這一列時退回不動")
	}
}

type snapshotOfBuyer struct {
	requests, conversations, turns, candidateSets, runs, usage int
	publishedRequestBuyerNull                                  bool
	anonymized                                                 map[string]int
}

var anonymizedTables = []string{"rfq_publication_approvals", "rfq_publications", "buyer_quote_acceptances"}

func snap(ctx context.Context, t *testing.T, d *db.DB, c chain) snapshotOfBuyer {
	t.Helper()
	s := snapshotOfBuyer{anonymized: map[string]int{}}
	s.requests = count(ctx, t, d, "requests", "id = $1", c.request)
	s.conversations = count(ctx, t, d, "conversations", "id = $1", c.conversation)
	s.turns = count(ctx, t, d, "turns", "id = $1", c.turn)
	s.candidateSets = count(ctx, t, d, "candidate_sets", "id = $1", c.candidateSet)
	s.runs = count(ctx, t, d, "agent_runs", "id = $1", c.run)
	s.usage = count(ctx, t, d, "usage", "buyer_id = $1", c.buyer)
	s.publishedRequestBuyerNull = count(ctx, t, d, "requests", "id = $1 AND buyer_id IS NULL", c.request) == 1
	for _, tbl := range anonymizedTables {
		s.anonymized[tbl] = count(ctx, t, d, tbl, "request_id = $1 AND buyer_id IS NULL", c.request)
	}
	return s
}

func TestErasingABuyerRemovesBuyerDataAndAnonymizesPublishedRecords(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	published := seed(ctx, t, q, idfixture.Buyer(41), true)
	draft := seed(ctx, t, q, idfixture.Buyer(41), false)
	if n, err := q.InsertApproval(ctx, store.InsertApprovalParams{
		ID: ids.New[ids.PublicationApprovalID](id), BuyerID: &draft.buyer, RequestID: draft.request, RequestRevisionID: draft.revision, Currency: "TWD", RangeLowerAmount: 400, RangeUpperAmount: 600,
		CandidateSetID: draft.candidateSet, SchemaVersion: "v3", ClientRequestID: id(), Now: epoch, ExpiresAt: epoch.Add(time.Hour),
	}); err != nil || n != 1 {
		t.Fatalf("未發布的需求也有一張核准（候選集被它引用）：n=%d err=%v", n, err)
	}
	unfinishedPreview(ctx, t, d, published)
	bystander := seed(ctx, t, q, idfixture.Buyer(42), true)
	exec(ctx, t, d, `INSERT INTO procurement.deleted_run_keys (buyer_id, client_request_id, deleted_at) VALUES ('00000000-0000-7000-800b-000000000029', $1, $3), ('00000000-0000-7000-800b-00000000002a', $2, $3)`, id(), id(), epoch)
	m := newModule(ports{Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), DB: d, Now: time.Now, Logger: slog.New(slog.DiscardHandler), Events: events.NewBus(), Media: mediatest.NewFake(), Parties: testParties()})

	deleteBuyer := func() error {
		return m.retention.Erase(ctx, idfixture.Buyer(41))
	}
	if err := deleteBuyer(); err != nil {
		t.Fatal(err)
	}

	if s := snap(ctx, t, d, draft); s.requests != 0 || s.conversations != 0 || s.turns != 0 || s.candidateSets != 0 || s.runs != 0 {
		t.Fatalf("沒發布過的需求與買家資料要全部刪除：%+v", s)
	}
	s := snap(ctx, t, d, published)
	if s.requests != 1 || !s.publishedRequestBuyerNull {
		t.Fatalf("已發布的需求保留且 buyer_id 為 NULL：%+v", s)
	}
	for _, tbl := range anonymizedTables {
		if s.anonymized[tbl] != 1 {
			t.Errorf("%s 保留且 buyer_id 為 NULL，實際 %d 列", tbl, s.anonymized[tbl])
		}
	}
	if s.conversations != 0 || s.turns != 0 || s.runs != 0 || s.usage != 0 {
		t.Fatalf("已發布的需求的買家專屬資料（對話、輪次、run、額度）要刪除：%+v", s)
	}
	if s.candidateSets != 1 || count(ctx, t, d, "candidate_sets", "id = $1 AND buyer_id IS NULL", published.candidateSet) != 1 ||
		count(ctx, t, d, "candidates", "candidate_set_id = $1", published.candidateSet) != 1 {
		t.Fatalf("核准引用的候選集（與它的候選列）要保留且 buyer_id 為 NULL：%+v", s)
	}
	if count(ctx, t, d, "rfq_publications", "id = $1", published.publication) != 1 || count(ctx, t, d, "buyer_quote_acceptances", "id = $1", published.acceptance) != 1 ||
		count(ctx, t, d, "rfq_publication_approvals", "id = $1 AND candidate_set_id = $2", published.approval, published.candidateSet) != 1 {
		t.Fatalf("發布、接受單與核准要保留：%+v", s)
	}
	if n := count(ctx, t, d, "rfq_publication_approvals", "request_id = $1 AND id <> $2", published.request, published.approval); n != 0 {
		t.Fatalf("已發布需求上沒執行的發布預覽要刪除，還有 %d 列", n)
	}
	for _, kept := range []struct{ table, where string }{
		{"rfq_publication_invites", "id = $1"}, {"seller_responses", "id = $1"}, {"rfq_publication_approval_recipients", "approval_id = $1"},
	} {
		arg := map[string]uuid.UUID{"rfq_publication_invites": published.invite.UUID(), "seller_responses": published.sellerResponse.UUID(), "rfq_publication_approval_recipients": published.approval.UUID()}[kept.table]
		if count(ctx, t, d, kept.table, kept.where, arg) != 1 {
			t.Errorf("賣家看得到的 %s 要保留", kept.table)
		}
	}
	if b := snap(ctx, t, d, bystander); b.requests != 1 || b.conversations != 1 || b.turns != 1 || b.runs != 1 || b.usage != 1 || b.publishedRequestBuyerNull {
		t.Fatalf("別的買家不受影響：%+v", b)
	}
	if mine, others := count(ctx, t, d, "deleted_run_keys", "buyer_id = '00000000-0000-7000-800b-000000000029'"), count(ctx, t, d, "deleted_run_keys", "buyer_id = '00000000-0000-7000-800b-00000000002a'"); mine != 0 || others != 1 {
		t.Fatalf("刪掉的送出鍵：本人 %d 列要 0，別人 %d 列要 1", mine, others)
	}
	if err := deleteBuyer(); err != nil {
		t.Fatalf("重送要冪等：%v", err)
	}
}

func TestErasingABuyerIsAtomicWhenALaterStepFails(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(51), true)
	if _, err := d.Pool().Exec(ctx, `
		CREATE FUNCTION procurement.fail_usage_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected'; END $$;
		CREATE TRIGGER fail_usage_delete BEFORE DELETE ON procurement.usage FOR EACH ROW EXECUTE FUNCTION procurement.fail_usage_delete();`); err != nil {
		t.Fatal(err)
	}
	m := newModule(ports{Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), DB: d, Now: time.Now, Logger: slog.New(slog.DiscardHandler), Events: events.NewBus(), Media: mediatest.NewFake(), Parties: testParties()})
	err := m.retention.Erase(ctx, idfixture.Buyer(51))
	if err == nil {
		t.Fatal("注入的失敗要讓清除回錯")
	}
	s := snap(ctx, t, d, c)
	if s.conversations != 1 || s.turns != 1 || s.runs != 1 || s.candidateSets != 1 || s.usage != 1 || s.publishedRequestBuyerNull {
		t.Fatalf("一步失敗時其餘步驟必須回滾：%+v", s)
	}
	for _, tbl := range anonymizedTables {
		if s.anonymized[tbl] != 0 {
			t.Errorf("%s 不該已被匿名", tbl)
		}
	}
}

func TestSellerResponseRequiresAnInviteForTheStore(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(62), true)
	err := q.InsertSellerResponse(ctx, store.InsertSellerResponseParams{ID: ids.New[ids.SellerResponseID](id), PublicationID: c.publication, RequestID: c.request, StoreID: idfixture.OffsetStore(storeID, 1), Now: epoch})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" || pgErr.ConstraintName != "seller_responses_invite_fk" {
		t.Fatalf("沒被邀請的店寫回價列要被外鍵擋下，得到 %v", err)
	}
}

func TestSellerResponseVersionRequiresAPositiveOfferedQuantity(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(61), true)
	insert := func(version, offered int) error {
		_, err := d.Pool().Exec(ctx, `
			INSERT INTO procurement.seller_response_versions (
				id, seller_response_id, version, response_type, spec_note, offered_quantity, currency,
				goods_amount, shipping_amount, total_amount, handling_days, valid_until,
				publication_version, client_request_id, submitted_at, created_at)
			VALUES ($1, $2, $3, 'MANUAL_QUOTE', '', $4, 'TWD', 100, 0, 100, 3, $5, 1, $6, $5, $5)`,
			id(), c.sellerResponse, version, offered, epoch, id())
		return err
	}
	if err := insert(1, 1); err != nil {
		t.Fatalf("報價數量 1 要能寫入：%v", err)
	}
	if err := insert(2, 0); err == nil {
		t.Fatal("報價數量 0 要被擋")
	}
}

func TestEveryUnitCanBeStoredOnARevisionAndNothingElse(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(63), false)
	set := func(unit string) error {
		_, err := d.Pool().Exec(ctx, `UPDATE procurement.request_revisions SET unit = $2 WHERE id = $1`, c.revision, unit)
		return err
	}
	for _, unit := range []string{"PIECE", "SET", "BOX", "PACK", "PAIR", "KILOGRAM", "METER"} {
		if err := set(unit); err != nil {
			t.Errorf("%s 要能寫入：%v", unit, err)
		}
	}
	for _, unit := range []string{"KG", "CATTY", "GRAM", "打"} {
		if err := set(unit); err == nil {
			t.Errorf("%s 要被擋", unit)
		}
	}
}

func TestMarkApprovalSucceededSurvivesBuyerDeletion(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(71), false)
	approval := ids.New[ids.PublicationApprovalID](id)
	if n, err := q.InsertApproval(ctx, store.InsertApprovalParams{
		ID: approval, BuyerID: &c.buyer, RequestID: c.request, RequestRevisionID: c.revision, Currency: "TWD", RangeLowerAmount: 1, RangeUpperAmount: 2, CandidateSetID: c.candidateSet,
		SchemaVersion: "v3", ClientRequestID: id(), Now: epoch, ExpiresAt: epoch.Add(time.Hour),
	}); err != nil || n != 1 {
		t.Fatalf("InsertApproval n=%d err=%v", n, err)
	}
	claimed, err := q.ClaimApprovalForExecute(ctx, store.ClaimApprovalForExecuteParams{ID: approval, Version: 1, BuyerID: &c.buyer, Now: epoch})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE procurement.rfq_publication_approvals SET buyer_id = NULL WHERE id = $1`, approval); err != nil {
		t.Fatal(err)
	}
	if n, err := q.MarkApprovalSucceeded(ctx, store.MarkApprovalSucceededParams{ID: approval, Version: claimed.Version, Now: epoch}); err != nil || n != 1 {
		t.Fatalf("buyer_id 為 NULL 後 MarkApprovalSucceeded n=%d err=%v", n, err)
	}
	if n, _ := q.MarkApprovalSucceeded(ctx, store.MarkApprovalSucceededParams{ID: approval, Version: claimed.Version, Now: epoch}); n != 0 {
		t.Fatal("已 SUCCEEDED 的核准不能再被標一次（CAS）")
	}
}

func TestDeletingACandidateSetReferencedByAnApprovalIsRestricted(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(81), true)
	_, err := d.Pool().Exec(ctx, `DELETE FROM procurement.candidate_sets WHERE id = $1`, c.candidateSet)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23001" || pgErr.ConstraintName != "rfq_publication_approvals_candidate_set_id_fkey" {
		t.Fatalf("要被 rfq_publication_approvals_candidate_set_id_fkey 以 23001（restrict_violation） 擋下：%v", err)
	}
	if n := count(ctx, t, d, "rfq_publication_approvals", "id = $1", c.approval); n != 1 {
		t.Fatalf("核准要保留，實際 %d 列", n)
	}
	if n := count(ctx, t, d, "rfq_publications", "id = $1", c.publication); n != 1 {
		t.Fatalf("發布要保留，實際 %d 列", n)
	}
}

func TestErasingABuyerDeletesRunsBeforeAnonymizingPublications(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(51), true)
	if _, err := d.Pool().Exec(ctx, `INSERT INTO procurement.agent_run_events (run_id, seq, event_type, occurred_at, created_at) VALUES ($1, 1, 'text', $2, $2)`, c.run, epoch); err != nil {
		t.Fatal(err)
	}
	m := newModule(ports{Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), DB: d, Now: time.Now, Logger: slog.New(slog.DiscardHandler), Events: events.NewBus(), Media: mediatest.NewFake(), Parties: testParties()})
	if err := m.retention.Erase(ctx, idfixture.Buyer(51)); err != nil {
		t.Fatal(err)
	}
	for _, tbl := range []string{"agent_runs", "agent_run_inputs", "agent_run_events"} {
		if n := count(ctx, t, d, tbl, "true"); n != 0 {
			t.Errorf("%s 還剩 %d 列", tbl, n)
		}
	}
	if n := count(ctx, t, d, "rfq_publications", "id = $1 AND buyer_id IS NULL", c.publication); n != 1 {
		t.Fatalf("發布要保留並匿名，實際 %d 列", n)
	}
}

func TestCurrencyColumnsAreLimitedToThePlatformTableAndPairedWithTheBudget(t *testing.T) {
	ctx := context.Background()
	d := newDB(t)
	q := store.New(d.Pool())
	c := seed(ctx, t, q, idfixture.Buyer(63), true)
	wantConstraint := func(what, constraint string, err error) {
		t.Helper()
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != constraint {
			t.Fatalf("%s：要被 %s 擋下，得到 %v", what, constraint, err)
		}
	}
	_, err := d.Pool().Exec(ctx, `UPDATE procurement.request_revisions SET currency = 'USD' WHERE id = $1`, c.revision)
	wantConstraint("預算幣別不在幣別表", "request_revisions_currency_check", err)
	_, err = d.Pool().Exec(ctx, `UPDATE procurement.request_revisions SET currency = NULL WHERE id = $1`, c.revision)
	wantConstraint("有預算沒有幣別", "request_revisions_currency_budget_check", err)
	_, err = d.Pool().Exec(ctx, `UPDATE procurement.request_revisions SET budget_per_unit = NULL WHERE id = $1`, c.revision)
	wantConstraint("有幣別沒有預算", "request_revisions_currency_budget_check", err)
	_, err = d.Pool().Exec(ctx, `UPDATE procurement.rfq_publication_approvals SET currency = 'USD' WHERE id = $1`, c.approval)
	wantConstraint("核准區間幣別不在幣別表", "rfq_publication_approvals_currency_check", err)
	_, err = d.Pool().Exec(ctx, `UPDATE procurement.rfq_publication_approvals SET currency = NULL WHERE id = $1`, c.approval)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23502" {
		t.Fatalf("核准區間的幣別不可為空，得到 %v", err)
	}
	_, err = d.Pool().Exec(ctx, `UPDATE procurement.buyer_quote_acceptances SET currency = 'USD' WHERE id = $1`, c.acceptance)
	wantConstraint("成交幣別不在幣別表", "buyer_quote_acceptances_currency_check", err)
	_, err = d.Pool().Exec(ctx, `
		INSERT INTO procurement.seller_response_versions (
			id, seller_response_id, version, response_type, spec_note,
			offered_quantity, currency,
			goods_amount, shipping_amount, total_amount, handling_days, valid_until,
			publication_version, client_request_id, submitted_at, created_at)
		VALUES ($1, $2, 1, 'MANUAL_QUOTE', '', 1, 'USD', 100, 0, 100, 3, $3, 1, $4, $3, $3)`,
		id(), c.sellerResponse, epoch, id())
	wantConstraint("報價幣別不在幣別表", "seller_response_versions_currency_check", err)
}
