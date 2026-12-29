-- name: InsertMatchEvent :exec
INSERT INTO contentmatch.match_events (
    id, created_at, content_kind, content_id, content_identity, owner_account_id, bank_entry_id,
    entry_measure_id, root_measure_id, entry_content_kind, entry_content_id, pdq_distance, title_jaccard, content_asset_id, entry_pdq_hash
)
VALUES (
    sqlc.arg(id), sqlc.arg(created_at), sqlc.arg(content_kind), sqlc.arg(content_id), sqlc.arg(content_identity), sqlc.arg(owner_account_id), sqlc.arg(bank_entry_id),
    sqlc.arg(entry_measure_id), sqlc.arg(root_measure_id), sqlc.arg(entry_content_kind), sqlc.arg(entry_content_id), sqlc.arg(pdq_distance), sqlc.arg(title_jaccard),
    sqlc.arg(content_asset_id), sqlc.arg(entry_pdq_hash)
);

-- name: MatchEventsByEntryMeasure :many
SELECT id, created_at, content_kind, content_id, content_identity, owner_account_id, bank_entry_id,
       entry_measure_id, root_measure_id, entry_content_kind, entry_content_id, pdq_distance, title_jaccard, content_asset_id, entry_pdq_hash
FROM contentmatch.match_events
WHERE entry_measure_id = sqlc.arg(entry_measure_id)
ORDER BY created_at, id;

-- name: MatchEventByID :one
SELECT id, created_at, content_kind, content_id, content_identity, owner_account_id, bank_entry_id,
       entry_measure_id, root_measure_id, entry_content_kind, entry_content_id, pdq_distance, title_jaccard, content_asset_id, entry_pdq_hash
FROM contentmatch.match_events
WHERE id = sqlc.arg(id);

-- name: ContentsAffectedByEntries :many
SELECT content_kind, content_id
FROM (
    SELECT e.content_kind, e.content_id FROM contentmatch.match_events e WHERE e.bank_entry_id = ANY(sqlc.arg(entry_ids)::uuid[])
    UNION
    SELECT b.content_kind, b.content_id FROM contentmatch.bank_entries b WHERE b.id = ANY(sqlc.arg(entry_ids)::uuid[])
) AS affected
WHERE (content_kind, content_id) > (sqlc.arg(after_kind)::text, sqlc.arg(after_id)::uuid)
ORDER BY content_kind, content_id
LIMIT sqlc.arg(page_size)::int;
