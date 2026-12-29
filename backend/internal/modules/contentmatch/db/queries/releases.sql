-- name: InsertMatchRelease :exec
INSERT INTO contentmatch.match_releases AS r (content_kind, content_id, content_identity, owner_account_id, sample_ids)
SELECT e.content_kind, e.content_id, e.content_identity, e.owner_account_id,
       ARRAY(
           SELECT b.id FROM contentmatch.bank_entries b
           WHERE b.owner_account_id = e.owner_account_id AND e.content_kind = ANY(b.applicable_kinds) AND b.disabled_at IS NULL
           UNION
           SELECT l.id FROM contentmatch.bank_entries l
           WHERE l.linked_account_ids @> ARRAY[e.owner_account_id] AND e.content_kind = ANY(l.applicable_kinds) AND l.disabled_at IS NULL
       )::uuid[]
FROM contentmatch.match_events e
WHERE e.id = sqlc.arg(match_event_id)
ON CONFLICT (content_kind, content_id, content_identity) DO UPDATE SET sample_ids = ARRAY(SELECT DISTINCT u.id FROM unnest(r.sample_ids || EXCLUDED.sample_ids) AS u(id))::uuid[];

-- name: ReleasedSamples :one
SELECT sample_ids
FROM contentmatch.match_releases
WHERE content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id) AND content_identity = sqlc.arg(content_identity);

-- name: DeleteOrphanedMatchReleases :execrows
WITH picked AS (
    SELECT r.content_kind, r.content_id, r.content_identity
    FROM contentmatch.match_releases r
    WHERE NOT EXISTS (SELECT 1 FROM contentmatch.bank_entries b WHERE b.id = ANY(r.sample_ids))
    LIMIT sqlc.arg(batch_size)::int
    FOR UPDATE OF r SKIP LOCKED
)
DELETE FROM contentmatch.match_releases d
USING picked
WHERE d.content_kind = picked.content_kind AND d.content_id = picked.content_id AND d.content_identity = picked.content_identity;
