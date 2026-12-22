-- name: ListCustomersBySpentDesc :many
SELECT s.buyer_id::bigint AS buyer_id, COALESCE(c.customer_type, 'NORMAL')::text AS customer_type, s.net_spent::bigint AS total_spent,
    s.currency::text AS currency, s.order_count::int AS order_count, s.first_completed_at::timestamptz AS first_order_at
FROM ordering.pub_store_customers(sqlc.arg(store_id)::bigint) AS s
LEFT JOIN crm.customers AS c ON c.store_id = sqlc.arg(store_id)::bigint AND c.buyer_id = s.buyer_id
WHERE TRUE
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = s.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = sqlc.arg(store_id)::bigint)
  AND (sqlc.narg(customer_type)::text IS NULL OR COALESCE(c.customer_type, 'NORMAL') = sqlc.narg(customer_type)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM crm.customer_tags AS ct
        WHERE ct.store_id = sqlc.arg(store_id)::bigint AND ct.buyer_id = s.buyer_id AND ct.tag_id = sqlc.narg(tag_id)::uuid))
  AND (sqlc.narg(after_key)::bigint IS NULL OR (s.net_spent, s.buyer_id) < (sqlc.narg(after_key)::bigint, sqlc.narg(after_buyer)::bigint))
ORDER BY s.net_spent DESC, s.buyer_id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListCustomersBySpentAsc :many
SELECT s.buyer_id::bigint AS buyer_id, COALESCE(c.customer_type, 'NORMAL')::text AS customer_type, s.net_spent::bigint AS total_spent,
    s.currency::text AS currency, s.order_count::int AS order_count, s.first_completed_at::timestamptz AS first_order_at
FROM ordering.pub_store_customers(sqlc.arg(store_id)::bigint) AS s
LEFT JOIN crm.customers AS c ON c.store_id = sqlc.arg(store_id)::bigint AND c.buyer_id = s.buyer_id
WHERE TRUE
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = s.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = sqlc.arg(store_id)::bigint)
  AND (sqlc.narg(customer_type)::text IS NULL OR COALESCE(c.customer_type, 'NORMAL') = sqlc.narg(customer_type)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM crm.customer_tags AS ct
        WHERE ct.store_id = sqlc.arg(store_id)::bigint AND ct.buyer_id = s.buyer_id AND ct.tag_id = sqlc.narg(tag_id)::uuid))
  AND (sqlc.narg(after_key)::bigint IS NULL OR (s.net_spent, s.buyer_id) > (sqlc.narg(after_key)::bigint, sqlc.narg(after_buyer)::bigint))
ORDER BY s.net_spent ASC, s.buyer_id ASC
LIMIT sqlc.arg(max_rows);

-- name: ListCustomersByOrdersDesc :many
SELECT s.buyer_id::bigint AS buyer_id, COALESCE(c.customer_type, 'NORMAL')::text AS customer_type, s.net_spent::bigint AS total_spent,
    s.currency::text AS currency, s.order_count::int AS order_count, s.first_completed_at::timestamptz AS first_order_at
FROM ordering.pub_store_customers(sqlc.arg(store_id)::bigint) AS s
LEFT JOIN crm.customers AS c ON c.store_id = sqlc.arg(store_id)::bigint AND c.buyer_id = s.buyer_id
WHERE TRUE
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = s.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = sqlc.arg(store_id)::bigint)
  AND (sqlc.narg(customer_type)::text IS NULL OR COALESCE(c.customer_type, 'NORMAL') = sqlc.narg(customer_type)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM crm.customer_tags AS ct
        WHERE ct.store_id = sqlc.arg(store_id)::bigint AND ct.buyer_id = s.buyer_id AND ct.tag_id = sqlc.narg(tag_id)::uuid))
  AND (sqlc.narg(after_key)::bigint IS NULL OR (s.order_count, s.buyer_id) < (sqlc.narg(after_key)::bigint, sqlc.narg(after_buyer)::bigint))
ORDER BY s.order_count DESC, s.buyer_id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListCustomersByOrdersAsc :many
SELECT s.buyer_id::bigint AS buyer_id, COALESCE(c.customer_type, 'NORMAL')::text AS customer_type, s.net_spent::bigint AS total_spent,
    s.currency::text AS currency, s.order_count::int AS order_count, s.first_completed_at::timestamptz AS first_order_at
FROM ordering.pub_store_customers(sqlc.arg(store_id)::bigint) AS s
LEFT JOIN crm.customers AS c ON c.store_id = sqlc.arg(store_id)::bigint AND c.buyer_id = s.buyer_id
WHERE TRUE
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = s.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = sqlc.arg(store_id)::bigint)
  AND (sqlc.narg(customer_type)::text IS NULL OR COALESCE(c.customer_type, 'NORMAL') = sqlc.narg(customer_type)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM crm.customer_tags AS ct
        WHERE ct.store_id = sqlc.arg(store_id)::bigint AND ct.buyer_id = s.buyer_id AND ct.tag_id = sqlc.narg(tag_id)::uuid))
  AND (sqlc.narg(after_key)::bigint IS NULL OR (s.order_count, s.buyer_id) > (sqlc.narg(after_key)::bigint, sqlc.narg(after_buyer)::bigint))
ORDER BY s.order_count ASC, s.buyer_id ASC
LIMIT sqlc.arg(max_rows);

-- name: ListCustomersByFirstOrderDesc :many
SELECT s.buyer_id::bigint AS buyer_id, COALESCE(c.customer_type, 'NORMAL')::text AS customer_type, s.net_spent::bigint AS total_spent,
    s.currency::text AS currency, s.order_count::int AS order_count, s.first_completed_at::timestamptz AS first_order_at
FROM ordering.pub_store_customers(sqlc.arg(store_id)::bigint) AS s
LEFT JOIN crm.customers AS c ON c.store_id = sqlc.arg(store_id)::bigint AND c.buyer_id = s.buyer_id
WHERE TRUE
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = s.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = sqlc.arg(store_id)::bigint)
  AND (sqlc.narg(customer_type)::text IS NULL OR COALESCE(c.customer_type, 'NORMAL') = sqlc.narg(customer_type)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM crm.customer_tags AS ct
        WHERE ct.store_id = sqlc.arg(store_id)::bigint AND ct.buyer_id = s.buyer_id AND ct.tag_id = sqlc.narg(tag_id)::uuid))
  AND (sqlc.narg(after_key)::timestamptz IS NULL OR (s.first_completed_at, s.buyer_id) < (sqlc.narg(after_key)::timestamptz, sqlc.narg(after_buyer)::bigint))
ORDER BY s.first_completed_at DESC, s.buyer_id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListCustomersByFirstOrderAsc :many
SELECT s.buyer_id::bigint AS buyer_id, COALESCE(c.customer_type, 'NORMAL')::text AS customer_type, s.net_spent::bigint AS total_spent,
    s.currency::text AS currency, s.order_count::int AS order_count, s.first_completed_at::timestamptz AS first_order_at
FROM ordering.pub_store_customers(sqlc.arg(store_id)::bigint) AS s
LEFT JOIN crm.customers AS c ON c.store_id = sqlc.arg(store_id)::bigint AND c.buyer_id = s.buyer_id
WHERE TRUE
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = s.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = sqlc.arg(store_id)::bigint)
  AND (sqlc.narg(customer_type)::text IS NULL OR COALESCE(c.customer_type, 'NORMAL') = sqlc.narg(customer_type)::text)
  AND (sqlc.narg(tag_id)::uuid IS NULL OR EXISTS (
        SELECT 1 FROM crm.customer_tags AS ct
        WHERE ct.store_id = sqlc.arg(store_id)::bigint AND ct.buyer_id = s.buyer_id AND ct.tag_id = sqlc.narg(tag_id)::uuid))
  AND (sqlc.narg(after_key)::timestamptz IS NULL OR (s.first_completed_at, s.buyer_id) > (sqlc.narg(after_key)::timestamptz, sqlc.narg(after_buyer)::bigint))
ORDER BY s.first_completed_at ASC, s.buyer_id ASC
LIMIT sqlc.arg(max_rows);

-- name: GetCustomer :one
SELECT s.buyer_id::bigint AS buyer_id, COALESCE(c.customer_type, 'NORMAL')::text AS customer_type, s.net_spent::bigint AS total_spent,
    s.currency::text AS currency, s.order_count::int AS order_count, s.first_completed_at::timestamptz AS first_order_at
FROM ordering.pub_store_customers(sqlc.arg(store_id)::bigint) AS s
LEFT JOIN crm.customers AS c ON c.store_id = sqlc.arg(store_id)::bigint AND c.buyer_id = s.buyer_id
WHERE s.buyer_id = sqlc.arg(buyer_id)::bigint
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = s.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = sqlc.arg(store_id)::bigint);

-- name: InsertCustomer :exec
INSERT INTO crm.customers (store_id, buyer_id, customer_type, updated_at)
VALUES (sqlc.arg(store_id), sqlc.arg(buyer_id), 'NORMAL', sqlc.arg(now))
ON CONFLICT (store_id, buyer_id) DO NOTHING;

-- name: SetCustomerType :exec
UPDATE crm.customers SET customer_type = sqlc.arg(customer_type), updated_at = sqlc.arg(now)
WHERE store_id = sqlc.arg(store_id) AND buyer_id = sqlc.arg(buyer_id);

-- name: ListVIPStores :many
SELECT c.store_id FROM crm.customers AS c
WHERE c.buyer_id = sqlc.arg(buyer_id) AND c.store_id = ANY(sqlc.arg(store_ids)::bigint[]) AND c.customer_type = 'VIP'
  AND EXISTS (SELECT 1 FROM ordering.pub_store_customers(c.store_id) AS s WHERE s.buyer_id = c.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = c.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = c.store_id);

-- name: ListCustomerBuyerIDs :many
SELECT s.buyer_id::bigint AS buyer_id
FROM ordering.pub_store_customers(sqlc.arg(store_id)::bigint) AS s
WHERE s.buyer_id = ANY(sqlc.arg(buyer_ids)::bigint[])
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_closed_buyers() AS cb WHERE cb.buyer_id = s.buyer_id)
  AND NOT EXISTS (SELECT 1 FROM seller.pub_retired_stores() AS rs WHERE rs.store_id = sqlc.arg(store_id)::bigint);
