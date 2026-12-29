-- name: InsertMatchCorrection :exec
INSERT INTO moderation.match_corrections (
    id, entry, reason, match_event_id, measure_id, match_review_id, disabled_sample_ids, clearance_id, admin_id, created_at
)
VALUES (
    sqlc.arg(id), sqlc.arg(entry), sqlc.arg(reason), sqlc.arg(match_event_id), sqlc.narg(measure_id), sqlc.narg(match_review_id),
    sqlc.arg(disabled_sample_ids), sqlc.narg(clearance_id), sqlc.arg(admin_id), sqlc.arg(created_at)
);

-- name: MatchCorrectionByID :one
SELECT sqlc.embed(c), r.admin_id AS reactivated_by_admin_id, r.created_at AS reactivated_at
FROM moderation.match_corrections c
LEFT JOIN moderation.match_correction_reactivations r ON r.correction_id = c.id
WHERE c.id = sqlc.arg(id);

-- name: MatchCorrectionsOfMeasure :many
SELECT sqlc.embed(c), r.admin_id AS reactivated_by_admin_id, r.created_at AS reactivated_at
FROM moderation.match_corrections c
LEFT JOIN moderation.match_correction_reactivations r ON r.correction_id = c.id
WHERE c.measure_id = sqlc.arg(measure_id)::uuid
ORDER BY c.created_at, c.id;

-- name: MatchCorrectionsOfReview :many
SELECT sqlc.embed(c), r.admin_id AS reactivated_by_admin_id, r.created_at AS reactivated_at
FROM moderation.match_corrections c
LEFT JOIN moderation.match_correction_reactivations r ON r.correction_id = c.id
WHERE c.match_review_id = sqlc.arg(match_review_id)::uuid
ORDER BY c.created_at, c.id;

-- name: InsertMatchCorrectionReactivation :execrows
INSERT INTO moderation.match_correction_reactivations (correction_id, admin_id, created_at)
VALUES (sqlc.arg(correction_id), sqlc.arg(admin_id), sqlc.arg(created_at))
ON CONFLICT (correction_id) DO NOTHING;

-- name: CountLiftedContentMatchMeasures :one
SELECT count(DISTINCT measure_id) AS lifted,
       count(DISTINCT measure_id) FILTER (WHERE reason = 'WRONG_SAMPLE') AS wrong_sample
FROM moderation.match_corrections
WHERE measure_id IS NOT NULL AND created_at >= sqlc.arg(from_time) AND created_at < sqlc.arg(to_time);

-- name: CountImageChoices :one
SELECT count(*) AS chosen,
       count(*) FILTER (WHERE cardinality(mc.violating_asset_ids) = 0) AS without_violating_images
FROM moderation.measure_contents mc
JOIN moderation.measures m ON m.id = mc.measure_id
WHERE mc.violating_asset_ids IS NOT NULL AND m.created_at >= sqlc.arg(from_time) AND m.created_at < sqlc.arg(to_time);
