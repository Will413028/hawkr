-- name: InsertReferenceImage :exec
INSERT INTO procurement.request_reference_images (id, request_id, asset_id, object_key, upload_digest, created_at)
VALUES (@id, @request_id, @asset_id, @object_key, @upload_digest, @now);

-- name: ListReferenceImages :many
SELECT * FROM procurement.request_reference_images WHERE id = ANY(@ids::uuid[]);

-- name: ListBuyerReferenceImages :many
SELECT i.* FROM procurement.request_reference_images i JOIN procurement.requests r ON r.id = i.request_id
WHERE i.id = ANY(@ids::uuid[]) AND r.buyer_id = @buyer_id;

-- name: DeleteRequestReferenceImages :many
UPDATE procurement.request_reference_images i SET deleted_at = @now
WHERE i.request_id = @request_id AND i.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM procurement.buyer_quote_acceptances a WHERE a.request_id = i.request_id AND a.order_data_cleared_at IS NULL)
RETURNING i.asset_id;

-- name: DeleteBuyerReferenceImages :many
UPDATE procurement.request_reference_images i SET deleted_at = @now
WHERE i.request_id IN (SELECT r.id FROM procurement.requests r WHERE r.buyer_id = @buyer_id) AND i.request_id <> ALL(@kept_requests::uuid[]) AND i.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM procurement.buyer_quote_acceptances a WHERE a.request_id = i.request_id AND a.order_data_cleared_at IS NULL)
RETURNING i.asset_id;

-- name: LockBuyerPublicReferenceImages :many
SELECT i.id, i.asset_id FROM procurement.request_reference_images i JOIN procurement.requests r ON r.id = i.request_id
WHERE r.buyer_id = @buyer_id AND i.deleted_at IS NULL AND NOT i.public_withdrawn
  AND NOT EXISTS (SELECT 1 FROM procurement.buyer_quote_acceptances a WHERE a.request_id = i.request_id AND a.order_data_cleared_at IS NULL)
ORDER BY i.id
FOR UPDATE OF i;

-- name: RepointReferenceImage :exec
UPDATE procurement.request_reference_images SET asset_id = @kept_asset_id, public_withdrawn = TRUE WHERE id = @id;

-- name: MarkReferenceImageWithdrawn :exec
UPDATE procurement.request_reference_images SET public_withdrawn = TRUE WHERE id = @id;

-- name: ListDeactivatedBuyersWithPublicImages :many
SELECT DISTINCT r.buyer_id::bigint AS buyer_id
FROM procurement.requests r JOIN procurement.request_reference_images i ON i.request_id = r.id
WHERE r.buyer_id > @after_id::bigint
  AND r.buyer_id IN (SELECT c.buyer_id FROM buyer.pub_closed_buyers() c)
  AND i.deleted_at IS NULL AND NOT i.public_withdrawn
  AND NOT EXISTS (SELECT 1 FROM procurement.buyer_quote_acceptances a WHERE a.request_id = i.request_id AND a.order_data_cleared_at IS NULL)
ORDER BY buyer_id
LIMIT @max_rows::int;
