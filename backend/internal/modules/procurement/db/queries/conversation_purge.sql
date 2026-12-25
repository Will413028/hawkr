-- name: ListExpiredConversations :many
SELECT id, buyer_id, updated_at FROM procurement.conversations
WHERE deleted_at IS NULL AND updated_at <= @cutoff AND (updated_at, id) > (@after_updated_at::timestamptz, @after_id::uuid)
ORDER BY updated_at, id
LIMIT @page_size;

-- name: ConversationExpirable :one
SELECT EXISTS (
    SELECT 1 FROM procurement.conversations c
    WHERE c.id = @id AND c.buyer_id = @buyer_id AND c.deleted_at IS NULL
      AND c.updated_at <= @cutoff::timestamptz
      AND NOT EXISTS (SELECT 1 FROM procurement.agent_runs r WHERE r.request_id = c.request_id AND r.created_at > @cutoff::timestamptz)
      AND NOT EXISTS (
          SELECT 1 FROM procurement.rfq_publications p JOIN procurement.rfq_publication_approvals a ON a.id = p.approval_id
          WHERE p.request_id = c.request_id AND a.response_deadline >= @today::date)
      AND NOT EXISTS (
          SELECT 1 FROM procurement.seller_responses s
          JOIN procurement.seller_response_versions v ON v.seller_response_id = s.id AND v.version = s.latest_version
          WHERE s.request_id = c.request_id AND s.withdrawn_version IS DISTINCT FROM s.latest_version AND s.write_closed_at IS NULL
            AND v.valid_until >= @now::timestamptz)
      AND NOT EXISTS (SELECT 1 FROM procurement.buyer_quote_acceptances q WHERE q.request_id = c.request_id AND q.order_data_cleared_at IS NULL)
      AND NOT EXISTS (SELECT 1 FROM procurement.rfq_publications p WHERE p.request_id = c.request_id AND p.published_at > @cutoff::timestamptz)
      AND NOT EXISTS (
          SELECT 1 FROM procurement.candidates k JOIN procurement.candidate_sets cs ON cs.id = k.candidate_set_id
          WHERE cs.request_id = c.request_id AND k.selected_at > @cutoff::timestamptz)
      AND NOT EXISTS (SELECT 1 FROM procurement.buyer_shortlist_entries e WHERE e.request_id = c.request_id AND e.updated_at > @cutoff::timestamptz)
      AND NOT EXISTS (SELECT 1 FROM procurement.buyer_quote_acceptances q WHERE q.request_id = c.request_id AND q.created_at > @cutoff::timestamptz)
      AND NOT EXISTS (SELECT 1 FROM procurement.seller_responses s WHERE s.request_id = c.request_id AND s.updated_at > @cutoff::timestamptz)
) AS expirable;

-- name: LockRequestRevisions :many
SELECT id FROM procurement.request_revisions WHERE request_id = @request_id ORDER BY id FOR UPDATE;

-- name: LockRequestRow :one
SELECT id FROM procurement.requests WHERE id = @id FOR UPDATE;

-- name: LockConversationRow :one
SELECT id FROM procurement.conversations WHERE id = @id FOR UPDATE;

-- name: RequestHasPublication :one
SELECT EXISTS (SELECT 1 FROM procurement.rfq_publications WHERE request_id = @request_id) AS published;

-- name: DeleteRequestRuns :execrows
WITH gone AS (
    DELETE FROM procurement.agent_runs WHERE request_id = @request_id RETURNING buyer_id, client_request_id
)
INSERT INTO procurement.deleted_run_keys (buyer_id, client_request_id, deleted_at)
SELECT buyer_id, client_request_id, @now::timestamptz FROM gone
ON CONFLICT (buyer_id, client_request_id) DO UPDATE SET deleted_at = EXCLUDED.deleted_at;

-- name: RunKeyDeleted :one
SELECT EXISTS (SELECT 1 FROM procurement.deleted_run_keys WHERE buyer_id = @buyer_id AND client_request_id = @client_request_id) AS deleted;

-- name: PurgeDeletedRunKeys :execrows
DELETE FROM procurement.deleted_run_keys WHERE deleted_at < @cutoff;

-- name: DeleteBuyerDeletedRunKeys :execrows
DELETE FROM procurement.deleted_run_keys WHERE buyer_id = @buyer_id;

-- name: DeleteDeadRevisions :execrows
WITH RECURSIVE kept AS (
    SELECT r.id, r.parent_revision_id FROM procurement.request_revisions r
    WHERE r.request_id = ANY(@request_ids::uuid[]) AND (
        r.status = 'ACTIVE'
        OR EXISTS (SELECT 1 FROM procurement.rfq_publications p WHERE p.request_revision_id = r.id)
        OR EXISTS (SELECT 1 FROM procurement.rfq_publication_approvals a WHERE a.request_revision_id = r.id)
        OR EXISTS (
            SELECT 1 FROM procurement.candidate_sets cs JOIN procurement.rfq_publication_approvals a ON a.candidate_set_id = cs.id
            WHERE cs.request_revision_id = r.id))
    UNION
    SELECT v.id, v.parent_revision_id FROM procurement.request_revisions v JOIN kept k ON v.id = k.parent_revision_id
)
DELETE FROM procurement.request_revisions d
WHERE d.request_id = ANY(@request_ids::uuid[]) AND d.id NOT IN (SELECT kept.id FROM kept);

-- name: BlankUnsentRevisionText :execrows
UPDATE procurement.request_revisions r
SET item = NULL, item_resolution_kind = NULL, item_resolution_label = NULL, item_resolution_category_id = NULL, spec = NULL
WHERE r.request_id = ANY(@request_ids::uuid[])
  AND NOT EXISTS (SELECT 1 FROM procurement.rfq_publications p WHERE p.request_revision_id = r.id)
  AND NOT EXISTS (SELECT 1 FROM procurement.rfq_publication_approvals a WHERE a.request_revision_id = r.id);

-- name: DeleteRequestTurns :execrows
DELETE FROM procurement.turns WHERE request_id = @request_id;

-- name: DeleteUnexecutedApprovals :execrows
DELETE FROM procurement.rfq_publication_approvals a
WHERE a.request_id = ANY(@request_ids::uuid[])
  AND NOT EXISTS (SELECT 1 FROM procurement.rfq_publications p WHERE p.approval_id = a.id);

-- name: DeleteRequestRow :execrows
DELETE FROM procurement.requests WHERE id = @id;
