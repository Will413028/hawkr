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
SELECT c.id, c.closed_at,
    (EXISTS (
        SELECT 1 FROM moderation.case_measures cm
        JOIN moderation.measures m ON m.id = cm.measure_id
        JOIN moderation.measure_requests r ON r.measure_id IN (m.id, m.derived_from_measure_id)
        WHERE cm.case_id = c.id AND r.kind = 'APPEAL' AND r.state = 'PENDING'
    ) OR EXISTS (
        SELECT 1 FROM moderation.violations v
        JOIN moderation.measure_requests r ON r.hide_violation_id = v.id
        WHERE v.case_id = c.id AND r.kind = 'APPEAL' AND r.state = 'PENDING'
    ))::boolean AS appeal_pending
FROM moderation.cases c
WHERE c.id = ANY (sqlc.arg(case_ids)::uuid[])
ORDER BY c.id;

-- name: CaseAppealableActions :many
SELECT a.case_id::uuid AS case_id, a.kind::text AS kind, a.created_at::timestamptz AS created_at, a.starts_at::timestamptz AS starts_at
FROM (
    SELECT cm.case_id, m.kind, m.created_at, m.starts_at
    FROM moderation.case_measures cm
    JOIN moderation.measures m ON m.id = cm.measure_id
    WHERE cm.case_id = ANY (sqlc.arg(case_ids)::uuid[])
    UNION ALL
    SELECT v.case_id, 'HIDE', v.created_at, v.created_at
    FROM moderation.violations v
    WHERE v.case_id = ANY (sqlc.arg(case_ids)::uuid[]) AND v.hide_id IS NOT NULL
) a
ORDER BY a.case_id, a.created_at;

-- name: CasesWithPendingAppealOn :many
SELECT DISTINCT cm.case_id
FROM moderation.case_measures cm
JOIN moderation.measure_requests r ON r.measure_id = cm.measure_id
WHERE cm.measure_id = ANY (sqlc.arg(measure_ids)::uuid[]) AND r.kind = 'APPEAL' AND r.state = 'PENDING'
ORDER BY cm.case_id;
