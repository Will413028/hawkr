-- name: InsertEvidenceAccess :exec
INSERT INTO moderation.evidence_accesses (access_id, report_id, submission_seq, request_id, position, admin_id, accessed_at)
VALUES (sqlc.arg(access_id), sqlc.narg(report_id), sqlc.narg(submission_seq), sqlc.narg(request_id), sqlc.arg(position), sqlc.arg(admin_id), sqlc.arg(now));
