DELETE FROM stock_tx_records;
DELETE FROM order_items WHERE order_no IN (SELECT order_no FROM orders WHERE status = '0');
DELETE FROM orders WHERE status = '0';

ALTER TABLE order_items ALTER COLUMN product_id TYPE UUID USING NULL;
ALTER TABLE order_items ALTER COLUMN sku_id TYPE UUID USING NULL;
