
-- name: InsertDelegationSession :one
INSERT INTO delegation.delegated_operation_sessions (
    display_code, handoff_code_hash, handoff_expires_at,
    actor_admin_id, actor_display_name, target_store_id, target_seller_account_id, target_store_name,
    reason_code, reason_label, case_reference, capabilities,
    issued_at, expires_at, last_active_at, status,
    create_request_id, create_correlation_id, create_user_agent,
    created_at, updated_at
) VALUES (
    sqlc.arg(display_code), sqlc.arg(handoff_code_hash),
    sqlc.arg(handoff_expires_at)::timestamptz,
    sqlc.arg(actor_admin_id), sqlc.arg(actor_display_name), sqlc.arg(target_store_id),
    sqlc.arg(target_seller_account_id), sqlc.arg(target_store_name),
    sqlc.arg(reason_code), sqlc.arg(reason_label), sqlc.arg(case_reference), sqlc.arg(capabilities)::text[],
    sqlc.arg(issued_at)::timestamptz, sqlc.arg(expires_at)::timestamptz, sqlc.arg(issued_at)::timestamptz, 'ACTIVE',
    sqlc.arg(request_id), sqlc.arg(correlation_id),
    sqlc.narg(user_agent), sqlc.arg(now)::timestamptz, sqlc.arg(now)::timestamptz
)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: GetDelegationSession :one
SELECT * FROM delegation.delegated_operation_sessions WHERE id = $1;

-- name: GetOwnDelegationSession :one
SELECT * FROM delegation.delegated_operation_sessions
WHERE id = sqlc.arg(id) AND actor_admin_id = sqlc.arg(actor_admin_id);

-- name: DelegationSessionOwnedByAnother :one
SELECT EXISTS (
    SELECT 1 FROM delegation.delegated_operation_sessions
    WHERE id = sqlc.arg(id) AND actor_admin_id <> sqlc.arg(actor_admin_id)
) AS owned_by_another;

-- name: GetDelegationSessionByCredential :one
SELECT * FROM delegation.delegated_operation_sessions WHERE credential_hash = $1;

-- name: TouchDelegationSession :one
UPDATE delegation.delegated_operation_sessions
SET last_active_at = CASE
        WHEN status = 'ACTIVE' AND ended_at IS NULL
             AND sqlc.arg(now)::timestamptz < expires_at
             AND last_active_at > sqlc.arg(idle_since)::timestamptz
        THEN date_trunc('second', sqlc.arg(now)::timestamptz)
        ELSE last_active_at
    END
WHERE credential_hash = sqlc.arg(credential_hash)
RETURNING *;

-- name: TouchDelegationSessionByID :exec
UPDATE delegation.delegated_operation_sessions
SET last_active_at = date_trunc('second', sqlc.arg(now)::timestamptz)
WHERE id = sqlc.arg(id)
  AND status = 'ACTIVE' AND ended_at IS NULL
  AND sqlc.arg(now)::timestamptz < expires_at
  AND last_active_at > sqlc.arg(idle_since)::timestamptz;

-- name: GetActiveDelegationSessionOfActor :one
SELECT * FROM delegation.delegated_operation_sessions
WHERE actor_admin_id = sqlc.arg(actor_admin_id)
  AND status = 'ACTIVE' AND ended_at IS NULL
  AND sqlc.arg(now)::timestamptz < expires_at
  AND last_active_at > sqlc.arg(idle_since)::timestamptz;

-- name: GetActiveDelegationSessionOfStore :one
SELECT * FROM delegation.delegated_operation_sessions
WHERE target_store_id = sqlc.arg(target_store_id)
  AND status = 'ACTIVE' AND ended_at IS NULL
  AND sqlc.arg(now)::timestamptz < expires_at
  AND last_active_at > sqlc.arg(idle_since)::timestamptz;

-- name: DelegationActorSlotTaken :one
SELECT EXISTS (
    SELECT 1 FROM delegation.delegated_operation_sessions
    WHERE actor_admin_id = $1 AND status = 'ACTIVE' AND ended_at IS NULL
) AS taken;

-- name: DelegationStoreSlotTaken :one
SELECT EXISTS (
    SELECT 1 FROM delegation.delegated_operation_sessions
    WHERE target_store_id = $1 AND status = 'ACTIVE' AND ended_at IS NULL
) AS taken;

-- name: CountActiveDelegationSessionsOfStore :one
SELECT count(*) FROM delegation.delegated_operation_sessions
WHERE target_store_id = sqlc.arg(target_store_id)
  AND status = 'ACTIVE' AND ended_at IS NULL
  AND sqlc.arg(now)::timestamptz < expires_at
  AND last_active_at > sqlc.arg(idle_since)::timestamptz;

-- name: RedeemDelegationHandoff :one
UPDATE delegation.delegated_operation_sessions
SET handoff_code_hash = NULL, credential_hash = sqlc.arg(credential_hash)
WHERE handoff_code_hash = sqlc.arg(handoff_code_hash)
  AND handoff_expires_at > sqlc.arg(now)::timestamptz
  AND credential_hash IS NULL
  AND status = 'ACTIVE' AND ended_at IS NULL
  AND sqlc.arg(now)::timestamptz < expires_at
  AND last_active_at > sqlc.arg(idle_since)::timestamptz
RETURNING *;

-- name: IssueDelegationHandoff :one
UPDATE delegation.delegated_operation_sessions
SET handoff_code_hash = sqlc.arg(handoff_code_hash), handoff_expires_at = sqlc.arg(handoff_expires_at)::timestamptz
WHERE id = sqlc.arg(id) AND actor_admin_id = sqlc.arg(actor_admin_id)
  AND credential_hash IS NULL
  AND status = 'ACTIVE' AND ended_at IS NULL
  AND sqlc.arg(now)::timestamptz < expires_at
  AND last_active_at > sqlc.arg(idle_since)::timestamptz
RETURNING *;

-- name: ListUnrevokedDelegationSessionIDsOfActor :many
SELECT id FROM delegation.delegated_operation_sessions
WHERE actor_admin_id = sqlc.arg(actor_admin_id) AND status <> 'REVOKED' AND id = ANY(sqlc.arg(ids)::bigint[])
ORDER BY id;

-- name: ListDelegationSessions :many
SELECT s.*
FROM delegation.delegated_operation_sessions s
WHERE (sqlc.narg(actor_admin_id)::bigint IS NULL OR s.actor_admin_id = sqlc.narg(actor_admin_id)::bigint)
  AND (sqlc.narg(target_store_id)::bigint IS NULL OR s.target_store_id = sqlc.narg(target_store_id)::bigint)
  AND (sqlc.arg(display_code)::text = '' OR s.display_code = sqlc.arg(display_code)::text)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR s.issued_at >= sqlc.narg(date_from)::timestamptz)
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR s.issued_at <= sqlc.narg(date_to)::timestamptz)
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (s.created_at, s.id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::bigint))
ORDER BY s.created_at DESC, s.id DESC
LIMIT sqlc.arg(row_limit) OFFSET sqlc.arg(row_offset);

-- name: CountDelegationSessions :one
SELECT count(*) FROM delegation.delegated_operation_sessions s
WHERE (sqlc.narg(actor_admin_id)::bigint IS NULL OR s.actor_admin_id = sqlc.narg(actor_admin_id)::bigint)
  AND (sqlc.narg(target_store_id)::bigint IS NULL OR s.target_store_id = sqlc.narg(target_store_id)::bigint)
  AND (sqlc.arg(display_code)::text = '' OR s.display_code = sqlc.arg(display_code)::text)
  AND (sqlc.narg(date_from)::timestamptz IS NULL OR s.issued_at >= sqlc.narg(date_from)::timestamptz)
  AND (sqlc.narg(date_to)::timestamptz IS NULL OR s.issued_at <= sqlc.narg(date_to)::timestamptz);

-- name: FinishDelegationSessions :many
UPDATE delegation.delegated_operation_sessions
SET ended_at = CASE
        WHEN sqlc.arg(scope)::text = 'STALE'
            THEN LEAST(expires_at, last_active_at + make_interval(secs => sqlc.arg(idle_seconds)::int))
        WHEN sqlc.arg(revoke)::boolean
            THEN LEAST(expires_at, date_trunc('second', sqlc.arg(now)::timestamptz))
        ELSE sqlc.arg(now)::timestamptz
    END,
    end_reason = CASE
        WHEN sqlc.arg(scope)::text = 'STALE'
            THEN CASE WHEN expires_at <= sqlc.arg(now)::timestamptz THEN 'EXPIRED' ELSE 'IDLE_EXPIRED' END
        ELSE sqlc.arg(end_reason)::text
    END,
    expires_at = CASE
        WHEN sqlc.arg(clamp)::boolean
            THEN GREATEST(issued_at + INTERVAL '1 second', LEAST(expires_at, date_trunc('second', sqlc.arg(now)::timestamptz)))
        ELSE expires_at
    END,
    status = CASE WHEN sqlc.arg(revoke)::boolean THEN 'REVOKED' ELSE status END,
    revoked_at = CASE WHEN sqlc.arg(revoke)::boolean THEN date_trunc('second', sqlc.arg(now)::timestamptz) ELSE revoked_at END,
    revoked_by_admin_id = CASE WHEN sqlc.arg(revoke)::boolean THEN sqlc.narg(revoked_by_admin_id)::bigint ELSE revoked_by_admin_id END,
    revoke_reason = CASE WHEN sqlc.arg(revoke)::boolean THEN sqlc.narg(revoke_reason)::text ELSE revoke_reason END,
    revision = revision + 1,
    updated_at = sqlc.arg(now)::timestamptz
WHERE status = 'ACTIVE' AND ended_at IS NULL
  AND (sqlc.narg(id)::bigint IS NULL OR id = sqlc.narg(id)::bigint)
  AND (sqlc.narg(actor_admin_id)::bigint IS NULL OR actor_admin_id = sqlc.narg(actor_admin_id)::bigint)
  AND (sqlc.narg(target_store_id)::bigint IS NULL OR target_store_id = sqlc.narg(target_store_id)::bigint)
  AND CASE sqlc.arg(scope)::text
        WHEN 'LIVE' THEN sqlc.arg(now)::timestamptz < expires_at AND last_active_at > sqlc.arg(idle_since)::timestamptz
        WHEN 'STALE' THEN expires_at <= sqlc.arg(now)::timestamptz OR last_active_at <= sqlc.arg(idle_since)::timestamptz
        ELSE TRUE
      END
RETURNING *;

-- name: MarkEndedDelegationRevoked :one
UPDATE delegation.delegated_operation_sessions
SET status = 'REVOKED',
    revoked_at = date_trunc('second', sqlc.arg(now)::timestamptz),
    revoke_reason = sqlc.arg(revoke_reason)::text,
    revoked_by_admin_id = sqlc.arg(revoked_by_admin_id)::bigint,
    revision = revision + 1,
    updated_at = sqlc.arg(now)::timestamptz
WHERE id = sqlc.arg(id) AND revoked_at IS NULL AND ended_at IS NOT NULL
RETURNING *;

-- name: ListStoreDelegationSessions :many
SELECT * FROM delegation.delegated_operation_sessions
WHERE target_store_id = sqlc.arg(target_store_id)
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::bigint))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetStoreDelegationSession :one
SELECT * FROM delegation.delegated_operation_sessions
WHERE id = sqlc.arg(id) AND target_store_id = sqlc.arg(target_store_id);
