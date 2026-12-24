
CREATE TYPE payment.pub_review_item AS (
    kind TEXT,
    item_id TEXT,
    store_id BIGINT,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ
);

CREATE FUNCTION payment.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF payment.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'PAYMENT_ACCOUNT_CREATE_FAILED'::text, a.store_id::text, a.store_id, a.create_failed_at, a.create_failed_at + INTERVAL '24 hours'
    FROM payment.accounts a
    WHERE a.create_failed_at IS NOT NULL
    UNION ALL
    SELECT 'PAYMENT_ACCOUNT_PURGE_STUCK'::text, a.store_id::text, a.store_id, a.purge_blocked_at, a.purge_blocked_at + INTERVAL '24 hours'
    FROM payment.accounts a
    WHERE a.purge_blocked_at IS NOT NULL;
END;

CREATE VIEW payment.refund_deductions AS
SELECT r.id, r.payment_order_id, o.payment_id, r.amount, r.status,
    COALESCE(r.settlement_amount, CASE WHEN r.status IN ('NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE') THEN round(o.settlement_amount::numeric * r.amount / o.amount)::bigint END) AS settlement_amount
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id;

CREATE VIEW payment.refund_current_attempts AS
SELECT DISTINCT ON (a.refund_id) a.refund_id, a.id AS attempt_id, a.external_refund_id, a.failure_reason
FROM payment.refund_attempts a
ORDER BY a.refund_id,
    (COALESCE(a.state, '') = 'ANOMALY') DESC,
    (COALESCE(a.state, '') = 'SUCCEEDED') DESC,
    (COALESCE(a.state, '') = 'REFUNDING') DESC,
    (a.closed_at IS NOT NULL AND a.state IS NULL),
    a.created_at DESC, a.id DESC;
