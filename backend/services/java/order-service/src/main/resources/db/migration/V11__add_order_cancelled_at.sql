ALTER TABLE orders ADD COLUMN IF NOT EXISTS cancelled_at TIMESTAMPTZ;

COMMENT ON COLUMN orders.cancelled_at IS
    'issue #2471：訂單取消時間戳，由三支取消 CAS（cancelOrderInternalCas / cancelOrderByBuyerCas / cancelOrderByPaymentExpireCas）寫入。NULL = 未取消，或取消於本 migration 之前（無法回填）。';
