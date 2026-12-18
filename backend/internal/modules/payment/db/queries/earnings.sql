-- name: SellerListEarnings :many
SELECT e.id, e.kind, e.order_no, e.amount, e.status, e.created_at
FROM (
    SELECT o.id, 'ORDER'::text AS kind, o.order_no, o.amount::bigint AS amount, 'COMPLETED'::text AS status, p.paid_at AS created_at
    FROM payment.payment_orders o
    JOIN payment.payments p ON p.id = o.payment_id
    WHERE o.store_id = sqlc.arg(store_id)::bigint AND p.status = 'SUCCEEDED'
    UNION ALL
    SELECT r.id, 'REFUND'::text, o.order_no, (-r.amount)::bigint, 'COMPLETED'::text, r.created_at
    FROM payment.refunds r
    JOIN payment.payment_orders o ON o.id = r.payment_order_id
    WHERE o.store_id = sqlc.arg(store_id)::bigint AND r.status <> 'FAILED'
    UNION ALL
    SELECT m.id, m.kind::text, o.order_no, (CASE WHEN m.kind = 'TRANSFER' THEN m.amount ELSE -m.amount END)::bigint, m.status::text, m.created_at
    FROM payment.movements m
    JOIN payment.payment_orders o ON o.id = m.payment_order_id
    WHERE o.store_id = sqlc.arg(store_id)::bigint
) e
WHERE (sqlc.arg(order_no)::text = '' OR e.order_no = sqlc.arg(order_no)::text)
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR e.created_at >= sqlc.narg(from_time)::timestamptz)
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR e.created_at < sqlc.narg(to_time)::timestamptz)
  AND e.id < sqlc.arg(after_id)::uuid
ORDER BY e.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: SellerHasOrderPayment :one
SELECT EXISTS (
    SELECT 1 FROM payment.payment_orders WHERE store_id = sqlc.arg(store_id)::bigint AND order_no = sqlc.arg(order_no)::text
) AS found;

-- name: SellerOrderSettlement :one
SELECT o.id, o.amount, o.released_at, o.settle_blocked_reason
FROM payment.payment_orders o
WHERE o.store_id = sqlc.arg(store_id)::bigint AND o.order_no = sqlc.arg(order_no)::text;
