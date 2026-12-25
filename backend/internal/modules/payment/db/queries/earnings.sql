-- name: SellerHasOrderPayment :one
SELECT EXISTS (
    SELECT 1 FROM payment.payment_orders WHERE store_id = sqlc.arg(store_id)::bigint AND order_no = sqlc.arg(order_no)::text
) AS found;

-- name: SellerOrderSettlement :one
SELECT o.id, o.payment_id, o.amount, o.currency, o.settlement_currency, o.settlement_net, o.released_at, o.settle_blocked_reason
FROM payment.payment_orders o
WHERE o.store_id = sqlc.arg(store_id)::bigint AND o.order_no = sqlc.arg(order_no)::text;

-- name: EarningsFactTargets :many
WITH orders AS (
    SELECT o.id, o.payment_id, o.store_id, o.settlement_currency, o.settlement_amount, o.settlement_net,
           COALESCE(p.paid_at, p.updated_at) AS paid_at
    FROM payment.payment_orders o
    JOIN payment.payments p ON p.id = o.payment_id
    WHERE o.payment_id = sqlc.arg(payment_id) AND o.settlement_net IS NOT NULL
), targets AS (
    SELECT o.id AS payment_order_id, 'CAPTURE'::text AS source_kind, o.payment_id AS source_id,
           o.settlement_amount AS gross, o.settlement_amount - o.settlement_net AS fee, o.settlement_net AS net, o.paid_at AS occurred_at
    FROM orders o
    UNION ALL
    SELECT r.payment_order_id, 'REFUND'::text, r.id, t.net, 0::bigint, t.net, f.created_at
    FROM payment.refund_deductions r
    JOIN payment.refunds f ON f.id = r.id
    CROSS JOIN LATERAL (
        SELECT CASE
            WHEN r.status = 'WAIVED' THEN 0
            WHEN r.status IN ('REFUNDING', 'SUCCEEDED', 'NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE') THEN -r.settlement_amount
        END::bigint AS net
    ) t
    WHERE r.payment_id = sqlc.arg(payment_id) AND t.net IS NOT NULL
    UNION ALL
    SELECT o.id, 'DISPUTE'::text, d.id, t.net, 0::bigint, t.net, COALESCE(d.closed_at, d.opened_at)
    FROM payment.disputes d
    JOIN orders o ON o.payment_id = d.payment_id
    LEFT JOIN payment.dispute_deductions x ON x.dispute_id = d.id AND x.payment_order_id = o.id
    CROSS JOIN LATERAL (
        SELECT CASE
            WHEN x.dispute_id IS NULL THEN 0
            WHEN x.closed AND NOT x.awaiting_record THEN -x.amount
        END::bigint AS net
    ) t
    WHERE t.net IS NOT NULL
)
SELECT o.id AS payment_order_id, o.store_id, o.settlement_currency::text AS currency, t.source_kind, t.source_id::uuid AS source_id,
       (t.gross - l.gross)::bigint AS gross, (t.fee - l.fee)::bigint AS fee, (t.net - l.net)::bigint AS net,
       (l.entries + 1)::int AS seq, (t.gross = 0 AND t.fee = 0)::boolean AS cleared, t.occurred_at::timestamptz AS occurred_at
FROM targets t
JOIN orders o ON o.id = t.payment_order_id
CROSS JOIN LATERAL (
    SELECT COALESCE(SUM(e.gross), 0) AS gross, COALESCE(SUM(e.fee), 0) AS fee, COALESCE(SUM(e.net), 0) AS net, COUNT(*) AS entries
    FROM payment.earnings_entries e
    WHERE e.payment_order_id = t.payment_order_id AND e.source_kind = t.source_kind AND e.source_id = t.source_id
) l
WHERE t.gross <> l.gross OR t.fee <> l.fee
ORDER BY o.id, t.source_kind, t.source_id;

-- name: EarningsPlatformTargets :many
SELECT o.id AS payment_order_id, o.store_id, o.settlement_currency::text AS currency,
       (t.net - l.net)::bigint AS net, (l.entries + 1)::int AS seq, (t.net = 0)::boolean AS cleared
FROM payment.payment_orders o
CROSS JOIN LATERAL (
    SELECT GREATEST(-COALESCE(SUM(e.net), 0) - o.settlement_net, 0)::bigint AS net
    FROM payment.earnings_entries e
    WHERE e.payment_order_id = o.id AND e.source_kind IN ('REFUND', 'DISPUTE')
) t
CROSS JOIN LATERAL (
    SELECT COALESCE(SUM(e.net), 0) AS net, COUNT(*) AS entries
    FROM payment.earnings_entries e
    WHERE e.payment_order_id = o.id AND e.source_kind = 'PLATFORM'
) l
WHERE o.payment_id = sqlc.arg(payment_id) AND o.settlement_net IS NOT NULL AND t.net <> l.net
ORDER BY o.id;

-- name: InsertEarningsEntry :exec
INSERT INTO payment.earnings_entries (id, payment_order_id, store_id, source_kind, source_id, seq, entry_kind, currency, gross, fee, net, occurred_at, created_at)
VALUES (sqlc.arg(id), sqlc.arg(payment_order_id), sqlc.arg(store_id), sqlc.arg(source_kind), sqlc.arg(source_id), sqlc.arg(seq), sqlc.arg(entry_kind), sqlc.arg(currency), sqlc.arg(gross), sqlc.arg(fee), sqlc.arg(net), sqlc.arg(occurred_at), sqlc.arg(created_at));

-- name: RecordEarningsMismatches :many
WITH found AS (
    SELECT o.id AS payment_order_id, o.order_no, o.store_id, l.total::bigint AS recorded, x.total::bigint AS expected
    FROM payment.payment_orders o
    CROSS JOIN LATERAL (
        SELECT COALESCE(SUM(e.net), 0) AS total
        FROM payment.earnings_entries e
        WHERE e.payment_order_id = o.id
    ) l
    CROSS JOIN LATERAL (
        SELECT COALESCE(SUM(CASE
            WHEN r.status = 'WAIVED' THEN 0
            WHEN r.status IN ('REFUNDING', 'SUCCEEDED', 'NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE') AND r.settlement_amount IS NOT NULL THEN r.settlement_amount
            ELSE -COALESCE((SELECT SUM(e.net) FROM payment.earnings_entries e WHERE e.payment_order_id = o.id AND e.source_kind = 'REFUND' AND e.source_id = r.id), 0)
        END), 0) AS total
        FROM payment.refund_deductions r
        WHERE r.payment_order_id = o.id
    ) f
    CROSS JOIN LATERAL (
        SELECT COALESCE(SUM(CASE
            WHEN d.closed AND NOT d.awaiting_record THEN d.amount
            ELSE -COALESCE((SELECT SUM(e.net) FROM payment.earnings_entries e WHERE e.payment_order_id = o.id AND e.source_kind = 'DISPUTE' AND e.source_id = d.dispute_id), 0)
        END), 0) AS total
        FROM payment.dispute_deductions d
        WHERE d.payment_order_id = o.id
    ) c
    CROSS JOIN LATERAL (
        SELECT CASE WHEN o.settlement_net IS NULL THEN 0 ELSE GREATEST(o.settlement_net - f.total - c.total, 0) END AS total
    ) x
    WHERE l.total <> x.total
), kept AS (
    INSERT INTO payment.earnings_mismatches (payment_order_id, recorded, expected, found_at)
    SELECT f.payment_order_id, f.recorded, f.expected, sqlc.arg(now)::timestamptz
    FROM found f
    ON CONFLICT (payment_order_id) DO UPDATE SET recorded = EXCLUDED.recorded, expected = EXCLUDED.expected
), closed AS (
    DELETE FROM payment.earnings_mismatches m
    WHERE NOT EXISTS (SELECT 1 FROM found f WHERE f.payment_order_id = m.payment_order_id)
)
SELECT payment_order_id, order_no, store_id, recorded, expected, COUNT(*) OVER ()::bigint AS total
FROM found
ORDER BY payment_order_id
LIMIT sqlc.arg(max_rows);

-- name: EarningsMismatchAmounts :many
SELECT m.payment_order_id, m.recorded, m.expected,
    COALESCE(o.settlement_currency, (SELECT MIN(e.currency) FROM payment.earnings_entries e WHERE e.payment_order_id = m.payment_order_id))::text AS currency
FROM payment.earnings_mismatches m
JOIN payment.payment_orders o ON o.id = m.payment_order_id
WHERE m.payment_order_id = ANY(sqlc.arg(payment_order_ids)::uuid[]);

-- name: StoreEarningsBalances :many
WITH facts AS (
    SELECT o.id, o.settlement_currency, (o.released_at IS NOT NULL)::boolean AS released,
        (o.settle_blocked_reason IS NOT DISTINCT FROM 'ACCOUNT_INACTIVE')::boolean AS account_inactive,
        (o.settlement_net IS NOT NULL
            AND NOT EXISTS (SELECT 1 FROM payment.refund_deductions r WHERE r.payment_id = o.payment_id AND r.status <> 'WAIVED' AND r.settlement_amount IS NULL)
            AND NOT EXISTS (SELECT 1 FROM payment.dispute_deductions x WHERE x.payment_order_id = o.id AND x.awaiting_record)
        )::boolean AS known,
        GREATEST(COALESCE(o.settlement_net, 0)
            - COALESCE((SELECT SUM(r.settlement_amount) FROM payment.refund_deductions r WHERE r.payment_order_id = o.id), 0)
            - COALESCE((SELECT SUM(x.amount) FROM payment.dispute_deductions x WHERE x.payment_order_id = o.id), 0), 0) AS conservative,
        COALESCE((SELECT SUM(e.net) FROM payment.earnings_entries e WHERE e.payment_order_id = o.id), 0) AS recorded,
        COALESCE((SELECT SUM(e.amount) FROM payment.external_payouts e WHERE e.payment_order_id = o.id), 0) AS external,
        COALESCE((SELECT SUM(CASE m.kind WHEN 'TRANSFER' THEN m.amount ELSE -m.amount END) FROM payment.movements m WHERE m.payment_order_id = o.id AND m.status = 'SUCCEEDED'), 0) AS transferred
    FROM payment.payment_orders o
    JOIN payment.payments p ON p.id = o.payment_id
    WHERE o.store_id = sqlc.arg(store_id)::bigint AND p.status = 'SUCCEEDED'
), sums AS (
    SELECT known, released, account_inactive, settlement_currency, recorded AS c, LEAST(conservative, recorded) AS v, transferred + external AS m, external AS e
    FROM facts
)
SELECT (CASE WHEN known THEN settlement_currency ELSE '' END)::text AS currency,
       COUNT(*)::bigint AS orders,
       COALESCE(SUM(GREATEST(v - m, 0)) FILTER (WHERE known AND NOT released), 0)::bigint AS processing,
       COALESCE(SUM(GREATEST(v - m, 0)) FILTER (WHERE known AND released), 0)::bigint AS pending,
       COALESCE(SUM(GREATEST(v - m, 0)) FILTER (WHERE known AND released AND account_inactive), 0)::bigint AS pending_account_inactive,
       COALESCE(SUM(GREATEST(c - GREATEST(v, m), 0)) FILTER (WHERE known), 0)::bigint AS held,
       COALESCE(SUM(CASE WHEN m > c THEN LEAST(m - c, m - e) ELSE 0 END) FILTER (WHERE known), 0)::bigint AS owed_back
FROM sums
GROUP BY 1
ORDER BY 1;

-- name: StoreEarningsSummary :many
WITH lines AS (
    SELECT e.currency, e.source_kind, e.gross, e.fee, e.net, 0::bigint AS transferred
    FROM payment.earnings_entries e
    WHERE e.store_id = sqlc.arg(store_id)::bigint
      AND e.created_at >= sqlc.arg(from_time)::timestamptz AND e.created_at < sqlc.arg(until_time)::timestamptz
    UNION ALL
    SELECT m.currency, ''::text, 0::bigint, 0::bigint, 0::bigint, CASE m.kind WHEN 'TRANSFER' THEN m.amount ELSE -m.amount END
    FROM payment.movements m
    JOIN payment.payment_orders o ON o.id = m.payment_order_id
    WHERE o.store_id = sqlc.arg(store_id)::bigint AND m.status = 'SUCCEEDED'
      AND m.updated_at >= sqlc.arg(from_time)::timestamptz AND m.updated_at < sqlc.arg(until_time)::timestamptz
    UNION ALL
    SELECT x.currency, ''::text, 0::bigint, 0::bigint, 0::bigint, x.amount
    FROM payment.external_payouts x
    JOIN payment.payment_orders o ON o.id = x.payment_order_id
    WHERE o.store_id = sqlc.arg(store_id)::bigint
      AND x.transferred_on >= sqlc.arg(from_day)::date AND x.transferred_on < sqlc.arg(until_day)::date
)
SELECT currency::text AS currency,
       COALESCE(SUM(gross) FILTER (WHERE source_kind = 'CAPTURE'), 0)::bigint AS order_payments,
       COALESCE(SUM(fee), 0)::bigint AS fees,
       COALESCE(SUM(net) FILTER (WHERE source_kind = 'REFUND'), 0)::bigint AS refunds,
       COALESCE(SUM(net) FILTER (WHERE source_kind = 'DISPUTE'), 0)::bigint AS disputes,
       COALESCE(SUM(net) FILTER (WHERE source_kind = 'PLATFORM'), 0)::bigint AS platform_covered,
       COALESCE(SUM(net), 0)::bigint AS net,
       COALESCE(SUM(transferred), 0)::bigint AS transferred
FROM lines
GROUP BY 1
ORDER BY 1;

-- name: StoreEarningsEntries :many
SELECT e.id, e.source_kind, e.entry_kind, o.order_no, e.currency, e.gross, e.fee, e.net,
       o.amount AS order_amount, o.currency AS order_currency, e.created_at, e.occurred_at
FROM payment.earnings_entries e
JOIN payment.payment_orders o ON o.id = e.payment_order_id
WHERE e.store_id = sqlc.arg(store_id)::bigint
  AND (sqlc.narg(before_time)::timestamptz IS NULL OR (e.created_at, e.id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY e.created_at DESC, e.id DESC
LIMIT sqlc.arg(max_rows);

-- name: StorePayoutTransfers :many
WITH transfers AS (
    SELECT m.id, m.kind, o.order_no, m.amount, m.currency, m.updated_at AS happened_at
    FROM payment.movements m
    JOIN payment.payment_orders o ON o.id = m.payment_order_id
    WHERE o.store_id = sqlc.arg(store_id)::bigint AND m.status = 'SUCCEEDED'
    UNION ALL
    SELECT x.id, 'EXTERNAL'::text, o.order_no, x.amount, x.currency, (x.transferred_on::timestamp AT TIME ZONE 'Asia/Taipei') AS happened_at
    FROM payment.external_payouts x
    JOIN payment.payment_orders o ON o.id = x.payment_order_id
    WHERE o.store_id = sqlc.arg(store_id)::bigint
)
SELECT id::uuid AS id, kind::text AS kind, order_no::text AS order_no, amount::bigint AS amount, currency::text AS currency, happened_at::timestamptz AS happened_at
FROM transfers
WHERE sqlc.narg(before_time)::timestamptz IS NULL OR (happened_at, id) < (sqlc.narg(before_time)::timestamptz, sqlc.narg(before_id)::uuid)
ORDER BY happened_at DESC, id DESC
LIMIT sqlc.arg(max_rows);
