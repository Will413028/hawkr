//go:build integration

package delegation

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestAuditRetentionKeepsRowsOfAHeldStoreOrSellerUntilReleased(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	admin := f.delegationAdmin(t, "ops@hawkr.example", true)
	f.grant(t, admin, testStore)
	s := f.start(t, startInput(admin, testStore, "ik-held"))
	var account = idfixture.Account(4242)
	old := f.now.Add(-800 * 24 * time.Hour)
	insert := func(request string, seller ids.AccountID) {
		t.Helper()
		if _, err := f.db.Pool().Exec(ctx, `INSERT INTO delegation.admin_operation_audit_logs
			(id, session_id, actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
			 origin, capability, action, resource_type, result, request_id, correlation_id, risk_level, created_at)
			VALUES (gen_random_uuid(), $1::uuid, '00000000-0000-7000-8000-000000000001', 'x', $2, $3, 'x', 'INTERACTIVE', 'PRODUCTS_WRITE', 'PRODUCT_BATCH_UNPUBLISH', 'PRODUCT',
			       'SUCCEEDED', $4, 'c', 'LOW', $5)`, s.Session.ID, testStore, seller, request, old); err != nil {
			t.Fatal(err)
		}
	}
	remaining := func(request string) int {
		t.Helper()
		var n int
		if err := f.db.Pool().QueryRow(ctx, `SELECT count(*) FROM delegation.admin_operation_audit_logs WHERE request_id = $1`, request).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	for name, subject := range map[string]preservation.Subject{
		"store":  {Kind: preservation.SubjectStore, ID: testStore.UUID()},
		"seller": preservation.Account(account),
	} {
		insert(name, account)
		insert(name+"-other", idfixture.OffsetAccount(account, 1))
		holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
		if err := f.db.InTx(ctx, func(ctx context.Context) error {
			return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.m.PurgeExpiredAuditLogs(ctx); err != nil {
			t.Fatal(err)
		}
		wantOther := 0
		if subject.Kind == preservation.SubjectStore {
			wantOther = 1
		}
		if remaining(name) != 1 || remaining(name+"-other") != wantOther {
			t.Errorf("%s held: held rows %d, other rows %d", name, remaining(name), remaining(name+"-other"))
		}
		owner := preservation.OwnerIdentity
		if subject.Kind == preservation.SubjectStore {
			owner = preservation.OwnerSeller
		}
		if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, owner, holder) }); err != nil {
			t.Fatal(err)
		}
		if _, err := f.m.PurgeExpiredAuditLogs(ctx); err != nil {
			t.Fatal(err)
		}
		if remaining(name) != 0 || remaining(name+"-other") != 0 {
			t.Errorf("%s released: rows remain", name)
		}
	}
}
