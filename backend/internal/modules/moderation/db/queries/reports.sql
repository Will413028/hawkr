-- name: InsertEvidenceAccess :exec
INSERT INTO moderation.evidence_accesses (access_id, report_id, submission_seq, request_id, position, admin_id, accessed_at)
VALUES (sqlc.arg(access_id), sqlc.narg(report_id), sqlc.narg(submission_seq), sqlc.narg(request_id), sqlc.arg(position), sqlc.arg(admin_id), sqlc.arg(now));

-- name: SnapshotEvidenceOwner :one
SELECT evidence_owner_kind::text AS owner_kind FROM moderation.report_submissions WHERE evidence_snapshot_id = sqlc.arg(snapshot_id)::uuid
UNION ALL
SELECT evidence_owner_kind::text FROM moderation.measure_contents WHERE evidence_snapshot_id = sqlc.arg(snapshot_id)::uuid
UNION ALL
SELECT evidence_owner_kind::text FROM moderation.match_reviews WHERE evidence_snapshot_id = sqlc.arg(snapshot_id)::uuid
LIMIT 1;

-- name: InsertSnapshotImageAccess :exec
INSERT INTO moderation.snapshot_image_accesses (access_id, snapshot_owner_kind, snapshot_id, asset_id, admin_id, accessed_at)
VALUES (sqlc.arg(access_id), sqlc.arg(snapshot_owner_kind), sqlc.arg(snapshot_id), sqlc.arg(asset_id), sqlc.arg(admin_id), sqlc.arg(now));
