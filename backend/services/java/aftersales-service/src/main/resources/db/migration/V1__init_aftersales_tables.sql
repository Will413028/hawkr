CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TABLE aftersale_cases (
    id                     BIGINT       PRIMARY KEY,
    case_no                VARCHAR(64)  NOT NULL,
    order_no               VARCHAR(64)  NOT NULL,
    buyer_account_id       BIGINT       NOT NULL,
    seller_account_id      BIGINT       NOT NULL,
    status                 VARCHAR(4)   NOT NULL DEFAULT '0',
    reason                 VARCHAR(20)  NOT NULL,
    description            TEXT         NOT NULL,
    refundable_amount      BIGINT       NOT NULL,
    shipping_fee           BIGINT       NOT NULL DEFAULT 0,
    delivery_temp          VARCHAR(20),
    buyer_name             VARCHAR(50),
    buyer_phone            VARCHAR(20),
    buyer_city             VARCHAR(20),
    buyer_district         VARCHAR(20),
    buyer_address_detail   VARCHAR(200),
    buyer_postal_code      VARCHAR(10),
    transaction_id         VARCHAR(128),
    payment_method         VARCHAR(30),
    mer_id                 VARCHAR(30),
    shipping_method        VARCHAR(30),
    reopen_count           SMALLINT     NOT NULL DEFAULT 0,
    max_reopen_count       SMALLINT     NOT NULL DEFAULT 1,
    return_shipment_no     VARCHAR(64),
    return_shipping_method VARCHAR(30),
    ship_trade_no          VARCHAR(64),
    partner_id             VARCHAR(10),
    odno                   VARCHAR(20),
    validation_no          VARCHAR(10),
    label_retry_count      SMALLINT     NOT NULL DEFAULT 0,
    return_delivered_at    TIMESTAMPTZ,
    auto_confirm_at        TIMESTAMPTZ,
    return_provider_status VARCHAR(20),
    return_provider_message TEXT,
    store_arrived_at              TIMESTAMPTZ,
    store_pickup_deadline_at      TIMESTAMPTZ,
    seller_picked_up_at           TIMESTAMPTZ,
    auto_complete_at_stamp        TIMESTAMPTZ,
    warned_store_pickup_24h_at    TIMESTAMPTZ,
    warned_confirm_receipt_24h_at TIMESTAMPTZ,
    delivered_at           TIMESTAMPTZ,
    closed_at              TIMESTAMPTZ,
    appeal_state           VARCHAR(4)   NOT NULL DEFAULT '0',
    appeal_submitted_at    TIMESTAMPTZ,
    appeal_resolved_at     TIMESTAMPTZ,
    last_rejected_at       TIMESTAMPTZ,
    appeal_reason          VARCHAR(128),
    appeal_description     TEXT,
    process_deadline       TIMESTAMPTZ,
    auto_escalated         BOOLEAN      NOT NULL DEFAULT false,
    escalated_at           TIMESTAMPTZ,
    created_at             TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ    DEFAULT NOW()
);

CREATE UNIQUE INDEX uk_aftersale_cases_case_no ON aftersale_cases (case_no);
CREATE INDEX idx_aftersale_cases_order_no ON aftersale_cases (order_no);
CREATE INDEX idx_aftersale_cases_buyer ON aftersale_cases (buyer_account_id, status);
CREATE INDEX idx_aftersale_cases_seller ON aftersale_cases (seller_account_id, status);
CREATE INDEX idx_aftersale_cases_return_timeout ON aftersale_cases (created_at)
    WHERE status = '20';

CREATE INDEX idx_aftersale_cases_auto_confirm ON aftersale_cases (auto_confirm_at)
    WHERE status = '27' AND auto_confirm_at IS NOT NULL;

CREATE INDEX idx_aftersale_cases_store_pickup_deadline ON aftersale_cases (store_pickup_deadline_at)
    WHERE status = '26' AND store_pickup_deadline_at IS NOT NULL;

CREATE INDEX idx_aftersale_cases_warn_store_24h ON aftersale_cases (store_pickup_deadline_at)
    WHERE status = '26' AND warned_store_pickup_24h_at IS NULL;
CREATE INDEX idx_aftersale_cases_warn_confirm_24h ON aftersale_cases (auto_confirm_at)
    WHERE status = '27' AND warned_confirm_receipt_24h_at IS NULL;

CREATE INDEX idx_aftersale_cases_process_deadline ON aftersale_cases (process_deadline)
    WHERE process_deadline IS NOT NULL AND auto_escalated = false;

CREATE INDEX idx_aftersale_cases_label_retry ON aftersale_cases (created_at, label_retry_count)
    WHERE status IN ('20', '25') AND return_shipping_method = '3002' AND partner_id IS NULL;

CREATE UNIQUE INDEX uk_aftersale_cases_active_order ON aftersale_cases (order_no)
    WHERE status NOT IN ('50', '70');

CREATE INDEX idx_aftersale_cases_appeal_state ON aftersale_cases (appeal_state, appeal_submitted_at)
    WHERE appeal_state <> '0';

DROP TRIGGER IF EXISTS update_aftersale_cases_updated_at ON aftersale_cases;
CREATE TRIGGER update_aftersale_cases_updated_at
    BEFORE UPDATE ON aftersale_cases
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE aftersale_case_items (
    id                 BIGINT       PRIMARY KEY,
    case_no            VARCHAR(64)  NOT NULL,
    order_item_id      BIGINT       NOT NULL,
    sku_id             BIGINT       NOT NULL,
    sku_name           VARCHAR(255) NOT NULL,
    quantity           INTEGER      NOT NULL,
    original_price     BIGINT       NOT NULL,
    actual_pay_amount  BIGINT       NOT NULL,
    image_object_key   VARCHAR(512),
    created_at         TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_aftersale_case_items_case_no ON aftersale_case_items (case_no);

CREATE TABLE aftersale_evidence (
    id             BIGINT       PRIMARY KEY,
    case_no        VARCHAR(64)  NOT NULL,
    asset_id       BIGINT       NOT NULL,
    object_key     VARCHAR(512) NOT NULL,
    uploaded_by    BIGINT       NOT NULL,
    evidence_type  VARCHAR(20)  NOT NULL,
    created_at     TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_aftersale_evidence_case_no ON aftersale_evidence (case_no);

CREATE TABLE aftersale_resolutions (
    id                      BIGINT       PRIMARY KEY,
    case_no                 VARCHAR(64)  NOT NULL,
    resolution_type         VARCHAR(30)  NOT NULL,
    resolution_source       VARCHAR(16)  NOT NULL DEFAULT 'SELLER',
    refund_amount           BIGINT,
    coupon_amount           BIGINT,
    coupon_min_spend        BIGINT,
    coupon_message          VARCHAR(500),
    coupon_template_id      VARCHAR(64),
    reject_reason           VARCHAR(30),
    reject_message          TEXT,
    negotiation_reason      VARCHAR(500),
    return_shipping_method  VARCHAR(30),
    deduction_reason        VARCHAR(200),
    inspection_note         TEXT,
    resolved_by             BIGINT,
    created_at              TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_aftersale_resolutions_case_no ON aftersale_resolutions (case_no);

CREATE TABLE refund_tasks (
    id                     BIGINT        PRIMARY KEY,
    case_no                VARCHAR(64),
    cancel_id              BIGINT,
    order_no               VARCHAR(64)   NOT NULL,
    transaction_id         VARCHAR(128)  NOT NULL,
    refund_amount          BIGINT        NOT NULL,
    payment_method         VARCHAR(30)   NOT NULL,
    mer_id                 VARCHAR(30)   NOT NULL,
    status                 VARCHAR(4)    NOT NULL DEFAULT '0',
    external_ref_id        VARCHAR(128),
    last_error             TEXT,
    retry_count            INTEGER       NOT NULL DEFAULT 0,
    max_retry_count        INTEGER       NOT NULL DEFAULT 10,
    next_retry_time        TIMESTAMPTZ,
    payuni_status          VARCHAR(20),
    payuni_message         TEXT,
    estimated_refund_date  DATE,
    bank_date              DATE,
    client_type            VARCHAR(16)   NOT NULL DEFAULT 'MOBILE_APP',
    app_type               VARCHAR(8)    NOT NULL DEFAULT 'BUYER',
    current_attempt        SMALLINT      NOT NULL DEFAULT 1,
    created_at             TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at             TIMESTAMPTZ   DEFAULT NOW(),

    CONSTRAINT chk_refund_tasks_source CHECK (
        (case_no IS NOT NULL AND cancel_id IS NULL) OR
        (case_no IS NULL AND cancel_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX uk_refund_tasks_case_no ON refund_tasks (case_no) WHERE case_no IS NOT NULL;
CREATE UNIQUE INDEX uk_refund_tasks_cancel_id ON refund_tasks (cancel_id) WHERE cancel_id IS NOT NULL;
CREATE INDEX idx_refund_tasks_status_retry ON refund_tasks (status, next_retry_time);
CREATE INDEX idx_refund_tasks_order_no ON refund_tasks (order_no);
CREATE INDEX idx_refund_tasks_cleanup ON refund_tasks (updated_at)
    WHERE status IN ('20', '40');

DROP TRIGGER IF EXISTS update_refund_tasks_updated_at ON refund_tasks;
CREATE TRIGGER update_refund_tasks_updated_at
    BEFORE UPDATE ON refund_tasks
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE seller_cancel_requests (
    id                 BIGINT       PRIMARY KEY,
    order_no           VARCHAR(64)  NOT NULL,
    seller_account_id  BIGINT       NOT NULL,
    buyer_account_id   BIGINT       NOT NULL,
    reason             VARCHAR(200) NOT NULL,
    remark             VARCHAR(500),
    status             VARCHAR(4)   NOT NULL DEFAULT '0',
    refund_amount      BIGINT       NOT NULL,
    transaction_id     VARCHAR(128) NOT NULL,
    payment_method     VARCHAR(30)  NOT NULL,
    mer_id             VARCHAR(30)  NOT NULL,
    created_at         TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ    DEFAULT NOW()
);

CREATE UNIQUE INDEX uk_seller_cancel_order_no ON seller_cancel_requests (order_no);
CREATE INDEX idx_seller_cancel_seller ON seller_cancel_requests (seller_account_id);
CREATE INDEX idx_seller_cancel_status ON seller_cancel_requests (status);

DROP TRIGGER IF EXISTS update_seller_cancel_requests_updated_at ON seller_cancel_requests;
CREATE TRIGGER update_seller_cancel_requests_updated_at
    BEFORE UPDATE ON seller_cancel_requests
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

CREATE TABLE aftersale_audit_logs (
    id                 BIGSERIAL    PRIMARY KEY,
    case_no            VARCHAR(64),
    cancel_id          BIGINT,
    actor_account_id   BIGINT,
    actor_type         VARCHAR(20)  NOT NULL,
    action             VARCHAR(50)  NOT NULL,
    detail             JSONB,
    created_at         TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_case_no ON aftersale_audit_logs (case_no) WHERE case_no IS NOT NULL;
CREATE INDEX idx_audit_logs_cancel_id ON aftersale_audit_logs (cancel_id) WHERE cancel_id IS NOT NULL;
CREATE INDEX idx_audit_logs_created_at ON aftersale_audit_logs (created_at);

CREATE TABLE aftersale_platform_decisions (
    id                   BIGSERIAL    PRIMARY KEY,
    case_no              VARCHAR(64)  NOT NULL,
    outcome              VARCHAR(30)  NOT NULL,
    refund_amount        BIGINT,
    reason               TEXT         NOT NULL,
    decided_by_admin_id  BIGINT       NOT NULL,
    decided_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uk_aftersale_platform_decisions_case_no ON aftersale_platform_decisions (case_no);
CREATE INDEX idx_aftersale_platform_decisions_admin ON aftersale_platform_decisions (decided_by_admin_id, decided_at);

CREATE TABLE aftersale_appeal_events (
    id           BIGSERIAL    PRIMARY KEY,
    case_no      VARCHAR(64)  NOT NULL,
    event_type   VARCHAR(30)  NOT NULL,
    actor_type   VARCHAR(20)  NOT NULL,
    actor_id     BIGINT,
    label        VARCHAR(64)  NOT NULL,
    description  TEXT,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_aftersale_appeal_events_case_no ON aftersale_appeal_events (case_no, created_at);
