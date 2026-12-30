
-- name: GetSellerPublicationView :one
SELECT sqlc.embed(p), sqlc.embed(a), sqlc.embed(rev),
    (p.buyer_id IS NULL OR EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() c WHERE c.buyer_id = p.buyer_id))::boolean AS requester_gone
FROM procurement.rfq_publication_invites i
JOIN procurement.rfq_publications p ON p.id = i.publication_id
JOIN procurement.rfq_publication_approvals a ON a.id = p.approval_id
JOIN procurement.request_revisions rev ON rev.id = a.request_revision_id
WHERE i.publication_id = @publication_id AND i.store_id = @store_id;

-- name: ListSellerPublicationViews :many
SELECT sqlc.embed(p), sqlc.embed(a), sqlc.embed(rev),
    (p.buyer_id IS NULL OR EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() c WHERE c.buyer_id = p.buyer_id))::boolean AS requester_gone
FROM procurement.rfq_publication_invites i
JOIN procurement.rfq_publications p ON p.id = i.publication_id
JOIN procurement.rfq_publication_approvals a ON a.id = p.approval_id
JOIN procurement.request_revisions rev ON rev.id = a.request_revision_id
WHERE i.store_id = @store_id
  AND (sqlc.narg('after_id')::uuid IS NULL
       OR p.published_at < sqlc.narg('after_published_at')::timestamptz
       OR (p.published_at = sqlc.narg('after_published_at')::timestamptz AND p.id < sqlc.narg('after_id')::uuid))
ORDER BY p.published_at DESC, p.id DESC
LIMIT @page_size;

-- name: ListSellerResponseStates :many
SELECT r.publication_id, r.latest_version, r.withdrawn_version, r.write_closed_at, v.valid_until
FROM procurement.seller_responses r
LEFT JOIN procurement.seller_response_versions v ON v.seller_response_id = r.id AND v.version = r.latest_version
WHERE r.store_id = @store_id AND r.publication_id = ANY(@publication_ids::uuid[]);

-- name: EnsureSellerResponse :exec
INSERT INTO procurement.seller_responses (id, publication_id, request_id, store_id, created_at, updated_at)
SELECT @id, i.publication_id, p.request_id, i.store_id, @now, @now
FROM procurement.rfq_publication_invites i
JOIN procurement.rfq_publications p ON p.id = i.publication_id
WHERE i.publication_id = @publication_id AND i.store_id = @store_id
ON CONFLICT (publication_id, store_id) DO NOTHING;

-- name: LockSellerResponseForStore :one
SELECT * FROM procurement.seller_responses WHERE publication_id = @publication_id AND store_id = @store_id FOR UPDATE;

-- name: LockRequestConversationDeleted :one
SELECT (deleted_at IS NOT NULL)::boolean AS deleted FROM procurement.conversations WHERE request_id = @request_id FOR SHARE;

-- name: ListDeletedConversationRequests :many
SELECT request_id FROM procurement.conversations WHERE request_id = ANY(@request_ids::uuid[]) AND deleted_at IS NOT NULL;

-- name: PublicationRequesterGone :one
SELECT (p.buyer_id IS NULL OR EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() c WHERE c.buyer_id = p.buyer_id))::boolean AS requester_gone
FROM procurement.rfq_publications p WHERE p.id = @id;

-- name: HasActiveAcceptance :one
SELECT EXISTS (SELECT 1 FROM procurement.buyer_quote_acceptances WHERE request_id = @request_id AND state = 'ACTIVE') AS active;

-- name: ListActiveAcceptanceRequests :many
SELECT DISTINCT request_id FROM procurement.buyer_quote_acceptances WHERE request_id = ANY(@request_ids::uuid[]) AND state = 'ACTIVE';

-- name: ListStoreAcceptances :many
SELECT publication_id, order_no, seller_response_version FROM procurement.buyer_quote_acceptances
WHERE store_id = @store_id AND publication_id = ANY(@publication_ids::uuid[]) AND state = 'ACTIVE';

-- name: ListActiveRevisions :many
SELECT * FROM procurement.request_revisions WHERE request_id = ANY(@request_ids::uuid[]) AND status = 'ACTIVE';

-- name: GetSellerResponseVersionByKey :one
SELECT * FROM procurement.seller_response_versions WHERE seller_response_id = @seller_response_id AND client_request_id = @client_request_id;

-- name: InsertSellerResponseVersion :one
INSERT INTO procurement.seller_response_versions (
    id, seller_response_id, version, response_type, spec_note, offered_quantity, currency, goods_amount, shipping_amount, total_amount, handling_days,
    promised_delivery_date, valid_until, terms_note, deviation_disclosure, publication_version, client_request_id, submitted_at, created_at)
VALUES (
    @id, @seller_response_id, @version, @response_type, @spec_note, @offered_quantity, @currency, @goods_amount, @shipping_amount, @total_amount, @handling_days,
    @promised_delivery_date, @valid_until, @terms_note, @deviation_disclosure, @publication_version, @client_request_id, @now, @now)
RETURNING *;

-- name: BumpSellerResponseVersion :execrows
UPDATE procurement.seller_responses SET latest_version = @version::int, updated_at = @now::timestamptz
WHERE id = @id AND latest_version = @expected_version::int;

-- name: WithdrawSellerResponse :execrows
UPDATE procurement.seller_responses
SET withdrawn_version = @version::int, withdrawn_at = @now::timestamptz, withdrawn_reason_code = sqlc.narg('reason_code')::text, updated_at = @now::timestamptz
WHERE id = @id AND latest_version = @version::int;

-- name: DeclineSellerResponse :execrows
UPDATE procurement.seller_responses
SET write_closed_at = @now::timestamptz, write_closed_reason = 'DECLINED', write_closed_reason_code = sqlc.narg('reason_code')::text, updated_at = @now::timestamptz
WHERE id = @id AND write_closed_at IS NULL;
