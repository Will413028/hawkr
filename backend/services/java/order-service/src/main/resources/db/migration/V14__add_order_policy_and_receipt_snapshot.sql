ALTER TABLE orders ADD COLUMN commerce_model   VARCHAR(24) NOT NULL DEFAULT 'SELLER_DIRECT';
ALTER TABLE orders ADD COLUMN collection_model VARCHAR(32) NOT NULL DEFAULT 'SELLER_MERCHANT';
ALTER TABLE orders ADD COLUMN fulfillment_mode VARCHAR(24) NOT NULL DEFAULT 'SELLER_MANAGED';
ALTER TABLE orders ADD COLUMN invoice_model    VARCHAR(24) NOT NULL DEFAULT 'SELLER_TO_BUYER';
ALTER TABLE orders ADD COLUMN policy_version   VARCHAR(32) NOT NULL DEFAULT 'v0-legacy';
ALTER TABLE orders ADD COLUMN consignment_agreement_version VARCHAR(32);

UPDATE orders SET fulfillment_mode = 'PLATFORM_LOGISTICS'
WHERE shipping_method IS NOT NULL AND shipping_method <> '3005';

ALTER TABLE orders ADD CONSTRAINT chk_orders_commerce_model
    CHECK (commerce_model IN ('SELLER_DIRECT', 'PLATFORM_CONSIGNMENT'));
ALTER TABLE orders ADD CONSTRAINT chk_orders_collection_model
    CHECK (collection_model IN ('SELLER_MERCHANT', 'PLATFORM_AGENT_MERCHANT', 'PROVIDER_COLLECTED', 'EXTERNAL_PREPAID'));
ALTER TABLE orders ADD CONSTRAINT chk_orders_fulfillment_mode
    CHECK (fulfillment_mode IN ('SELLER_MANAGED', 'PLATFORM_LOGISTICS'));
ALTER TABLE orders ADD CONSTRAINT chk_orders_invoice_model
    CHECK (invoice_model IN ('SELLER_TO_BUYER', 'PLATFORM_TO_BUYER'));

ALTER TABLE orders ADD CONSTRAINT chk_orders_policy_matrix
    CHECK ((commerce_model = 'PLATFORM_CONSIGNMENT') = (collection_model = 'PLATFORM_AGENT_MERCHANT'));

ALTER TABLE orders ADD CONSTRAINT chk_orders_invoice_collection
    CHECK ((invoice_model = 'PLATFORM_TO_BUYER') = (collection_model = 'PLATFORM_AGENT_MERCHANT'));

ALTER TABLE orders ADD CONSTRAINT chk_orders_consignment_agreement
    CHECK (commerce_model <> 'PLATFORM_CONSIGNMENT' OR consignment_agreement_version IS NOT NULL);

ALTER TABLE orders ADD CONSTRAINT chk_orders_fulfillment_mode_consistent
    CHECK (shipping_method IS DISTINCT FROM '3005' OR fulfillment_mode = 'SELLER_MANAGED');

ALTER TABLE orders ADD COLUMN receipt_status            VARCHAR(24);
ALTER TABLE orders ADD COLUMN receipt_status_entered_at TIMESTAMPTZ;
ALTER TABLE orders ADD COLUMN receipt_review_due_at     TIMESTAMPTZ;

UPDATE orders SET
    receipt_status = CASE
        WHEN confirm_type = 'MANUAL'  THEN 'BUYER_CONFIRMED'
        WHEN confirm_type = 'AUTO'    THEN 'AUTO_CONFIRMED'
        WHEN delivered_at IS NOT NULL THEN 'PENDING'
        ELSE NULL END,
    receipt_status_entered_at = CASE
        WHEN confirm_type IN ('MANUAL', 'AUTO') OR delivered_at IS NOT NULL
            THEN COALESCE(confirmed_at, delivered_at, created_at)
        ELSE NULL END
WHERE receipt_status IS NULL;

ALTER TABLE orders ADD CONSTRAINT chk_orders_receipt_status
    CHECK (receipt_status IS NULL OR receipt_status IN
        ('PENDING', 'BUYER_CONFIRMED', 'AUTO_CONFIRMED', 'REVIEW_PENDING',
         'ADMIN_CONFIRMED', 'ADMIN_REJECTED', 'DISPUTED'));

ALTER TABLE orders ADD CONSTRAINT chk_orders_receipt_axis_present
    CHECK (delivered_at IS NULL OR receipt_status IS NOT NULL);

ALTER TABLE orders ADD CONSTRAINT chk_orders_receipt_entered_pair
    CHECK ((receipt_status IS NULL) = (receipt_status_entered_at IS NULL));

ALTER TABLE orders ADD COLUMN seller_borne_discount_amount BIGINT NOT NULL DEFAULT 0;
ALTER TABLE orders ADD CONSTRAINT chk_orders_seller_borne_discount_non_negative
    CHECK (seller_borne_discount_amount >= 0);

CREATE INDEX IF NOT EXISTS idx_orders_consignment_settlement
    ON orders (commerce_model, status, delivered_at)
    WHERE commerce_model = 'PLATFORM_CONSIGNMENT';

CREATE INDEX IF NOT EXISTS idx_orders_receipt_review_due
    ON orders (receipt_review_due_at)
    WHERE receipt_review_due_at IS NOT NULL AND receipt_status = 'REVIEW_PENDING';

COMMENT ON COLUMN orders.commerce_model IS
    '商流模式快照（付款後鎖定）。撥款資格的軸守門：非 PLATFORM_CONSIGNMENT 一律 NOT_APPLICABLE。';
COMMENT ON COLUMN orders.collection_model IS
    '收款模式快照。🔴 resolvePaymentMerId 必須由本欄驅動，不得再讀 buyer request 透傳的 consolidated。';
COMMENT ON COLUMN orders.receipt_status IS
    'E 軸（收貨確認）狀態。NULL 的語意是「這條軸還沒開始」不是一個狀態值 ⇒ aging 指標必須排除 NULL 列，'
    '否則所有未送達訂單都會被算成「卡在 receipt 軸」。';
COMMENT ON COLUMN orders.seller_borne_discount_amount IS
    '賣家負擔的商品折扣（元）。費基公式的減項。⚠️ 連帶契約：coupon-service 必須在核銷回應中回傳 bearer 拆分，'
    '否則 order-service 沒有值可寫（本波為 open item，存量與新單皆落 0）。';
