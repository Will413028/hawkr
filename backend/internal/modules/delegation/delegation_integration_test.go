//go:build integration

package delegation

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	stdimage "image"
	"image/png"
	"log/slog"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/testkit/delegationfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/delegatedactor"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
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
	storeFn    func(id ids.StoreID) (seller.Store, error)
	social     SocialSchedules
	jobs       *queue
	realSocial *social.Module
	catalog    *catalog.Module
	media      *sellerfixture.Media
	sellers    *seller.Reader
	nextID     int64
}

type noSchedules struct{ SocialSchedules }

func (noSchedules) CancelScheduledBy(context.Context, social.ScheduleKind, []string, social.CancelReason) ([]uuid.UUID, error) {
	return nil, nil
}

func (noSchedules) CancelDelegatedSchedulesOfStore(context.Context, ids.StoreID, social.CancelReason) ([]uuid.UUID, error) {
	return nil, nil
}

type fakeSeller struct{ f *fixture }

func (s fakeSeller) Store(_ context.Context, id ids.StoreID) (seller.Store, error) {
	return s.f.storeFn(id)
}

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
			sellerfixture.MediaMigration(),
			sellerfixture.PaymentMigration(),
			delegationfixture.ContentMatchMigration(),
			migrate.Module{Name: "seller", Dir: seller.Migrations()},
			migrate.Module{Name: "social", Dir: social.Migrations()},
			migrate.Module{Name: "catalog", Dir: catalog.Migrations()},
			delegationfixture.ShippingMigration(),
		)
	}
	steps := []testdb.Step{testdb.Migrations(modules...)}
	if withSocial {
		steps = append([]testdb.Step{testdb.Jobs()}, steps...)
	}
	d := pg.NewDB(t, steps...)
	f.db = d
	f.bus = events.NewBus()
	f.identity = identity.New(identity.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return f.now }}), Jobs: jobs.NewDiscard(), DB: d, Events: f.bus, Now: func() time.Time { return f.now }, Logger: slog.New(slog.DiscardHandler)})
	if withSocial {
		log := slog.New(slog.DiscardHandler)
		clock := func() time.Time { return f.now }
		jc, err := jobs.NewInsertOnly(d, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		objects := sellerfixture.NewMemoryStore()
		if f.media, err = sellerfixture.NewMedia(d, jc, objects, clock, log); err != nil {
			t.Fatal(err)
		}
		kit, err := delegationfixture.New(delegationfixture.Config{
			DB: d, Events: f.bus, Jobs: jc, Objects: objects, KYCMAC: sealtest.MAC(t), Now: clock, Logger: log,
		})
		if err != nil {
			t.Fatal(err)
		}
		f.sellers, f.realSocial, f.catalog = kit.SellerReader, kit.Social, kit.Catalog
		f.social = f.realSocial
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

func (f *fixture) deps() ports {
	parties := partyfixture.DB(f.db)
	if f.realSocial == nil {
		parties = partyfixture.Each(noBuyerAccount, func(_ context.Context, storeID ids.StoreID) (ids.AccountID, error) {
			return idfixture.Account(idfixture.Number(storeID.UUID()) + 900000), nil
		})
	}
	ports := portsOf(Deps{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), DB: f.db, Events: f.bus, Identity: f.identity,
		NewID: uuid.NewV7, Now: func() time.Time { return f.now }, Logger: slog.New(slog.DiscardHandler)})
	ports.StoreAccounts, ports.Seller, ports.Social, ports.Jobs = parties.Stores, fakeSeller{f}, f.social, f.jobs
	return ports
}

func (f *fixture) newDelegation() *Module { return newModule(f.deps()) }

func (f *fixture) admin(t *testing.T, email string) ids.AdminID {
	t.Helper()
	var id ids.AdminID
	err := f.db.Pool().QueryRow(context.Background(), `INSERT INTO identity.admins (id, access_subject, email) VALUES (uuidv7(), $1, $2) RETURNING id`, uuid.NewV7().String(), email).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) grantOwner(t *testing.T, id ids.AdminID) {
	t.Helper()
	_, err := f.identity.GrantAdminRole(context.Background(), identity.AdminRoleChangeInput{
		AdminID: id, Role: adminperm.RoleOwner, Reason: "測試的管理員", Source: identity.AdminRoleSourceCLI,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) deleteAdmin(t *testing.T, id ids.AdminID) {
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

func (noSchedules) PendingSchedulerRefs(context.Context, social.ScheduleKind) ([]string, error) {
	return nil, nil
}

func noBuyerAccount(_ context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	return ids.AccountID{}, fmt.Errorf("delegation 不查買家帳號，卻查了 %s", buyerID)
}

func (f *fixture) stage(t *testing.T, uploader sellerfixture.Uploader) string {
	t.Helper()
	var image bytes.Buffer
	if err := png.Encode(&image, stdimage.NewRGBA(stdimage.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	staged, err := f.media.PutPublic(context.Background(), uploader, &image)
	if err != nil {
		t.Fatal(err)
	}
	return staged.Token
}

func (f *fixture) postToken(t *testing.T, storeID ids.StoreID) string {
	t.Helper()
	st, err := f.sellers.Store(context.Background(), storeID)
	if err != nil {
		t.Fatal(err)
	}
	return f.stage(t, sellerfixture.Uploader{AccountID: st.AccountID})
}
