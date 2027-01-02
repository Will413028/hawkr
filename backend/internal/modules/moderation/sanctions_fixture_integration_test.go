//go:build integration

package moderation

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/seal"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/jobsfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type contentRecorder struct {
	mu        sync.Mutex
	openings  []contentaction.ReviewOpening
	closings  []contentaction.ReviewClosing
	releases  []contentaction.Release
	onApply   []func(context.Context, contentaction.Takedown) error
	onOpen    []func(context.Context, contentaction.ReviewOpening) error
	onRelease []func(context.Context, []contentaction.Release, []contentaction.ReviewClosing) error
	samples   []contentaction.SampleRegistration
	hits      map[contentkind.ContentRef]contentmatch.ContentHit
	prints    map[uuid.UUID][]contentaction.ImagePrint
	excluded  [][]ids.BankEntryID
}

func (r *contentRecorder) MatchContent(_ context.Context, ref contentkind.ContentRef, excluded []ids.BankEntryID) (contentmatch.ContentHit, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.excluded = append(r.excluded, excluded)
	return r.hits[ref], nil
}

func (r *contentRecorder) FreezeMatched(context.Context, contentkind.ContentRef, string) (contentkind.EvidenceSnapshotRef, bool, error) {
	return contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerCatalog, SnapshotID: uuid.NewV7()}, true, nil
}

func (r *contentRecorder) SnapshotPrints(_ context.Context, ref contentkind.EvidenceSnapshotRef, _ contentkind.ContentRef, _ ids.StoreID) ([]contentaction.ImagePrint, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.prints[ref.SnapshotID], nil
}

func (r *contentRecorder) RegisterViolatingImages(_ context.Context, in contentaction.SampleRegistration) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.samples = append(r.samples, in)
	return 0, nil
}

func (r *contentRecorder) ApplyTakedown(ctx context.Context, takedown contentaction.Takedown) (map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef, error) {
	refs := map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{}
	maps.Copy(refs, takedown.EvidenceSnapshots)
	takedown.EvidenceSnapshots = refs
	r.mu.Lock()
	hooks := slices.Clone(r.onApply)
	r.mu.Unlock()
	for _, hook := range hooks {
		if err := hook(ctx, takedown); err != nil {
			return nil, err
		}
	}
	return refs, nil
}

func (r *contentRecorder) Release(ctx context.Context, releases []contentaction.Release, closings []contentaction.ReviewClosing, openings []contentaction.ReviewOpening) error {
	r.mu.Lock()
	r.releases = append(r.releases, releases...)
	r.closings = append(r.closings, closings...)
	hooks := slices.Clone(r.onRelease)
	r.mu.Unlock()
	if len(releases)+len(closings) == 0 {
		hooks = nil
	}
	for _, hook := range hooks {
		if err := hook(ctx, releases, closings); err != nil {
			return err
		}
	}
	for _, opening := range openings {
		if err := r.OpenMatchReview(ctx, opening); err != nil {
			return err
		}
	}
	return nil
}

func (r *contentRecorder) OpenMatchReview(ctx context.Context, opening contentaction.ReviewOpening) error {
	r.mu.Lock()
	hooks := slices.Clone(r.onOpen)
	r.mu.Unlock()
	for _, hook := range hooks {
		if err := hook(ctx, opening); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.openings = append(r.openings, opening)
	r.mu.Unlock()
	return nil
}

func (r *contentRecorder) CloseMatchReview(_ context.Context, closing contentaction.ReviewClosing) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closings = append(r.closings, closing)
	return nil
}

func (r *contentRecorder) closedReviews() []contentaction.ReviewClosing {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.closings)
}

func (r *contentRecorder) openedReviews() []contentaction.ReviewOpening {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.openings)
}

type orderRecorder struct{}

func (orderRecorder) CaptureOrderEvidence(context.Context, contentaction.OrderCapture) error {
	return nil
}

func (orderRecorder) ExtendOrderEvidence(context.Context, contentaction.OrderHold) ([]ids.ProductID, error) {
	return nil, nil
}

func (orderRecorder) ReleaseOrderEvidence(context.Context, ids.AuthorityOrderID) error { return nil }

func setupSanctions(t *testing.T) *fixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()}, sellerfixture.IdentityMigration(),
		sellerfixture.PaymentMigration(), sellerfixture.MediaMigration(),
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}, migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()}, migrate.Module{Name: contentmatch.Schema, Dir: contentmatch.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()}, migrate.Module{Name: "seller", Dir: seller.Migrations()},
		migrate.Module{Name: "moderation", Dir: Migrations()},
	))
	f := &fixture{db: d, bus: events.NewBus(), content: &contentRecorder{}, now: time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)}
	log := slog.New(slog.DiscardHandler)
	clock := func() time.Time { return f.now }
	f.matcher = contentmatch.New(contentmatch.Deps{DB: d, Now: clock, NewID: uuid.NewV7})
	_, err := d.Conn(context.Background()).Exec(context.Background(), `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series('2026-01-01'::date, '2026-12-31'::date, '1 day'::interval) AS d`)
	must(t, err)
	river := mustV[*jobs.Client](t)(jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler)))
	f.paymentFake = paymenttest.NewFake()
	f.identity = identity.New(identity.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), Jobs: jobs.NewDiscard(), DB: d, Events: f.bus, Now: clock, Logger: log})
	f.payments = payment.New(payment.Deps{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}),
		DB:           d, Audit: adminaudit.New(d, time.Now), Events: f.bus, Jobs: river, Inbox: inbox.New(inbox.Deps{DB: d, Jobs: river, Now: clock, Logger: log}), Provider: paymenttest.Provider(f.paymentFake),
		Identity: f.identity, Now: clock, Logger: log,
	})
	f.probe = sellerfixture.NewMediaProbe(t, d, clock)
	f.buildModules(t, sealtest.MAC(t))
	events.SubscribeNamed(f.bus, seller.StoreOpenedShippingSubscriber, func(context.Context, seller.StoreOpened) error { return nil })
	events.SubscribeNamed(f.bus, StoreOpenedMeasureSubscriber, f.module.Sanctions().OnStoreOpened)
	events.SubscribeNamed(f.bus, StoreClosedMeasureSubscriber, f.module.Sanctions().OnStoreClosed)
	events.SubscribeNamed(f.bus, StoreRetiredMeasureSubscriber, f.module.Sanctions().OnStoreRetired)
	events.Subscribe(f.bus, func(ctx context.Context, e payment.PayoutAccountChanged) error {
		return f.seller.OnPayoutAccountChanged(ctx, e)
	})
	return f
}

func (f *fixture) account(t *testing.T) ids.AccountID {
	t.Helper()
	return sellerfixture.NewSellerAccount(t, f.db)
}

func validApply(accountID ids.AccountID) seller.ApplyInput {
	return sellerfixture.ValidApply(accountID)
}

func (f *fixture) setContact(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	sellerfixture.SetContact(t, f.db, storeID)
}

func (f *fixture) open(t *testing.T) (ids.AccountID, seller.Store) {
	t.Helper()
	accountID := f.account(t)
	s, err := f.seller.Apply(context.Background(), validApply(accountID))
	must(t, err)
	f.setContact(t, s.StoreID)
	s, err = f.seller.Store(context.Background(), s.StoreID)
	must(t, err)
	return accountID, s
}

func (f *fixture) isSeller(t *testing.T, accountID ids.AccountID) bool {
	t.Helper()
	a, err := f.identity.Account(context.Background(), accountID)
	must(t, err)
	return slices.Contains(a.Roles, identity.RoleSeller)
}

func (f *fixture) resetJobs(t *testing.T) {
	t.Helper()
	must(t, jobsfixture.Clear(context.Background(), f.db))
}

type queuedJob struct {
	args      []byte
	scheduled time.Time
	unique    bool
}

func (f *fixture) queuedJobs(t *testing.T, kind string) []queuedJob {
	t.Helper()
	rows, err := f.db.Conn(context.Background()).Query(context.Background(),
		`SELECT args, scheduled_at, unique_key IS NOT NULL FROM `+jobs.Schema+`.river_job WHERE kind = $1 ORDER BY id`, kind)
	must(t, err)
	defer rows.Close()
	var out []queuedJob
	for rows.Next() {
		var j queuedJob
		must(t, rows.Scan(&j.args, &j.scheduled, &j.unique))
		out = append(out, j)
	}
	must(t, rows.Err())
	rows.Close()
	for i, j := range out {
		out[i].unique = j.unique && f.enqueueSkipped(t, kind, j.args) && !f.enqueueSkipped(t, kind, append([]byte(`{"other":1,`), j.args[1:]...))
	}
	return out
}

type rawJob struct {
	kind string
	args []byte
}

func (j rawJob) Kind() string { return j.kind }

func (j rawJob) MarshalJSON() ([]byte, error) { return j.args, nil }

func (f *fixture) enqueueSkipped(t *testing.T, kind string, args []byte) bool {
	t.Helper()
	client, err := jobs.NewInsertOnly(f.db, slog.New(slog.DiscardHandler))
	must(t, err)
	rollback := errors.New("rollback the probe")
	var inserted bool
	err = f.db.InTx(context.Background(), func(ctx context.Context) error {
		opts := jobs.UniqueByArgs(0)
		var err error
		if inserted, err = client.EnqueueReport(ctx, rawJob{kind: kind, args: args}, &opts); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	return !inserted
}

func (f *fixture) stagePublic(t *testing.T, uploader media.Uploader) (string, ids.AssetID) {
	t.Helper()
	return f.probe.StagePublic(t, f.db, uploader)
}

func (f *fixture) stageSecure(t *testing.T, uploader media.Uploader, data []byte) (string, ids.AssetID) {
	t.Helper()
	return f.probe.StageSecure(t, f.db, uploader, data)
}

func evidencePDF(name string) []byte { return sellerfixture.EvidencePDF(name) }

func (f *fixture) evidence(t *testing.T, uploader media.Uploader, names ...string) []string {
	t.Helper()
	tokens := make([]string, len(names))
	for i, name := range names {
		tokens[i], _ = f.stageSecure(t, uploader, evidencePDF(name))
	}
	return tokens
}

func (f *fixture) wantAsset(t *testing.T, assetID ids.AssetID, want string) {
	t.Helper()
	if got := f.assetState(t, assetID); got != want {
		t.Fatalf("資產 %s state=%s，預期 %s", assetID, got, want)
	}
}

func (f *fixture) markAssetDeleted(t *testing.T, ctx context.Context, id ids.AssetID) {
	t.Helper()
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.probe.MarkDeleted(ctx, []ids.AssetID{id}) }))
}

func (f *fixture) activeEvidenceAssets(t *testing.T, inquiryID ids.CaseInquiryID) int {
	t.Helper()
	return sellerfixture.ActiveEvidenceAssets(t, f.db, "SELECT asset_id FROM moderation.case_inquiry_reply_evidence WHERE inquiry_id = $1", inquiryID)
}

func (f *fixture) readSecureCalls() int { return f.probe.Reads() }

func (f *fixture) countRows(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	var n int64
	must(t, f.db.Conn(context.Background()).QueryRow(context.Background(), query, args...).Scan(&n))
	return n
}

func (f *fixture) buildModules(t *testing.T, mac *seal.MAC) {
	t.Helper()
	clock := func() time.Time { return f.now }
	f.seller, f.module = f.newModulesAt(t, mac, clock)
	f.sellerRd = seller.NewReader(f.db, clock, slog.New(slog.DiscardHandler))
}

func (f *fixture) newModulesAt(t *testing.T, mac *seal.MAC, clock func() time.Time) (*seller.Module, *Module) {
	t.Helper()
	d := f.db
	log := slog.New(slog.DiscardHandler)
	audit := adminaudit.New(d, clock)
	calendar := bizcalendar.New(d, audit)
	river := mustV[*jobs.Client](t)(jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler)))
	registry, err := sellerfixture.NewRegistry()
	must(t, err)
	buyers := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}), DB: d, Events: f.bus, Media: f.probe.Module, Jobs: river, Now: clock, Logger: log})
	f.buyer = buyers
	sellers := seller.New(seller.Deps{NewID: uuid.NewV7,
		Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}),
		DB:           d, Events: f.bus, Jobs: river, Identity: f.identity, Media: f.probe.Module, Buyer: buyers, KYCMAC: mac, Payment: f.payments, Registry: registry,
		Now: clock, Logger: log, Audit: audit,
	})
	return sellers, newModule(ports{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: clock}),
		Parties: retention.PartyAccounts{Buyers: partyfixture.Each(func(_ context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
			return idfixture.Account(idfixture.Number(buyerID.UUID()) + 900000), nil
		}, nil).Buyers, Stores: partyfixture.DB(d).Stores},
		DB: d, Events: f.bus, Jobs: jobsfixture.Transactional{Queue: river}, Seller: sellers, Buyer: buyers, NewID: uuid.NewV7, Now: clock, Logger: log,
		Identity: f.identity, Media: f.probe, Payment: f.payments, Calendar: calendar, ContentMatch: f.matcher, Audit: audit,
	}, f.content, orderRecorder{})
}

func (f *fixture) assertCurrentValuesMatchHistory(t *testing.T) {
	t.Helper()
	if n := f.countRows(t, `SELECT count(*) FROM moderation.measures m LEFT JOIN moderation.measure_revisions r ON r.measure_id = m.id AND r.revision = m.current_revision
		WHERE r.measure_id IS NULL OR r.statement <> m.statement OR r.ends_at IS DISTINCT FROM m.ends_at`); n != 0 {
		t.Errorf("%d 筆措施的目前值與 current_revision 那一版的快照不同", n)
	}
	if n := f.countRows(t, `SELECT count(*) FROM moderation.measures m WHERE m.current_revision <> (SELECT count(*) FROM moderation.measure_revisions r WHERE r.measure_id = m.id)
		OR m.current_revision <> (SELECT max(revision) FROM moderation.measure_revisions r WHERE r.measure_id = m.id)`); n != 0 {
		t.Errorf("%d 筆措施的 current_revision 不是歷史的版本數與最大版本", n)
	}
}
