
CREATE TYPE payment.pub_review_item AS (
    kind TEXT,
    item_id TEXT,
    store_id BIGINT,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ,
    order_no TEXT
);

CREATE VIEW payment.refund_deductions AS
SELECT r.id, r.payment_order_id, o.payment_id, r.amount, r.status,
    COALESCE(c.settlement_amount, CASE WHEN r.status IN ('NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE') THEN e.amount END) AS settlement_amount,
    (r.status IN ('REFUNDING', 'SUCCEEDED', 'NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE'))::boolean AS accepted,
    e.amount AS estimated_amount
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
CROSS JOIN LATERAL (SELECT round(o.settlement_amount::numeric * r.amount / o.amount)::bigint AS amount) e
LEFT JOIN LATERAL (
    SELECT a.settlement_amount
    FROM payment.refund_attempts a
    WHERE a.refund_id = r.id
      AND CASE r.status
              WHEN 'SUCCEEDED' THEN a.state = 'SUCCEEDED'
              WHEN 'REFUNDING' THEN a.state = 'REFUNDING'
              WHEN 'ANOMALY' THEN a.state = 'ANOMALY'
              WHEN 'PENDING' THEN a.closed_at IS NULL
              ELSE false
          END
    ORDER BY EXISTS (SELECT 1 FROM payment.refund_duplicates d WHERE d.attempt_id = a.id), a.created_at, a.id
    LIMIT 1
) c ON true;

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

CREATE VIEW payment.order_entitlements AS
SELECT o.id AS payment_order_id,
    (o.settlement_net IS NOT NULL AND NOT u.refund_unsettled AND NOT d.awaiting_record)::boolean AS facts_known,
    d.awaiting_record::boolean AS awaiting_record,
    GREATEST(COALESCE(o.settlement_net, 0) - r.withheld - d.withheld, 0)::bigint AS conservative,
    GREATEST(COALESCE(o.settlement_net, 0) - r.accepted - d.accepted, 0)::bigint AS confirmed,
    (r.withheld > r.accepted)::boolean AS refunds_unsettled
FROM payment.payment_orders o
CROSS JOIN LATERAL (
    SELECT EXISTS (
        SELECT 1 FROM payment.refund_deductions x WHERE x.payment_id = o.payment_id AND x.status <> 'WAIVED' AND x.settlement_amount IS NULL
    ) AS refund_unsettled
) u
CROSS JOIN LATERAL (
    SELECT COALESCE(SUM(x.settlement_amount), 0) AS withheld,
        COALESCE(SUM(x.settlement_amount) FILTER (WHERE x.accepted), 0) AS accepted
    FROM payment.refund_deductions x
    WHERE x.payment_order_id = o.id
) r
CROSS JOIN LATERAL (
    SELECT COALESCE(SUM(x.amount), 0) AS withheld,
        COALESCE(SUM(x.amount) FILTER (WHERE x.closed), 0) AS accepted,
        COALESCE(bool_or(x.awaiting_record), false) AS awaiting_record
    FROM payment.dispute_deductions x
    WHERE x.payment_order_id = o.id
) d;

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
        SELECT (CASE WHEN COUNT(DISTINCT p.store_id) = 1 THEN (array_agg(p.store_id))[1] END)::bigint AS store_id, MIN(p.order_no)::text AS order_no
        FROM payment.payment_orders p
        WHERE p.payment_id = d.payment_id
    ) o
    WHERE s.needs_assignment
    UNION ALL
    SELECT 'PAYMENT_DISPUTE_DEBIT_UNREADABLE'::text, d.id::text, o.store_id, d.debit_unreadable_since, d.debit_unreadable_since + INTERVAL '24 hours', o.order_no
    FROM payment.disputes d
    JOIN payment.dispute_states s ON s.dispute_id = d.id
    CROSS JOIN LATERAL (
        SELECT (CASE WHEN COUNT(DISTINCT p.store_id) = 1 THEN (array_agg(p.store_id))[1] END)::bigint AS store_id, MIN(p.order_no)::text AS order_no
        FROM payment.payment_orders p
        WHERE p.payment_id = d.payment_id
    ) o
    WHERE s.debit_blocked
    UNION ALL
    SELECT 'PAYMENT_EARNINGS_MISMATCH'::text, m.payment_order_id::text, o.store_id, m.found_at, m.found_at + INTERVAL '24 hours', o.order_no
    FROM payment.earnings_mismatches m
    JOIN payment.payment_orders o ON o.id = m.payment_order_id;
END;

CREATE VIEW payment.refund_current_attempts AS
SELECT DISTINCT ON (a.refund_id) a.refund_id, a.id AS attempt_id, a.external_refund_id, a.failure_reason
FROM payment.refund_attempts a
ORDER BY a.refund_id,
    (COALESCE(a.state, '') = 'ANOMALY') DESC,
    (COALESCE(a.state, '') = 'SUCCEEDED') DESC,
    (COALESCE(a.state, '') = 'REFUNDING') DESC,
    (a.closed_at IS NOT NULL AND a.state IS NULL),
    a.created_at DESC, a.id DESC;

CREATE FUNCTION payment.earnings_entries_append_only() RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'payment.earnings_entries 只能新增，不能改或刪（明細 %）', OLD.id USING ERRCODE = 'check_violation';
END;
$$;

CREATE TRIGGER earnings_entries_append_only BEFORE UPDATE OR DELETE ON payment.earnings_entries
    FOR EACH ROW EXECUTE FUNCTION payment.earnings_entries_append_only();
