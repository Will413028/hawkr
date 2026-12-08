CREATE TABLE IF NOT EXISTS sales_count_event_dedup (
    order_no    VARCHAR(64)  NOT NULL,
    consumed_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (order_no)
);

CREATE INDEX IF NOT EXISTS idx_sales_dedup_consumed_at
    ON sales_count_event_dedup (consumed_at);

COMMENT ON TABLE  sales_count_event_dedup IS
    'order.sales.accumulated 事件去重表；SalesAccumulator.applyAll 同事務 INSERT ON CONFLICT DO NOTHING，rowsAffected=1 才逐筆累計 product.sales_count';
COMMENT ON COLUMN sales_count_event_dedup.order_no    IS '訂單編號（去重鍵；一張訂單的銷量只累計一次）';
COMMENT ON COLUMN sales_count_event_dedup.consumed_at IS '消費時間（DB DEFAULT NOW()）';
