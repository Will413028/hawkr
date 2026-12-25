-- name: LockBuyerRevisions :many
SELECT v.id FROM procurement.request_revisions v JOIN procurement.requests r ON r.id = v.request_id
WHERE r.buyer_id = @buyer_id
ORDER BY v.id
FOR UPDATE OF v;

-- name: LockBuyerRequests :many
SELECT id FROM procurement.requests WHERE buyer_id = @buyer_id ORDER BY id FOR UPDATE;

-- name: LockBuyerRuns :many
SELECT id FROM procurement.agent_runs WHERE buyer_id = @buyer_id ORDER BY id FOR UPDATE;

-- name: ListBuyerRequestStores :many
SELECT DISTINCT p.request_id, i.store_id
FROM procurement.rfq_publications p JOIN procurement.rfq_publication_invites i ON i.publication_id = p.id
WHERE p.buyer_id = @buyer_id
ORDER BY p.request_id, i.store_id;

-- name: ListRequestStores :many
SELECT DISTINCT i.store_id
FROM procurement.rfq_publications p JOIN procurement.rfq_publication_invites i ON i.publication_id = p.id
WHERE p.request_id = @request_id
ORDER BY i.store_id;

-- name: DeleteBuyerConversations :execrows
DELETE FROM procurement.conversations WHERE buyer_id = @buyer_id;

-- name: DeleteBuyerRuns :execrows
DELETE FROM procurement.agent_runs WHERE buyer_id = @buyer_id;

-- name: DeleteBuyerCandidateSets :execrows
DELETE FROM procurement.candidate_sets s
WHERE s.buyer_id = @buyer_id::bigint AND s.request_id <> ALL(@kept_requests::uuid[])
  AND NOT EXISTS (SELECT 1 FROM procurement.rfq_publication_approvals a WHERE a.candidate_set_id = s.id);

-- name: AnonymizeBuyerCandidateSets :execrows
UPDATE procurement.candidate_sets SET buyer_id = NULL WHERE buyer_id = @buyer_id AND request_id <> ALL(@kept_requests::uuid[]);

-- name: DeleteBuyerShortlists :execrows
DELETE FROM procurement.buyer_shortlist_entries
WHERE request_id IN (SELECT id FROM procurement.requests WHERE buyer_id = @buyer_id) AND request_id <> ALL(@kept_requests::uuid[]);

-- name: DeleteUnpublishedBuyerRequests :execrows
DELETE FROM procurement.requests r
WHERE r.buyer_id = @buyer_id
  AND NOT EXISTS (SELECT 1 FROM procurement.rfq_publications p WHERE p.request_id = r.id);

-- name: AnonymizeBuyerApprovals :execrows
UPDATE procurement.rfq_publication_approvals SET buyer_id = NULL WHERE buyer_id = @buyer_id AND request_id <> ALL(@kept_requests::uuid[]);

-- name: AnonymizeBuyerPublications :execrows
UPDATE procurement.rfq_publications SET buyer_id = NULL WHERE buyer_id = @buyer_id AND request_id <> ALL(@kept_requests::uuid[]);

-- name: AnonymizeBuyerAcceptances :execrows
UPDATE procurement.buyer_quote_acceptances SET buyer_id = NULL, request_hash = NULL
WHERE buyer_id = @buyer_id AND request_id <> ALL(@kept_requests::uuid[]);

-- name: AnonymizeBuyerRequests :execrows
UPDATE procurement.requests SET buyer_id = NULL WHERE buyer_id = @buyer_id AND id <> ALL(@kept_requests::uuid[]);

-- name: DeleteBuyerUsage :execrows
DELETE FROM procurement.usage WHERE buyer_id = @buyer_id;

-- name: ListBuyerUnfinishedRunIDs :many
SELECT id FROM procurement.agent_runs
WHERE buyer_id = @buyer_id AND status IN ('QUEUED', 'RUNNING', 'CANCEL_REQUESTED', 'WAITING_FOR_INPUT')
ORDER BY id;

-- name: MarkBuyerPublicationsDeactivated :execrows
UPDATE procurement.rfq_publications SET requester_deactivated_at = @now::timestamptz
WHERE id IN (
    SELECT p.id FROM procurement.rfq_publications p
    WHERE p.buyer_id = @buyer_id AND p.requester_deactivated_at IS NULL
    ORDER BY p.id
    FOR UPDATE
);

-- name: ListErasableBuyersWithProcurementData :many
SELECT d.buyer_id::bigint AS buyer_id FROM (
    SELECT buyer_id FROM procurement.requests
    UNION SELECT buyer_id FROM procurement.conversations
    UNION SELECT buyer_id FROM procurement.agent_runs
    UNION SELECT buyer_id FROM procurement.candidate_sets
    UNION SELECT buyer_id FROM procurement.usage
    UNION SELECT buyer_id FROM procurement.deleted_run_keys
) d
WHERE d.buyer_id > @after_id::bigint
  AND d.buyer_id IN (SELECT e.buyer_id FROM buyer.pub_erasable_buyers() e)
ORDER BY d.buyer_id
LIMIT @max_rows::int;
