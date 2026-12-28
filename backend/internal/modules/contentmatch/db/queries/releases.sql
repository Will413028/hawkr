-- name: InsertMatchRelease :exec
INSERT INTO contentmatch.match_releases AS r (content_kind, content_id, content_identity, owner_account_id, samples_through)
SELECT e.content_kind, e.content_id, e.content_identity, e.owner_account_id, e.samples_through
FROM contentmatch.match_events e
WHERE e.id = sqlc.arg(match_event_id)
ON CONFLICT (content_kind, content_id, content_identity) DO UPDATE SET samples_through = greatest(r.samples_through, EXCLUDED.samples_through);

-- name: ReleasedThrough :one
SELECT coalesce(max(samples_through), 0)::bigint
FROM contentmatch.match_releases
WHERE content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id) AND content_identity = sqlc.arg(content_identity);

-- name: MeasuresSampledAfterEvent :many
SELECT DISTINCT b.measure_id
FROM contentmatch.match_events e
JOIN contentmatch.bank_entries b ON b.source_seq > e.samples_through
    AND e.content_kind = ANY(b.applicable_kinds)
    AND (b.owner_account_id = e.owner_account_id OR b.linked_account_ids @> ARRAY[e.owner_account_id])
WHERE e.id = sqlc.arg(match_event_id)
ORDER BY b.measure_id;

-- name: DeleteOrphanedMatchReleases :execrows
WITH picked AS (
    SELECT r.content_kind, r.content_id, r.content_identity
    FROM contentmatch.match_releases r
    WHERE NOT EXISTS (SELECT 1 FROM contentmatch.bank_entries b WHERE b.owner_account_id = r.owner_account_id AND b.source_seq <= r.samples_through)
      AND NOT EXISTS (SELECT 1 FROM contentmatch.bank_entries b WHERE b.linked_account_ids @> ARRAY[r.owner_account_id] AND b.source_seq <= r.samples_through)
    LIMIT sqlc.arg(batch_size)::int
    FOR UPDATE OF r SKIP LOCKED
)
DELETE FROM contentmatch.match_releases d
USING picked
WHERE d.content_kind = picked.content_kind AND d.content_id = picked.content_id AND d.content_identity = picked.content_identity;
