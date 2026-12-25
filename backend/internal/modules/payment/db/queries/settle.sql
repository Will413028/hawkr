-- name: RequestSettle :exec
INSERT INTO payment.settle_queue AS q (payment_order_id, due_at)
SELECT p, sqlc.arg(now)::timestamptz FROM (SELECT DISTINCT unnest(sqlc.arg(order_ids)::uuid[]) AS p ORDER BY p) AS ids
ON CONFLICT (payment_order_id) DO UPDATE SET
    seq = q.seq + 1,
    due_at = CASE WHEN q.failed_at IS NOT NULL THEN EXCLUDED.due_at ELSE LEAST(q.due_at, EXCLUDED.due_at) END,
    attempts = CASE WHEN q.failed_at IS NOT NULL THEN 0 ELSE q.attempts END,
    last_error = CASE WHEN q.failed_at IS NOT NULL THEN NULL ELSE q.last_error END,
    failed_at = NULL;

-- name: WakeSettle :exec
INSERT INTO payment.settle_queue AS q (payment_order_id, due_at)
SELECT p, sqlc.arg(now)::timestamptz FROM (SELECT DISTINCT unnest(sqlc.arg(order_ids)::uuid[]) AS p ORDER BY p) AS ids
ON CONFLICT (payment_order_id) DO UPDATE SET
    seq = q.seq + 1,
    due_at = LEAST(q.due_at, EXCLUDED.due_at)
WHERE q.attempts = 0 AND q.failed_at IS NULL;

-- name: RequestSettleForStoreAccount :exec
WITH picked AS (
    SELECT o.id
    FROM payment.payment_orders o
    WHERE o.store_id = sqlc.arg(store_id)::bigint
      AND o.released_at IS NOT NULL
      AND o.settlement_net IS NOT NULL
      AND o.settlement_net - COALESCE((SELECT SUM(r.settlement_amount) FROM payment.refund_deductions r WHERE r.payment_order_id = o.id), 0)
          - COALESCE((SELECT SUM(x.amount) FROM payment.dispute_deductions x WHERE x.payment_order_id = o.id), 0)
          > COALESCE((SELECT SUM(CASE m.kind WHEN 'TRANSFER' THEN m.amount ELSE -m.amount END) FROM payment.movements m WHERE m.payment_order_id = o.id AND m.status = 'SUCCEEDED'), 0)
            + COALESCE((SELECT SUM(e.amount) FROM payment.external_payouts e WHERE e.payment_order_id = o.id), 0)
    ORDER BY o.id)
INSERT INTO payment.settle_queue AS q (payment_order_id, due_at)
SELECT p.id, sqlc.arg(now)::timestamptz FROM picked p
ON CONFLICT (payment_order_id) DO UPDATE SET
    seq = q.seq + 1,
    due_at = CASE WHEN q.failed_at IS NOT NULL THEN EXCLUDED.due_at ELSE LEAST(q.due_at, EXCLUDED.due_at) END,
    attempts = CASE WHEN q.failed_at IS NOT NULL THEN 0 ELSE q.attempts END,
    last_error = CASE WHEN q.failed_at IS NOT NULL THEN NULL ELSE q.last_error END,
    failed_at = NULL;

-- name: ClaimSettle :many
WITH picked AS (
    SELECT payment_order_id FROM payment.settle_queue
    WHERE failed_at IS NULL AND due_at <= sqlc.arg(now)::timestamptz AND (claimed_until IS NULL OR claimed_until < sqlc.arg(now)::timestamptz)
    ORDER BY due_at, payment_order_id
    LIMIT sqlc.arg(max_rows)
    FOR UPDATE SKIP LOCKED)
UPDATE payment.settle_queue AS q SET claimed_until = sqlc.arg(lease_until)::timestamptz, claim_token = sqlc.arg(claim_token)::uuid
FROM picked AS p WHERE q.payment_order_id = p.payment_order_id
RETURNING q.payment_order_id, q.seq, q.attempts;

-- name: StartSettle :execrows
UPDATE payment.settle_queue SET attempts = attempts + 1
WHERE payment_order_id = sqlc.arg(payment_order_id) AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: FinishSettle :execrows
DELETE FROM payment.settle_queue WHERE payment_order_id = sqlc.arg(payment_order_id) AND seq = sqlc.arg(seq) AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: RearmSettle :execrows
UPDATE payment.settle_queue SET claimed_until = NULL, claim_token = NULL, due_at = sqlc.arg(due_at), attempts = sqlc.arg(attempts)
WHERE payment_order_id = sqlc.arg(payment_order_id) AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: FailSettle :execrows
UPDATE payment.settle_queue SET due_at = sqlc.arg(due_at), claimed_until = NULL, claim_token = NULL, last_error = sqlc.arg(last_error), failed_at = sqlc.narg(failed_at)
WHERE payment_order_id = sqlc.arg(payment_order_id) AND seq = sqlc.arg(seq) AND claim_token = sqlc.arg(claim_token)::uuid;

-- name: MarkSettleErrored :exec
UPDATE payment.payment_orders
SET settle_blocked_at = CASE WHEN settle_blocked_reason IS DISTINCT FROM 'RECONCILE_ERROR' THEN sqlc.arg(now)::timestamptz ELSE settle_blocked_at END,
    settle_blocked_reason = 'RECONCILE_ERROR',
    settle_retry_at = NULL
WHERE id = sqlc.arg(id) AND released_at IS NOT NULL;
