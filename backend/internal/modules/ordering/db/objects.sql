CREATE VIEW ordering.order_refunds AS
SELECT o.id, o.order_no, o.buyer_id, o.store_id, o.status, o.currency, o.payable_amount, o.discount_amount,
    o.placed_at, o.paid_at, o.completed_at, o.cancelled_at,
    refunds.amount AS refunded_amount,
    COALESCE(refunds.amount >= o.payable_amount, false)::boolean AS fully_refunded,
    (o.status = 'COMPLETED' AND NOT COALESCE(refunds.amount >= o.payable_amount, false))::boolean AS has_spending,
    GREATEST(o.payable_amount - COALESCE(refunds.amount, 0), 0)::bigint AS net_amount
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT SUM(x.amount)::bigint AS amount
    FROM (
        SELECT r.refund_amount AS amount FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status = 'RECEIVED' AND r.refund_revoked_at IS NULL
        UNION ALL
        SELECT n.refund_amount FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED' AND n.refund_revoked_at IS NULL
        UNION ALL
        SELECT s.amount FROM ordering.seller_refunds s WHERE s.order_id = o.id AND s.refund_revoked_at IS NULL
    ) x
) refunds;

CREATE VIEW ordering.after_sale_cases AS
SELECT r.id, r.order_id, r.requested_at AS created_at, r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK') AS is_open FROM ordering.return_requests r
UNION ALL
SELECT n.id, n.order_id, n.reported_at, n.status = 'REPORTED' FROM ordering.not_received_reports n;

CREATE TYPE ordering.pub_store_customer AS (buyer_id BIGINT, net_spent BIGINT, order_count BIGINT, first_completed_at TIMESTAMPTZ, currency TEXT);

CREATE FUNCTION ordering.pub_store_customers(p_store_id BIGINT) RETURNS SETOF ordering.pub_store_customer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT o.buyer_id, SUM(o.net_amount)::bigint, COUNT(*), MIN(o.completed_at), MIN(o.currency)
    FROM ordering.order_refunds o
    WHERE o.store_id = p_store_id AND o.status = 'COMPLETED'
    GROUP BY o.buyer_id;
END;
