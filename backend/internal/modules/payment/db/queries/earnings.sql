-- name: SellerHasOrderPayment :one
SELECT EXISTS (
    SELECT 1 FROM payment.payment_orders WHERE store_id = sqlc.arg(store_id)::bigint AND order_no = sqlc.arg(order_no)::text
) AS found;

-- name: SellerOrderSettlement :one
SELECT o.id, o.payment_id, o.amount, o.currency, o.settlement_currency, o.settlement_net, o.released_at, o.settle_blocked_reason
FROM payment.payment_orders o
WHERE o.store_id = sqlc.arg(store_id)::bigint AND o.order_no = sqlc.arg(order_no)::text;
