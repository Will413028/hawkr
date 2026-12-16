ALTER TABLE orders ADD COLUMN IF NOT EXISTS shipment_backstop_given_up_at TIMESTAMPTZ;

COMMENT ON COLUMN orders.shipment_backstop_given_up_at IS
    'issue #2294 H4：建單兜底「第一次放棄（送取消+退款）」的時間戳，純觀測欄（不進候選述詞）。搶佔用的是 shipment_create_next_retry_at 租約。';

DROP INDEX IF EXISTS idx_order_outbox_dispatch;

CREATE INDEX IF NOT EXISTS idx_order_outbox_dispatch
    ON order_outbox(status, next_retry_at)
    WHERE status IN ('8221', '8223');
