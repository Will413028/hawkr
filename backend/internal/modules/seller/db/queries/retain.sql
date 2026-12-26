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
