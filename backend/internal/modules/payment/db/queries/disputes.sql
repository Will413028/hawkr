-- name: UpsertDispute :execrows
INSERT INTO payment.disputes AS d (id, provider, external_dispute_id, payment_id, external_payment_id, status, opened_at, closed_at, fetched_at)
VALUES (sqlc.arg(id), sqlc.arg(provider), sqlc.arg(external_dispute_id), sqlc.arg(payment_id), sqlc.arg(external_payment_id), sqlc.arg(status), sqlc.arg(opened_at), sqlc.narg(closed_at), sqlc.arg(fetched_at))
ON CONFLICT (provider, external_dispute_id) DO UPDATE
SET status = EXCLUDED.status,
    closed_at = CASE WHEN d.status = EXCLUDED.status THEN COALESCE(d.closed_at, EXCLUDED.closed_at) ELSE EXCLUDED.closed_at END,
    fetched_at = EXCLUDED.fetched_at
WHERE d.fetched_at <= EXCLUDED.fetched_at;

-- name: StaleOpenDisputeIDs :many
SELECT external_dispute_id
FROM payment.disputes
WHERE provider = sqlc.arg(provider) AND closed_at IS NULL AND fetched_at < sqlc.arg(read_before) AND external_dispute_id > sqlc.arg(after_id)
ORDER BY external_dispute_id
LIMIT sqlc.arg(batch);

-- name: DisputeStatusesByExternal :many
SELECT external_dispute_id, status
FROM payment.disputes
WHERE provider = sqlc.arg(provider) AND external_dispute_id = ANY(sqlc.arg(external_dispute_ids)::text[]);

-- name: DisputesByOrderNos :many
SELECT DISTINCT ON (o.order_no)
       o.order_no,
       (bool_or(d.closed_at IS NULL) OVER (PARTITION BY o.order_no))::boolean AS has_open,
       d.closed_at AS last_closed_at
FROM payment.payment_orders o
JOIN payment.disputes d ON d.payment_id = o.payment_id
WHERE o.order_no = ANY(sqlc.arg(order_nos)::text[])
ORDER BY o.order_no, d.closed_at DESC NULLS LAST;
