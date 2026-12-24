-- name: EffectiveRestrictions :many
SELECT r.account_id, r.source_id::uuid AS measure_id, r.kind, r.legacy_termination_ground, r.legacy_basis, r.legacy_risk_ground
FROM seller.restrictions r
WHERE r.account_id = ANY(sqlc.arg(account_ids)::bigint[])
  AND r.id IN (
    SELECT e.id FROM seller.effective_restrictions(sqlc.arg(now)::timestamptz) e WHERE e.account_id = ANY(sqlc.arg(account_ids)::bigint[])
  )
ORDER BY r.account_id, r.id DESC;

-- name: EffectiveRestrictionsAll :many
SELECT r.account_id, r.source_id::uuid AS measure_id, r.kind, r.legacy_termination_ground, r.legacy_basis, r.legacy_risk_ground
FROM seller.restrictions r
WHERE r.id IN (SELECT e.id FROM seller.effective_restrictions(sqlc.arg(now)::timestamptz) e)
ORDER BY r.account_id, r.id DESC;

-- name: MeasureRestrictionInForce :one
SELECT EXISTS (
    SELECT 1 FROM seller.effective_restrictions(sqlc.arg(now)::timestamptz) e
    WHERE e.source_kind = 'MEASURE' AND e.source_id = sqlc.arg(measure_id)::uuid::text
)::boolean;

-- name: WriteMeasureRestriction :exec
INSERT INTO seller.restrictions (
    id, account_id, kind, source_kind, source_id, affects_identity, starts_at, ends_at, lifted_at, legacy_basis, legacy_termination_ground, legacy_risk_ground
)
SELECT sqlc.arg(id)::uuid, m.account_id, CASE m.kind WHEN 'SUSPENSION' THEN 'SUSPENDED' ELSE 'TERMINATED' END, 'MEASURE', m.id::text,
       (m.kind = 'SUSPENSION' OR m.termination_ground <> 'NOTICE'), m.starts_at, m.ends_at, m.revoked_at, m.basis, m.termination_ground, m.risk_ground
FROM seller.measures m
WHERE m.id = sqlc.arg(measure_id)::uuid AND m.kind IN ('SUSPENSION', 'TERMINATION')
ON CONFLICT (source_kind, source_id, kind) DO UPDATE
SET starts_at = EXCLUDED.starts_at, ends_at = EXCLUDED.ends_at, lifted_at = EXCLUDED.lifted_at;

-- name: ActiveMeasureIDs :many
SELECT e.id::uuid AS id
FROM seller.active_measures(sqlc.arg(now)::timestamptz) e
WHERE sqlc.narg(account_id)::bigint IS NULL OR e.account_id = sqlc.narg(account_id)::bigint;

-- name: ScheduledMeasureIDs :many
WITH timed AS (
  SELECT m.id
  FROM seller.measures m
  WHERE m.ends_at > sqlc.arg(now)::timestamptz
    AND m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.starts_at > sqlc.arg(now)::timestamptz
    AND (sqlc.narg(account_id)::bigint IS NULL OR m.account_id = sqlc.narg(account_id)::bigint)
), open_ended AS (
  SELECT m.id
  FROM seller.measures m
  WHERE m.ends_at IS NULL
    AND m.status = 'ENFORCED' AND m.kind IN ('SUSPENSION', 'TERMINATION') AND m.starts_at > sqlc.arg(now)::timestamptz
    AND (sqlc.narg(account_id)::bigint IS NULL OR m.account_id = sqlc.narg(account_id)::bigint)
)
SELECT id::uuid AS id FROM (SELECT id FROM timed UNION ALL SELECT id FROM open_ended) e;

-- name: SetStoreSuspension :exec
UPDATE seller.stores
SET suspension_id = sqlc.narg(suspension_id), updated_at = sqlc.arg(now)
WHERE store_id = sqlc.arg(store_id);

-- name: AccountsWithSuspension :many
SELECT DISTINCT st.account_id
FROM seller.stores st
WHERE st.suspension_id IS NOT NULL AND st.account_id > sqlc.arg(after_account_id)
ORDER BY st.account_id
LIMIT sqlc.arg(batch_size);
