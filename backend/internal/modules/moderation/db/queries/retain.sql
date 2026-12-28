-- name: PendingAppealsOfMeasure :many
SELECT r.id
FROM moderation.measure_requests r
JOIN moderation.measures m ON m.id = r.measure_id
WHERE r.measure_id = sqlc.arg(measure_id)::uuid AND r.kind = 'APPEAL' AND r.state = 'PENDING' AND m.kind = 'TERMINATION' AND m.status = 'ENFORCED'
ORDER BY r.id;

-- name: PendingAppealsCoveringAccount :many
SELECT DISTINCT r.id
FROM moderation.measures tm
JOIN moderation.measure_requests r ON r.measure_id IN (tm.id, tm.derived_from_measure_id)
WHERE tm.account_id = sqlc.arg(account_id) AND tm.kind = 'TERMINATION' AND tm.status = 'ENFORCED'
  AND r.kind = 'APPEAL' AND r.state = 'PENDING'
ORDER BY r.id;

-- name: CaseClocksOf :many
SELECT id, closed_at
FROM moderation.cases
WHERE id = ANY (sqlc.arg(case_ids)::uuid[])
ORDER BY id;

-- name: CaseAppealableActions :many
SELECT cm.case_id, m.kind, m.created_at, m.starts_at
FROM moderation.case_measures cm
JOIN moderation.measures m ON m.id = cm.measure_id
WHERE cm.case_id = ANY (sqlc.arg(case_ids)::uuid[])
ORDER BY cm.case_id, m.created_at;

-- name: AppealCaseLinks :many
SELECT DISTINCT cm.case_id, a.id AS measure_id
FROM moderation.case_measures cm
JOIN moderation.measures m ON m.id = cm.measure_id
JOIN moderation.measures a ON a.id = m.id OR a.id = m.derived_from_measure_id
WHERE (sqlc.narg(case_ids)::uuid[] IS NULL OR cm.case_id = ANY (sqlc.narg(case_ids)::uuid[]))
  AND (sqlc.narg(measure_ids)::uuid[] IS NULL OR a.id = ANY (sqlc.narg(measure_ids)::uuid[]))
ORDER BY cm.case_id, a.id;

-- name: MeasuresWithPendingAppeal :many
SELECT measure_id::uuid AS measure_id
FROM moderation.measure_requests
WHERE measure_id = ANY (sqlc.arg(measure_ids)::uuid[]) AND kind = 'APPEAL' AND state = 'PENDING';
