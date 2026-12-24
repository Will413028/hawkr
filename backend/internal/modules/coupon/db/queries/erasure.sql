-- name: VoidAvailableVouchersByBuyer :many
UPDATE coupon.coupon_vouchers SET status = 'VOIDED', voided_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE buyer_id = sqlc.arg(buyer_id) AND status = 'AVAILABLE'
RETURNING id, campaign_id;

-- name: LockTargetAccountsByBuyer :many
SELECT t.campaign_id, c.store_id
FROM coupon.coupon_target_accounts t
JOIN coupon.coupon_campaigns c ON c.id = t.campaign_id
WHERE t.buyer_id = sqlc.arg(buyer_id)
ORDER BY t.campaign_id
FOR UPDATE OF t;

-- name: DeleteTargetAccounts :execrows
DELETE FROM coupon.coupon_target_accounts
WHERE buyer_id = sqlc.arg(buyer_id) AND campaign_id = ANY(sqlc.arg(campaign_ids)::uuid[]);

-- name: ListErasableBuyersWithTargetAccounts :many
SELECT DISTINCT buyer_id FROM coupon.coupon_target_accounts
WHERE buyer_id > sqlc.arg(after_buyer_id)::bigint
  AND buyer_id IN (SELECT buyer_id FROM buyer.pub_erasable_buyers())
ORDER BY buyer_id
LIMIT sqlc.arg(max_rows);
