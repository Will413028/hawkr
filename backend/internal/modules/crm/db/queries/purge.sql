
-- name: LockCustomersByBuyer :many
SELECT store_id FROM crm.customers
WHERE buyer_id = sqlc.arg(buyer_id) AND store_id > sqlc.arg(after_id)::bigint
ORDER BY store_id
LIMIT sqlc.arg(max_rows)
FOR UPDATE;

-- name: LockCustomersByStore :many
SELECT buyer_id FROM crm.customers
WHERE store_id = sqlc.arg(store_id) AND buyer_id > sqlc.arg(after_id)::bigint
ORDER BY buyer_id
LIMIT sqlc.arg(max_rows)
FOR UPDATE;

-- name: DeleteBuyerCustomers :exec
DELETE FROM crm.customers WHERE buyer_id = sqlc.arg(buyer_id) AND store_id = ANY(sqlc.arg(store_ids)::bigint[]);

-- name: DeleteStoreCustomers :exec
DELETE FROM crm.customers WHERE store_id = sqlc.arg(store_id) AND buyer_id = ANY(sqlc.arg(buyer_ids)::bigint[]);

-- name: LockUnusedTagsByStore :many
SELECT t.id FROM crm.tags AS t
WHERE t.store_id = sqlc.arg(store_id)
  AND NOT EXISTS (SELECT 1 FROM crm.customer_tags AS ct WHERE ct.store_id = t.store_id AND ct.tag_id = t.id)
ORDER BY t.id
LIMIT sqlc.arg(max_rows)
FOR UPDATE;

-- name: DeleteTags :exec
DELETE FROM crm.tags WHERE id = ANY(sqlc.arg(ids)::uuid[]);

-- name: ListErasablePartiesWithData :many
SELECT p.kind::text AS kind, p.party_id::bigint AS party_id FROM (
    SELECT 'BUYER' AS kind, eb.buyer_id AS party_id FROM buyer.pub_erasable_buyers() AS eb
    WHERE EXISTS (SELECT 1 FROM crm.customers AS c WHERE c.buyer_id = eb.buyer_id)
    UNION ALL
    SELECT 'STORE' AS kind, rs.store_id AS party_id FROM seller.pub_retired_stores() AS rs
    WHERE EXISTS (SELECT 1 FROM crm.customers AS c WHERE c.store_id = rs.store_id)
       OR EXISTS (SELECT 1 FROM crm.tags AS t WHERE t.store_id = rs.store_id)
) AS p
WHERE (p.kind, p.party_id) > (sqlc.arg(after_kind)::text, sqlc.arg(after_id)::bigint)
ORDER BY p.kind, p.party_id
LIMIT sqlc.arg(max_rows);
