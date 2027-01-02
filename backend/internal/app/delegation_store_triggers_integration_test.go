//go:build integration

package app

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

func TestNewDelegationEndsSessionsOfASuspendedOrClosedStore(t *testing.T) {
	for name, publish := range map[string]func(ctx context.Context, bus *events.Bus, storeID ids.StoreID) error{
		"StoreSuspended": func(ctx context.Context, bus *events.Bus, storeID ids.StoreID) error {
			return events.Publish(ctx, bus, seller.StoreSuspended{EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: storeID, AccountID: idfixture.Account(idfixture.Number(idfixture.OffsetStore(storeID, 100).UUID())), SuspensionID: uuid.NewV7()})
		},
		"StoreClosing": func(ctx context.Context, bus *events.Bus, storeID ids.StoreID) error {
			return events.Publish(ctx, bus, seller.StoreClosing{Reason: seller.ClosedByOwner, EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: storeID, StoreCode: idfixture.Number(storeID.UUID()) + 200, AccountID: idfixture.Account(idfixture.Number(idfixture.OffsetStore(storeID, 100).UUID()))})
		},
		"StoreClosed": func(ctx context.Context, bus *events.Bus, storeID ids.StoreID) error {
			return events.Publish(ctx, bus, seller.StoreClosed{EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: storeID, StoreCode: idfixture.Number(storeID.UUID()) + 200, AccountID: idfixture.Account(idfixture.Number(idfixture.OffsetStore(storeID, 100).UUID()))})
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			url := pg.NewURL(t)
			t.Setenv("DATABASE_URL", url)
			if err := run(ctx, []string{"migrate"}); err != nil {
				t.Fatalf("migrate：%v", err)
			}
			d, err := db.Open(ctx, db.Config{URL: url, MaxConns: 2})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(d.Close)
			var adminA, adminB ids.AdminID
			for i, dst := range []*ids.AdminID{&adminA, &adminB} {
				if err := d.Pool().QueryRow(ctx, `INSERT INTO identity.admins (id, access_subject, email) VALUES (uuidv7(), $1, $2) RETURNING id`,
					[]string{"sub-a", "sub-b"}[i], []string{"a@example.com", "b@example.com"}[i]).Scan(dst); err != nil {
					t.Fatal(err)
				}
			}
			session := func(admin ids.AdminID, storeID ids.StoreID, code string) ids.DelegationSessionID {
				var id ids.DelegationSessionID
				if err := d.Pool().QueryRow(ctx, `INSERT INTO delegation.delegated_operation_sessions (
					id, display_code, actor_admin_id, actor_display_name, target_store_id,
					target_seller_account_id, target_store_name, reason_code, case_reference, capabilities,
					issued_at, expires_at, last_active_at, status, create_request_id, create_correlation_id
				) VALUES (uuidv7(), $1, $2, 'ops', $3, '00000000-0000-7000-800a-000000000002', 'store',
					'SELLER_REQUEST', 'HK-2026-0001', ARRAY['POSTS_READ'],
					date_trunc('second', now()) - interval '5 minutes', date_trunc('second', now()) + interval '25 minutes',
					date_trunc('second', now()), 'ACTIVE', $1, $1) RETURNING id`, code, admin, storeID).Scan(&id); err != nil {
					t.Fatal(err)
				}
				return id
			}
			target, other := session(adminA, idfixture.Store(1), "OPS-0000000000011"), session(adminB, idfixture.Store(2), "OPS-0000000000012")

			bus := events.NewBus()
			log := newLogger("test")
			subscribeTriggeredDelegation(t, d, bus, log)
			if err := d.InTx(ctx, func(ctx context.Context) error { return publish(ctx, bus, idfixture.Store(1)) }); err != nil {
				t.Fatalf("publish：%v", err)
			}
			state := func(sessionID ids.DelegationSessionID) (ended bool, status string, expiryKept bool) {
				if err := d.Pool().QueryRow(ctx, `SELECT ended_at IS NOT NULL, status, expires_at = issued_at + interval '30 minutes' FROM delegation.delegated_operation_sessions WHERE id = $1`, sessionID).Scan(&ended, &status, &expiryKept); err != nil {
					t.Fatal(err)
				}
				return ended, status, expiryKept
			}
			if ended, status, kept := state(target); !ended || status != "ACTIVE" || !kept {
				t.Fatalf("該店的 session：ended=%v status=%s expiryKept=%v，預期已結束（不是撤銷）且到期時間不變（訂閱沒接上？）", ended, status, kept)
			}
			if ended, status, kept := state(other); ended || status != "ACTIVE" || !kept {
				t.Fatalf("別家店的 session 不受影響：ended=%v status=%s expiryKept=%v", ended, status, kept)
			}
		})
	}
}

func subscribeTriggeredDelegation(t *testing.T, d *db.DB, bus *events.Bus, log *slog.Logger) {
	t.Helper()
	r := testResources(t, d, bus)
	r.Logger = log
	subscribeDelegation(bus, assembly.New(r).Delegation)
}
