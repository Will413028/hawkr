//go:build integration

package sellerside_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/quote"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/rfq"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/sellerside"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

var start = time.Date(2026, 11, 23, 3, 0, 0, 0, time.UTC)

var (
	outsider = idfixture.Store(99)
)

var (
	buyerID           = idfixture.Buyer(1)
	invitedStore      = idfixture.Store(10)
	otherInvitedStore = idfixture.Store(11)
)

func ptr[T any](v T) *T { return &v }

type fakeStores struct {
	mu        sync.Mutex
	suspended bool
	retired   bool
}

func (f *fakeStores) set(suspended, retired bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.suspended, f.retired = suspended, retired
}

func (f *fakeStores) RequireNotRetired(_ context.Context, _ ids.StoreID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.retired {
		return apperr.DeveloperOnly(apperr.KindNotFound, "store retired")
	}
	return nil
}

func (f *fakeStores) Store(_ context.Context, id ids.StoreID) (seller.Store, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	st := seller.Store{StoreID: id, Status: seller.Active, Conditions: seller.Conditions{Derived: true, Active: true, NotClosing: true}}
	if !f.suspended {
		st.Sanctions = seller.NoSanctions()
	}
	return st, nil
}

func (f *fakeStores) StoreCurrency(_ context.Context, _ ids.StoreID) (string, error) {
	return "TWD", nil
}

type fixture struct {
	exactMatch  bool
	t           *testing.T
	d           *db.DB
	jobs        *jobs.Client
	bus         *events.Bus
	stores      *fakeStores
	now         time.Time
	buyer       ids.BuyerID
	request     ids.ProcurementRequestID
	revision    ids.RequestRevisionID
	publication ids.RfqPublicationID
	hash        string
	revisionNo  int32
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrate.Module{Name: "buyer", Dir: buyer.Migrations()}), testdb.Migrations(migrate.Module{Name: "procurement", Dir: procurement.Migrations()}))
	jc, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, d: d, jobs: jc, bus: events.NewBus(), stores: &fakeStores{}, now: start}
	f.adopt(buyerID)
	return f
}

func (f *fixture) sibling(buyer ids.BuyerID, at time.Time) *fixture {
	g := &fixture{t: f.t, d: f.d, jobs: f.jobs, bus: f.bus, stores: f.stores, now: at}
	g.adopt(buyer)
	return g
}

func (f *fixture) adopt(buyer ids.BuyerID) {
	ctx := context.Background()
	f.buyer, f.request, f.revision = buyer, ids.New[ids.ProcurementRequestID](uuid.NewV7), ids.New[ids.RequestRevisionID](uuid.NewV7)
	q := store.New(f.d.Conn(ctx))
	must(f.t, q.InsertRequest(ctx, store.InsertRequestParams{ID: f.request, BuyerID: &buyer, Now: f.now}))
	must(f.t, q.InsertConversation(ctx, store.InsertConversationParams{ID: ids.New[ids.ProcurementConversationID](uuid.NewV7), BuyerID: buyer, RequestID: f.request, Now: f.now}))
	f.revisionNo = 1
	f.insertRevision(nil, func(*store.InsertRevisionParams) {})
	f.exec(`UPDATE procurement.requests SET status = 'REQUIREMENT_READY' WHERE id = $1`, f.request)
	f.publication, f.hash = f.publish()
}

func recipient() ordering.ShippingRecipient {
	return ordering.ShippingRecipient{ReceiverName: "收件人甲", ReceiverPhone: "0912345678", Destination: postaladdr.Address{
		RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000020", Lines: []string{"秘密路一段99號"},
	}}
}

func (f *fixture) insertRevision(parent *ids.RequestRevisionID, edit func(*store.InsertRevisionParams)) {
	f.t.Helper()
	ctx := context.Background()
	owner := f.buyer
	p := store.InsertRevisionParams{
		ID: f.revision, RevisionNo: f.revisionNo, ParentRevisionID: parent, Item: ptr("帆布袋"), Quantity: ptr(int32(3)), Unit: ptr("PIECE"), RegionCode: ptr("TW"), AdministrativeArea: ptr("63000"), Locality: ptr("63000020"),
		Now: f.now, RequestID: f.request, BuyerID: &owner,
	}
	edit(&p)
	if n, err := store.New(f.d.Conn(ctx)).InsertRevision(ctx, p); err != nil || n != 1 {
		f.t.Fatalf("InsertRevision n=%d err=%v", n, err)
	}
}

func (f *fixture) revise(edit func(*store.InsertRevisionParams)) {
	f.t.Helper()
	ctx := context.Background()
	owner := f.buyer
	if _, err := store.New(f.d.Conn(ctx)).SupersedeActiveRevision(ctx, store.SupersedeActiveRevisionParams{RequestID: f.request, BuyerID: &owner}); err != nil {
		f.t.Fatal(err)
	}
	parent := f.revision
	f.revision = ids.New[ids.RequestRevisionID](uuid.NewV7)
	f.revisionNo++
	f.insertRevision(&parent, edit)
}

func (f *fixture) publish() (ids.RfqPublicationID, string) {
	f.t.Helper()
	ctx := context.Background()
	svc := rfq.Service{DB: f.d, Now: func() time.Time { return f.now }, Events: f.bus, Blocks: allStores{}, Open: allStores{}, Buyers: acceptParties{}}
	q := store.New(f.d.Conn(ctx))
	set := ids.New[ids.CandidateSetID](uuid.NewV7)
	must(f.t, q.InsertCandidateSet(ctx, store.InsertCandidateSetParams{ID: set, RequestID: f.request, RequestRevisionID: f.revision, BuyerID: f.buyer.UUID(), Now: f.now}))
	var cands []ids.CandidateID
	for i, s := range []ids.StoreID{invitedStore, otherInvitedStore} {
		cand := ids.New[ids.CandidateID](uuid.NewV7)
		cands = append(cands, cand)
		must(f.t, q.InsertCandidate(ctx, store.InsertCandidateParams{ID: cand, CandidateSetID: set, StoreID: s, SourceID: "p", Rank: int32(i), Now: f.now}))
	}
	f.exec(`INSERT INTO procurement.agent_runs (id, buyer_id, request_id, candidate_set_id, run_type, status, client_request_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'CANDIDATE_SEARCH', 'SUCCEEDED', $5, $6, $6)`, uuid.NewV7(), f.buyer, f.request, set, uuid.NewV7(), f.now)
	f.exec(`UPDATE procurement.requests SET status = 'MATCHING' WHERE id = $1`, f.request)
	p, err := svc.PreviewPublication(ctx, rfq.PreviewPublicationInput{
		BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ExpectedRevisionID: f.revision, LowerBoundAmount: 100, UpperBoundAmount: 200,
		CandidateSetID: set, SelectedCandidateIDs: cands, ExactMatchRequired: f.exactMatch,
	})
	must(f.t, err)
	pub, err := svc.ExecutePublication(ctx, rfq.ExecuteInput{
		BuyerID: f.buyer, RequestID: f.request, ClientRequestID: uuid.NewV7(), ApprovalID: p.ApprovalID, ExpectedRevisionID: f.revision, ApprovalVersion: p.ApprovalVersion,
		PayloadHash: p.SellerFacingHash,
	})
	must(f.t, err)
	return pub.ID, pub.SellerFacingHash
}

func (f *fixture) service() sellerside.Service {
	return sellerside.Service{DB: f.d, Now: func() time.Time { return f.now }, Stores: f.stores}
}

func (f *fixture) buyerQuotes() quote.Service {
	return quote.Service{DB: f.d, Now: func() time.Time { return f.now }, Buyers: acceptParties{}, Stores: acceptParties{}, Orders: acceptOrders{}}
}

func (f *fixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Pool().Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT count(*) FROM "+sql, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fixture) validQuote() model.QuoteInput {
	return model.QuoteInput{
		ResponseType: model.ResponseTypeManualQuote, SpecNote: "規格如圖",
		OfferedQuantity: 12, Currency: "TWD", GoodsAmount: 1000, ShippingAmount: 50,
		TotalAmount: 1050, HandlingDays: ptr(int32(3)), ValidDays: 7,
	}
}

func (f *fixture) submitIn(store ids.StoreID, cid uuid.UUID, expectedResponse string, q model.QuoteInput) sellerside.SubmitInput {
	return sellerside.SubmitInput{
		StoreID: store, PublicationID: f.publication, ClientRequestID: cid, ExpectedPublicationVersion: "1", ExpectedSellerFacingHash: f.hash,
		ExpectedResponseVersion: expectedResponse, Quote: q,
	}
}

func (f *fixture) submit(store ids.StoreID, expectedResponse string, q model.QuoteInput) model.SellerResponseVersion {
	f.t.Helper()
	v, err := f.service().Submit(context.Background(), f.submitIn(store, uuid.NewV7(), expectedResponse, q))
	must(f.t, err)
	return v
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantKind(t *testing.T, err error, kind apperr.Kind) {
	t.Helper()
	if apperr.KindOf(err) != kind {
		t.Fatalf("要 %v，得到 %v", kind, err)
	}
}

func wantConflict(t *testing.T, err error, target string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindVersionConflict || ae.Reason != apperr.ReasonVersionConflict || ae.Metadata["conflictTarget"] != target {
		t.Fatalf("要 VERSION_CONFLICT conflictTarget=%s，得到 %v", target, err)
	}
}

func wantClosed(t *testing.T, err error, want apperr.Reason) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != want {
		t.Fatalf("要 FAILED_PRECONDITION／%s，得到 %v", want, err)
	}
	if _, ok := ae.Metadata["orderNo"]; ok {
		t.Fatalf("賣家端的停止寫入不帶 orderNo：%v", ae.Metadata)
	}
}

type allStores struct{}

func (allStores) StoreIDsBlockingBuyer(context.Context, ids.BuyerID, []ids.StoreID) (map[ids.StoreID]struct{}, error) {
	return map[ids.StoreID]struct{}{}, nil
}

func (allStores) OpenStoreIDs(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]struct{}, error) {
	out := make(map[ids.StoreID]struct{}, len(storeIDs))
	for _, id := range storeIDs {
		out[id] = struct{}{}
	}
	return out, nil
}

type acceptParties struct{}

func (acceptParties) RequireActive(context.Context, ids.BuyerID) error { return nil }

func (acceptParties) RequireOpen(context.Context, []ids.StoreID) error { return nil }

func (acceptParties) LockActive(context.Context, ids.BuyerID) error { return nil }

func (acceptParties) RequireUnrestricted(context.Context, ids.BuyerID) error { return nil }
func (acceptParties) LockOpen(context.Context, []ids.StoreID) error          { return nil }

type acceptOrders struct{}

func (acceptOrders) CreateFromAcceptance(_ context.Context, in ordering.AcceptanceOrderInput) (ordering.AcceptanceOrderResult, error) {
	return ordering.AcceptanceOrderResult{OrderNo: "O-" + in.AcceptanceID.String(), PayableAmount: in.DealPrice, PaymentDueAt: in.AcceptedAt.Add(30 * time.Minute)}, nil
}

func (f *fixture) leave(ctx context.Context, buyer ids.BuyerID) error {
	_, err := f.d.Conn(ctx).Exec(ctx, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at) VALUES ($1::uuid, $2::uuid, 'CLOSED', '買家', now(), now(), now())`, buyer, idfixture.Account(idfixture.Number(buyer.UUID())+1000))
	return err
}
