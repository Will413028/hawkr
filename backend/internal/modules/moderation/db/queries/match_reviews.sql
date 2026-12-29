-- name: ConfirmContentMatchMeasure :one
WITH advanced AS (
    UPDATE moderation.measures
    SET basis = 'VIOLATION',
        lead_finding_id = sqlc.arg(lead_finding_id),
        automated_decision = 'PARTIALLY',
        statement = sqlc.arg(statement)::text,
        current_revision = current_revision + 1,
        updated_at = sqlc.arg(now),
        version = version + 1
    WHERE id = sqlc.arg(id) AND version = sqlc.arg(expected_version) AND status = 'ENFORCED' AND basis = 'CONTRACT'
    RETURNING *
), history AS (
    INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, system_cause, created_at)
    SELECT id, current_revision, statement, ends_at, sqlc.arg(admin_id)::bigint, NULL, updated_at FROM advanced
)
SELECT * FROM advanced;

-- name: InsertMatchReview :one
INSERT INTO moderation.match_reviews (
    id, match_event_id, store_id, account_id, source_measure_id, content_kind, content_id, evidence_owner_kind, evidence_snapshot_id, measure_id, status,
    opened_at, due_at, created_at, updated_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(match_event_id), sqlc.arg(store_id), sqlc.arg(account_id), sqlc.arg(source_measure_id),
    sqlc.arg(content_kind), sqlc.arg(content_id), sqlc.narg(evidence_owner_kind), sqlc.narg(evidence_snapshot_id), sqlc.narg(measure_id), sqlc.arg(status),
    sqlc.arg(opened_at), sqlc.arg(due_at), sqlc.arg(created_at), sqlc.arg(updated_at)
)
RETURNING *;

-- name: MatchReviewByID :one
SELECT * FROM moderation.match_reviews WHERE id = sqlc.arg(id)::uuid;

-- name: OpenMatchReviewOfContent :one
SELECT * FROM moderation.match_reviews
WHERE content_kind = sqlc.arg(content_kind)::text AND content_id = sqlc.arg(content_id)::uuid AND status = 'OPEN';

-- name: OpenMatchReviewsOfMeasures :many
SELECT *
FROM moderation.match_reviews
WHERE status = 'OPEN'
  AND (source_measure_id = ANY(sqlc.arg(affected_ids)::uuid[]) OR measure_id = ANY(sqlc.arg(affected_ids)::uuid[]))
ORDER BY id;

-- name: MatchReviewsByIDs :many
SELECT *
FROM moderation.match_reviews
WHERE id = ANY(sqlc.arg(ids)::uuid[])
ORDER BY id;

-- name: CloseMatchReview :one
UPDATE moderation.match_reviews
SET status = sqlc.arg(status)::text,
    measure_id = COALESCE(sqlc.narg(measure_id)::uuid, measure_id),
    closed_at = sqlc.arg(now),
    closed_by_admin_id = sqlc.narg(admin_id)::bigint,
    closed_by_system_cause = sqlc.narg(system_cause)::text,
    version = version + 1,
    updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id)::uuid AND status = 'OPEN'
RETURNING *;

-- name: VoidOpenMatchReviews :many
UPDATE moderation.match_reviews
SET status = 'VOIDED',
    closed_at = sqlc.arg(now),
    closed_by_admin_id = sqlc.narg(admin_id)::bigint,
    closed_by_system_cause = sqlc.narg(system_cause)::text,
    version = version + 1,
    updated_at = sqlc.arg(now)
WHERE status = 'OPEN'
  AND (source_measure_id = ANY(sqlc.arg(affected_ids)::uuid[]) OR measure_id = ANY(sqlc.arg(affected_ids)::uuid[]))
  AND (sqlc.narg(skip_id)::uuid IS NULL OR id <> sqlc.narg(skip_id)::uuid)
RETURNING *;

-- name: VoidOpenMatchReviewsByStores :many
UPDATE moderation.match_reviews
SET status = 'VOIDED',
    closed_at = sqlc.arg(now),
    closed_by_admin_id = NULL,
    closed_by_system_cause = 'STORE_CLOSED',
    version = version + 1,
    updated_at = sqlc.arg(now)
WHERE store_id = ANY(sqlc.arg(store_ids)::bigint[])
  AND status = 'OPEN'
RETURNING *;

-- name: ConfirmedMatchReviewsToReopenByEvents :many
SELECT r.id, r.account_id, r.store_id, r.measure_id, r.source_measure_id,
       m.account_id AS measure_account_id, src.account_id AS source_account_id
FROM moderation.match_reviews r
JOIN moderation.measures m ON m.id = r.measure_id AND m.status = 'ENFORCED'
JOIN moderation.measures src ON src.id = r.source_measure_id AND src.status = 'ENFORCED'
WHERE r.match_event_id = ANY(sqlc.arg(event_ids)::uuid[])
  AND r.status = 'CONFIRMED'
  AND NOT (r.source_measure_id = ANY(sqlc.arg(affected_ids)::uuid[]))
  AND NOT (r.measure_id = ANY(sqlc.arg(affected_ids)::uuid[]))
ORDER BY r.id;

-- name: LockMatchReviewsForReopen :many
SELECT id FROM moderation.match_reviews
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND status = 'CONFIRMED'
ORDER BY id
FOR UPDATE;

-- name: ReopenMatchReviewsByIDs :many
UPDATE moderation.match_reviews
SET status = 'OPEN',
    opened_at = sqlc.arg(opened_at),
    due_at = sqlc.arg(due_at),
    closed_at = NULL,
    closed_by_admin_id = NULL,
    closed_by_system_cause = NULL,
    version = version + 1,
    updated_at = sqlc.arg(opened_at)
WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND status = 'CONFIRMED'
RETURNING *;

-- name: MatchReviewOfMeasure :one
SELECT * FROM moderation.match_reviews
WHERE measure_id = sqlc.arg(measure_id)::uuid
ORDER BY opened_at DESC, id DESC
LIMIT 1;

-- name: LiveMatchReviewsOfContent :many
SELECT r.* FROM moderation.match_reviews r
LEFT JOIN moderation.measures m ON m.id = r.measure_id
WHERE r.content_kind = sqlc.arg(content_kind)::text AND r.content_id = sqlc.arg(content_id)::uuid
  AND (r.status = 'OPEN' OR (r.status = 'CONFIRMED' AND m.status = 'ENFORCED'))
ORDER BY r.opened_at, r.id;
