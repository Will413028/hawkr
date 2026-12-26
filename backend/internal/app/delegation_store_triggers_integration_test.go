//go:build integration

package app

import (
	"context"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
)

func TestNewDelegationEndsSessionsOfASuspendedOrClosedStore(t *testing.T) {
	for name, publish := range map[string]func(ctx context.Context, bus *events.Bus, storeID int64) error{
		"StoreSuspended": func(ctx context.Context, bus *events.Bus, storeID int64) error {
			return events.Publish(ctx, bus, seller.StoreSuspended{EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: storeID, AccountID: storeID + 100, SuspensionID: uuid.NewV7()})
		},
		"StoreClosing": func(ctx context.Context, bus *events.Bus, storeID int64) error {
			return events.Publish(ctx, bus, seller.StoreClosing{Reason: seller.ClosedByOwner, EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: storeID, StoreCode: storeID + 200, AccountID: storeID + 100})
		},
		"StoreClosed": func(ctx context.Context, bus *events.Bus, storeID int64) error {
			return events.Publish(ctx, bus, seller.StoreClosed{EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: storeID, StoreCode: storeID + 200, AccountID: storeID + 100})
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
			var adminA, adminB int64
			for i, dst := range []*int64{&adminA, &adminB} {
				if err := d.Pool().QueryRow(ctx, `INSERT INTO identity.admins (access_subject, email) VALUES ($1, $2) RETURNING id`,
					[]string{"sub-a", "sub-b"}[i], []string{"a@example.com", "b@example.com"}[i]).Scan(dst); err != nil {
					t.Fatal(err)
				}
			}
			session := func(admin, storeID int64, code string) uuid.UUID {
				var id uuid.UUID
				if err := d.Pool().QueryRow(ctx, `INSERT INTO delegation.delegated_operation_sessions (
					id, display_code, actor_admin_id, actor_display_name, target_store_id,
					target_seller_account_id, target_store_name, reason_code, case_reference, capabilities,
					issued_at, expires_at, last_active_at, status, create_request_id, create_correlation_id
				) VALUES (uuidv7(), $1, $2, 'ops', $3, 2, 'store',
					'SELLER_REQUEST', 'HK-2026-0001', ARRAY['POSTS_READ'],
					date_trunc('second', now()) - interval '5 minutes', date_trunc('second', now()) + interval '25 minutes',
					date_trunc('second', now()), 'ACTIVE', $1, $1) RETURNING id`, code, admin, storeID).Scan(&id); err != nil {
					t.Fatal(err)
				}
				return id
			}
			target, other := session(adminA, 1, "OPS-0000000000011"), session(adminB, 2, "OPS-0000000000012")

			bus := events.NewBus()
			log := newLogger()
			id := identity.New(identity.Deps{Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: time.Now, Logger: log})
			subscribeTriggeredDelegation(t, d, bus, id, log)
			if err := d.InTx(ctx, func(ctx context.Context) error { return publish(ctx, bus, 1) }); err != nil {
				t.Fatalf("publish：%v", err)
			}
			state := func(sessionID uuid.UUID) (ended bool, status string, expiryKept bool) {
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

func subscribeTriggeredDelegation(t *testing.T, d *db.DB, bus *events.Bus, id *identity.Module, log *slog.Logger) {
	t.Helper()
	jc, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	soc := social.New(social.Deps{
		DB: d, Events: bus, Media: &media.Module{}, ContentMatch: &contentmatch.Module{}, Jobs: jc,
		Buyers: &buyer.Module{}, Sellers: &seller.Module{}, Catalog: &catalog.Module{}, NewID: uuid.NewV7, Now: time.Now, Logger: log,
	})
	subscribeDelegation(bus, newDelegation(bus, delegation.Deps{
		DB: d, Identity: id, Seller: seller.NewReader(d, time.Now), Social: soc, Jobs: jc, NewID: uuid.NewV7, Now: time.Now, Logger: log,
	}))
}
