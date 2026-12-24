
-- name: InsertInactiveAuthor :execrows
INSERT INTO social.inactive_authors (buyer_id, since)
VALUES (sqlc.arg(buyer_id), sqlc.arg(since))
ON CONFLICT (buyer_id) DO NOTHING;

-- name: LockAuthorComments :many
SELECT id, post_id, parent_id FROM social.comments
WHERE actor_kind = 'BUYER' AND actor_id = sqlc.arg(buyer_id)
ORDER BY id
FOR NO KEY UPDATE;

-- name: LockAuthorForumEntries :many
SELECT id, parent_id FROM social.forum_entries
WHERE actor_kind = 'BUYER' AND actor_id = sqlc.arg(buyer_id)
ORDER BY id
FOR NO KEY UPDATE;

-- name: MissingInactiveAuthors :many
SELECT b.buyer_id FROM buyer.pub_inactive_buyers() AS b
WHERE NOT EXISTS (SELECT 1 FROM social.inactive_authors AS ia WHERE ia.buyer_id = b.buyer_id)
ORDER BY b.buyer_id;

-- name: AuthorIsInactive :one
SELECT EXISTS (SELECT 1 FROM social.inactive_authors WHERE buyer_id = sqlc.arg(actor_id) AND sqlc.arg(actor_kind)::text = 'BUYER');

-- name: LockAuthorPostLikes :many
SELECT post_id FROM social.post_likes WHERE buyer_id = sqlc.arg(buyer_id) ORDER BY post_id FOR UPDATE;

-- name: LockAuthorPostShares :many
SELECT post_id FROM social.post_shares WHERE buyer_id = sqlc.arg(buyer_id) ORDER BY post_id FOR UPDATE;

-- name: LockAuthorCommentLikes :many
SELECT comment_id FROM social.comment_likes WHERE actor_kind = 'BUYER' AND actor_id = sqlc.arg(buyer_id) ORDER BY comment_id FOR UPDATE;

-- name: AuthorEngagement :many
SELECT 'POST_LIKE'::text AS kind, post_id AS id, NULL::uuid AS post_id FROM social.post_likes WHERE post_likes.buyer_id = sqlc.arg(buyer_id)
UNION ALL
SELECT 'POST_SHARE'::text, post_id, NULL::uuid FROM social.post_shares WHERE post_shares.buyer_id = sqlc.arg(buyer_id)
UNION ALL
SELECT 'COMMENT_LIKE'::text, l.comment_id, c.post_id FROM social.comment_likes AS l JOIN social.comments AS c ON c.id = l.comment_id
WHERE l.actor_kind = 'BUYER' AND l.actor_id = sqlc.arg(buyer_id);

-- name: AuthorForumStores :many
SELECT DISTINCT store_id FROM social.forum_entries WHERE actor_kind = 'BUYER' AND actor_id = sqlc.arg(buyer_id) ORDER BY store_id;

-- name: UncountAuthorPostLikes :exec
UPDATE social.post_stats SET like_count = like_count - 1
WHERE post_id IN (SELECT l.post_id FROM social.post_likes AS l WHERE l.buyer_id = sqlc.arg(buyer_id));

-- name: UncountAuthorPostShares :exec
UPDATE social.post_stats SET share_count = share_count - 1
WHERE post_id IN (SELECT s.post_id FROM social.post_shares AS s WHERE s.buyer_id = sqlc.arg(buyer_id));

-- name: UncountAuthorCommentLikes :exec
UPDATE social.comment_stats SET like_count = like_count - 1
WHERE comment_id IN (SELECT l.comment_id FROM social.comment_likes AS l WHERE l.actor_kind = 'BUYER' AND l.actor_id = sqlc.arg(buyer_id));
