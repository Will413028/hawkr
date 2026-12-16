ALTER TABLE orders ADD COLUMN IF NOT EXISTS acceptance_id BIGINT NULL;

COMMENT ON COLUMN orders.acceptance_id IS
    'EXTERNAL lane RFQ 成交的 buyer acceptance id（ai-service 的 procurement_buyer_quote_acceptances.id）。非 RFQ 訂單為 NULL。64 號 §6.4.7';

CREATE UNIQUE INDEX IF NOT EXISTS uk_orders_acceptance_id
    ON orders (acceptance_id)
    WHERE acceptance_id IS NOT NULL;
