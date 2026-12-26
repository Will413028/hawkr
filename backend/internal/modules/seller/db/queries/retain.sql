-- name: TerminationClosedStores :many
SELECT s.store_id, r.source_id, r.starts_at
FROM seller.stores s
JOIN seller.store_closures c ON c.store_id = s.store_id AND c.reopened_at IS NULL
JOIN seller.restrictions r ON r.account_id = s.account_id AND r.kind = 'TERMINATED' AND r.source_kind = 'MEASURE'
  AND r.lifted_at IS NULL
  AND (r.ends_at IS NULL OR r.ends_at > sqlc.arg(now)::timestamptz
       OR EXISTS (SELECT 1 FROM seller.store_closure_reasons cause
                  WHERE cause.store_id = c.store_id AND cause.closed_at = c.closed_at AND cause.kind = 'TERMINATION' AND cause.source_id::text = r.source_id))
WHERE s.account_id = sqlc.arg(account_id) AND s.status = 'CLOSED' AND s.pii_purged_at IS NULL
  AND EXISTS (SELECT 1 FROM seller.store_closure_reasons cr WHERE cr.store_id = c.store_id AND cr.closed_at = c.closed_at AND cr.kind = 'TERMINATION')
ORDER BY s.store_id, r.source_id;

-- name: UnpurgedStoresOfAccounts :many
SELECT store_id
FROM seller.stores
WHERE account_id = ANY(sqlc.arg(account_ids)::bigint[]) AND pii_purged_at IS NULL
ORDER BY store_id;

-- name: PendingAppealsOfMeasure :many
SELECT r.id
FROM seller.measure_requests r
JOIN seller.measures m ON m.id = r.measure_id
WHERE r.measure_id = sqlc.arg(measure_id) AND r.kind = 'APPEAL' AND r.state = 'PENDING' AND m.kind = 'TERMINATION' AND m.status = 'ENFORCED'
ORDER BY r.id;

-- name: PendingAppealsCoveringAccount :many
SELECT DISTINCT r.id
FROM seller.measures tm
JOIN seller.measure_requests r ON r.measure_id IN (tm.id, tm.derived_from_measure_id)
WHERE tm.account_id = sqlc.arg(account_id) AND tm.kind = 'TERMINATION' AND tm.status = 'ENFORCED'
  AND r.kind = 'APPEAL' AND r.state = 'PENDING'
ORDER BY r.id;
