CREATE VIEW ordering.order_refunds AS
SELECT o.id, o.order_no, o.buyer_id, o.store_id, o.status, o.currency, o.payable_amount, o.discount_amount,
    o.placed_at, o.paid_at, o.completed_at, o.cancelled_at,
    refunds.amount AS refunded_amount,
    (not_received.approved OR COALESCE(refunds.amount >= o.payable_amount, false))::boolean AS fully_refunded,
    (o.status = 'COMPLETED' AND NOT (not_received.approved OR COALESCE(refunds.amount >= o.payable_amount, false)))::boolean AS has_spending,
    (CASE WHEN not_received.approved THEN 0 ELSE GREATEST(o.payable_amount - COALESCE(refunds.amount, 0), 0) END)::bigint AS net_amount
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT SUM(r.refund_amount)::bigint AS amount
    FROM ordering.return_requests r
    WHERE r.order_id = o.id AND r.status = 'RECEIVED'
) refunds
CROSS JOIN LATERAL (
    SELECT EXISTS (
        SELECT 1 FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED'
    ) AS approved
) not_received;

CREATE TYPE ordering.pub_store_customer AS (buyer_id BIGINT, net_spent BIGINT, order_count BIGINT, first_completed_at TIMESTAMPTZ, currency TEXT);

CREATE FUNCTION ordering.pub_store_customers(p_store_id BIGINT) RETURNS SETOF ordering.pub_store_customer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT o.buyer_id, SUM(o.net_amount)::bigint, COUNT(*), MIN(o.completed_at), MIN(o.currency)
    FROM ordering.order_refunds o
    WHERE o.store_id = p_store_id AND o.status = 'COMPLETED'
    GROUP BY o.buyer_id;
END;
