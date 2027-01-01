-- name: ListPurgeCandidates :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.status IN ('COMPLETED', 'CANCELLED')
  AND o.personal_data_cleared_at IS NULL
  AND o.id > @after_id
  AND (sqlc.narg(buyer_id)::uuid IS NULL OR o.buyer_id = sqlc.narg(buyer_id)::uuid)
  AND (o.buyer_id IN (SELECT e.buyer_id FROM buyer.pub_erasable_buyers() e) OR COALESCE(o.completed_at, o.cancelled_at) <= @ended_until::timestamptz)
  AND NOT EXISTS (SELECT 1 FROM ordering.after_sale_cases a WHERE a.order_id = o.id AND a.is_open)
ORDER BY o.id ASC
LIMIT @batch_size::int;

-- name: ListDeactivatedBuyerOrders :many
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.buyer_deleted_at IS NOT NULL
  AND o.personal_data_cleared_at IS NULL
  AND o.status IN ('COMPLETED', 'CANCELLED')
  AND o.id > @after_id
  AND (sqlc.narg(buyer_id)::uuid IS NULL OR o.buyer_id = sqlc.narg(buyer_id)::uuid)
ORDER BY o.id ASC
LIMIT @batch_size::int;

-- name: ListErasableBuyersAmong :many
SELECT e.buyer_id::uuid AS buyer_id FROM buyer.pub_erasable_buyers() e WHERE e.buyer_id = ANY (@buyer_ids::uuid[]);

-- name: ListClearedQuoteAcceptances :many
SELECT o.quote_acceptance_id::uuid AS quote_acceptance_id
FROM ordering.orders o
WHERE o.quote_acceptance_id = ANY (@acceptance_ids::uuid[]) AND o.personal_data_cleared_at IS NOT NULL;

-- name: LockOrderForPurge :one
SELECT sqlc.embed(o)
FROM ordering.orders o
WHERE o.id = @id
FOR UPDATE;

-- name: ListOrderIDsWithOpenAfterSale :many
SELECT DISTINCT a.order_id
FROM ordering.after_sale_cases a
WHERE a.order_id = ANY (@order_ids::uuid[]) AND a.is_open;

-- name: MarkBuyerOrdersDeleted :execrows
UPDATE ordering.orders
SET buyer_deleted_at = @deleted_at::timestamptz
WHERE id IN (
    SELECT o.id FROM ordering.orders o
    WHERE o.buyer_id = @buyer_id AND o.buyer_deleted_at IS NULL
    ORDER BY o.id
    FOR UPDATE
);

-- name: SetOrderRecipientHidden :exec
UPDATE ordering.orders
SET recipient_hidden_at = sqlc.narg(hidden_at)::timestamptz
WHERE id = @id;

-- name: ClearOrderPersonalData :execrows
UPDATE ordering.orders
SET receiver_name = NULL, receiver_phone = NULL, postal_code = NULL, address_line1 = NULL, address_line2 = NULL, buyer_note = '',
    personal_data_cleared_at = @cleared_at::timestamptz
WHERE id = @id AND personal_data_cleared_at IS NULL;

-- name: ClearReturnRequestPersonalData :exec
UPDATE ordering.return_requests
SET description = NULL, return_receiver_name = NULL, return_receiver_phone = NULL, return_region_code = NULL, return_postal_code = NULL,
    return_administrative_area = NULL, return_locality = NULL, return_address_line1 = NULL, return_address_line2 = NULL
WHERE order_id = @order_id;

-- name: ClearNotReceivedPersonalData :exec
UPDATE ordering.not_received_reports
SET description = NULL
WHERE order_id = @order_id;

-- name: ClearCheckoutRequestHash :exec
UPDATE ordering.checkouts c
SET request_hash = NULL
WHERE c.id = @id
  AND NOT EXISTS (SELECT 1 FROM ordering.orders o WHERE o.checkout_id = c.id AND o.personal_data_cleared_at IS NULL);
