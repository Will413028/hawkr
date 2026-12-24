-- name: LockAcceptanceRequest :one
SELECT r.id FROM procurement.requests r JOIN procurement.buyer_quote_acceptances a ON a.request_id = r.id
WHERE a.id = @acceptance_id
FOR UPDATE OF r;

-- name: ClearAcceptanceOrderData :execrows
UPDATE procurement.buyer_quote_acceptances
SET request_hash = NULL, order_data_cleared_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE id = @id AND order_data_cleared_at IS NULL;
