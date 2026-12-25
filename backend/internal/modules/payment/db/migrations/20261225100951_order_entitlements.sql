CREATE OR REPLACE VIEW payment.refund_deductions AS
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
