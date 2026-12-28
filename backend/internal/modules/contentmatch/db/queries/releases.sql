-- name: InsertMatchRelease :exec
INSERT INTO contentmatch.match_releases (content_kind, content_id, content_identity, root_measure_id)
SELECT e.content_kind, e.content_id, e.content_identity, e.root_measure_id
FROM contentmatch.match_events e
WHERE e.id = sqlc.arg(match_event_id)
ON CONFLICT (content_kind, content_id, content_identity, root_measure_id) DO NOTHING;

-- name: ReleasedRootMeasures :many
SELECT root_measure_id
FROM contentmatch.match_releases
WHERE content_kind = sqlc.arg(content_kind) AND content_id = sqlc.arg(content_id) AND content_identity = sqlc.arg(content_identity);

-- name: DeleteOrphanedMatchReleases :execrows
WITH picked AS (
    SELECT r.content_kind, r.content_id, r.content_identity, r.root_measure_id
    FROM contentmatch.match_releases r
    WHERE NOT EXISTS (SELECT 1 FROM contentmatch.bank_entries b WHERE b.root_measure_id = r.root_measure_id)
    LIMIT sqlc.arg(batch_size)::int
    FOR UPDATE OF r SKIP LOCKED
)
DELETE FROM contentmatch.match_releases d
USING picked
WHERE d.content_kind = picked.content_kind AND d.content_id = picked.content_id
  AND d.content_identity = picked.content_identity AND d.root_measure_id = picked.root_measure_id;
