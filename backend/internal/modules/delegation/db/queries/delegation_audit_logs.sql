
-- name: InsertDelegationAuditLog :one
INSERT INTO delegation.admin_operation_audit_logs (
    id, session_id, actor_admin_id, actor_display_name,
    target_store_id, target_seller_account_id, target_store_name,
    origin, capability, action, resource_type, resource_id, resource_name,
    result,
    request_id, correlation_id, idempotency_key, payload_hash,
    before_snapshot, resource_version_before, user_agent,
    risk_level, created_at
) VALUES (
    sqlc.arg(id), sqlc.arg(session_id), sqlc.arg(actor_admin_id), sqlc.arg(actor_display_name),
    sqlc.arg(target_store_id), sqlc.arg(target_seller_account_id), sqlc.arg(target_store_name),
    sqlc.arg(origin), sqlc.arg(capability), sqlc.arg(action), sqlc.arg(resource_type), sqlc.narg(resource_id),
    sqlc.narg(resource_name),
    'PENDING',
    sqlc.arg(request_id), sqlc.arg(correlation_id), sqlc.narg(idempotency_key), sqlc.narg(payload_hash),
    sqlc.narg(before_snapshot), sqlc.narg(resource_version_before), sqlc.narg(user_agent),
    sqlc.arg(risk_level), sqlc.arg(now)::timestamptz
)
ON CONFLICT (session_id, idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING
RETURNING *;

-- name: InsertScheduledPublishAuditLog :one
INSERT INTO delegation.admin_operation_audit_logs (
    id, session_id, actor_admin_id, actor_display_name,
    target_store_id, target_seller_account_id, target_store_name,
    origin, capability, action, resource_type, resource_id, resource_name,
    result,
    request_id, correlation_id, idempotency_key,
    risk_level, created_at, confirmed_at
) VALUES (
    sqlc.arg(id), sqlc.arg(session_id), sqlc.arg(actor_admin_id), sqlc.arg(actor_display_name),
    sqlc.arg(target_store_id), sqlc.arg(target_seller_account_id), sqlc.arg(target_store_name),
    'SCHEDULED', 'POSTS_PUBLISH', 'POST_PUBLISH', 'POST', sqlc.arg(resource_id)::text, sqlc.narg(resource_name),
    'SUCCEEDED',
    sqlc.arg(request_id), sqlc.arg(correlation_id), sqlc.arg(idempotency_key)::text,
    sqlc.arg(risk_level), sqlc.arg(now)::timestamptz, date_trunc('second', sqlc.arg(now)::timestamptz)
)
ON CONFLICT (session_id, idempotency_key) WHERE idempotency_key IS NOT NULL DO NOTHING
RETURNING *;

-- name: InsertOperationAuditLog :one
INSERT INTO delegation.admin_operation_audit_logs (
    id, session_id, actor_admin_id, actor_display_name,
    target_store_id, target_seller_account_id, target_store_name,
    origin, capability, action, resource_type, resource_id, resource_name,
    result,
    request_id, correlation_id, idempotency_key, payload_hash,
    resource_version_before, user_agent,
    risk_level, created_at, confirmed_at
) VALUES (
    sqlc.arg(id), sqlc.arg(session_id), sqlc.arg(actor_admin_id), sqlc.arg(actor_display_name),
    sqlc.arg(target_store_id), sqlc.arg(target_seller_account_id), sqlc.arg(target_store_name),
    'INTERACTIVE', sqlc.arg(capability), sqlc.arg(action), sqlc.arg(resource_type), sqlc.narg(resource_id)::text, sqlc.narg(resource_name),
    sqlc.arg(result)::text,
    sqlc.arg(request_id), sqlc.arg(correlation_id), NULL, sqlc.arg(payload_hash),
    sqlc.narg(resource_version_before), sqlc.narg(user_agent),
    sqlc.arg(risk_level), sqlc.arg(now)::timestamptz, date_trunc('second', sqlc.arg(now)::timestamptz)
)
RETURNING *;

-- name: InsertFailedAuditLog :one
INSERT INTO delegation.admin_operation_audit_logs (
    id, session_id, actor_admin_id, actor_display_name,
    target_store_id, target_seller_account_id, target_store_name,
    origin, capability, action, resource_type, resource_id, resource_name,
    result, failure_reason,
    request_id, correlation_id, resource_version_before, user_agent,
    risk_level, created_at, confirmed_at
) VALUES (
    sqlc.arg(id), sqlc.arg(session_id), sqlc.arg(actor_admin_id), sqlc.arg(actor_display_name),
    sqlc.arg(target_store_id), sqlc.arg(target_seller_account_id), sqlc.arg(target_store_name),
    'INTERACTIVE', sqlc.arg(capability), sqlc.arg(action), sqlc.arg(resource_type), sqlc.narg(resource_id)::text, sqlc.narg(resource_name),
    'FAILED', sqlc.arg(failure_reason)::text,
    sqlc.arg(request_id), sqlc.arg(correlation_id), sqlc.narg(resource_version_before), sqlc.narg(user_agent),
    sqlc.arg(risk_level), sqlc.arg(now)::timestamptz, date_trunc('second', sqlc.arg(now)::timestamptz)
)
RETURNING *;

-- name: SetAuditLogOutcome :one
UPDATE delegation.admin_operation_audit_logs
SET resource_id = COALESCE(resource_id, sqlc.narg(resource_id)::text),
    resource_name = COALESCE(sqlc.narg(resource_name), resource_name),
    resource_version_after = sqlc.narg(resource_version_after),
    changed_fields = COALESCE(sqlc.narg(changed_fields)::jsonb, changed_fields)
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: GetDelegationAuditLog :one
SELECT * FROM delegation.admin_operation_audit_logs WHERE id = $1;

-- name: GetDelegationAuditLogByIdempotencyKey :one
SELECT * FROM delegation.admin_operation_audit_logs
WHERE session_id = sqlc.arg(session_id) AND idempotency_key = sqlc.arg(idempotency_key);

-- name: ConfirmDelegationAuditLog :one
UPDATE delegation.admin_operation_audit_logs
SET result = sqlc.arg(result),
    resource_id = COALESCE(sqlc.narg(resource_id), resource_id),
    after_snapshot = sqlc.narg(after_snapshot),
    changed_fields = sqlc.narg(changed_fields),
    resource_version_after = sqlc.narg(resource_version_after),
    biz_code = sqlc.narg(biz_code),
    failure_reason = sqlc.narg(failure_reason),
    confirmed_at = date_trunc('second', sqlc.arg(now)::timestamptz)
WHERE id = sqlc.arg(id) AND result = 'PENDING'
RETURNING *;

-- name: ListDelegationAuditLogs :many
SELECT sqlc.embed(a), s.reason_code, s.reason_label, s.case_reference
FROM delegation.admin_operation_audit_logs AS a
JOIN delegation.delegated_operation_sessions AS s ON s.id = a.session_id
WHERE (sqlc.narg(session_id)::bigint IS NULL OR a.session_id = sqlc.narg(session_id)::bigint)
  AND (sqlc.narg(actor_admin_id)::bigint IS NULL OR a.actor_admin_id = sqlc.narg(actor_admin_id)::bigint)
  AND (sqlc.narg(target_store_id)::bigint IS NULL OR a.target_store_id = sqlc.narg(target_store_id)::bigint)
  AND (sqlc.arg(action)::text = '' OR a.action = sqlc.arg(action)::text)
  AND (sqlc.arg(action)::text <> '' OR NOT (a.result = 'SUCCEEDED' AND a.action LIKE '%\_READ'))
  AND (sqlc.arg(resource_type)::text = '' OR a.resource_type = sqlc.arg(resource_type)::text)
  AND (sqlc.arg(result)::text = '' OR a.result = sqlc.arg(result)::text)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR a.created_at >= sqlc.narg(date_from)::timestamptz)
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR a.created_at <= sqlc.narg(date_to)::timestamptz)
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (a.created_at, a.id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY a.created_at DESC, a.id DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountDelegationAuditLogs :one
SELECT count(*) FROM delegation.admin_operation_audit_logs
WHERE (sqlc.narg(session_id)::bigint IS NULL OR session_id = sqlc.narg(session_id)::bigint)
  AND (sqlc.narg(actor_admin_id)::bigint IS NULL OR actor_admin_id = sqlc.narg(actor_admin_id)::bigint)
  AND (sqlc.narg(target_store_id)::bigint IS NULL OR target_store_id = sqlc.narg(target_store_id)::bigint)
  AND (sqlc.arg(action)::text = '' OR action = sqlc.arg(action)::text)
  AND (sqlc.arg(action)::text <> '' OR NOT (result = 'SUCCEEDED' AND action LIKE '%\_READ'))
  AND (sqlc.arg(resource_type)::text = '' OR resource_type = sqlc.arg(resource_type)::text)
  AND (sqlc.arg(result)::text = '' OR result = sqlc.arg(result)::text)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR created_at >= sqlc.narg(date_from)::timestamptz)
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR created_at <= sqlc.narg(date_to)::timestamptz);

-- name: DelegationAuditSummary :one
SELECT count(*) FILTER (WHERE result = 'SUCCEEDED' AND action NOT LIKE '%\_READ')    AS succeeded_count,
       count(*) FILTER (WHERE risk_level = 'HIGH' AND result = 'SUCCEEDED') AS high_risk_count,
       count(*) FILTER (WHERE result = 'PENDING')                           AS pending_count,
       count(*) FILTER (WHERE lower(action) LIKE ANY (sqlc.arg(fulfillment_patterns)::text[])) AS fulfillment_count,
       count(*) FILTER (WHERE lower(action) LIKE ANY (sqlc.arg(finance_patterns)::text[]))     AS finance_count
FROM delegation.admin_operation_audit_logs
WHERE session_id = sqlc.arg(session_id);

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
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action IN ('STOREFRONT_READ', 'PRODUCT_READ', 'POST_READ', 'ORDER_READ'))::bigint AS read_count,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action = 'ORDER_PII_REVEAL')::bigint AS reveal_count,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action NOT IN ('STOREFRONT_READ', 'PRODUCT_READ', 'POST_READ', 'ORDER_READ', 'ORDER_PII_REVEAL', 'AUDIT_CORRECTION'))::bigint AS change_count
FROM delegation.admin_operation_audit_logs
WHERE session_id = sqlc.arg(session_id);

-- name: SessionActionCountsOf :many
SELECT session_id,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action IN ('STOREFRONT_READ', 'PRODUCT_READ', 'POST_READ', 'ORDER_READ'))::bigint AS read_count,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action = 'ORDER_PII_REVEAL')::bigint AS reveal_count,
    count(*) FILTER (WHERE result = 'SUCCEEDED' AND action NOT IN ('STOREFRONT_READ', 'PRODUCT_READ', 'POST_READ', 'ORDER_READ', 'ORDER_PII_REVEAL', 'AUDIT_CORRECTION'))::bigint AS change_count
FROM delegation.admin_operation_audit_logs
WHERE session_id = ANY(sqlc.arg(session_ids)::bigint[])
GROUP BY session_id;
