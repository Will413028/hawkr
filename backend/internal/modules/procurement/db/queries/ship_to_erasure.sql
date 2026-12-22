-- name: ListUnerasedShipTos :many
SELECT id, request_id FROM procurement.request_ship_tos
WHERE erased_at IS NULL AND id > @after_id
ORDER BY id
LIMIT @page_size;

-- name: LockRequestNoWait :one
SELECT id FROM procurement.requests WHERE id = @id FOR UPDATE NOWAIT;

-- name: LockShipToPublicationsNoWait :many
SELECT p.id FROM procurement.rfq_publications p
JOIN procurement.request_revisions v ON v.id = p.request_revision_id
WHERE v.ship_to_id = @ship_to_id::uuid
ORDER BY p.id
FOR UPDATE OF p NOWAIT;

-- name: LockUnerasedShipToNoWait :one
SELECT id FROM procurement.request_ship_tos WHERE id = @id AND erased_at IS NULL FOR NO KEY UPDATE NOWAIT;

-- name: ListShipToPublicationDeadlines :many
SELECT p.id, a.response_deadline FROM procurement.rfq_publications p
JOIN procurement.rfq_publication_approvals a ON a.id = p.approval_id
JOIN procurement.request_revisions v ON v.id = p.request_revision_id
WHERE v.ship_to_id = @ship_to_id::uuid
ORDER BY p.id;

-- name: ListPublicationLatestResponses :many
SELECT sqlc.embed(r), v.valid_until FROM procurement.seller_responses r
JOIN procurement.seller_response_versions v ON v.seller_response_id = r.id AND v.version = r.latest_version
WHERE r.publication_id = @publication_id;

-- name: ListPublicationAcceptances :many
SELECT state, shipped_at FROM procurement.buyer_quote_acceptances WHERE publication_id = @publication_id;

-- name: GetRequestConversationUpdatedAt :one
SELECT updated_at FROM procurement.conversations WHERE request_id = @request_id;

-- name: EraseShipTo :execrows
UPDATE procurement.request_ship_tos
SET receiver_name = NULL, receiver_phone = NULL, postal_code = NULL, address_line1 = NULL, address_line2 = NULL, erased_at = @now::timestamptz
WHERE id = @id AND erased_at IS NULL;

-- name: EraseRequestShipTos :execrows
UPDATE procurement.request_ship_tos
SET receiver_name = NULL, receiver_phone = NULL, postal_code = NULL, address_line1 = NULL, address_line2 = NULL, erased_at = @now::timestamptz
WHERE request_id = @request_id AND erased_at IS NULL;
