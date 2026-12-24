-- name: AddBlockedBuyer :execrows
INSERT INTO buyer.blocked_buyers (blocker_buyer_id, blocked_buyer_id, created_at)
VALUES ($1, $2, $3)
ON CONFLICT (blocker_buyer_id, blocked_buyer_id) DO NOTHING;

-- name: RemoveBlockedBuyer :execrows
DELETE
FROM buyer.blocked_buyers
WHERE blocker_buyer_id = $1 AND blocked_buyer_id = $2;

-- name: ListBlockedBuyers :many
SELECT k.blocked_buyer_id, k.created_at
FROM buyer.blocked_buyers k
JOIN buyer.buyers b ON b.buyer_id = k.blocked_buyer_id AND b.status <> 'CLOSED'
WHERE k.blocker_buyer_id = @blocker_buyer_id
  AND (NOT @has_after::boolean OR (k.created_at, k.blocked_buyer_id) < (@after_time::timestamptz, @after_id::bigint))
ORDER BY k.created_at DESC, k.blocked_buyer_id DESC
LIMIT @page_limit;

-- name: IsBlockedBetweenBuyers :one
SELECT EXISTS(SELECT 1
FROM buyer.blocked_buyers
WHERE (blocker_buyer_id = @buyer_a AND blocked_buyer_id = @buyer_b) OR (blocker_buyer_id = @buyer_b AND blocked_buyer_id = @buyer_a));

-- name: AddBlockedStore :execrows
INSERT INTO buyer.blocked_stores (blocker_buyer_id, store_id, created_at)
VALUES ($1, $2, $3)
ON CONFLICT (blocker_buyer_id, store_id) DO NOTHING;

-- name: RemoveBlockedStore :execrows
DELETE
FROM buyer.blocked_stores
WHERE blocker_buyer_id = $1 AND store_id = $2;

-- name: ListBlockedStores :many
SELECT store_id, created_at
FROM buyer.blocked_stores
WHERE blocker_buyer_id = @blocker_buyer_id
  AND (NOT @has_after::boolean OR (created_at, store_id) < (@after_time::timestamptz, @after_id::bigint))
ORDER BY created_at DESC, store_id DESC
LIMIT @page_limit;

-- name: IsBlockingStore :one
SELECT EXISTS(SELECT 1
FROM buyer.blocked_stores
WHERE blocker_buyer_id = $1 AND store_id = $2);

-- name: ClearBlockedStores :exec
DELETE
FROM buyer.blocked_stores
WHERE blocker_buyer_id = $1;

-- name: ClearBlockedBuyers :exec
DELETE
FROM buyer.blocked_buyers
WHERE blocker_buyer_id = $1;

-- name: LockBlocksAgainstBuyer :many
SELECT k.blocker_buyer_id, b.account_id AS blocker_account_id
FROM buyer.blocked_buyers AS k
JOIN buyer.buyers AS b ON b.buyer_id = k.blocker_buyer_id
WHERE k.blocked_buyer_id = sqlc.arg(buyer_id)
ORDER BY k.blocker_buyer_id
FOR UPDATE OF k;

-- name: DeleteBlocksAgainstBuyer :exec
DELETE
FROM buyer.blocked_buyers
WHERE blocked_buyer_id = sqlc.arg(buyer_id) AND blocker_buyer_id = ANY(sqlc.arg(blocker_buyer_ids)::bigint[]);

-- name: ListErasableBlockedBuyers :many
SELECT DISTINCT k.blocked_buyer_id
FROM buyer.blocked_buyers AS k
JOIN buyer.buyers AS b ON b.buyer_id = k.blocked_buyer_id
WHERE b.erasable_at IS NOT NULL AND k.blocked_buyer_id > sqlc.arg(after_buyer_id)
ORDER BY k.blocked_buyer_id
LIMIT sqlc.arg(max_rows);
