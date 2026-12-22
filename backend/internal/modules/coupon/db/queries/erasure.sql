-- name: DeleteTargetAccountsByBuyer :execrows
DELETE FROM coupon.coupon_target_accounts WHERE buyer_id = sqlc.arg(buyer_id);

-- name: VoidAvailableVouchersByBuyer :many
UPDATE coupon.coupon_vouchers SET status = 'VOIDED', voided_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE buyer_id = sqlc.arg(buyer_id) AND status = 'AVAILABLE'
RETURNING id, campaign_id;
