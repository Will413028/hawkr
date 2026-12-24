-- name: InsertPayment :exec
INSERT INTO payment.payments (id, buyer_id, amount, currency, provider, description, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(buyer_id), sqlc.arg(amount), sqlc.arg(currency), sqlc.arg(provider), sqlc.arg(description), sqlc.arg(now), sqlc.arg(now));

-- name: InsertPaymentOrder :execrows
INSERT INTO payment.payment_orders (id, payment_id, order_no, store_id, amount, currency, created_at)
VALUES (sqlc.arg(id), sqlc.arg(payment_id), sqlc.arg(order_no), sqlc.arg(store_id), sqlc.arg(amount), sqlc.arg(currency), sqlc.arg(now))
ON CONFLICT (order_no) DO NOTHING;

-- name: UpdatePaymentOrderTerms :one
UPDATE payment.payment_orders
SET store_id = sqlc.arg(store_id),
    amount = sqlc.arg(amount)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: PaymentByID :one
SELECT *
FROM payment.payments
WHERE id = $1;

-- name: PaymentByOrderNo :one
SELECT p.*
FROM payment.payments p
JOIN payment.payment_orders o ON o.payment_id = p.id
WHERE o.order_no = $1;

-- name: PaymentByExternal :one
SELECT p.*
FROM payment.payments p
JOIN payment.payment_attempts a ON a.payment_id = p.id
WHERE a.provider = sqlc.arg(provider) AND a.external_payment_id = sqlc.arg(external_payment_id);

-- name: LockPayment :one
SELECT *
FROM payment.payments
WHERE id = $1
FOR UPDATE;

-- name: ApplyPaymentIntentSnapshot :one
UPDATE payment.payments
SET status = sqlc.arg(status),
    provider = sqlc.arg(provider),
    external_payment_id = sqlc.arg(external_payment_id),
    external_charge_id = sqlc.narg(external_charge_id),
    paid_at = sqlc.narg(paid_at),
    last_error = sqlc.narg(last_error),
    fetched_at = sqlc.arg(fetched_at),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: BumpAttemptLookupFailures :one
WITH creating AS (
    UPDATE payment.payments AS pay
    SET updated_at = sqlc.arg(now)
    WHERE pay.id = sqlc.arg(payment_id) AND pay.status = 'CREATING' AND pay.external_payment_id IS NULL
    RETURNING pay.id
)
UPDATE payment.payment_attempts a
SET lookup_failures = a.lookup_failures + 1
FROM creating c
WHERE a.payment_id = c.id AND a.superseded_at IS NULL
RETURNING a.lookup_failures;

-- name: ClearAttemptLookupFailures :exec
UPDATE payment.payment_attempts
SET lookup_failures = 0
WHERE payment_id = sqlc.arg(payment_id) AND superseded_at IS NULL AND lookup_failures > 0;

-- name: AnomalyPayment :one
UPDATE payment.payments
SET status = 'ANOMALY',
    failure_reason = sqlc.arg(reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'CREATING' AND external_payment_id IS NULL
RETURNING *;

-- name: ResolvePaymentLinked :one
UPDATE payment.payments
SET status = 'AWAITING_PAYMENT',
    external_payment_id = sqlc.arg(external_payment_id),
    failure_reason = NULL,
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'ANOMALY' AND external_payment_id IS NULL
RETURNING *;

-- name: ResolvePaymentFailed :one
UPDATE payment.payments
SET status = 'CREATE_FAILED',
    failure_reason = sqlc.arg(failure_reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'ANOMALY'
RETURNING *;

-- name: EffectiveAttempt :one
SELECT *
FROM payment.payment_attempts
WHERE payment_id = sqlc.arg(payment_id) AND superseded_at IS NULL;

-- name: LinkEffectiveAttempt :one
UPDATE payment.payment_attempts
SET external_payment_id = sqlc.arg(external_payment_id),
    called_at = COALESCE(called_at, sqlc.arg(now)::timestamptz),
    lookup_failures = 0
WHERE payment_id = sqlc.arg(payment_id) AND superseded_at IS NULL AND external_payment_id IS NULL
RETURNING *;

-- name: FailPaymentCreate :one
UPDATE payment.payments
SET status = 'CREATE_FAILED',
    failure_reason = sqlc.arg(failure_reason),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'CREATING' AND external_payment_id IS NULL
RETURNING *;

-- name: ResetPayment :one
UPDATE payment.payments
SET status = 'CREATING',
    failure_reason = NULL,
    last_error = NULL,
    external_payment_id = NULL,
    external_charge_id = NULL,
    paid_at = NULL,
    fetched_at = NULL,
    provider = sqlc.arg(provider),
    description = sqlc.arg(description),
    buyer_id = sqlc.arg(buyer_id),
    amount = sqlc.arg(amount),
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status IN ('CREATE_FAILED', 'CANCELED')
RETURNING *;

-- name: RebindCreatingPayment :one
UPDATE payment.payments p
SET provider = sqlc.arg(provider),
    updated_at = sqlc.arg(now)
WHERE p.id = sqlc.arg(id) AND p.status = 'CREATING' AND p.external_payment_id IS NULL AND p.provider <> sqlc.arg(provider)
  AND NOT EXISTS (SELECT 1 FROM payment.payment_attempts a WHERE a.payment_id = p.id AND a.superseded_at IS NULL AND a.called_at IS NOT NULL)
RETURNING *;

-- name: CreatingPaymentIDs :many
SELECT p.id
FROM payment.payments p
LEFT JOIN payment.payment_attempts a ON a.payment_id = p.id AND a.superseded_at IS NULL
WHERE p.status = 'CREATING' AND COALESCE(a.called_at, p.created_at) <= sqlc.arg(idle_before) AND p.id > sqlc.arg(after_id)
ORDER BY p.id
LIMIT sqlc.arg(batch);

-- name: PollablePaymentIDs :many
SELECT id
FROM payment.payments
WHERE status IN ('AWAITING_PAYMENT', 'PROCESSING') AND COALESCE(fetched_at, created_at) <= sqlc.arg(read_before) AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: PaymentIDsByExternal :many
SELECT DISTINCT a.payment_id
FROM payment.payment_attempts a
WHERE a.provider = sqlc.arg(provider) AND a.external_payment_id = ANY(sqlc.arg(external_payment_ids)::text[])
ORDER BY a.payment_id;

-- name: KnownPaymentExternalIDs :many
SELECT a.external_payment_id
FROM payment.payment_attempts a
WHERE a.provider = sqlc.arg(provider) AND a.external_payment_id = ANY(sqlc.arg(external_payment_ids)::text[]);

-- name: EnsureEffectiveAttempt :exec
INSERT INTO payment.payment_attempts (id, payment_id, provider, created_at)
SELECT sqlc.arg(id), p.id, p.provider, sqlc.arg(now)
FROM payment.payments p
WHERE p.id = sqlc.arg(payment_id) AND p.status = 'CREATING'
ON CONFLICT (payment_id) WHERE superseded_at IS NULL DO NOTHING;

-- name: SupersedeEffectiveAttempt :one
UPDATE payment.payment_attempts
SET superseded_at = sqlc.arg(now)
WHERE payment_id = sqlc.arg(payment_id) AND superseded_at IS NULL
RETURNING *;

-- name: ReviveAttempt :one
UPDATE payment.payment_attempts
SET superseded_at = NULL
WHERE id = sqlc.arg(id) AND superseded_at IS NOT NULL
RETURNING *;

-- name: AttemptByID :one
SELECT *
FROM payment.payment_attempts
WHERE id = sqlc.arg(id) AND payment_id = sqlc.arg(payment_id);

-- name: AttemptByIDOnly :one
SELECT *
FROM payment.payment_attempts
WHERE id = sqlc.arg(id);

-- name: AttemptsOfPayment :many
SELECT *
FROM payment.payment_attempts
WHERE payment_id = sqlc.arg(payment_id) AND provider = sqlc.arg(provider) AND external_payment_id IS NOT NULL
ORDER BY created_at, id;

-- name: MarkAttemptCalled :one
WITH creating AS (
    UPDATE payment.payments AS pay
    SET updated_at = sqlc.arg(now)
    WHERE pay.id = sqlc.arg(payment_id) AND pay.status = 'CREATING'
    RETURNING pay.id
)
UPDATE payment.payment_attempts a
SET called_at = COALESCE(a.called_at, sqlc.arg(now)::timestamptz)
FROM creating c
WHERE a.payment_id = c.id AND a.superseded_at IS NULL
RETURNING a.*;


-- name: ApplyAttemptSnapshot :one
UPDATE payment.payment_attempts
SET external_payment_id = COALESCE(external_payment_id, sqlc.arg(external_payment_id)::text),
    state = CASE WHEN state = 'SUCCEEDED' THEN state ELSE sqlc.arg(state)::text END,
    fetched_at = sqlc.arg(fetched_at)
WHERE id = sqlc.arg(id) AND (fetched_at IS NULL OR fetched_at <= sqlc.arg(fetched_at)::timestamptz)
RETURNING *;

-- name: MarkAttemptExcessPaid :exec
UPDATE payment.payment_attempts
SET excess_paid_at = COALESCE(excess_paid_at, sqlc.arg(now)::timestamptz)
WHERE id = sqlc.arg(id) AND state = 'SUCCEEDED' AND superseded_at IS NOT NULL;

-- name: ExcessPaidAttempts :many
SELECT *
FROM payment.payment_attempts
WHERE excess_paid_at IS NOT NULL AND id > sqlc.arg(after_id)
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: StaleAttemptPaymentIDs :many
SELECT DISTINCT payment_id
FROM payment.payment_attempts
WHERE superseded_at IS NOT NULL AND external_payment_id IS NOT NULL AND (state IS NULL OR state NOT IN ('SUCCEEDED', 'CANCELED'))
  AND COALESCE(fetched_at, created_at) <= sqlc.arg(read_before)::timestamptz AND payment_id > sqlc.arg(after_id)
ORDER BY payment_id
LIMIT sqlc.arg(batch);

-- name: PaymentsByOrderNos :many
SELECT sqlc.embed(p), sqlc.embed(o)
FROM payment.payment_orders o
JOIN payment.payments p ON p.id = o.payment_id
WHERE o.order_no = ANY(sqlc.arg(order_nos)::text[]);

-- name: RecordPaymentSettlement :one
UPDATE payment.payments
SET settlement_currency = sqlc.arg(settlement_currency),
    settlement_amount = sqlc.arg(settlement_amount),
    settlement_fee = sqlc.arg(settlement_fee),
    exchange_rate = sqlc.arg(exchange_rate)::numeric,
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'SUCCEEDED' AND settlement_currency IS NULL
RETURNING *;

-- name: SetPaymentOrderSettlement :exec
UPDATE payment.payment_orders
SET settlement_currency = sqlc.arg(settlement_currency),
    settlement_amount = sqlc.arg(settlement_amount),
    settlement_net = sqlc.arg(settlement_net)
WHERE id = sqlc.arg(id) AND settlement_currency IS NULL;

-- name: ReleasedOrderIDsOfPayment :many
SELECT id
FROM payment.payment_orders
WHERE payment_id = sqlc.arg(payment_id) AND released_at IS NOT NULL
ORDER BY id;

-- name: MarkSettlementOverdue :one
UPDATE payment.payments
SET settlement_overdue_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status = 'SUCCEEDED' AND settlement_currency IS NULL AND settlement_overdue_at IS NULL
RETURNING id;

-- name: SettlementMissingPaymentIDs :many
SELECT id
FROM payment.payments
WHERE status = 'SUCCEEDED' AND settlement_currency IS NULL AND paid_at IS NOT NULL AND id > sqlc.arg(after_id)
  AND CASE WHEN paid_at > sqlc.arg(overdue_before)::timestamptz THEN updated_at <= sqlc.arg(young_idle_before)::timestamptz ELSE updated_at <= sqlc.arg(old_idle_before)::timestamptz END
ORDER BY id
LIMIT sqlc.arg(batch);

-- name: SourceCapacity :one
SELECT (
    p.settlement_amount
    - COALESCE((SELECT SUM(r.settlement_amount * GREATEST(CASE WHEN r.status = 'WAIVED' THEN 0 ELSE 1 END, (SELECT COUNT(*) FROM payment.refund_attempts a WHERE a.refund_id = r.id AND a.state IN ('REFUNDING', 'SUCCEEDED')))) FROM payment.refund_deductions r WHERE r.payment_id = p.id), 0)
    - COALESCE((SELECT SUM(m.amount) FROM payment.movements m JOIN payment.payment_orders o ON o.id = m.payment_order_id WHERE o.payment_id = p.id AND m.kind = 'TRANSFER' AND m.status IN ('SUCCEEDED', 'CALLING', 'ANOMALY')), 0)
    + COALESCE((SELECT SUM(m.amount) FROM payment.movements m JOIN payment.payment_orders o ON o.id = m.payment_order_id WHERE o.payment_id = p.id AND m.kind = 'REVERSAL' AND m.status = 'SUCCEEDED'), 0)
)::bigint AS capacity
FROM payment.payments p
WHERE p.id = sqlc.arg(payment_id) AND p.settlement_amount IS NOT NULL;
