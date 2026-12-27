-- name: SharedBankAccountPendingAccounts :many
SELECT h.account_id::bigint AS account_id
FROM seller.pub_bank_account_hits(sqlc.arg(at)::timestamptz) h
JOIN moderation.measures m ON m.id = h.source_id
WHERE m.id = sqlc.arg(measure_id)::uuid AND h.account_id <> m.account_id AND NOT h.restricted AND h.first_hit_at > m.created_at
  AND NOT EXISTS (SELECT 1 FROM moderation.measure_linked_reviews r WHERE r.measure_id = m.id AND r.account_id = h.account_id)
ORDER BY h.account_id;

-- name: MeasureLinkedReviews :many
SELECT account_id, reviewed_at
FROM moderation.measure_linked_reviews
WHERE measure_id = $1
ORDER BY account_id;

-- name: MarkLinkedAccountReviewed :execrows
INSERT INTO moderation.measure_linked_reviews (measure_id, account_id, reviewed_at, reviewed_by_admin_id)
VALUES (sqlc.arg(measure_id), sqlc.arg(account_id), sqlc.arg(now), sqlc.arg(admin_id))
ON CONFLICT DO NOTHING;
