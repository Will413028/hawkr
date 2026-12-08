ALTER TABLE orders RENAME COLUMN buyer_account_id TO buyer_id;
ALTER TABLE coupon_consumption_tasks RENAME COLUMN buyer_account_id TO buyer_id;
ALTER TABLE cart_cleanup_retry_tasks RENAME COLUMN buyer_account_id TO buyer_id;
