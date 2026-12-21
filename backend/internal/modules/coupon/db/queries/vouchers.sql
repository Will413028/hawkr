
-- name: InsertVoucher :execrows
INSERT INTO coupon.coupon_vouchers (id, campaign_id, buyer_id, origin, source_type, source_id, status, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(campaign_id), sqlc.arg(buyer_id), sqlc.arg(origin), sqlc.narg(source_type), sqlc.narg(source_id), 'AVAILABLE', sqlc.arg(now), sqlc.arg(now))
ON CONFLICT (campaign_id, buyer_id) DO NOTHING;

-- name: ListHeldBuyers :many
SELECT buyer_id FROM coupon.coupon_vouchers WHERE campaign_id = sqlc.arg(campaign_id) AND buyer_id = ANY(sqlc.arg(buyer_ids)::bigint[]);

-- name: GetVoucher :one
SELECT * FROM coupon.coupon_vouchers WHERE id = sqlc.arg(id);

-- name: GetVoucherForUpdate :one
SELECT * FROM coupon.coupon_vouchers WHERE id = sqlc.arg(id) FOR UPDATE;

-- name: GetVoucherByCampaignBuyer :one
SELECT * FROM coupon.coupon_vouchers WHERE campaign_id = sqlc.arg(campaign_id) AND buyer_id = sqlc.arg(buyer_id);

-- name: GetVoucherByLockKey :one
SELECT * FROM coupon.coupon_vouchers WHERE lock_key = sqlc.arg(lock_key);

-- name: LockVoucher :one
UPDATE coupon.coupon_vouchers
SET status = 'LOCKED', lock_key = sqlc.arg(lock_key), locked_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND buyer_id = sqlc.arg(buyer_id) AND status = 'AVAILABLE'
RETURNING id, campaign_id, buyer_id;

-- name: RedeemVoucher :one
UPDATE coupon.coupon_vouchers
SET status = 'REDEEMED', redeemed_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND lock_key = sqlc.arg(lock_key) AND status = 'LOCKED'
RETURNING id, campaign_id, buyer_id;

-- name: ReleaseVoucher :one
UPDATE coupon.coupon_vouchers
SET status = sqlc.arg(to_status)::text, lock_key = NULL, locked_at = NULL, redeemed_at = NULL,
    voided_at = sqlc.narg(voided_at), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND lock_key = sqlc.arg(lock_key) AND status IN ('LOCKED', 'REDEEMED')
RETURNING id, campaign_id, buyer_id;

-- name: VoidAvailableVouchers :execrows
UPDATE coupon.coupon_vouchers SET status = 'VOIDED', voided_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE campaign_id = sqlc.arg(campaign_id) AND status = 'AVAILABLE';

-- name: VoidVoucher :one
UPDATE coupon.coupon_vouchers
SET status = 'VOIDED', lock_key = NULL, locked_at = NULL, voided_at = sqlc.arg(now), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND status IN ('AVAILABLE', 'LOCKED')
RETURNING id, campaign_id, buyer_id;

-- name: InsertVoucherOrder :exec
INSERT INTO coupon.voucher_orders (lock_key, voucher_id, order_no, store_id, discount_amount, status)
VALUES (sqlc.arg(lock_key), sqlc.arg(voucher_id), sqlc.arg(order_no), sqlc.arg(store_id), sqlc.arg(discount_amount), 'LOCKED');

-- name: GetActiveVoucherOrderByOrderNo :one
SELECT * FROM coupon.voucher_orders
WHERE order_no = sqlc.arg(order_no) AND status IN ('LOCKED', 'REDEEMED');

-- name: ListVoucherOrdersByLockKey :many
SELECT * FROM coupon.voucher_orders
WHERE lock_key = sqlc.arg(lock_key)
ORDER BY store_id ASC, order_no ASC;

-- name: ListVoucherOrdersByLockKeys :many
SELECT lock_key, order_no, store_id, discount_amount, status FROM coupon.voucher_orders
WHERE lock_key = ANY(sqlc.arg(lock_keys)::text[])
ORDER BY lock_key ASC, store_id ASC, order_no ASC;

-- name: MarkVoucherOrderRedeemed :one
UPDATE coupon.voucher_orders
SET status = 'REDEEMED'
WHERE lock_key = sqlc.arg(lock_key) AND order_no = sqlc.arg(order_no) AND status = 'LOCKED'
RETURNING *;

-- name: MarkVoucherOrderReleased :one
UPDATE coupon.voucher_orders
SET status = 'RELEASED'
WHERE lock_key = sqlc.arg(lock_key) AND order_no = sqlc.arg(order_no) AND status IN ('LOCKED', 'REDEEMED')
RETURNING *;

-- name: CountActiveVoucherOrders :one
SELECT count(*)::int FROM coupon.voucher_orders
WHERE lock_key = sqlc.arg(lock_key) AND status IN ('LOCKED', 'REDEEMED');

-- name: ReleaseLockedVoucherOrdersByLockKey :exec
UPDATE coupon.voucher_orders
SET status = 'RELEASED'
WHERE voucher_id = sqlc.arg(voucher_id) AND lock_key = sqlc.arg(lock_key) AND status = 'LOCKED';

-- name: InsertLog :exec
INSERT INTO coupon.coupon_redemption_logs (campaign_id, voucher_id, buyer_id, action, order_no, operator_admin_id, operator_store_id, reason, voided_count, created_at)
VALUES (sqlc.arg(campaign_id), sqlc.narg(voucher_id), sqlc.narg(buyer_id), sqlc.arg(action), sqlc.narg(order_no), sqlc.narg(operator_admin_id), sqlc.narg(operator_store_id), sqlc.narg(reason), sqlc.narg(voided_count), sqlc.arg(now));

-- name: GetVoucherBySource :one
SELECT * FROM coupon.coupon_vouchers WHERE source_type = sqlc.arg(source_type) AND source_id = sqlc.arg(source_id);

-- name: ListBuyerVouchers :many
SELECT * FROM coupon.coupon_vouchers
WHERE buyer_id = sqlc.arg(buyer_id)
  AND (cardinality(sqlc.arg(statuses)::text[]) = 0 OR status = ANY(sqlc.arg(statuses)::text[]))
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(max_rows);

-- name: CountCampaignVouchers :many
SELECT status, count(*)::int AS n FROM coupon.coupon_vouchers WHERE campaign_id = sqlc.arg(campaign_id) GROUP BY status;
