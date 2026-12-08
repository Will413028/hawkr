CREATE TABLE order_invoice_snapshots (
    id                          BIGINT       PRIMARY KEY,
    order_no                    VARCHAR(64)  NOT NULL,
    snapshot_version            INTEGER      NOT NULL DEFAULT 1,
    invoice_kind                VARCHAR(16)  NOT NULL,
    carrier_selection_mode      VARCHAR(24)  NOT NULL,
    buyer_invoice_preference_id BIGINT       NULL,
    buyer_tax_id                VARCHAR(8)   NULL,
    buyer_title                 VARCHAR(60)  NULL,
    donation_code               VARCHAR(7)   NULL,
    notify_email                VARCHAR(254) NULL,
    created_at                  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uk_order_invoice_snapshots UNIQUE (order_no, snapshot_version),
    CONSTRAINT chk_ois_kind CHECK (invoice_kind IN ('B2C', 'B2B')),
    CONSTRAINT chk_ois_mode CHECK (carrier_selection_mode IN ('USE_BUYER_DEFAULT', 'EXPLICIT_PREFERENCE', 'NONE', 'DONATION')),
    CONSTRAINT chk_ois_b2b CHECK (invoice_kind <> 'B2B' OR (COALESCE(buyer_tax_id, '') ~ '^[0-9]{8}$' AND buyer_title IS NOT NULL AND carrier_selection_mode = 'NONE')),
    CONSTRAINT chk_ois_b2c_no_taxid CHECK (invoice_kind <> 'B2C' OR buyer_tax_id IS NULL),
    CONSTRAINT chk_ois_pref_pair CHECK ((carrier_selection_mode = 'EXPLICIT_PREFERENCE') = (buyer_invoice_preference_id IS NOT NULL)),
    CONSTRAINT chk_ois_donation_pair CHECK ((carrier_selection_mode = 'DONATION') = (donation_code IS NOT NULL)),
    CONSTRAINT chk_ois_donation_fmt CHECK (donation_code IS NULL OR donation_code ~ '^[0-9]{3,7}$'),
    CONSTRAINT chk_ois_notify_email CHECK (
        notify_email IS NULL
        OR notify_email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'),
    CONSTRAINT chk_ois_exclusive CHECK (
        (CASE WHEN buyer_tax_id IS NOT NULL THEN 1 ELSE 0 END)
      + (CASE WHEN buyer_invoice_preference_id IS NOT NULL THEN 1 ELSE 0 END)
      + (CASE WHEN donation_code IS NOT NULL THEN 1 ELSE 0 END) <= 1),
    CONSTRAINT chk_ois_version CHECK (snapshot_version >= 1)
);

COMMENT ON TABLE  order_invoice_snapshots IS '訂單的發票開立選擇快照；零 PII，密文一律留在 invoice-service';
COMMENT ON COLUMN order_invoice_snapshots.buyer_invoice_preference_id IS 'invoice-service buyer_invoice_preferences.id；該表 append-only，故此 id 恆指向下單當下的值';
COMMENT ON COLUMN order_invoice_snapshots.carrier_selection_mode IS 'USE_BUYER_DEFAULT 由 invoice-service 在建立文件時解析預設，不在結帳同步呼叫';
COMMENT ON COLUMN order_invoice_snapshots.notify_email IS '發票開立通知信箱；買家未指定時為 NULL，由 invoice-service 依 D6 fallback 鏈解析';
