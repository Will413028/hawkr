//go:build integration

package ordering

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering/internal/orderno"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func setup(t *testing.T) *db.DB {
	t.Helper()
	return pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "ordering", Dir: Migrations()}))
}

func setupWithCalendar(t *testing.T) (*db.DB, *bizcalendar.Store) {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
		migrate.Module{Name: bizcalendar.Schema, Dir: bizcalendar.Migrations()},
		migrate.Module{Name: "ordering", Dir: Migrations()},
	))
	audit := adminaudit.New(d, func() time.Time { return time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) })
	return d, bizcalendar.New(d, audit)
}

func mustUUID(t *testing.T) uuid.UUID {
	t.Helper()
	return uuid.NewV7()
}

func insertCheckout(t *testing.T, ctx context.Context, conn db.DBTX, buyerID uuid.UUID, key string) uuid.UUID {
	t.Helper()
	id := mustUUID(t)
	h := sha256.Sum256([]byte(key))
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if _, err := conn.Exec(ctx,
		`INSERT INTO ordering.checkouts (id, buyer_id, idempotency_key, request_hash, created_at) VALUES ($1, $2, $3, $4, $5)`,
		id, buyerID, key, h[:], now,
	); err != nil {
		t.Fatalf("insert checkout: %v", err)
	}
	return id
}

func insertCatalogOrder(ctx context.Context, conn db.DBTX, id, checkoutID uuid.UUID, orderNo string) error {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, err := conn.Exec(ctx, `
		INSERT INTO ordering.orders (
			id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
			status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount,
			receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
			shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
			placed_at, payment_due_at
		) VALUES (
			$1, 'CATALOG', $2, NULL, $3, '00000000-0000-7000-800b-000000000065', '00000000-0000-7000-800c-0000000000c9',
			'PENDING_PAYMENT', 'TWD', 100, 60, 0, 160,
			'王小明', '0912345678', 'TW', '106', '63000', '63000030', '信義路 1 號',
			'opt-1', '宅配', false, 2,
			$4, $5
		)`,
		id, checkoutID, orderNo, now, now.Add(30*time.Minute),
	)
	return err
}

func assertPgCode(t *testing.T, err error, wantCode, wantConstraint string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected pg error %s (%s), got nil", wantCode, wantConstraint)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("expected *pgconn.PgError, got %T: %v", err, err)
	}
	if pgErr.Code != wantCode {
		t.Fatalf("pg code = %s, want %s (constraint %s, msg %s)", pgErr.Code, wantCode, pgErr.ConstraintName, pgErr.Message)
	}
	if wantConstraint != "" && pgErr.ConstraintName != wantConstraint {
		t.Fatalf("constraint = %q, want %q", pgErr.ConstraintName, wantConstraint)
	}
}

func TestInsertWithOrderNoRetriesCollisionInSavepoint(t *testing.T) {
	t.Parallel()
	d := setup(t)
	ctx := context.Background()
	cid1 := insertCheckout(t, ctx, d.Pool(), idfixture.Buyer(101), "idem-1")
	const colliding = "O111111111111"
	const fresh = "O222222222222"
	if err := insertCatalogOrder(ctx, d.Pool(), mustUUID(t), cid1, colliding); err != nil {
		t.Fatal(err)
	}

	cid2 := insertCheckout(t, ctx, d.Pool(), idfixture.Buyer(101), "idem-2")
	orderID2 := mustUUID(t)
	candidates := []string{colliding, fresh}
	idx := 0
	var gotOrderNo string
	err := d.InTx(ctx, func(ctx context.Context) error {
		var err error
		gotOrderNo, err = orderno.InsertWithOrderNo(ctx, d, orderno.DefaultMaxAttempts, func() (string, error) {
			c := candidates[idx]
			idx++
			return c, nil
		}, func(ctx context.Context, code string) error {
			return insertCatalogOrder(ctx, d.Conn(ctx), orderID2, cid2, code)
		})
		return err
	})
	if err != nil {
		t.Fatalf("InTx + InsertWithOrderNo error = %v", err)
	}
	if gotOrderNo != fresh {
		t.Fatalf("gotOrderNo = %q, want %q", gotOrderNo, fresh)
	}
	if idx != 2 {
		t.Fatalf("generator called %d times, want 2", idx)
	}
	for _, code := range []string{colliding, fresh} {
		var ok bool
		err := d.Pool().QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM ordering.orders WHERE order_no = $1)", code).Scan(&ok)
		if err != nil || !ok {
			t.Fatalf("order %q stored = %v, err = %v; want true", code, ok, err)
		}
	}
}

func TestSchemaConstraintsRejectInvalidAndMissingValues(t *testing.T) {
	t.Parallel()
	d := setup(t)
	ctx := context.Background()
	pool := d.Pool()
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	cid := insertCheckout(t, ctx, pool, idfixture.Buyer(101), "idem-constraints")
	orderID := mustUUID(t)
	if err := insertCatalogOrder(ctx, pool, orderID, cid, "O333333333333"); err != nil {
		t.Fatal(err)
	}

	t.Run("checkouts", func(t *testing.T) {
		badHash := []byte{1, 2, 3}
		_, err := pool.Exec(ctx, `INSERT INTO ordering.checkouts (id, buyer_id, idempotency_key, request_hash, created_at) VALUES ($1, '00000000-0000-7000-800b-000000000000', 'k', $2, $3)`, mustUUID(t), make([]byte, 32), now)
		assertPgCode(t, err, "23514", "checkouts_buyer_check")

		_, err = pool.Exec(ctx, `INSERT INTO ordering.checkouts (id, buyer_id, idempotency_key, request_hash, created_at) VALUES ($1, '00000000-0000-7000-800b-000000000065', 'k2', $2, $3)`, mustUUID(t), badHash, now)
		assertPgCode(t, err, "23514", "checkouts_request_hash_check")

		_, err = pool.Exec(ctx, `INSERT INTO ordering.checkouts (id, buyer_id, idempotency_key, request_hash, created_at) VALUES ($1, '00000000-0000-7000-800b-000000000065', 'idem-constraints', $2, $3)`, mustUUID(t), make([]byte, 32), now)
		assertPgCode(t, err, "23505", "checkouts_buyer_idempotency_key")
	})

	t.Run("orders", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO ordering.orders (
				id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
				status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount,
				receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
				shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
				placed_at, payment_due_at
			) VALUES (
				$1, 'CATALOG', NULL, NULL, 'O444444444444', '00000000-0000-7000-800b-000000000065', '00000000-0000-7000-800c-0000000000c9',
				'PENDING_PAYMENT', 'TWD', 100, 60, 0, 160,
				'王小明', '0912345678', 'TW', '106', '63000', '63000030', '信義路 1 號',
				'opt-1', '宅配', false, 2, $2, $3
			)`, mustUUID(t), now, now.Add(time.Minute))
		assertPgCode(t, err, "23514", "orders_source_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.orders (
				id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
				status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount,
				receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
				shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
				placed_at, payment_due_at
			) VALUES (
				$1, 'QUOTE', NULL, NULL, 'O444444444445', '00000000-0000-7000-800b-000000000065', '00000000-0000-7000-800c-0000000000c9',
				'PENDING_PAYMENT', 'TWD', 100, 60, 0, 160,
				'王小明', '0912345678', 'TW', '106', '63000', '63000030', '信義路 1 號',
				NULL, NULL, NULL, 2, $2, $3
			)`, mustUUID(t), now, now.Add(time.Minute))
		assertPgCode(t, err, "23514", "orders_source_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.orders (
				id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
				status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount,
				receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
				shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
				placed_at, payment_due_at
			) VALUES (
				$1, 'QUOTE', NULL, $2, 'O444444444446', '00000000-0000-7000-800b-000000000065', '00000000-0000-7000-800c-0000000000c9',
				'DELIVERED', 'TWD', 100, 60, 0, 160,
				'王小明', '0912345678', 'TW', '106', '63000', '63000030', '信義路 1 號',
				NULL, NULL, NULL, 2, $3, $4
			)`, mustUUID(t), mustUUID(t), now, now.Add(time.Minute))
		assertPgCode(t, err, "23514", "orders_status_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.orders (
				id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
				status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount,
				receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
				shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
				placed_at, payment_due_at
			) VALUES (
				$1, 'QUOTE', NULL, $2, 'O444444444447', '00000000-0000-7000-800b-000000000065', '00000000-0000-7000-800c-0000000000c9',
				'PENDING_PAYMENT', 'USD', 100, 60, 0, 160,
				'王小明', '0912345678', 'TW', '106', '63000', '63000030', '信義路 1 號',
				NULL, NULL, NULL, 2, $3, $4
			)`, mustUUID(t), mustUUID(t), now, now.Add(time.Minute))
		assertPgCode(t, err, "23514", "orders_currency_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.orders (
				id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
				status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount,
				receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
				shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
				placed_at, payment_due_at
			) VALUES (
				$1, 'QUOTE', NULL, $2, 'O444444444448', '00000000-0000-7000-800b-000000000065', '00000000-0000-7000-800c-0000000000c9',
				'PENDING_PAYMENT', 'TWD', 100, 60, 0, 160,
				'王小明', '0912345678', 'TW', '106', '63000', '64000010', '信義路 1 號',
				NULL, NULL, NULL, 2, $3, $4
			)`, mustUUID(t), mustUUID(t), now, now.Add(time.Minute))
		assertPgCode(t, err, "23514", "orders_tw_address_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.orders (
				id, source_kind, checkout_id, quote_acceptance_id, order_no, buyer_id, store_id,
				status, currency, items_subtotal, shipping_fee, discount_amount, payable_amount,
				receiver_name, receiver_phone, region_code, postal_code, administrative_area, locality, address_line1,
				shipping_option_handle, shipping_option_name, shipping_option_combined, handling_days,
				placed_at, payment_due_at
			) VALUES (
				$1, 'QUOTE', NULL, $2, 'O444444444449', '00000000-0000-7000-800b-000000000065', '00000000-0000-7000-800c-0000000000c9',
				'PENDING_PAYMENT', 'TWD', 100, 60, 0, 160,
				' 王小明', '0912345678', 'TW', '106', '63000', '63000030', '信義路 1 號',
				NULL, NULL, NULL, 2, $3, $4
			)`, mustUUID(t), mustUUID(t), now, now.Add(time.Minute))
		assertPgCode(t, err, "23514", "orders_receiver_name_check")
	})

	t.Run("order_shipping_profiles", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO ordering.order_shipping_profiles (
				id, order_id, profile_id, profile_version, zone_name, is_rest_of_world,
				option_id, option_name, rate_kind, fee, free_shipping_applied,
				handling_days, transit_days_min, transit_days_max
			) VALUES ($1, $2, uuidv7(), 1, '台灣本島', false, uuidv7(), '宅配', 'WEIGHT', 60, false, 2, 1, 3)`,
			mustUUID(t), orderID)
		assertPgCode(t, err, "23514", "order_shipping_profiles_rate_kind_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.order_shipping_profiles (
				id, order_id, profile_id, profile_version, zone_name, is_rest_of_world,
				option_id, option_name, rate_kind, fee, free_shipping_applied,
				handling_days, transit_days_min, transit_days_max
			) VALUES ($1, $2, uuidv7(), 1, '台灣本島', false, uuidv7(), '宅配', 'FLAT', 60, false, 2, 5, 3)`,
			mustUUID(t), orderID)
		assertPgCode(t, err, "23514", "order_shipping_profiles_days_check")

		for _, days := range [][2]int{{0, 3}, {1, 91}} {
			_, err = pool.Exec(ctx, `
				INSERT INTO ordering.order_shipping_profiles (
					id, order_id, profile_id, profile_version, zone_name, is_rest_of_world,
					option_id, option_name, rate_kind, fee, free_shipping_applied,
					handling_days, transit_days_min, transit_days_max
				) VALUES ($1, $2, uuidv7(), 1, '台灣本島', false, uuidv7(), '宅配', 'FLAT', 60, false, 2, $3, $4)`,
				mustUUID(t), orderID, days[0], days[1])
			assertPgCode(t, err, "23514", "order_shipping_profiles_days_check")
		}
	})

	t.Run("order_items", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO ordering.order_items (
				id, order_id, sku_id, product_id, product_title, sku_name, unit_price, quantity, unit, line_total
			) VALUES ($1, $2, $3, $4, '紅茶', '500g', 100, 0, 'PACK', 0)`,
			mustUUID(t), orderID, mustUUID(t), mustUUID(t))
		assertPgCode(t, err, "23514", "order_items_quantity_check")
	})

	t.Run("shipments", func(t *testing.T) {
		_, err := pool.Exec(ctx, `INSERT INTO ordering.shipments (id, order_id, carrier_code, tracking_no, shipped_at) VALUES ($1, $2, '', 'TRK1', $3)`, mustUUID(t), orderID, now)
		assertPgCode(t, err, "23514", "shipments_carrier_check")

		_, err = pool.Exec(ctx, `INSERT INTO ordering.shipments (id, order_id, carrier_code, tracking_no, shipped_at) VALUES ($1, $2, 'FEDEX', 'TRK1', $3)`, mustUUID(t), orderID, now)
		assertPgCode(t, err, "23514", "shipments_carrier_check")

		_, err = pool.Exec(ctx, `INSERT INTO ordering.shipments (id, order_id, carrier_code, tracking_no, shipped_at) VALUES ($1, $2, 'OTHER', 'TRK1', $3)`, mustUUID(t), orderID, now)
		assertPgCode(t, err, "23514", "shipments_carrier_name_check")

		_, err = pool.Exec(ctx, `INSERT INTO ordering.shipments (id, order_id, carrier_code, carrier_name, tracking_no, shipped_at) VALUES ($1, $2, 'BLACK_CAT', '黑貓', 'TRK1', $3)`, mustUUID(t), orderID, now)
		assertPgCode(t, err, "23514", "shipments_carrier_name_check")
	})

	t.Run("cancellations", func(t *testing.T) {
		_, err := pool.Exec(ctx, `INSERT INTO ordering.cancellations (id, order_id, role, reason_code, created_at) VALUES ($1, $2, 'SELLER', NULL, $3)`, mustUUID(t), orderID, now)
		assertPgCode(t, err, "23514", "cancellations_seller_reason_check")

		_, err = pool.Exec(ctx, `INSERT INTO ordering.cancellations (id, order_id, role, reason_code, created_at) VALUES ($1, $2, 'ADMIN', 'OTHER', $3)`, mustUUID(t), orderID, now)
		assertPgCode(t, err, "23514", "cancellations_role_check")

		if _, err := pool.Exec(ctx, `INSERT INTO ordering.cancellations (id, order_id, role, reason_code, created_at) VALUES ($1, $2, 'BUYER', NULL, $3)`, mustUUID(t), orderID, now); err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `INSERT INTO ordering.cancellations (id, order_id, role, reason_code, created_at) VALUES ($1, $2, 'SYSTEM', 'TIMEOUT', $3)`, mustUUID(t), orderID, now)
		assertPgCode(t, err, "23505", "cancellations_order_key")
	})

	retID := mustUUID(t)
	t.Run("return_requests", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, reject_reason)
			VALUES ($1, $2, gen_random_uuid(), 'REJECTED', 'DEFECTIVE', $3, $4, NULL)`,
			mustUUID(t), orderID, now, now.Add(72*time.Hour))
		assertPgCode(t, err, "23514", "return_requests_rejected_reason_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at)
			VALUES ($1, $2, gen_random_uuid(), 'REQUESTED', 'UNKNOWN_REASON', $3, $4)`,
			mustUUID(t), orderID, now, now.Add(72*time.Hour))
		assertPgCode(t, err, "23514", "return_requests_reason_code_check")

		if _, err := pool.Exec(ctx, `
			INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at)
			VALUES ($1, $2, gen_random_uuid(), 'REQUESTED', 'DEFECTIVE', $3, $4)`,
			retID, orderID, now, now.Add(72*time.Hour)); err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at, return_address_line1, return_shipping_payer, return_carrier_code, return_tracking_no)
			VALUES ($1, $2, gen_random_uuid(), 'APPROVED', 'WRONG_ITEM', $3, $4, '信義路 2 號', 'SELLER', 'BLACK_CAT', 'R-1')`,
			mustUUID(t), orderID, now, now.Add(72*time.Hour))
		assertPgCode(t, err, "23505", "return_requests_open_order")

		_, err = pool.Exec(ctx, `UPDATE ordering.return_requests SET status = 'APPROVED', return_address_line1 = '信義路 2 號', return_shipping_payer = 'SELLER' WHERE id = $1`, retID)
		assertPgCode(t, err, "23514", "return_requests_seller_paid_shipment_check")
		insertLabel := `INSERT INTO ordering.after_sale_evidence (id, return_request_id, asset_id, role) VALUES ($1, $2, $3, 'RETURN_LABEL')`
		if _, err := pool.Exec(ctx, insertLabel, mustUUID(t), retID, mustUUID(t)); err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, insertLabel, mustUUID(t), retID, mustUUID(t))
		assertPgCode(t, err, "23505", "after_sale_evidence_return_label")

		if _, err := pool.Exec(ctx, `UPDATE ordering.return_requests SET status = 'REJECTED', reject_reason = '不符合條件', responded_at = $2, closed_at = $2 WHERE id = $1`, retID, now); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO ordering.return_requests (id, order_id, request_id, status, reason_code, requested_at, respond_due_at)
			VALUES ($1, $2, gen_random_uuid(), 'REQUESTED', 'NOT_AS_DESCRIBED', $3, $4)`,
			mustUUID(t), orderID, now, now.Add(72*time.Hour)); err != nil {
			t.Fatalf("expected re-application after REJECTED to succeed: %v", err)
		}
	})

	nrID := mustUUID(t)
	t.Run("not_received_reports", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, reported_at, respond_due_at, reject_reason)
			VALUES ($1, $2, gen_random_uuid(), 'REJECTED', $3, $4, NULL)`,
			mustUUID(t), orderID, now, now.Add(72*time.Hour))
		assertPgCode(t, err, "23514", "not_received_reports_rejected_reason_check")

		if _, err := pool.Exec(ctx, `
			INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, reported_at, respond_due_at)
			VALUES ($1, $2, gen_random_uuid(), 'REPORTED', $3, $4)`,
			nrID, orderID, now, now.Add(72*time.Hour)); err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.not_received_reports (id, order_id, request_id, status, reported_at, respond_due_at)
			VALUES ($1, $2, gen_random_uuid(), 'REPORTED', $3, $4)`,
			mustUUID(t), orderID, now, now.Add(72*time.Hour))
		assertPgCode(t, err, "23505", "not_received_reports_open_order")
	})

	t.Run("after_sale_evidence", func(t *testing.T) {
		_, err := pool.Exec(ctx, `
			INSERT INTO ordering.after_sale_evidence (id, return_request_id, not_received_report_id, asset_id, role)
			VALUES ($1, NULL, NULL, $2, 'BUYER_CLAIM')`,
			mustUUID(t), mustUUID(t))
		assertPgCode(t, err, "23514", "after_sale_evidence_target_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.after_sale_evidence (id, return_request_id, not_received_report_id, asset_id, role)
			VALUES ($1, $2, $3, $4, 'BUYER_CLAIM')`,
			mustUUID(t), retID, nrID, mustUUID(t))
		assertPgCode(t, err, "23514", "after_sale_evidence_target_check")

		_, err = pool.Exec(ctx, `
			INSERT INTO ordering.after_sale_evidence (id, return_request_id, not_received_report_id, asset_id, role)
			VALUES ($1, $2, NULL, $3, 'ADMIN_NOTE')`,
			mustUUID(t), retID, mustUUID(t))
		assertPgCode(t, err, "23514", "after_sale_evidence_role_check")
	})
}

type logEntry struct {
	level slog.Level
	msg   string
}

type logCapture struct {
	mu      sync.Mutex
	entries []logEntry
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }

func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = append(c.entries, logEntry{level: r.Level, msg: r.Message})
	return nil
}

func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler { return c }

func (c *logCapture) WithGroup(string) slog.Handler { return c }

func (c *logCapture) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *logCapture) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = nil
}

func yearCSV(year int) string {
	var b strings.Builder
	b.WriteString("西元日期,星期,是否放假,備註\n")
	for d := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC); d.Year() == year; d = d.AddDate(0, 0, 1) {
		flag := "0"
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			flag = "2"
		}
		fmt.Fprintf(&b, "%s,一,%s,\n", d.Format("20060102"), flag)
	}
	return b.String()
}

func TestCalendarCoverageCheckIntegration(t *testing.T) {
	t.Parallel()
	d, cal := setupWithCalendar(t)
	ctx := context.Background()
	actor := adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "test"}
	if _, err := cal.Import(ctx, actor, 2026, yearCSV(2026)); err != nil {
		t.Fatal(err)
	}

	capLog := &logCapture{}
	m := newModule(ports{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: func() time.Time { return time.Date(2026, time.December, 1, 1, 0, 0, 0, time.UTC) }}),
		Parties:      partyfixture.DB(d),
		DB:           d,
		Jobs:         stubJobs{},
		Calendar:     cal,
		Buyers:       stubBuyers{},
		Stores:       stubStores{},
		Shipping:     stubStores{},
		Catalog:      stubCatalog{},
		Cart:         stubCart{},
		Coupon:       stubCoupon{},
		Payments:     stubPayments{},
		Media:        mediatest.NewFake(),
		Events:       events.NewBus(),
		NewID:        uuid.NewV7,
		Now:          func() time.Time { return time.Date(2026, time.December, 1, 1, 0, 0, 0, time.UTC) },
		Logger:       slog.New(capLog),
	})

	if err := m.CheckCalendarCoverage(ctx); err != nil {
		t.Fatalf("CheckCalendarCoverage() error = %v", err)
	}
	if capLog.count() != 1 || capLog.entries[0].level != slog.LevelError || !strings.Contains(capLog.entries[0].msg, "ordering.calendar_next_year_missing") {
		t.Fatalf("unexpected log entries when 2027 missing: %+v", capLog.entries)
	}

	if _, err := cal.Import(ctx, actor, 2027, yearCSV(2027)); err != nil {
		t.Fatal(err)
	}
	capLog.reset()
	if err := m.CheckCalendarCoverage(ctx); err != nil {
		t.Fatalf("CheckCalendarCoverage() error = %v", err)
	}
	if capLog.count() != 0 {
		t.Fatalf("unexpected log entries when 2027 covered: %+v", capLog.entries)
	}
}
