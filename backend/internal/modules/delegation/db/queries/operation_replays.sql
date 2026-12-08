-- name: InsertOperationReplay :exec
INSERT INTO delegation.operation_replays (audit_log_id, response, created_at)
VALUES (sqlc.arg(audit_log_id), sqlc.arg(response), sqlc.arg(now)::timestamptz);

-- name: GetOperationReplay :one
SELECT response FROM delegation.operation_replays WHERE audit_log_id = $1;

-- name: DeleteEndedSessionReplays :execrows
DELETE FROM delegation.operation_replays
WHERE audit_log_id IN (
    SELECT r.audit_log_id
    FROM delegation.operation_replays r
    JOIN delegation.admin_operation_audit_logs l ON l.id = r.audit_log_id
    JOIN delegation.delegated_operation_sessions s ON s.id = l.session_id
    WHERE s.ended_at IS NOT NULL OR s.status = 'REVOKED'
       OR s.expires_at <= sqlc.arg(now)::timestamptz
       OR s.last_active_at <= sqlc.arg(idle_since)::timestamptz
    LIMIT sqlc.arg(batch)
);
