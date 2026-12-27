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
