-- name: InsertImageClearance :exec
INSERT INTO contentmatch.image_clearances (id, pdq_hash, account_ids, admin_id, created_at)
VALUES (sqlc.arg(id), sqlc.arg(pdq_hash), sqlc.arg(account_ids), sqlc.arg(admin_id), sqlc.arg(created_at));

-- name: WithdrawImageClearance :execrows
UPDATE contentmatch.image_clearances
SET withdrawn_at = sqlc.arg(at)::timestamptz, withdrawn_by_admin_id = sqlc.arg(admin_id)::bigint
WHERE id = sqlc.arg(id) AND withdrawn_at IS NULL;

-- name: ImageClearancesOfAccount :many
SELECT pdq_hash, created_at
FROM contentmatch.image_clearances
WHERE withdrawn_at IS NULL AND account_ids @> ARRAY[sqlc.arg(account_id)::bigint]
ORDER BY created_at DESC, id;
