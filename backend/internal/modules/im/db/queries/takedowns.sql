
-- name: LockMessagesForTakedown :many
SELECT m.id, m.conversation_id, c.buyer_id, c.store_id, m.seq, m.sender_kind FROM im.messages AS m
JOIN im.conversations AS c ON c.id = m.conversation_id
WHERE m.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY m.id
FOR NO KEY UPDATE OF m;

-- name: MessageContentsByIDs :many
SELECT m.id, c.store_id, COALESCE(m.content, '')::text AS body FROM im.messages AS m
JOIN im.conversations AS c ON c.id = m.conversation_id
WHERE m.id = ANY(sqlc.arg(ids)::uuid[]);

-- name: InsertContentTakedowns :exec
INSERT INTO im.content_takedowns (measure_id, message_id)
SELECT sqlc.arg(measure_id)::uuid, m.id FROM im.messages AS m
WHERE m.id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY m.id;

-- name: DeleteContentTakedowns :exec
DELETE FROM im.content_takedowns WHERE measure_id = sqlc.arg(measure_id);

-- name: MessageVisible :one
SELECT EXISTS (SELECT 1 FROM im.messages AS m
               JOIN im.conversations AS c ON c.id = m.conversation_id
               WHERE m.id = sqlc.arg(id)::uuid AND m.erased_at IS NULL
                 AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = c.buyer_id));
