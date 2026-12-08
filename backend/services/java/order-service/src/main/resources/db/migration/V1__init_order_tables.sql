CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TABLE orders (
    id                    BIGINT        PRIMARY KEY,
    order_no              VARCHAR(64)   NOT NULL,
    buyer_account_id      BIGINT        NOT NULL,
    seller_account_id     BIGINT        NOT NULL,
    total_original_amount BIGINT        NOT NULL,
    total_actual_amount   BIGINT        NOT NULL,
    status                VARCHAR(4)    NOT NULL DEFAULT '0',
    payment_method        VARCHAR(30),
    transaction_id        VARCHAR(128),
    checkout_id           VARCHAR(64),
    delivery_temp         VARCHAR(20),
    shipping_method       VARCHAR(30),
    shipping_fee          BIGINT        DEFAULT 0,
    shipping_fee_payer    VARCHAR(20),
    recipient_name        VARCHAR(50),
    recipient_phone       VARCHAR(20),
    shipping_address      VARCHAR(255),
    shipping_note         VARCHAR(255),
    order_remark          VARCHAR(500),
    store_id              VARCHAR(20),
    store_name            VARCHAR(100),
    atm_bank_code         VARCHAR(10),
    atm_virtual_account   VARCHAR(30),
    atm_expire_date       VARCHAR(30),
    shipping_area         VARCHAR(20),
    sender_city           VARCHAR(20),
    sender_district       VARCHAR(20),
    dimension_sum         INTEGER,
    mer_id                VARCHAR(30),
    coupon_instance_id    VARCHAR(64),
    discount_amount       BIGINT        DEFAULT 0,
    shipment_no           VARCHAR(64),
    shipping_status       VARCHAR(4) DEFAULT NULL,
    shipping_status_desc  VARCHAR(200) DEFAULT NULL,
    label_url             VARCHAR(512) DEFAULT NULL,
    label_expire_at       TIMESTAMPTZ DEFAULT NULL,
    partner_id            VARCHAR(10)  DEFAULT NULL,
    odno                  VARCHAR(20)  DEFAULT NULL,
    validation_no         VARCHAR(10)  DEFAULT NULL,
    shipment_photo_urls   JSONB        DEFAULT NULL,
    receipt_photo_urls    JSONB        DEFAULT NULL,
    confirmed_at          TIMESTAMPTZ DEFAULT NULL,
    confirm_type          VARCHAR(10) DEFAULT NULL,
    payment_deadline      TIMESTAMPTZ,
    payment_attempts      SMALLINT    NOT NULL DEFAULT 0,
    pay_time              TIMESTAMPTZ,
    ship_time             TIMESTAMPTZ,
    auto_complete_at      TIMESTAMPTZ,
    countdown_paused_at   TIMESTAMPTZ DEFAULT NULL,
    countdown_pause_count SMALLINT    NOT NULL DEFAULT 0,
    processing_deadline   TIMESTAMPTZ DEFAULT NULL,
    cancel_reason         VARCHAR(200),
    cancel_remark         VARCHAR(500),
    cancel_by_role        VARCHAR(20),
    delivered_at          TIMESTAMPTZ,
    need_refund_page      BOOLEAN     NOT NULL DEFAULT FALSE,
    is_reviewed           BOOLEAN     NOT NULL DEFAULT FALSE,
    created_at            TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ DEFAULT NOW(),

    CONSTRAINT uk_orders_order_no UNIQUE (order_no)
);

CREATE INDEX idx_orders_buyer_status ON orders (buyer_account_id, status);
CREATE INDEX idx_orders_seller_status ON orders (seller_account_id, status);
CREATE INDEX idx_orders_created_at ON orders (created_at);
CREATE INDEX idx_orders_transaction_id ON orders (transaction_id);
CREATE INDEX idx_orders_checkout_id ON orders (checkout_id) WHERE checkout_id IS NOT NULL;
CREATE INDEX idx_orders_payment_deadline ON orders (payment_deadline) WHERE status = '0' AND payment_deadline IS NOT NULL;
CREATE INDEX idx_orders_auto_complete ON orders (auto_complete_at) WHERE status = '40' AND auto_complete_at IS NOT NULL AND countdown_paused_at IS NULL;

DROP TRIGGER IF EXISTS update_orders_updated_at ON orders;
CREATE TRIGGER update_orders_updated_at
    BEFORE UPDATE ON orders
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE order_items (
    id                BIGINT        PRIMARY KEY,
    order_no          VARCHAR(64)   NOT NULL,
    product_id        BIGINT,
    product_name      VARCHAR(255),
    sku_id            BIGINT        NOT NULL,
    sku_name          VARCHAR(255)  NOT NULL,
    quantity          INT           NOT NULL,
    list_price        BIGINT        NOT NULL,
    unit_price        BIGINT        NOT NULL,
    share_discount    BIGINT        NOT NULL DEFAULT 0,
    actual_pay_amount BIGINT        NOT NULL,
    refund_status     VARCHAR(4)    NOT NULL DEFAULT '0',
    image_object_key  VARCHAR(512),
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),

    CONSTRAINT uk_order_items_order_sku UNIQUE (order_no, sku_id)
);

COMMENT ON COLUMN order_items.list_price IS '原價快照（新台幣元，永遠 = 下單時 SKU.price，與是否參與特價無關。給前端 strike-through 顯示用）';
COMMENT ON COLUMN order_items.unit_price IS '實際成交單價快照（新台幣元，無特價=list_price；有特價=當時 sale_price）。原欄位 original_price 已於本期重命名為本欄位';
COMMENT ON COLUMN order_items.share_discount IS '分攤的優惠券折扣（新台幣元，基於 unit_price × quantity 比例分攤）';
COMMENT ON COLUMN order_items.actual_pay_amount IS '實付金額（新台幣元，退款基準）= unit_price × quantity − share_discount';

CREATE INDEX idx_order_items_order_no ON order_items (order_no);
CREATE INDEX idx_order_items_sku_id ON order_items (sku_id);

CREATE TABLE refund_requests (
    request_no      VARCHAR(64)   PRIMARY KEY,
    order_no        VARCHAR(64)   NOT NULL,
    order_item_id   BIGINT        NOT NULL,
    reason          VARCHAR(255),
    status          VARCHAR(4)    NOT NULL DEFAULT '0',
    audit_admin_account_id BIGINT,
    audit_remark    VARCHAR(255),
    selected_method VARCHAR(4),
    refund_amount   BIGINT        NOT NULL,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX idx_refund_requests_order_no ON refund_requests (order_no);
CREATE INDEX idx_refund_requests_status_time ON refund_requests (status, created_at);

DROP TRIGGER IF EXISTS update_refund_requests_updated_at ON refund_requests;
CREATE TRIGGER update_refund_requests_updated_at
    BEFORE UPDATE ON refund_requests
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE financial_logs (
    log_id          BIGINT        PRIMARY KEY,
    source_ref_no   VARCHAR(64)   NOT NULL,
    type            VARCHAR(4)    NOT NULL,
    amount          BIGINT        NOT NULL,
    external_txn_id VARCHAR(128)  NOT NULL,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),

    CONSTRAINT uk_financial_logs_type_txn UNIQUE (type, external_txn_id)
);

CREATE INDEX idx_financial_logs_source ON financial_logs (source_ref_no);
CREATE INDEX idx_financial_logs_type_time ON financial_logs (type, created_at);
CREATE INDEX idx_financial_logs_external ON financial_logs (external_txn_id);

CREATE TABLE stock_tx_records (
    stock_tx_id      VARCHAR(64)   NOT NULL,
    order_no         VARCHAR(64),
    phase            VARCHAR(16)   NOT NULL,
    status           VARCHAR(32)   NOT NULL,
    payload_snapshot JSONB         NOT NULL,
    last_error       TEXT,
    retry_count      INT           NOT NULL DEFAULT 0,
    next_retry_time  TIMESTAMPTZ,
    created_at       TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (stock_tx_id, phase)
);

CREATE INDEX idx_stock_tx_order_no ON stock_tx_records (order_no);
CREATE INDEX idx_stock_tx_status_updated ON stock_tx_records (status, updated_at);
CREATE INDEX idx_stock_tx_next_retry ON stock_tx_records (next_retry_time);
CREATE INDEX IF NOT EXISTS idx_stock_tx_records_cleanup
    ON stock_tx_records (updated_at)
    WHERE status = 'SUCCESS';

DROP TRIGGER IF EXISTS update_stock_tx_records_updated_at ON stock_tx_records;
CREATE TRIGGER update_stock_tx_records_updated_at
    BEFORE UPDATE ON stock_tx_records
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE payment_event_dedup (
    transaction_id VARCHAR(128)  PRIMARY KEY,
    order_no       VARCHAR(64)   NOT NULL,
    event_type     VARCHAR(32)   NOT NULL,
    payload_hash   VARCHAR(64),
    processed_time TIMESTAMPTZ   NOT NULL DEFAULT NOW()
);

CREATE TABLE auto_refund_tasks (
    task_id         BIGINT        PRIMARY KEY,
    order_no        VARCHAR(64)   NOT NULL,
    transaction_id  VARCHAR(128)  NOT NULL,
    amount          BIGINT        NOT NULL,
    payment_method  VARCHAR(16),
    status          VARCHAR(32)   NOT NULL DEFAULT '0',
    last_error      TEXT,
    retry_count     INT           NOT NULL DEFAULT 0,
    max_retry_count INT           NOT NULL DEFAULT 10,
    next_retry_time TIMESTAMPTZ,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW(),

    CONSTRAINT uk_auto_refund_order_txn UNIQUE (order_no, transaction_id)
);

CREATE INDEX idx_auto_refund_status_retry ON auto_refund_tasks (status, next_retry_time);
CREATE INDEX idx_auto_refund_txn ON auto_refund_tasks (transaction_id);
CREATE INDEX IF NOT EXISTS idx_auto_refund_tasks_cleanup
    ON auto_refund_tasks (updated_at)
    WHERE status IN ('20', '40');

DROP TRIGGER IF EXISTS update_auto_refund_tasks_updated_at ON auto_refund_tasks;
CREATE TRIGGER update_auto_refund_tasks_updated_at
    BEFORE UPDATE ON auto_refund_tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE refund_execute_tasks (
    task_id         BIGINT        PRIMARY KEY,
    request_no      VARCHAR(64)   NOT NULL,
    order_no        VARCHAR(64)   NOT NULL,
    order_item_id   BIGINT        NOT NULL,
    method          VARCHAR(4)    NOT NULL,
    refund_amount   BIGINT        NOT NULL,
    status          VARCHAR(24)   NOT NULL DEFAULT '0',
    bank_code       VARCHAR(10),
    bank_sub_code   VARCHAR(10),
    bank_account_no VARCHAR(128),
    uid             VARCHAR(128),
    external_ref_id VARCHAR(128),
    last_error      TEXT,
    retry_count     INT           NOT NULL DEFAULT 0,
    max_retry_count INT           NOT NULL DEFAULT 10,
    next_retry_time TIMESTAMPTZ,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW(),

    CONSTRAINT uk_refund_exec_request UNIQUE (request_no)
);

CREATE INDEX idx_refund_exec_status_retry ON refund_execute_tasks (status, next_retry_time);
CREATE INDEX idx_refund_exec_request ON refund_execute_tasks (request_no);
CREATE INDEX IF NOT EXISTS idx_refund_execute_tasks_cleanup
    ON refund_execute_tasks (updated_at)
    WHERE status IN ('DONE', 'MANUAL_INTERVENTION');

DROP TRIGGER IF EXISTS update_refund_execute_tasks_updated_at ON refund_execute_tasks;
CREATE TRIGGER update_refund_execute_tasks_updated_at
    BEFORE UPDATE ON refund_execute_tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE coupon_consumption_tasks (
    task_id         BIGINT        PRIMARY KEY,
    order_no        VARCHAR(64)   NOT NULL,
    coupon_instance_id VARCHAR(64) NOT NULL,
    buyer_account_id BIGINT       NOT NULL,
    status          VARCHAR(24)   NOT NULL DEFAULT '0',
    last_error      TEXT,
    retry_count     INT           NOT NULL DEFAULT 0,
    max_retry_count INT           NOT NULL DEFAULT 10,
    next_retry_time TIMESTAMPTZ,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW(),

    CONSTRAINT uk_coupon_consumption_order_coupon UNIQUE (order_no, coupon_instance_id)
);

CREATE INDEX idx_coupon_consumption_status_retry ON coupon_consumption_tasks (status, next_retry_time);
CREATE INDEX IF NOT EXISTS idx_coupon_consumption_tasks_cleanup
    ON coupon_consumption_tasks (updated_at)
    WHERE status IN ('DONE', 'MANUAL_INTERVENTION');

DROP TRIGGER IF EXISTS update_coupon_consumption_tasks_updated_at ON coupon_consumption_tasks;
CREATE TRIGGER update_coupon_consumption_tasks_updated_at
    BEFORE UPDATE ON coupon_consumption_tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE cart_cleanup_retry_tasks (
    task_id         BIGINT        PRIMARY KEY,
    order_no        VARCHAR(64)   NOT NULL,
    checkout_id     VARCHAR(64)   NOT NULL,
    buyer_account_id BIGINT       NOT NULL,
    status          VARCHAR(24)   NOT NULL DEFAULT '0',
    last_error      TEXT,
    retry_count     INT           NOT NULL DEFAULT 0,
    max_retry_count INT           NOT NULL DEFAULT 10,
    next_retry_time TIMESTAMPTZ,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW(),

    CONSTRAINT uk_cart_cleanup_order_checkout UNIQUE (order_no, checkout_id)
);

CREATE INDEX idx_cart_cleanup_status_retry ON cart_cleanup_retry_tasks (status, next_retry_time);
CREATE INDEX IF NOT EXISTS idx_cart_cleanup_tasks_cleanup
    ON cart_cleanup_retry_tasks (updated_at)
    WHERE status IN ('DONE', 'MANUAL_INTERVENTION');

DROP TRIGGER IF EXISTS update_cart_cleanup_retry_tasks_updated_at ON cart_cleanup_retry_tasks;
CREATE TRIGGER update_cart_cleanup_retry_tasks_updated_at
    BEFORE UPDATE ON cart_cleanup_retry_tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE grant_payment_tasks (
    task_id         BIGINT        PRIMARY KEY,
    order_no        VARCHAR(64)   NOT NULL,
    confirm_type    VARCHAR(10)   NOT NULL,
    status          VARCHAR(24)   NOT NULL DEFAULT '0',
    last_error      TEXT,
    retry_count     INT           NOT NULL DEFAULT 0,
    max_retry_count INT           NOT NULL DEFAULT 10,
    next_retry_time TIMESTAMPTZ,
    created_at      TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ DEFAULT NOW(),

    CONSTRAINT uk_grant_payment_order UNIQUE (order_no)
);

CREATE INDEX idx_grant_payment_status_retry ON grant_payment_tasks (status, next_retry_time);
CREATE INDEX IF NOT EXISTS idx_grant_payment_tasks_cleanup
    ON grant_payment_tasks (updated_at)
    WHERE status IN ('20', '40');

DROP TRIGGER IF EXISTS update_grant_payment_tasks_updated_at ON grant_payment_tasks;
CREATE TRIGGER update_grant_payment_tasks_updated_at
    BEFORE UPDATE ON grant_payment_tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();
