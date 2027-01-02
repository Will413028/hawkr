-- name: AdminListPayments :many
SELECT *
FROM payment.payments
WHERE (sqlc.arg(status)::text = '' OR status = sqlc.arg(status)::text)
  AND (sqlc.arg(order_no)::text = '' OR EXISTS (SELECT 1 FROM payment.payment_orders o WHERE o.payment_id = payments.id AND o.order_no = sqlc.arg(order_no)::text))
  AND id < sqlc.arg(after_id)::uuid
ORDER BY id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: AdminPaymentOrders :many
SELECT id, payment_id, order_no, store_id, amount, currency
FROM payment.payment_orders
WHERE payment_id = ANY(sqlc.arg(payment_ids)::uuid[])
ORDER BY payment_id, id;

-- name: AdminListMovements :many
SELECT m.id, o.payment_id, m.payment_order_id, o.order_no, o.store_id, m.kind, m.target_movement_id, m.amount, m.currency, m.status, m.external_id, m.failure_reason, m.provider_error_code, m.created_at
FROM payment.movements m
JOIN payment.payment_orders o ON o.id = m.payment_order_id
WHERE (sqlc.arg(status)::text = '' OR m.status = sqlc.arg(status)::text)
  AND (sqlc.arg(kind)::text = '' OR m.kind = sqlc.arg(kind)::text)
  AND (sqlc.arg(order_no)::text = '' OR o.order_no = sqlc.arg(order_no)::text)
  AND m.id < sqlc.arg(after_id)::uuid
ORDER BY m.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: AdminListRefunds :many
SELECT r.id, o.payment_id, r.payment_order_id, o.order_no, r.request_key, r.amount, r.currency, r.auto, r.status,
       c.external_refund_id, c.failure_reason, r.created_at, r.status_changed_at,
       (SELECT a.failure_reason FROM payment.refund_attempts a WHERE a.refund_id = r.id AND a.state = 'FAILED' ORDER BY a.created_at DESC, a.id DESC LIMIT 1) AS last_failure_reason,
       EXISTS (SELECT 1 FROM payment.disputes d WHERE d.payment_id = o.payment_id AND d.closed_at IS NULL) AS has_open_dispute
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
LEFT JOIN payment.refund_current_attempts c ON c.refund_id = r.id
WHERE (sqlc.arg(status)::text = '' OR r.status = sqlc.arg(status)::text)
  AND (sqlc.arg(order_no)::text = '' OR o.order_no = sqlc.arg(order_no)::text)
  AND (NOT sqlc.arg(anomaly_only)::boolean OR r.status IN ('ANOMALY', 'NEEDS_ACTION'))
  AND r.id < sqlc.arg(after_id)::uuid
ORDER BY r.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: AdminCurrentRefundAttempts :many
SELECT c.refund_id, c.attempt_id
FROM payment.refund_current_attempts c
WHERE c.refund_id = ANY(sqlc.arg(refund_ids)::uuid[]);

-- name: AdminListBlockedSettlements :many
SELECT o.id, o.payment_id, o.order_no, o.store_id, o.settle_blocked_reason, o.settle_blocked_at, COALESCE(s.streak_start, o.settle_blocked_at)::timestamptz AS streak_start
FROM payment.payment_orders o
LEFT JOIN LATERAL (
    SELECT MIN(x.created_at) AS streak_start
    FROM (
        SELECT m.created_at,
               bool_and(m.status = 'FAILED' AND m.failure_reason IN ('THROTTLED', 'PLATFORM_BALANCE')) OVER (ORDER BY m.created_at DESC, m.id DESC) AS in_streak
        FROM payment.movements m
        WHERE m.payment_order_id = o.id
          AND m.status <> 'CALLING'
          AND m.kind = (SELECT m2.kind FROM payment.movements m2 WHERE m2.payment_order_id = o.id AND m2.status <> 'CALLING' ORDER BY m2.created_at DESC, m2.id DESC LIMIT 1)
    ) x
    WHERE x.in_streak
) s ON o.settle_blocked_reason IN ('PLATFORM_BALANCE', 'PROVIDER_THROTTLED')
WHERE o.settle_blocked_reason IS NOT NULL
  AND (
      o.settle_blocked_reason NOT IN ('FACTS_PENDING', 'PLATFORM_BALANCE', 'PROVIDER_THROTTLED')
      OR (o.settle_blocked_reason = 'FACTS_PENDING' AND o.settle_blocked_at < sqlc.arg(waiting_before)::timestamptz)
      OR (o.settle_blocked_reason IN ('PLATFORM_BALANCE', 'PROVIDER_THROTTLED') AND s.streak_start < sqlc.arg(waiting_before)::timestamptz)
  )
  AND (
      o.settle_blocked_reason <> 'ACCOUNT_INACTIVE'
      OR EXISTS (SELECT 1 FROM payment.closed_stores c WHERE c.store_id = o.store_id)
  )
  AND (sqlc.arg(reason)::text = '' OR o.settle_blocked_reason = sqlc.arg(reason)::text)
  AND (sqlc.arg(order_no)::text = '' OR o.order_no = sqlc.arg(order_no)::text)
  AND (o.settle_blocked_at, o.id) > (sqlc.arg(after_blocked_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY o.settle_blocked_at, o.id
LIMIT sqlc.arg(max_rows)::int;

-- name: AdminListRefundDuplicates :many
SELECT d.id, d.refund_id, o.order_no, r.amount, r.currency, a.external_refund_id, d.found_at
FROM payment.refund_duplicates d
JOIN payment.refunds r ON r.id = d.refund_id
JOIN payment.payment_orders o ON o.id = r.payment_order_id
JOIN payment.refund_attempts a ON a.id = d.attempt_id
WHERE d.resolution IS NULL
  AND (sqlc.arg(order_no)::text = '' OR o.order_no = sqlc.arg(order_no)::text)
  AND d.id < sqlc.arg(after_id)::uuid
ORDER BY d.id DESC
LIMIT sqlc.arg(max_rows)::int;
