package session

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/adminperm"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type grantRow struct{ granted []string }

func (r grantRow) Scan(dest ...any) error {
	for _, d := range dest {
		if caps, ok := d.(*[]string); ok {
			*caps = r.granted
		}
	}
	return nil
}

type grantDB struct{ granted []string }

func (grantDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (grantDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (d grantDB) QueryRow(context.Context, string, ...any) pgx.Row { return grantRow(d) }

type roleSource struct {
	allows bool
	err    error
	asked  []adminperm.Permission
	admins []ids.AdminID
}

func (r *roleSource) allow(_ context.Context, adminID ids.AdminID, perm adminperm.Permission) (bool, error) {
	r.admins, r.asked = append(r.admins, adminID), append(r.asked, perm)
	return r.allows, r.err
}

var heldForShipping = []model.Capability{model.CapabilityOrdersRead, model.CapabilityOrdersFulfill}

func effectiveFor(t *testing.T, roles *roleSource, granted ...string) ([]model.Capability, error) {
	t.Helper()
	m := New(Deps{Logger: slog.New(slog.DiscardHandler), RoleAllows: roles.allow})
	return m.effectiveCapabilities(t.Context(), store.New(grantDB{granted}), idfixture.Admin(42), idfixture.Store(5), heldForShipping, time.Now())
}

func TestFulfilmentNeedsBothTheStoreGrantAndTheAdminRole(t *testing.T) {
	both := []string{"ORDERS_READ", "ORDERS_FULFILL"}

	roles := &roleSource{allows: true}
	got, err := effectiveFor(t, roles, both...)
	if err != nil || !slices.Equal(got, heldForShipping) {
		t.Fatalf("role and grant = %v, %v", got, err)
	}
	if !slices.Equal(roles.asked, []adminperm.Permission{adminperm.DelegationOrdersFulfill}) || !slices.Equal(roles.admins, []ids.AdminID{idfixture.Admin(42)}) {
		t.Fatalf("asked %v for admins %v", roles.asked, roles.admins)
	}

	got, err = effectiveFor(t, &roleSource{}, both...)
	if err != nil || !slices.Equal(got, []model.Capability{model.CapabilityOrdersRead}) {
		t.Fatalf("role lacks the permission = %v, %v", got, err)
	}

	got, err = effectiveFor(t, &roleSource{allows: true}, "ORDERS_READ")
	if err != nil || !slices.Equal(got, []model.Capability{model.CapabilityOrdersRead}) {
		t.Fatalf("store did not grant it = %v, %v", got, err)
	}
}

func TestCapabilitiesWithoutARolePermissionNeverAskTheRoleSource(t *testing.T) {
	roles := &roleSource{}
	got, err := effectiveFor(t, roles, "ORDERS_READ")
	if err != nil || !slices.Equal(got, []model.Capability{model.CapabilityOrdersRead}) || len(roles.asked) != 0 {
		t.Fatalf("got %v, %v, asked %v", got, err, roles.asked)
	}
}

func TestAFailingRoleSourceIsAnErrorNotAGrant(t *testing.T) {
	boom := errors.New("boom")
	got, err := effectiveFor(t, &roleSource{allows: true, err: boom}, "ORDERS_FULFILL")
	if !errors.Is(err, boom) || got != nil {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestCancellationNeedsBothTheStoreGrantAndTheAdminRole(t *testing.T) {
	held := []model.Capability{model.CapabilityOrdersRead, model.CapabilityOrdersRefund}
	effective := func(roles *roleSource, granted ...string) []model.Capability {
		m := New(Deps{Logger: slog.New(slog.DiscardHandler), RoleAllows: roles.allow})
		got, err := m.effectiveCapabilities(t.Context(), store.New(grantDB{granted}), idfixture.Admin(42), idfixture.Store(5), held, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	both := []string{"ORDERS_READ", "ORDERS_REFUND"}
	roles := &roleSource{allows: true}
	if got := effective(roles, both...); !slices.Equal(got, held) {
		t.Fatalf("role and grant = %v", got)
	}
	if !slices.Equal(roles.asked, []adminperm.Permission{adminperm.DelegationOrdersRefund}) {
		t.Fatalf("asked %v", roles.asked)
	}
	if got := effective(&roleSource{}, both...); !slices.Equal(got, held[:1]) {
		t.Fatalf("role lacks the permission = %v", got)
	}
	if got := effective(&roleSource{allows: true}, "ORDERS_READ"); !slices.Equal(got, held[:1]) {
		t.Fatalf("store did not grant it = %v", got)
	}
}
