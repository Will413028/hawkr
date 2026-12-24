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
DELETE FROM procurement.agent_runs WHERE request_id = @request_id;

-- name: DeleteRequestTurns :execrows
DELETE FROM procurement.turns WHERE request_id = @request_id;

-- name: DeleteUnexecutedApprovals :execrows
DELETE FROM procurement.rfq_publication_approvals a
WHERE a.request_id = ANY(@request_ids::uuid[])
  AND NOT EXISTS (SELECT 1 FROM procurement.rfq_publications p WHERE p.approval_id = a.id);

-- name: DeleteRequestRow :execrows
DELETE FROM procurement.requests WHERE id = @id;
