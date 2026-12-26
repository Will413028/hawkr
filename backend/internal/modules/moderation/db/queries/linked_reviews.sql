-- name: SharedBankAccountPendingAccounts :many
SELECT r.account_id::bigint AS account_id
FROM moderation.review_shared_bank_account(sqlc.arg(at)::timestamptz) r
WHERE r.measure_id = sqlc.arg(measure_id)::uuid
ORDER BY r.account_id;

-- name: MeasureLinkedReviews :many
SELECT account_id, reviewed_at
FROM moderation.measure_linked_reviews
WHERE measure_id = $1
ORDER BY account_id;

-- name: MarkLinkedAccountReviewed :execrows
INSERT INTO moderation.measure_linked_reviews (measure_id, account_id, reviewed_at, reviewed_by_admin_id)
VALUES (sqlc.arg(measure_id), sqlc.arg(account_id), sqlc.arg(now), sqlc.arg(admin_id))
ON CONFLICT DO NOTHING;
