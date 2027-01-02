//go:build integration

package procurement

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/retention"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type recordedJobs struct {
	mu   sync.Mutex
	args []river.JobArgs
}

func (r *recordedJobs) Enqueue(_ context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.args = append(r.args, args)
	return nil
}

type erasureFixture struct {
	t     *testing.T
	d     *db.DB
	m     *Module
	jobs  *recordedJobs
	media *mediatest.Fake
	now   time.Time
}

func newErasureFixture(t *testing.T) *erasureFixture {
	t.Helper()
	d := pg.NewDB(t,
		testdb.Migrations(migrate.Module{Name: "buyer", Dir: buyer.Migrations()}),
		testdb.Migrations(migrate.Module{Name: "procurement", Dir: Migrations()}),
		testdb.Migrations(migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	f := &erasureFixture{t: t, d: d, jobs: &recordedJobs{}, media: mediatest.NewFake(), now: epoch.Add(time.Hour)}
	f.m = newModule(ports{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return f.now }}),
		DB:           d, Now: func() time.Time { return f.now }, Logger: slog.New(slog.DiscardHandler), Jobs: &fakeJobs{}, Enqueuer: f.jobs,
		Events: events.NewBus(), Media: f.media, Parties: testParties(),
	})
	return f
}

func (f *erasureFixture) hold(subject preservation.Subject) (release func()) {
	f.t.Helper()
	ctx := context.Background()
	registry := preservation.New(preservation.Deps{DB: f.d, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
	}); err != nil {
		f.t.Fatal(err)
	}
	owner := preservation.OwnerIdentity
	if subject.Kind == preservation.SubjectStore {
		owner = preservation.OwnerSeller
	}
	return func() {
		if err := f.d.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, owner, holder) }); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *erasureFixture) erase(buyerID ids.BuyerID) {
	f.t.Helper()
	if err := f.m.retention.Erase(context.Background(), buyerID); err != nil {
		f.t.Fatal(err)
	}
}

func (f *erasureFixture) want(what, table, where string, want int, args ...any) {
	f.t.Helper()
	if got := count(context.Background(), f.t, f.d, table, where, args...); got != want {
		f.t.Errorf("%s：%s 有 %d 列，要 %d", what, table, got, want)
	}
}

func TestDeactivatingABuyerStopsRunsAndClosesItsRfqsButKeepsTheData(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	c := seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), true)
	exec(ctx, t, f.d, `UPDATE procurement.agent_runs SET job_id = 1 WHERE id = $1`, c.run)
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return f.m.OnBuyerDeleted(ctx, buyer.BuyerDeleted{BuyerID: idfixture.Buyer(41)})
	}); err != nil {
		t.Fatal(err)
	}
	f.want("停用後", "agent_runs", "buyer_id = '00000000-0000-7000-800b-000000000029' AND status IN ('QUEUED', 'RUNNING', 'WAITING_FOR_INPUT')", 0)
	f.want("停用後", "rfq_publications", "id = $1 AND buyer_id = '00000000-0000-7000-800b-000000000029'", 1, c.publication)
	f.want("停用後", "requests", "id = $1 AND buyer_id = '00000000-0000-7000-800b-000000000029'", 1, c.request)
	f.want("停用後", "conversations", "id = $1", 1, c.conversation)
	if !slices.Contains(f.jobs.args, river.JobArgs(retention.HideBuyerArgs{BuyerID: idfixture.Buyer(41)})) {
		t.Errorf("沒有排隱藏工作：%v", f.jobs.args)
	}
}

func TestErasingAHeldBuyerKeepsEverythingUntilReleased(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	c := seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), true)
	release := f.hold(preservation.Account(idfixture.Account(1041)))
	f.erase(idfixture.Buyer(41))
	f.want("保留中", "agent_runs", "buyer_id = '00000000-0000-7000-800b-000000000029'", 1)
	f.want("保留中", "rfq_publications", "id = $1 AND buyer_id = '00000000-0000-7000-800b-000000000029'", 1, c.publication)
	f.want("保留中", "conversations", "buyer_id = '00000000-0000-7000-800b-000000000029'", 1)
	release()
	for range 2 {
		f.erase(idfixture.Buyer(41))
		f.want("解除後", "agent_runs", "buyer_id = '00000000-0000-7000-800b-000000000029'", 0)
		f.want("解除後", "conversations", "buyer_id = '00000000-0000-7000-800b-000000000029'", 0)
		f.want("解除後", "rfq_publications", "id = $1 AND buyer_id IS NULL", 1, c.publication)
	}
}

func TestErasingABuyerWithMoreRequestsThanOneBatchCommitsEachBatchAndResumes(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	exec(ctx, t, f.d, `INSERT INTO procurement.requests (id, buyer_id, created_at, updated_at)
		SELECT ('00000000-0000-7000-8000-' || lpad(n::text, 12, '0'))::uuid, '00000000-0000-7000-800b-000000000029', $1, $1 FROM generate_series(1, 101) n`, epoch)
	exec(ctx, t, f.d, `INSERT INTO procurement.deleted_run_keys (buyer_id, client_request_id, deleted_at) VALUES ('00000000-0000-7000-800b-000000000029', $1, $2)`, id(), epoch)
	exec(ctx, t, f.d, `CREATE FUNCTION procurement.fail_last_request() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected'; END $$`)
	exec(ctx, t, f.d, `CREATE TRIGGER fail_last_request BEFORE DELETE ON procurement.requests FOR EACH ROW
		WHEN (OLD.id = '00000000-0000-7000-8000-000000000101') EXECUTE FUNCTION procurement.fail_last_request()`)

	if err := f.m.retention.Erase(ctx, idfixture.Buyer(41)); err == nil {
		t.Fatal("第二批的失敗要讓清除回錯")
	}
	f.want("第二批失敗", "requests", "buyer_id = '00000000-0000-7000-800b-000000000029'", 1)
	f.want("第二批失敗", "deleted_run_keys", "buyer_id = '00000000-0000-7000-800b-000000000029'", 1)

	exec(ctx, t, f.d, `DROP TRIGGER fail_last_request ON procurement.requests`)
	f.erase(idfixture.Buyer(41))
	f.want("重跑", "requests", "buyer_id = '00000000-0000-7000-800b-000000000029'", 0)
	f.want("重跑", "deleted_run_keys", "buyer_id = '00000000-0000-7000-800b-000000000029'", 0)
}

func TestErasingABuyerKeepsRequestsSharedWithAHeldStore(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	shared := seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), true)
	draft := seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), false)
	old, oldSet, unsent := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	exec(ctx, t, f.d, `INSERT INTO procurement.request_revisions (id, request_id, revision_no, status, item, spec, created_at)
		VALUES ($1, $2, 2, 'SUPERSEDED', '舊品項', '舊規格', $3)`, old, shared.request, epoch)
	exec(ctx, t, f.d, `INSERT INTO procurement.candidate_sets SELECT (jsonb_populate_record(cs, jsonb_build_object('id', $1::uuid, 'request_revision_id', $2::uuid))).*
		FROM procurement.candidate_sets cs WHERE cs.id = $3`, oldSet, old, shared.candidateSet)
	exec(ctx, t, f.d, `INSERT INTO procurement.rfq_publication_approvals SELECT (jsonb_populate_record(a, jsonb_build_object('id', $1::uuid, 'client_request_id', $2::uuid))).*
		FROM procurement.rfq_publication_approvals a WHERE a.id = $3`, unsent, uuid.New(), shared.approval)
	release := f.hold(preservation.Store(storeID))
	f.erase(idfixture.Buyer(41))
	f.want("店家保留中", "request_revisions", "id = $1 AND item = '舊品項' AND spec = '舊規格'", 1, old)
	f.want("店家保留中", "candidate_sets", "id = $1 AND buyer_id = '00000000-0000-7000-800b-000000000029'", 1, oldSet)
	f.want("店家保留中", "rfq_publication_approvals", "id = $1 AND buyer_id = '00000000-0000-7000-800b-000000000029'", 1, unsent)
	f.want("店家保留中", "requests", "id = $1 AND buyer_id = '00000000-0000-7000-800b-000000000029'", 1, shared.request)
	f.want("店家保留中", "rfq_publications", "id = $1 AND buyer_id = '00000000-0000-7000-800b-000000000029'", 1, shared.publication)
	f.want("店家保留中", "buyer_quote_acceptances", "id = $1 AND buyer_id = '00000000-0000-7000-800b-000000000029' AND request_hash IS NOT NULL", 1, shared.acceptance)
	f.want("與店家無關", "requests", "id = $1", 0, draft.request)
	f.want("只屬於買家", "agent_runs", "buyer_id = '00000000-0000-7000-800b-000000000029'", 0)
	release()
	f.erase(idfixture.Buyer(41))
	f.want("解除後", "requests", "id = $1 AND buyer_id IS NULL", 1, shared.request)
	f.want("解除後", "request_revisions", "id = $1", 0, old)
	f.want("解除後", "rfq_publication_approvals", "id = $1", 0, unsent)
	f.want("解除後", "buyer_quote_acceptances", "id = $1 AND buyer_id IS NULL AND request_hash IS NULL", 1, shared.acceptance)
}

func TestEraseSweepEnqueuesOnlyErasableBuyersThatStillHaveData(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	for _, b := range []struct {
		id       int64
		erasable bool
	}{{41, true}, {42, false}, {43, true}} {
		exec(ctx, t, f.d, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at, erasable_at)
			VALUES ($1, $2, 'CLOSED', 'b', $3, $3, $3, CASE WHEN $4 THEN $3::timestamptz END)`, idfixture.Buyer(b.id), idfixture.Account(b.id+1000), epoch, b.erasable)
	}
	seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), true)
	seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(42), true)
	if n, err := f.m.retention.SweepErase(ctx); err != nil || n != 1 {
		t.Fatalf("SweepErase = %d, %v", n, err)
	}
	if !slices.Equal(f.jobs.args, []river.JobArgs{retention.EraseBuyerArgs{BuyerID: idfixture.Buyer(41)}}) {
		t.Fatalf("排入的工作 = %v", f.jobs.args)
	}
}

func TestHidingADeactivatedBuyersReferenceImagesRepointsThemAtASecureCopy(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	c := seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), true)
	exec(ctx, t, f.d, `INSERT INTO buyer.buyers (buyer_id, account_id, status, display_name, created_at, updated_at, deleted_at)
		VALUES ('00000000-0000-7000-800b-000000000029', '00000000-0000-7000-800a-000000000411', 'CLOSED', 'b', $1, $1, $1)`, epoch)
	public := ids.New[ids.AssetID](uuid.New)
	exec(ctx, t, f.d, `INSERT INTO procurement.request_reference_images (id, request_id, asset_id, object_key, upload_digest, created_at)
		VALUES ($1, $2, $3, 'public/a.jpg', $4, $5)`, uuid.NewV7(), c.request, public, make([]byte, 32), epoch)
	if n, err := f.m.retention.SweepHide(ctx); err != nil || n != 1 {
		t.Fatalf("SweepHide = %d, %v", n, err)
	}
	if !slices.Equal(f.jobs.args, []river.JobArgs{retention.HideBuyerArgs{BuyerID: idfixture.Buyer(41)}}) {
		t.Fatalf("排入的工作 = %v", f.jobs.args)
	}
	for range 2 {
		if err := f.m.retention.Hide(ctx, idfixture.Buyer(41)); err != nil {
			t.Fatal(err)
		}
	}
	f.want("隱藏後", "request_reference_images", "request_id = $1 AND asset_id <> $2 AND public_withdrawn AND deleted_at IS NULL", 1, c.request, public)
	if !f.media.IsDeleted(public) {
		t.Error("公開圖沒有下架")
	}
	if n, err := f.m.retention.SweepHide(ctx); err != nil || n != 0 {
		t.Fatalf("隱藏過的不再排：%d, %v", n, err)
	}
}

func TestErasingBeforeHidingStillWithdrawsThePublicImageOfAnAcceptedRequest(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	c := seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), true)
	public := ids.New[ids.AssetID](uuid.New)
	exec(ctx, t, f.d, `INSERT INTO procurement.request_reference_images (id, request_id, asset_id, object_key, upload_digest, created_at)
		VALUES ($1, $2, $3, 'public/a.jpg', $4, $5)`, uuid.NewV7(), c.request, public, make([]byte, 32), epoch)
	f.erase(idfixture.Buyer(41))
	f.want("清除後", "requests", "id = $1 AND buyer_id IS NULL", 1, c.request)
	if err := f.m.retention.Hide(ctx, idfixture.Buyer(41)); err != nil {
		t.Fatal(err)
	}
	f.want("清除後", "request_reference_images", "request_id = $1 AND asset_id <> $2 AND public_withdrawn AND deleted_at IS NULL", 1, c.request, public)
	if !f.media.IsDeleted(public) {
		t.Error("先清除再下架時，公開圖沒有下架")
	}
}

func TestExpiryKeepsAHeldBuyersConversationAndStillClearsTheNextOne(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	f.now = epoch
	old := epoch.AddDate(0, 0, -chatDays-1)
	held := newConversation(ctx, t, f.d, idfixture.Buyer(41), old)
	free := newConversation(ctx, t, f.d, idfixture.Buyer(42), old.Add(time.Second))
	release := f.hold(preservation.Account(idfixture.Account(1041)))
	expire(ctx, t, f.m)
	f.want("保留中", "conversations", "id = $1", 1, held)
	f.want("沒保留", "conversations", "id = $1", 0, free)
	release()
	expire(ctx, t, f.m)
	f.want("解除後", "conversations", "id = $1", 0, held)
}

func TestClearingAcceptanceDataWaitsForEveryHeldParty(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	c := seed(ctx, t, store.New(f.d.Pool()), idfixture.Buyer(41), true)
	clear := func() {
		t.Helper()
		if err := f.m.retention.ClearAcceptanceData(ctx, c.acceptance); err != nil {
			t.Fatal(err)
		}
	}
	for name, subject := range map[string]preservation.Subject{"買家帳號": preservation.Account(idfixture.Account(1041)), "店家": preservation.Store(storeID), "店主帳號": preservation.Account(idfixture.Account(idfixture.Number(idfixture.OffsetStore(storeID, int64(2000)).UUID())))} {
		release := f.hold(subject)
		clear()
		f.want(name+"保留中", "buyer_quote_acceptances", "id = $1 AND order_data_cleared_at IS NULL AND request_hash IS NOT NULL", 1, c.acceptance)
		release()
	}
	clear()
	f.want("解除後", "buyer_quote_acceptances", "id = $1 AND order_data_cleared_at IS NOT NULL AND request_hash IS NULL", 1, c.acceptance)
}

func TestRunEventPurgeSkipsHeldBuyersAndReachesTheRest(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	held := seedFinished(ctx, t, f.d, idfixture.Buyer(41), false)
	free := seedFinished(ctx, t, f.d, idfixture.Buyer(42), false)
	exec(ctx, t, f.d, `UPDATE procurement.agent_runs SET last_event_seq = 1, min_available_seq = 1`)
	f.now = epoch.AddDate(0, 0, 30)
	release := f.hold(preservation.Account(idfixture.Account(1041)))
	if _, err := f.m.purger.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	f.want("保留中", "agent_runs", "id = $1 AND min_available_seq = 1", 1, held.run)
	f.want("沒保留", "agent_runs", "id = $1 AND min_available_seq = 2", 1, free.run)
	release()
	if _, err := f.m.purger.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	f.want("解除後", "agent_runs", "id = $1 AND min_available_seq = 2", 1, held.run)
}

type closedBuyers struct{ openBuyers }

var errBuyerClosed = errors.New("buyer closed")

func (closedBuyers) RequireNotClosed(context.Context, ids.BuyerID) error { return errBuyerClosed }

func TestADeactivatedBuyerCannotChangeTheirRequests(t *testing.T) {
	ctx := context.Background()
	f := newErasureFixture(t)
	f.m.buyers = closedBuyers{}
	var buyerID = idfixture.Buyer(41)
	for name, write := range map[string]func() error{
		"StartCandidateSearch": func() error {
			_, err := f.m.StartCandidateSearch(ctx, StartCandidateSearchInput{BuyerID: buyerID})
			return err
		},
		"ToggleSelection": func() error { return f.m.ToggleSelection(ctx, ToggleSelectionInput{BuyerID: buyerID}) },
		"SubmitAnswer": func() error {
			_, err := f.m.SubmitAnswer(ctx, SubmitAnswerInput{BuyerID: buyerID})
			return err
		},
		"Rewind": func() error {
			_, err := f.m.Rewind(ctx, RewindInput{BuyerID: buyerID})
			return err
		},
		"ResumeRun": func() error {
			_, err := f.m.ResumeRun(ctx, ResumeRunInput{BuyerID: buyerID})
			return err
		},
		"PreviewRfqPublication": func() error {
			_, err := f.m.PreviewRfqPublication(ctx, PreviewRfqPublicationInput{BuyerID: buyerID})
			return err
		},
		"ExecuteRfqPublication": func() error {
			_, err := f.m.ExecuteRfqPublication(ctx, ExecuteRfqPublicationInput{BuyerID: buyerID})
			return err
		},
		"PutShortlistEntry": func() error {
			_, err := f.m.PutShortlistEntry(ctx, buyerID, ids.ProcurementRequestID{}, ids.SellerResponseID{}, 1)
			return err
		},
		"DeleteShortlistEntry": func() error {
			_, err := f.m.DeleteShortlistEntry(ctx, buyerID, ids.ProcurementRequestID{}, ids.SellerResponseID{}, 1)
			return err
		},
	} {
		if err := write(); !errors.Is(err, errBuyerClosed) {
			t.Errorf("停用後的 %s = %v", name, err)
		}
	}
}
