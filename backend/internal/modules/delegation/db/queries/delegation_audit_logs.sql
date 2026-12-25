
-- name: InsertScheduledPublishAuditLog :exec
INSERT INTO delegation.admin_operation_audit_logs (
    id, session_id, actor_admin_id, actor_display_name,
    target_store_id, target_seller_account_id, target_store_name,
    origin, capability, action, resource_type, resource_id, resource_name,
    result,
    request_id, correlation_id,
    risk_level, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(session_id), sqlc.arg(actor_admin_id), sqlc.arg(actor_display_name),
    sqlc.arg(target_store_id), sqlc.arg(target_seller_account_id), sqlc.arg(target_store_name),
    'SCHEDULED', 'POSTS_PUBLISH', 'POST_PUBLISH', 'POST', sqlc.arg(resource_id)::text, sqlc.narg(resource_name),
    'SUCCEEDED',
    sqlc.arg(request_id), sqlc.arg(correlation_id),
    sqlc.arg(risk_level), sqlc.arg(now)::timestamptz
);

-- name: InsertOperationAuditLog :exec
INSERT INTO delegation.admin_operation_audit_logs (
    id, session_id, actor_admin_id, actor_display_name,
    target_store_id, target_seller_account_id, target_store_name,
    origin, capability, action, resource_type, resource_id, resource_name,
    result,
    request_id, correlation_id,
    resource_version_before, resource_version_after, changed_fields, user_agent,
    risk_level, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(session_id), sqlc.arg(actor_admin_id), sqlc.arg(actor_display_name),
    sqlc.arg(target_store_id), sqlc.arg(target_seller_account_id), sqlc.arg(target_store_name),
    'INTERACTIVE', sqlc.arg(capability), sqlc.arg(action), sqlc.arg(resource_type), sqlc.narg(resource_id)::text, sqlc.narg(resource_name),
    sqlc.arg(result)::text,
    sqlc.arg(request_id), sqlc.arg(correlation_id),
    sqlc.narg(resource_version_before), sqlc.narg(resource_version_after), sqlc.narg(changed_fields)::jsonb, sqlc.narg(user_agent),
    sqlc.arg(risk_level), sqlc.arg(now)::timestamptz
);

-- name: InsertFailedAuditLog :exec
INSERT INTO delegation.admin_operation_audit_logs (
    id, session_id, actor_admin_id, actor_display_name,
    target_store_id, target_seller_account_id, target_store_name,
    origin, capability, action, resource_type, resource_id, resource_name,
    result, failure_reason,
    request_id, correlation_id, resource_version_before, user_agent,
    risk_level, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(session_id), sqlc.arg(actor_admin_id), sqlc.arg(actor_display_name),
    sqlc.arg(target_store_id), sqlc.arg(target_seller_account_id), sqlc.arg(target_store_name),
    'INTERACTIVE', sqlc.arg(capability), sqlc.arg(action), sqlc.arg(resource_type), sqlc.narg(resource_id)::text, sqlc.narg(resource_name),
    'FAILED', sqlc.arg(failure_reason)::text,
    sqlc.arg(request_id), sqlc.arg(correlation_id), sqlc.narg(resource_version_before), sqlc.narg(user_agent),
    sqlc.arg(risk_level), sqlc.arg(now)::timestamptz
);

-- name: ListDelegationAuditLogs :many
SELECT sqlc.embed(a), s.reason_code, s.case_reference
FROM delegation.admin_operation_audit_logs AS a
JOIN delegation.delegated_operation_sessions AS s ON s.id = a.session_id
WHERE (sqlc.narg(session_id)::uuid IS NULL OR a.session_id = sqlc.narg(session_id)::uuid)
  AND (sqlc.narg(actor_admin_id)::bigint IS NULL OR a.actor_admin_id = sqlc.narg(actor_admin_id)::bigint)
  AND (sqlc.narg(target_store_id)::bigint IS NULL OR a.target_store_id = sqlc.narg(target_store_id)::bigint)
  AND (sqlc.arg(action)::text = '' OR a.action = sqlc.arg(action)::text)
  AND (sqlc.arg(action)::text <> '' OR NOT (a.result = 'SUCCEEDED' AND a.action = ANY(sqlc.arg(read_actions)::text[])))
  AND (sqlc.arg(resource_type)::text = '' OR a.resource_type = sqlc.arg(resource_type)::text)
  AND (sqlc.arg(result)::text = '' OR a.result = sqlc.arg(result)::text)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR a.created_at >= sqlc.narg(date_from)::timestamptz)
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR a.created_at <= sqlc.narg(date_to)::timestamptz)
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (a.created_at, a.id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(row_limit);

-- name: CountDelegationAuditLogs :one
SELECT count(*) FROM delegation.admin_operation_audit_logs
WHERE (sqlc.narg(session_id)::uuid IS NULL OR session_id = sqlc.narg(session_id)::uuid)
  AND (sqlc.narg(actor_admin_id)::bigint IS NULL OR actor_admin_id = sqlc.narg(actor_admin_id)::bigint)
  AND (sqlc.narg(target_store_id)::bigint IS NULL OR target_store_id = sqlc.narg(target_store_id)::bigint)
  AND (sqlc.arg(action)::text = '' OR action = sqlc.arg(action)::text)
  AND (sqlc.arg(action)::text <> '' OR NOT (result = 'SUCCEEDED' AND action = ANY(sqlc.arg(read_actions)::text[])))
  AND (sqlc.arg(resource_type)::text = '' OR resource_type = sqlc.arg(resource_type)::text)
  AND (sqlc.arg(result)::text = '' OR result = sqlc.arg(result)::text)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR created_at >= sqlc.narg(date_from)::timestamptz)
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR created_at <= sqlc.narg(date_to)::timestamptz);

-- name: DelegationAuditSummary :one
SELECT count(*) FILTER (WHERE result = 'SUCCEEDED' AND action <> ALL(sqlc.arg(read_actions)::text[])) AS succeeded_count,
       count(*) FILTER (WHERE risk_level = 'HIGH' AND result = 'SUCCEEDED') AS high_risk_count,
       count(*) FILTER (WHERE result = 'FAILED' AND action <> ALL(sqlc.arg(read_actions)::text[])) AS failed_count
FROM delegation.admin_operation_audit_logs
WHERE session_id = sqlc.arg(session_id);

-- name: DelegationAuditActionCounts :many
SELECT action, count(*) AS succeeded_count
FROM delegation.admin_operation_audit_logs
WHERE session_id = sqlc.arg(session_id) AND result = 'SUCCEEDED' AND action <> ALL(sqlc.arg(read_actions)::text[])
GROUP BY action
ORDER BY action;

-- name: InsertDelegationAuditLogItem :exec
INSERT INTO delegation.admin_operation_audit_log_items (audit_log_id, resource_id, resource_name, resource_version_before, resource_version_after)
VALUES (sqlc.arg(audit_log_id), sqlc.arg(resource_id), sqlc.narg(resource_name), sqlc.narg(resource_version_before), sqlc.narg(resource_version_after));

-- name: ListDelegationAuditLogItems :many
SELECT * FROM delegation.admin_operation_audit_log_items
WHERE audit_log_id = sqlc.arg(audit_log_id)
ORDER BY resource_id;

-- name: SucceededAuditLogExists :one
SELECT EXISTS (SELECT 1 FROM delegation.admin_operation_audit_logs WHERE id = $1 AND result = 'SUCCEEDED');

-- name: GetFirstSucceededOperationByRequest :one
SELECT l.* FROM delegation.admin_operation_audit_logs l
WHERE l.target_store_id = (SELECT s.target_store_id FROM delegation.delegated_operation_sessions s WHERE s.id = sqlc.arg(session_id))
  AND l.request_id = sqlc.arg(request_id)
  AND l.action = sqlc.arg(action)
  AND l.origin = 'INTERACTIVE' AND l.result = 'SUCCEEDED'
ORDER BY l.created_at, l.id
LIMIT 1;

-- name: ListStoreSessionActions :many
SELECT * FROM delegation.admin_operation_audit_logs
WHERE session_id = sqlc.arg(session_id) AND target_store_id = sqlc.arg(target_store_id)
  AND result IN ('SUCCEEDED', 'FAILED')
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: SessionActionCounts :one
SELECT
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action = ANY(sqlc.arg(read_actions)::text[]))::bigint AS read_count,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action = 'ORDER_PII_REVEAL')::bigint AS reveal_count,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action <> ALL(sqlc.arg(read_actions)::text[]) AND action <> 'ORDER_PII_REVEAL')::bigint AS change_count
FROM delegation.admin_operation_audit_logs
WHERE session_id = sqlc.arg(session_id);

-- name: SessionActionCountsOf :many
SELECT session_id,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action = ANY(sqlc.arg(read_actions)::text[]))::bigint AS read_count,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action = 'ORDER_PII_REVEAL')::bigint AS reveal_count,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action <> ALL(sqlc.arg(read_actions)::text[]) AND action <> 'ORDER_PII_REVEAL')::bigint AS change_count
FROM delegation.admin_operation_audit_logs
WHERE session_id = ANY(sqlc.arg(session_ids)::uuid[])
GROUP BY session_id;

-- name: ListExpiredAuditLogs :many
SELECT l.id, l.created_at, l.target_store_id, l.target_seller_account_id
FROM delegation.admin_operation_audit_logs AS l
WHERE l.created_at < sqlc.arg(before)::timestamptz
  AND (l.created_at, l.id) > (sqlc.arg(after_created_at)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY l.created_at, l.id
LIMIT sqlc.arg(row_limit)::int
FOR UPDATE OF l SKIP LOCKED;

-- name: DeleteAuditLogs :execrows
WITH expired_items AS (
    DELETE FROM delegation.admin_operation_audit_log_items
    WHERE audit_log_id = ANY (sqlc.arg(ids)::uuid[])
)
DELETE FROM delegation.admin_operation_audit_logs
WHERE id = ANY (sqlc.arg(ids)::uuid[]);
