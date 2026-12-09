-- name: GetHomeLayoutVersion :one
SELECT version
FROM discovery.home_layout_state
WHERE singleton;

-- name: LockHomeLayoutState :one
SELECT version
FROM discovery.home_layout_state
WHERE singleton
FOR UPDATE;

-- name: ListHomeBlocks :many
SELECT position, kind, collection_id, title, intro
FROM discovery.home_blocks
ORDER BY position;

-- name: UpdateHomeLayoutVersion :one
UPDATE discovery.home_layout_state
SET version = version + 1
WHERE singleton
RETURNING version;

-- name: DeleteHomeBlocks :exec
DELETE FROM discovery.home_blocks;

-- name: InsertHomeBlock :exec
INSERT INTO discovery.home_blocks (position, kind, collection_id, title, intro)
VALUES (sqlc.arg(position), sqlc.arg(kind), sqlc.narg(collection_id), sqlc.arg(title), sqlc.arg(intro));
