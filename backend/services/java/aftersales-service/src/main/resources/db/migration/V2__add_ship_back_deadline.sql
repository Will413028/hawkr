ALTER TABLE aftersale_cases
    ADD COLUMN IF NOT EXISTS ship_back_deadline_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS warned_ship_back_24h_at TIMESTAMPTZ;

UPDATE aftersale_cases
   SET ship_back_deadline_at = NOW() + INTERVAL '7 days'
 WHERE status = '20' AND ship_back_deadline_at IS NULL;

DROP INDEX IF EXISTS idx_aftersale_cases_return_timeout;
CREATE INDEX idx_aftersale_cases_return_timeout ON aftersale_cases (ship_back_deadline_at)
    WHERE status = '20' AND ship_back_deadline_at IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_aftersale_cases_warn_ship_back_24h ON aftersale_cases (ship_back_deadline_at)
    WHERE status = '20' AND warned_ship_back_24h_at IS NULL;
