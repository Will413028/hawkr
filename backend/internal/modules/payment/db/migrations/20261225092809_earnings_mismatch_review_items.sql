DROP FUNCTION payment.pub_review_items(timestamptz);
CREATE FUNCTION payment.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF payment.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'PAYMENT_ACCOUNT_CREATE_FAILED'::text, a.store_id::text, a.store_id, a.create_failed_at, a.create_failed_at + INTERVAL '24 hours', NULL::text
    FROM payment.accounts a
    WHERE a.create_failed_at IS NOT NULL
    UNION ALL
    SELECT 'PAYMENT_ACCOUNT_PURGE_STUCK'::text, a.store_id::text, a.store_id, a.purge_blocked_at, a.purge_blocked_at + INTERVAL '24 hours', NULL::text
    FROM payment.accounts a
    WHERE a.purge_blocked_at IS NOT NULL
    UNION ALL
    SELECT 'PAYMENT_REFUND_NEEDS_ACTION'::text, r.id::text, o.store_id, r.status_changed_at, r.status_changed_at + INTERVAL '24 hours', o.order_no
    FROM payment.refunds r
    JOIN payment.payment_orders o ON o.id = r.payment_order_id
    WHERE r.status = 'NEEDS_ACTION'
    UNION ALL
    SELECT 'PAYMENT_REFUND_DUPLICATE'::text, d.id::text, o.store_id, d.found_at, d.found_at + INTERVAL '24 hours', o.order_no
    FROM payment.refund_duplicates d
    JOIN payment.refunds r ON r.id = d.refund_id
    JOIN payment.payment_orders o ON o.id = r.payment_order_id
    WHERE d.resolution IS NULL
    UNION ALL
    SELECT 'PAYMENT_DISPUTE_NEEDS_ASSIGNMENT'::text, d.id::text, o.store_id, d.allocation_decided_at, d.allocation_decided_at + INTERVAL '24 hours', o.order_no
    FROM payment.disputes d
    JOIN payment.dispute_states s ON s.dispute_id = d.id
    CROSS JOIN LATERAL (
        SELECT (CASE WHEN COUNT(DISTINCT p.store_id) = 1 THEN MIN(p.store_id) END)::bigint AS store_id, MIN(p.order_no)::text AS order_no
        FROM payment.payment_orders p
        WHERE p.payment_id = d.payment_id
    ) o
    WHERE s.needs_assignment
    UNION ALL
    SELECT 'PAYMENT_DISPUTE_DEBIT_UNREADABLE'::text, d.id::text, o.store_id, d.debit_unreadable_since, d.debit_unreadable_since + INTERVAL '24 hours', o.order_no
    FROM payment.disputes d
    JOIN payment.dispute_states s ON s.dispute_id = d.id
    CROSS JOIN LATERAL (
        SELECT (CASE WHEN COUNT(DISTINCT p.store_id) = 1 THEN MIN(p.store_id) END)::bigint AS store_id, MIN(p.order_no)::text AS order_no
        FROM payment.payment_orders p
        WHERE p.payment_id = d.payment_id
    ) o
    WHERE s.debit_blocked
    UNION ALL
    SELECT 'PAYMENT_EARNINGS_MISMATCH'::text, m.payment_order_id::text, o.store_id, m.found_at, m.found_at + INTERVAL '24 hours', o.order_no
    FROM payment.earnings_mismatches m
    JOIN payment.payment_orders o ON o.id = m.payment_order_id;
END;
