-- name: UpsertDispute :execrows
INSERT INTO payment.disputes AS d (id, provider, external_dispute_id, payment_id, external_payment_id, status, opened_at, closed_at, fetched_at, amount, currency, settlement_currency, settlement_debited, debit_unreadable_since)
VALUES (sqlc.arg(id), sqlc.arg(provider), sqlc.arg(external_dispute_id), sqlc.arg(payment_id), sqlc.arg(external_payment_id), sqlc.arg(status), sqlc.arg(opened_at), sqlc.narg(closed_at), sqlc.arg(fetched_at), sqlc.narg(amount), sqlc.narg(currency), sqlc.narg(settlement_currency), sqlc.narg(settlement_debited), sqlc.narg(debit_unreadable_since))
ON CONFLICT (provider, external_dispute_id) DO UPDATE
SET status = EXCLUDED.status,
    closed_at = CASE WHEN d.status = EXCLUDED.status THEN COALESCE(d.closed_at, EXCLUDED.closed_at) ELSE EXCLUDED.closed_at END,
    fetched_at = EXCLUDED.fetched_at,
    amount = COALESCE(EXCLUDED.amount, d.amount),
    currency = COALESCE(EXCLUDED.currency, d.currency),
    settlement_currency = COALESCE(EXCLUDED.settlement_currency, d.settlement_currency),
    settlement_debited = COALESCE(EXCLUDED.settlement_debited, d.settlement_debited),
    debit_unreadable_since = CASE WHEN EXCLUDED.debit_unreadable_since IS NULL THEN NULL ELSE COALESCE(d.debit_unreadable_since, EXCLUDED.debit_unreadable_since) END
WHERE d.fetched_at <= EXCLUDED.fetched_at;

-- name: StaleOpenDisputeIDs :many
SELECT external_dispute_id
FROM payment.disputes
WHERE provider = sqlc.arg(provider) AND (closed_at IS NULL OR (status = 'lost' AND settlement_debited IS NULL) OR debit_unreadable_since IS NOT NULL) AND fetched_at < sqlc.arg(read_before) AND external_dispute_id > sqlc.arg(after_id)
ORDER BY external_dispute_id
LIMIT sqlc.arg(batch);

-- name: DisputeStatusesByExternal :many
SELECT external_dispute_id, status, settlement_debited
FROM payment.disputes
WHERE provider = sqlc.arg(provider) AND external_dispute_id = ANY(sqlc.arg(external_dispute_ids)::text[]);

-- name: DisputesByOrderNos :many
SELECT DISTINCT ON (o.order_no)
       o.order_no,
       (bool_or(d.closed_at IS NULL) OVER (PARTITION BY o.order_no))::boolean AS has_open,
       d.closed_at AS last_closed_at
FROM payment.payment_orders o
JOIN payment.disputes d ON d.payment_id = o.payment_id
WHERE o.order_no = ANY(sqlc.arg(order_nos)::text[])
ORDER BY o.order_no, d.closed_at DESC NULLS LAST;

-- name: DisputeByID :one
SELECT *
FROM payment.disputes
WHERE id = $1;

-- name: DisputeOrderRows :many
SELECT *
FROM payment.dispute_orders
WHERE dispute_id = $1
ORDER BY payment_order_id;

-- name: PutDisputeOrder :exec
INSERT INTO payment.dispute_orders (dispute_id, payment_order_id, weight, settlement_amount, assigned_by)
VALUES (sqlc.arg(dispute_id), sqlc.arg(payment_order_id), sqlc.arg(weight), sqlc.narg(settlement_amount), sqlc.narg(assigned_by))
ON CONFLICT (dispute_id, payment_order_id) DO UPDATE
SET settlement_amount = EXCLUDED.settlement_amount;

-- name: SetDisputeAllocation :exec
UPDATE payment.disputes SET allocation = sqlc.arg(allocation)::text, allocation_decided_at = sqlc.arg(decided_at)::timestamptz WHERE id = sqlc.arg(id);

-- name: DeleteDisputeOrders :exec
DELETE FROM payment.dispute_orders WHERE dispute_id = $1;

-- name: ReturnedRefundTotalsOfPayment :many
SELECT r.payment_order_id, SUM(r.amount * (SELECT COUNT(*) FROM payment.refund_attempts a WHERE a.refund_id = r.id AND a.state = 'SUCCEEDED'))::bigint AS amount
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
WHERE o.payment_id = sqlc.arg(payment_id)
GROUP BY r.payment_order_id;

-- name: DisputeState :one
SELECT effective, outcome
FROM payment.dispute_states
WHERE dispute_id = sqlc.arg(dispute_id);

-- name: DisputeTotals :one
SELECT COALESCE(SUM(amount), 0)::bigint AS withheld,
       COALESCE(SUM(amount) FILTER (WHERE closed), 0)::bigint AS accepted,
       COALESCE(bool_or(awaiting_record), false)::boolean AS awaiting_record
FROM payment.dispute_deductions
WHERE payment_order_id = $1;

-- name: SellerOrderDisputes :many
SELECT s.outcome, d.closed_at, d.settlement_currency, d.settlement_debited, d.allocation,
       (d.platform_absorbed_at IS NOT NULL)::boolean AS absorbed,
       (x.dispute_id IS NULL AND EXISTS (SELECT 1 FROM payment.dispute_orders y WHERE y.dispute_id = d.id))::boolean AS assigned_elsewhere,
       (x.settlement_amount IS NOT NULL)::boolean AS allocated,
       COALESCE(dd.amount, 0)::bigint AS deduction,
       COALESCE(dd.awaiting_record, false)::boolean AS awaiting_record
FROM payment.payment_orders o
JOIN payment.disputes d ON d.payment_id = o.payment_id
JOIN payment.dispute_states s ON s.dispute_id = d.id
LEFT JOIN payment.dispute_orders x ON x.dispute_id = d.id AND x.payment_order_id = o.id
LEFT JOIN payment.dispute_deductions dd ON dd.dispute_id = d.id AND dd.payment_order_id = o.id
WHERE o.id = sqlc.arg(payment_order_id) AND s.effective
ORDER BY d.id DESC;

-- name: SetDisputeAbsorbed :exec
UPDATE payment.disputes SET platform_absorbed_at = sqlc.narg(absorbed_at)::timestamptz WHERE id = sqlc.arg(id);

-- name: AdminListDisputes :many
SELECT d.*, s.effective, s.needs_assignment, s.outcome, s.debit_blocked
FROM payment.disputes d
JOIN payment.dispute_states s ON s.dispute_id = d.id
WHERE (sqlc.arg(order_no)::text = '' OR EXISTS (SELECT 1 FROM payment.payment_orders o WHERE o.payment_id = d.payment_id AND o.order_no = sqlc.arg(order_no)::text))
  AND (NOT sqlc.arg(needs_assignment_only)::boolean OR s.needs_assignment)
  AND (sqlc.narg(dispute_id)::uuid IS NULL OR d.id = sqlc.narg(dispute_id)::uuid)
  AND d.id < sqlc.arg(after_id)::uuid
ORDER BY d.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: AdminDisputeOrders :many
SELECT d.id AS dispute_id, o.id AS payment_order_id, o.order_no, o.store_id, o.amount AS order_amount, o.currency,
       (x.dispute_id IS NOT NULL)::boolean AS allocated, x.weight, x.settlement_amount, x.assigned_by,
       COALESCE(dd.amount, 0)::bigint AS deduction
FROM payment.disputes d
JOIN payment.payment_orders o ON o.payment_id = d.payment_id
LEFT JOIN payment.dispute_orders x ON x.dispute_id = d.id AND x.payment_order_id = o.id
LEFT JOIN payment.dispute_deductions dd ON dd.dispute_id = d.id AND dd.payment_order_id = o.id
WHERE d.id = ANY(sqlc.arg(dispute_ids)::uuid[])
ORDER BY d.id, o.id;
