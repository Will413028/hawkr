//go:build integration

package delegation

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

type fixture struct {
	m          *Module
	identity   *identity.Module
	db         *db.DB
	bus        *events.Bus
	now        time.Time
	storeFn    func(id int64) (seller.Store, error)
	social     SocialSchedules
	jobs       *queue
	realSocial *social.Module
	catalog    *catalog.Module
	media      *sellerfixture.FakeMedia
	sellers    *seller.Reader
	nextID     int64
}

type noSchedules struct{ SocialSchedules }

func (noSchedules) CancelScheduledBy(context.Context, social.ScheduleKind, []string, social.CancelReason) ([]uuid.UUID, error) {
	return nil, nil
}

func (noSchedules) CancelDelegatedSchedulesOfStore(context.Context, int64, social.CancelReason) ([]uuid.UUID, error) {
	return nil, nil
}

type fakeSeller struct{ f *fixture }

func (s fakeSeller) Store(_ context.Context, id int64) (seller.Store, error) { return s.f.storeFn(id) }

func setup(t *testing.T) *fixture { return build(t, false) }

func build(t *testing.T, withSocial bool) *fixture {
	t.Helper()
	f := &fixture{now: time.Date(2026, 9, 27, 12, 0, 0, 0, time.UTC), storeFn: liveFn, social: noSchedules{}, jobs: &queue{}}
	modules := []migrate.Module{
		{Name: "identity", Dir: identity.Migrations()},
		{Name: "delegation", Dir: Migrations()},
		{Name: preservation.Schema, Dir: preservation.Migrations()},
	}
	if withSocial {
		modules = append(modules,
			sellerfixture.BuyerMigration(),
			migrate.Module{Name: "seller", Dir: seller.Migrations()},
			migrate.Module{Name: "social", Dir: social.Migrations()},
			migrate.Module{Name: "catalog", Dir: catalog.Migrations()},
		)
	}
	steps := []testdb.Step{testdb.Migrations(modules...)}
	if withSocial {
		steps = append([]testdb.Step{testdb.Jobs()}, steps...)
	}
	d := pg.NewDB(t, steps...)
	f.db = d
	f.bus = events.NewBus()
	f.identity = identity.New(identity.Deps{DB: d, Events: f.bus, Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if withSocial {
		f.media = sellerfixture.NewFakeMedia()
		f.media.Key = func(token string) string { return "post/" + token + ".jpg" }
		f.sellers = seller.NewReader(d, func() time.Time { return f.now })
		ports := social.PortsOf(social.Deps{DB: d, Events: f.bus, NewID: uuid.NewV7, Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
		ports.Parties, ports.Media, ports.Fingerprints, ports.Jobs = partyfixture.DB(d), f.media, f.media, &queue{}
		ports.Stores, ports.StoreBlocks = f.sellers, noStoreBlocks{}
		ports.HasOpenMatchReview = func(context.Context, uuid.UUID) (bool, error) { return false, nil }
		f.realSocial = social.NewWithPorts(ports)
		f.social = f.realSocial
		f.catalog = catalog.NewWithPorts(withScreenStubs(catalog.Ports{StoreAccounts: partyfixture.DB(d).Stores, DB: d, NewID: uuid.NewV7, Now: func() time.Time { return f.now }, Media: f.media, Events: f.bus, Restock: noRestock{}, Jobs: &queue{}, HasActiveMeasure: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, HasOpenMatchReview: func(context.Context, uuid.UUID) (bool, error) { return false, nil }, ShippingFeeConfigured: func(context.Context, int64) (bool, error) { return true, nil }}))
	}
	f.m = f.newDelegation()
	events.Subscribe(f.bus, f.m.OnAdminRoleRevoked)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostPublished)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostCreated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostUpdated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostUnpublished)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostScheduled)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostPublishRepeated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostUnpublishRepeated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostUnscheduled)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostUnscheduleRepeated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnPostDeleted)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductCreated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductUpdated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductPublished)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductUnpublished)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductPublishRepeated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductUnpublishRepeated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductsUnpublished)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductDrafted)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductDraftRepeated)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductDeleted)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductStockAdjusted)
	events.SubscribeNamed(f.bus, delegatedactor.AuditHandler, f.m.OnProductStockSet)
	events.Subscribe(f.bus, f.m.OnStoreSuspended)
	events.Subscribe(f.bus, f.m.OnStoreClosed)
	return f
}

func (f *fixture) deps() Ports {
	parties := partyfixture.DB(f.db)
	if f.realSocial == nil {
		parties = partyfixture.Each(noBuyerAccount, func(_ context.Context, storeID int64) (int64, error) { return -storeID, nil })
	}
	ports := PortsOf(Deps{DB: f.db, Events: f.bus, Identity: f.identity,
		NewID: uuid.NewV7, Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	ports.StoreAccounts, ports.Seller, ports.Social, ports.Jobs = parties.Stores, fakeSeller{f}, f.social, f.jobs
	return ports
}

func (f *fixture) newDelegation() *Module { return NewWithPorts(f.deps()) }

func (f *fixture) admin(t *testing.T, email string) int64 {
	t.Helper()
	var id int64
	err := f.db.Pool().QueryRow(context.Background(), `INSERT INTO identity.admins (access_subject, email) VALUES ($1, $2) RETURNING id`, uuid.NewV7().String(), email).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) grantOwner(t *testing.T, id int64) {
	t.Helper()
	_, err := f.identity.GrantAdminRole(context.Background(), identity.AdminRoleChangeInput{
		AdminID: id, Role: adminperm.RoleOwner, Reason: "測試的管理員", Source: identity.AdminRoleSourceCLI,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) deleteAdmin(t *testing.T, id int64) {
	t.Helper()
	ctx := context.Background()
	for _, q := range []string{
		`DELETE FROM identity.admin_role_events WHERE admin_id = $1`,
		`DELETE FROM identity.admin_roles WHERE admin_id = $1`,
		`DELETE FROM identity.admins WHERE id = $1`,
	} {
		if _, err := f.db.Pool().Exec(ctx, q, id); err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Pool().QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func ptr[T any](value T) *T { return &value }

type queue struct {
	mu   sync.Mutex
	args []river.JobArgs
	opts []*river.InsertOpts
	err  error
}

func (q *queue) Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	if _, ok := db.TxFrom(ctx); !ok {
		return errors.New("enqueue outside transaction")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.err != nil {
		return q.err
	}
	q.args, q.opts = append(q.args, args), append(q.opts, opts)
	return nil
}

func (q *queue) scheduled() []PublishScheduledArgs {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []PublishScheduledArgs
	for _, a := range q.args {
		if j, ok := a.(PublishScheduledArgs); ok {
			out = append(out, j)
		}
	}
	return out
}

func (q *queue) optsOf(scheduleID uuid.UUID) *river.InsertOpts {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, a := range q.args {
		if j, ok := a.(PublishScheduledArgs); ok && j.ScheduleID == scheduleID {
			return q.opts[i]
		}
	}
	return nil
}

type noStoreBlocks struct{}

func (noStoreBlocks) StoreBlocksBuyer(context.Context, int64, int64) (bool, error) { return false, nil }

func (noSchedules) PendingSchedulerRefs(context.Context, social.ScheduleKind) ([]string, error) {
	return nil, nil
}

type noRestock struct{}

func (noRestock) NotifyRestocked(context.Context, catalog.RestockedSKU) error { return nil }

func (noRestock) PurgeSKUSubscriptions(context.Context, []uuid.UUID) error {
	return nil
}
func (noRestock) SubscribedSKUs(context.Context, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}

func noBuyerAccount(_ context.Context, buyerID int64) (int64, error) {
	return 0, fmt.Errorf("delegation 不查買家帳號，卻查了 %d", buyerID)
}
