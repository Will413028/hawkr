-- name: LockStorePayments :many
SELECT p.id
FROM payment.payments p
WHERE p.id IN (SELECT o.payment_id FROM payment.payment_orders o WHERE o.store_id = sqlc.arg(store_id)::bigint)
ORDER BY p.id
FOR UPDATE;

-- name: StoreOutstandingMoney :one
SELECT
    EXISTS (
        SELECT 1
        FROM payment.refunds r
        JOIN payment.payment_orders o ON o.id = r.payment_order_id
        WHERE o.store_id = sqlc.arg(store_id)::bigint AND r.status IN ('PENDING', 'REFUNDING', 'ANOMALY', 'NEEDS_ACTION')
    ) AS refunds,
    (EXISTS (
        SELECT 1
        FROM payment.movements m
        JOIN payment.payment_orders o ON o.id = m.payment_order_id
        WHERE o.store_id = sqlc.arg(store_id)::bigint AND m.status IN ('CALLING', 'ANOMALY') AND m.kind = 'TRANSFER'
    ) OR v.owed)::boolean AS owed,
    (EXISTS (
        SELECT 1
        FROM payment.movements m
        JOIN payment.payment_orders o ON o.id = m.payment_order_id
        WHERE o.store_id = sqlc.arg(store_id)::bigint AND m.status IN ('CALLING', 'ANOMALY') AND m.kind <> 'TRANSFER'
    ) OR v.receivable)::boolean AS receivable,
    EXISTS (
        SELECT 1
        FROM payment.disputes s
        JOIN payment.payment_orders o ON o.payment_id = s.payment_id
        WHERE o.store_id = sqlc.arg(store_id)::bigint AND s.closed_at IS NULL
    ) AS disputes
FROM (
    SELECT
        COALESCE(bool_or(CASE
            WHEN o.released_at IS NULL THEN o.amount > r.returned
            WHEN o.settlement_net IS NULL THEN true
            ELSE d.awaiting_record
                OR t.transferred + e.paid < GREATEST(o.settlement_net - r.withheld - d.withheld, 0)
        END), false) AS owed,
        COALESCE(bool_or(CASE
            WHEN o.released_at IS NULL OR o.settlement_net IS NULL THEN false
            ELSE t.transferred > 0 AND t.transferred + e.paid > GREATEST(o.settlement_net - r.accepted - d.accepted, 0)
        END), false) AS receivable
    FROM payment.payment_orders o
    JOIN payment.payments p ON p.id = o.payment_id
    CROSS JOIN LATERAL (
        SELECT COALESCE(SUM(d.amount), 0) AS returned,
               COALESCE(SUM(d.settlement_amount), 0) AS withheld,
               COALESCE(SUM(d.settlement_amount) FILTER (WHERE d.status IN ('REFUNDING', 'SUCCEEDED', 'NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE')), 0) AS accepted
        FROM payment.refund_deductions d
        WHERE d.payment_order_id = o.id AND d.status <> 'WAIVED'
    ) r
    CROSS JOIN LATERAL (
        SELECT COALESCE(SUM(x.amount), 0) AS withheld,
               COALESCE(SUM(x.amount) FILTER (WHERE x.closed), 0) AS accepted,
               COALESCE(bool_or(x.awaiting_record), false) AS awaiting_record
        FROM payment.dispute_deductions x
        WHERE x.payment_order_id = o.id
    ) d
    CROSS JOIN LATERAL (
        SELECT COALESCE(SUM(CASE m.kind WHEN 'TRANSFER' THEN m.amount ELSE -m.amount END), 0) AS transferred
        FROM payment.movements m
        WHERE m.payment_order_id = o.id AND m.status = 'SUCCEEDED'
    ) t
    CROSS JOIN LATERAL (
        SELECT COALESCE(SUM(e.amount), 0) AS paid
        FROM payment.external_payouts e
        WHERE e.payment_order_id = o.id
    ) e
    WHERE o.store_id = sqlc.arg(store_id)::bigint
      AND p.status = 'SUCCEEDED'
) v;

-- name: MarkStoreClosed :exec
INSERT INTO payment.closed_stores (store_id, closed_at)
VALUES (sqlc.arg(store_id)::bigint, sqlc.arg(closed_at)::timestamptz)
ON CONFLICT (store_id) DO NOTHING;

-- name: DeleteClosedStore :exec
DELETE FROM payment.closed_stores WHERE store_id = sqlc.arg(store_id)::bigint;

-- name: LockClosedStoreShared :one
SELECT store_id FROM payment.closed_stores WHERE store_id = sqlc.arg(store_id)::bigint FOR SHARE;

-- name: LockClosedStores :many
SELECT store_id FROM payment.closed_stores WHERE store_id = ANY(sqlc.arg(store_ids)::bigint[]) ORDER BY store_id FOR UPDATE;

-- name: InsertExternalPayout :exec
INSERT INTO payment.external_payouts (id, payment_order_id, amount, currency, transferred_on, reference, admin_id, created_at)
VALUES (sqlc.arg(id), sqlc.arg(payment_order_id), sqlc.arg(amount), sqlc.arg(currency), sqlc.arg(transferred_on), sqlc.arg(reference), sqlc.arg(admin_id), sqlc.arg(now));

-- name: StoreMarkedClosed :one
SELECT EXISTS (SELECT 1 FROM payment.closed_stores WHERE store_id = sqlc.arg(store_id)::bigint) AS found;
