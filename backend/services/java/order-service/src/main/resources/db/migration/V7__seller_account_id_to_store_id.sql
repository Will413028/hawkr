ALTER TABLE orders RENAME COLUMN store_id TO cvs_store_id;
ALTER TABLE orders RENAME COLUMN store_name TO cvs_store_name;

ALTER TABLE orders RENAME COLUMN seller_account_id TO store_id;
ALTER INDEX idx_orders_seller_status RENAME TO idx_orders_store_status;
