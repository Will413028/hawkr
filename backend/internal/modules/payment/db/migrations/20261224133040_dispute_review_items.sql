DROP FUNCTION payment.pub_review_items(timestamptz);
DROP VIEW payment.dispute_deductions;

ALTER TABLE payment.disputes ADD COLUMN debit_unreadable_since timestamptz NULL, ADD COLUMN allocation_decided_at timestamptz NULL;
UPDATE payment.disputes SET debit_unreadable_since = fetched_at WHERE debit_unreadable;
UPDATE payment.disputes SET allocation_decided_at = fetched_at WHERE allocation IS NOT NULL;
ALTER TABLE payment.disputes DROP COLUMN debit_unreadable, ADD CONSTRAINT disputes_allocation_decided_check CHECK ((allocation IS NULL) = (allocation_decided_at IS NULL));
DROP INDEX IF EXISTS payment.disputes_unsettled;
CREATE INDEX disputes_unsettled ON payment.disputes (provider, external_dispute_id) WHERE closed_at IS NULL OR (status = 'lost' AND settlement_debited IS NULL) OR debit_unreadable_since IS NOT NULL;

CREATE VIEW payment.dispute_states AS
SELECT d.id AS dispute_id, e.effective, o.outcome,
    (d.status <> 'won' AND (d.debit_unreadable_since IS NOT NULL OR (d.status = 'lost' AND d.settlement_debited IS NULL)))::boolean AS awaiting_record,
    (e.effective
        AND d.platform_absorbed_at IS NULL
        AND o.outcome NOT IN ('WON', 'CLOSED')
        AND COALESCE(d.allocation, '') = 'MANUAL'
        AND NOT EXISTS (SELECT 1 FROM payment.dispute_orders x WHERE x.dispute_id = d.id))::boolean AS needs_assignment,
    (e.effective AND d.platform_absorbed_at IS NULL AND d.status <> 'won' AND d.debit_unreadable_since IS NOT NULL)::boolean AS debit_blocked
FROM payment.disputes d
CROSS JOIN LATERAL (
    SELECT EXISTS (
        SELECT 1 FROM payment.payment_attempts a
        WHERE a.payment_id = d.payment_id AND a.superseded_at IS NULL AND a.external_payment_id = d.external_payment_id
    )::boolean AS effective
) e
CROSS JOIN LATERAL (
    SELECT (CASE
        WHEN d.status = 'won' THEN 'WON'
        WHEN d.status = 'lost' THEN 'LOST'
        WHEN d.status IN ('warning_closed', 'prevented') THEN CASE
            WHEN d.settlement_debited > 0 THEN 'LOST'
            WHEN d.debit_unreadable_since IS NOT NULL THEN 'OPEN'
            ELSE 'CLOSED'
        END
        ELSE 'OPEN'
    END)::text AS outcome
) o;

CREATE VIEW payment.dispute_deductions AS
SELECT d.id AS dispute_id, o.id AS payment_order_id,
    (d.closed_at IS NOT NULL)::boolean AS closed,
    s.awaiting_record,
    CASE WHEN d.status = 'won' THEN 0 ELSE GREATEST(COALESCE(x.settlement_amount, 0) - COALESCE((
        SELECT SUM(r.settlement_amount)
        FROM payment.refund_closures c
        JOIN payment.refund_deductions r ON r.id = c.refund_id
        WHERE c.kind = 'RECOVERED_BY_DISPUTE' AND c.voided_at IS NULL AND c.dispute_id = d.id
          AND (r.payment_order_id = o.id OR (d.allocation = 'MANUAL' AND r.payment_id = d.payment_id))
    ), 0), 0) END::bigint AS amount
FROM payment.disputes d
JOIN payment.dispute_states s ON s.dispute_id = d.id
JOIN payment.payment_orders o ON o.payment_id = d.payment_id
LEFT JOIN payment.dispute_orders x ON x.dispute_id = d.id AND x.payment_order_id = o.id
WHERE d.platform_absorbed_at IS NULL
  AND (x.dispute_id IS NOT NULL OR d.allocation IS NULL)
  AND s.effective;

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
    WHERE s.debit_blocked;
END;
