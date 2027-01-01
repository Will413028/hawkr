CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA ordering;

CREATE TABLE ordering.checkouts (
    id              UUID        PRIMARY KEY,
    buyer_id        UUID      NOT NULL,
    idempotency_key TEXT        NOT NULL,
    request_hash    BYTEA,
    created_at      TIMESTAMPTZ NOT NULL,
    CONSTRAINT checkouts_buyer_idempotency_key UNIQUE (buyer_id, idempotency_key),
    CONSTRAINT checkouts_idempotency_key_check CHECK (char_length(idempotency_key) BETWEEN 1 AND 128),
    CONSTRAINT checkouts_request_hash_check CHECK (octet_length(request_hash) = 32),
    CONSTRAINT checkouts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, buyer_id]))
);

CREATE TABLE ordering.orders (
    id                       UUID        PRIMARY KEY,
    source_kind              TEXT        NOT NULL,
    checkout_id              UUID        REFERENCES ordering.checkouts (id),
    quote_acceptance_id      UUID,
    order_no                 TEXT        NOT NULL,
    buyer_id                 UUID      NOT NULL,
    store_id                 UUID      NOT NULL,
    status                   TEXT        NOT NULL,
    currency                 TEXT        NOT NULL,
    items_subtotal           BIGINT      NOT NULL,
    shipping_fee             BIGINT      NOT NULL,
    discount_amount          BIGINT      NOT NULL,
    payable_amount           BIGINT      NOT NULL,
    voucher_id               UUID,
    receiver_name            TEXT,
    receiver_phone           TEXT,
    region_code              TEXT        NOT NULL,
    postal_code              TEXT,
    administrative_area      TEXT        NOT NULL,
    locality                 TEXT        NOT NULL,
    address_line1            TEXT,
    address_line2            TEXT,
    buyer_note               TEXT        NOT NULL DEFAULT '',
    shipping_option_handle   TEXT,
    shipping_option_name     TEXT,
    shipping_option_combined BOOLEAN,
    handling_days            INTEGER     NOT NULL,
    placed_at                TIMESTAMPTZ NOT NULL,
    payment_due_at           TIMESTAMPTZ NOT NULL,
    paid_at                  TIMESTAMPTZ,
    handling_due_at          TIMESTAMPTZ,
    handling_warned_at       TIMESTAMPTZ,
    shipped_at               TIMESTAMPTZ,
    receipt_confirmed_at     TIMESTAMPTZ,
    completion_due_at        TIMESTAMPTZ,
    completed_at             TIMESTAMPTZ,
    cancelled_at             TIMESTAMPTZ,
    transfer_accepted_at     TIMESTAMPTZ,
    buyer_deleted_at         TIMESTAMPTZ,
    personal_data_cleared_at TIMESTAMPTZ,
    recipient_hidden_at      TIMESTAMPTZ,
    CONSTRAINT orders_order_no_key UNIQUE (order_no),
    CONSTRAINT orders_quote_acceptance_id_key UNIQUE (quote_acceptance_id),
    CONSTRAINT orders_source_kind_check CHECK (source_kind IN ('CATALOG', 'QUOTE')),
    CONSTRAINT orders_status_check CHECK (status IN ('PENDING_PAYMENT', 'PAID', 'SHIPPED', 'COMPLETED', 'CANCELLED')),
    CONSTRAINT orders_currency_check CHECK (currency IN ('TWD')),
    CONSTRAINT orders_order_no_check CHECK (char_length(order_no) BETWEEN 1 AND 64),
    CONSTRAINT orders_amounts_check CHECK (items_subtotal >= 0 AND shipping_fee >= 0 AND discount_amount >= 0 AND payable_amount >= 0),
    CONSTRAINT orders_receiver_name_check CHECK (char_length(receiver_name) >= 1 AND char_length(receiver_name) <= 100 AND receiver_name !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT orders_receiver_phone_check CHECK (char_length(receiver_phone) >= 1 AND char_length(receiver_phone) <= 50 AND receiver_phone !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT orders_buyer_note_check CHECK (char_length(buyer_note) <= 500 AND buyer_note !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT orders_region_code_check CHECK (region_code ~ '^[A-Z]{2}$'),
    CONSTRAINT orders_tw_address_check CHECK (region_code <> 'TW' OR (administrative_area ~ '^[0-9]{5}$' AND locality ~ '^[0-9]{8}$' AND left(locality, 5) = administrative_area AND postal_code ~ '^[0-9]{3}$')),
    CONSTRAINT orders_address_line1_check CHECK (char_length(address_line1) BETWEEN 1 AND 255),
    CONSTRAINT orders_address_line2_check CHECK (address_line2 IS NULL OR (char_length(address_line2) BETWEEN 1 AND 255)),
    CONSTRAINT orders_personal_data_check CHECK (
        (personal_data_cleared_at IS NULL AND receiver_name IS NOT NULL AND receiver_phone IS NOT NULL AND postal_code IS NOT NULL AND address_line1 IS NOT NULL) OR
        (personal_data_cleared_at IS NOT NULL AND receiver_name IS NULL AND receiver_phone IS NULL AND postal_code IS NULL AND address_line1 IS NULL AND address_line2 IS NULL AND buyer_note = '')
    ),
    CONSTRAINT orders_handling_days_check CHECK (handling_days >= 0),
    CONSTRAINT orders_shipping_option_handle_check CHECK (shipping_option_handle IS NULL OR char_length(shipping_option_handle) BETWEEN 1 AND 64),
    CONSTRAINT orders_shipping_option_name_check CHECK (shipping_option_name IS NULL OR char_length(shipping_option_name) BETWEEN 1 AND 50),
    CONSTRAINT orders_source_check CHECK (
        (source_kind = 'CATALOG' AND checkout_id IS NOT NULL AND quote_acceptance_id IS NULL AND shipping_option_handle IS NOT NULL AND shipping_option_name IS NOT NULL AND shipping_option_combined IS NOT NULL) OR
        (source_kind = 'QUOTE' AND checkout_id IS NULL AND quote_acceptance_id IS NOT NULL AND shipping_option_handle IS NULL AND shipping_option_name IS NULL AND shipping_option_combined IS NULL)
    ),
    CONSTRAINT orders_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, buyer_id, store_id]))
);
CREATE INDEX orders_checkout ON ordering.orders (checkout_id) WHERE checkout_id IS NOT NULL;
CREATE INDEX orders_buyer_placed ON ordering.orders (buyer_id, placed_at DESC, id DESC);
CREATE INDEX orders_store_placed ON ordering.orders (store_id, placed_at DESC, id DESC);
CREATE INDEX orders_placed ON ordering.orders (placed_at DESC, id DESC);
CREATE INDEX orders_status_payment_due ON ordering.orders (payment_due_at) WHERE status = 'PENDING_PAYMENT';
CREATE INDEX orders_status_handling_due ON ordering.orders (handling_due_at) WHERE status = 'PAID' AND handling_due_at IS NOT NULL;
CREATE INDEX orders_status_completed_at ON ordering.orders (completed_at) WHERE status = 'COMPLETED' AND completed_at IS NOT NULL;
CREATE INDEX orders_status_completion_due ON ordering.orders (completion_due_at) WHERE status = 'SHIPPED' AND completion_due_at IS NOT NULL;
CREATE INDEX orders_transfer_unaccepted ON ordering.orders (id) WHERE status = 'COMPLETED' AND payable_amount > 0 AND transfer_accepted_at IS NULL;
CREATE INDEX orders_deactivated_buyer ON ordering.orders (id) WHERE buyer_deleted_at IS NOT NULL AND personal_data_cleared_at IS NULL AND status IN ('COMPLETED', 'CANCELLED');
CREATE INDEX orders_purge_candidates ON ordering.orders (id) WHERE status IN ('COMPLETED', 'CANCELLED') AND personal_data_cleared_at IS NULL;

CREATE TABLE ordering.order_shipping_profiles (
    id                    UUID    PRIMARY KEY,
    order_id              UUID    NOT NULL REFERENCES ordering.orders (id) ON DELETE CASCADE,
    profile_id            UUID    NOT NULL,
    profile_version       BIGINT  NOT NULL,
    zone_name             TEXT    NOT NULL,
    is_rest_of_world      BOOLEAN NOT NULL,
    option_id             UUID    NOT NULL,
    option_name           TEXT    NOT NULL,
    rate_kind             TEXT    NOT NULL,
    fee                   BIGINT  NOT NULL,
    free_shipping_applied BOOLEAN NOT NULL,
    handling_days         INTEGER NOT NULL,
    transit_days_min      INTEGER NOT NULL,
    transit_days_max      INTEGER NOT NULL,
    CONSTRAINT order_shipping_profiles_version_check CHECK (profile_version >= 1),
    CONSTRAINT order_shipping_profiles_names_check CHECK (char_length(zone_name) >= 1 AND char_length(zone_name) <= 50 AND (char_length(option_name) >= 1 AND char_length(option_name) <= 50)),
    CONSTRAINT order_shipping_profiles_rate_kind_check CHECK (rate_kind IN ('FLAT', 'PER_ITEM')),
    CONSTRAINT order_shipping_profiles_fee_check CHECK (fee >= 0),
    CONSTRAINT order_shipping_profiles_days_check CHECK (handling_days >= 0 AND transit_days_min >= 1 AND transit_days_max >= transit_days_min AND transit_days_max <= 90),
    CONSTRAINT order_shipping_profiles_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, order_id, profile_id, option_id]))
);
CREATE INDEX order_shipping_profiles_order ON ordering.order_shipping_profiles (order_id);

CREATE TABLE ordering.order_items (
    id            UUID           PRIMARY KEY,
    order_id      UUID           NOT NULL REFERENCES ordering.orders (id) ON DELETE CASCADE,
    sku_id        UUID,
    product_id    UUID,
    product_title TEXT           NOT NULL,
    sku_name      TEXT           NOT NULL,
    unit_price    BIGINT,
    quantity      INT NOT NULL,
    unit          TEXT,
    line_total    BIGINT         NOT NULL,
    CONSTRAINT order_items_title_check CHECK (char_length(product_title) >= 1 AND char_length(product_title) <= 255 AND char_length(sku_name) <= 255),
    CONSTRAINT order_items_quantity_check CHECK (quantity > 0),
    CONSTRAINT order_items_price_check CHECK (unit_price >= 0 AND line_total >= 0),
    CONSTRAINT order_items_sku_price_check CHECK ((sku_id IS NULL) = (unit_price IS NULL)),
    CONSTRAINT order_items_unit_check CHECK (unit IN ('PIECE', 'SET', 'BOX', 'PACK', 'PAIR', 'KILOGRAM', 'METER')),
    CONSTRAINT order_items_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, order_id]))
);
CREATE INDEX order_items_order ON ordering.order_items (order_id);

CREATE TABLE ordering.shipments (
    id           UUID        PRIMARY KEY,
    order_id     UUID        NOT NULL REFERENCES ordering.orders (id),
    carrier_code TEXT        NOT NULL,
    carrier_name TEXT,
    tracking_no  TEXT        NOT NULL,
    shipped_at   TIMESTAMPTZ NOT NULL,
    CONSTRAINT shipments_carrier_check CHECK (carrier_code IN ('BLACK_CAT', 'HSINCHU_LOGISTICS', 'CHUNGHWA_POST', 'KERRY_TJ_LOGISTICS', 'ECAN', 'SEVEN_ELEVEN', 'FAMILY_MART', 'HILIFE', 'OK_MART', 'OTHER')),
    CONSTRAINT shipments_carrier_name_check CHECK ((carrier_code = 'OTHER' AND carrier_name IS NOT NULL AND char_length(carrier_name) >= 1 AND char_length(carrier_name) <= 50) OR (carrier_code <> 'OTHER' AND carrier_name IS NULL)),
    CONSTRAINT shipments_tracking_check CHECK (char_length(tracking_no) BETWEEN 1 AND 128),
    CONSTRAINT shipments_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, order_id]))
);
CREATE INDEX shipments_order ON ordering.shipments (order_id, shipped_at, id);

CREATE TABLE ordering.cancellations (
    id          UUID        PRIMARY KEY,
    order_id    UUID        NOT NULL REFERENCES ordering.orders (id),
    role        TEXT        NOT NULL,
    reason_code TEXT,
    remark      TEXT,
    created_at  TIMESTAMPTZ NOT NULL,
    refund_accepted_at TIMESTAMPTZ,
    CONSTRAINT cancellations_order_key UNIQUE (order_id),
    CONSTRAINT cancellations_role_check CHECK (role IN ('BUYER', 'SELLER', 'SYSTEM')),
    CONSTRAINT cancellations_seller_reason_check CHECK (role <> 'SELLER' OR reason_code IS NOT NULL),
    CONSTRAINT cancellations_reason_code_check CHECK (reason_code IS NULL OR char_length(reason_code) BETWEEN 1 AND 64),
    CONSTRAINT cancellations_remark_check CHECK (remark IS NULL OR char_length(remark) <= 500),
    CONSTRAINT cancellations_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, order_id]))
);
CREATE INDEX cancellations_refund_unaccepted ON ordering.cancellations (order_id) WHERE refund_accepted_at IS NULL;

CREATE TABLE ordering.return_requests (
    id                  UUID        PRIMARY KEY,
    order_id            UUID        NOT NULL REFERENCES ordering.orders (id),
    status              TEXT        NOT NULL,
    reason_code         TEXT        NOT NULL,
    description         TEXT,
    requested_at        TIMESTAMPTZ NOT NULL,
    respond_due_at      TIMESTAMPTZ NOT NULL,
    responded_at        TIMESTAMPTZ,
    reject_reason       TEXT,
    ship_back_due_at    TIMESTAMPTZ,
    return_carrier_code TEXT,
    return_tracking_no  TEXT,
    shipped_back_at     TIMESTAMPTZ,
    confirm_due_at      TIMESTAMPTZ,
    received_at         TIMESTAMPTZ,
    refund_amount       BIGINT,
    short_refund_reason TEXT,
    closed_at           TIMESTAMPTZ,
    request_id              UUID        NOT NULL,
    return_receiver_name    TEXT,
    return_receiver_phone   TEXT,
    return_region_code      TEXT,
    return_postal_code      TEXT,
    return_administrative_area TEXT,
    return_locality         TEXT,
    return_address_line1    TEXT,
    return_address_line2    TEXT,
    return_shipping_payer   TEXT,
    return_carrier_name     TEXT,
    confirm_extended_at     TIMESTAMPTZ,
    received_by             TEXT,
    refund_revoked_at       TIMESTAMPTZ,
    refund_accepted_at  TIMESTAMPTZ,
    CONSTRAINT return_requests_request_key UNIQUE (order_id, request_id),
    CONSTRAINT return_requests_shipping_payer_check CHECK (return_shipping_payer IS NULL OR return_shipping_payer IN ('BUYER', 'SELLER')),
    CONSTRAINT return_requests_received_by_check CHECK (received_by IS NULL OR (status = 'RECEIVED' AND received_by IN ('SELLER', 'DEADLINE'))),
    CONSTRAINT return_requests_return_address_check CHECK (status NOT IN ('APPROVED', 'SHIPPED_BACK') OR (return_address_line1 IS NOT NULL AND return_shipping_payer IS NOT NULL)),
    CONSTRAINT return_requests_seller_paid_shipment_check CHECK (status NOT IN ('APPROVED', 'SHIPPED_BACK') OR return_shipping_payer IS DISTINCT FROM 'SELLER' OR (return_carrier_code IS NOT NULL AND return_tracking_no IS NOT NULL)),
    CONSTRAINT return_requests_return_carrier_name_check CHECK (return_carrier_name IS NULL OR (return_carrier_code = 'OTHER' AND char_length(return_carrier_name) >= 1 AND char_length(return_carrier_name) <= 50)),
    CONSTRAINT return_requests_status_check CHECK (status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK', 'RECEIVED', 'REJECTED', 'WITHDRAWN', 'LAPSED')),
    CONSTRAINT return_requests_reason_code_check CHECK (reason_code IN ('DEFECTIVE', 'WRONG_ITEM', 'NOT_AS_DESCRIBED', 'CHANGE_OF_MIND', 'OTHER')),
    CONSTRAINT return_requests_refund_amount_check CHECK (refund_amount IS NULL OR refund_amount >= 0),
    CONSTRAINT return_requests_description_check CHECK (description IS NULL OR char_length(description) <= 2000),
    CONSTRAINT return_requests_reject_reason_check CHECK (reject_reason IS NULL OR char_length(reject_reason) BETWEEN 1 AND 500),
    CONSTRAINT return_requests_short_refund_reason_check CHECK (short_refund_reason IS NULL OR char_length(short_refund_reason) BETWEEN 1 AND 500),
    CONSTRAINT return_requests_carrier_check CHECK (return_carrier_code IS NULL OR return_carrier_code IN ('BLACK_CAT', 'HSINCHU_LOGISTICS', 'CHUNGHWA_POST', 'KERRY_TJ_LOGISTICS', 'ECAN', 'SEVEN_ELEVEN', 'FAMILY_MART', 'HILIFE', 'OK_MART', 'OTHER')),
    CONSTRAINT return_requests_tracking_check CHECK (return_tracking_no IS NULL OR char_length(return_tracking_no) BETWEEN 1 AND 128),
    CONSTRAINT return_requests_rejected_reason_check CHECK (status <> 'REJECTED' OR reject_reason IS NOT NULL),
    CONSTRAINT return_requests_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, order_id, request_id]))
);
CREATE UNIQUE INDEX return_requests_open_order ON ordering.return_requests (order_id) WHERE status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK');
CREATE INDEX return_requests_order ON ordering.return_requests (order_id, requested_at DESC, id DESC);
CREATE INDEX return_requests_respond_due ON ordering.return_requests (respond_due_at) WHERE status = 'REQUESTED';
CREATE INDEX return_requests_ship_back_due ON ordering.return_requests (ship_back_due_at) WHERE status = 'APPROVED';
CREATE INDEX return_requests_confirm_due ON ordering.return_requests (confirm_due_at) WHERE status = 'SHIPPED_BACK';
CREATE INDEX return_requests_refund_unaccepted ON ordering.return_requests (order_id) WHERE status = 'RECEIVED' AND refund_revoked_at IS NULL AND refund_amount > 0 AND refund_accepted_at IS NULL;

CREATE TABLE ordering.not_received_reports (
    id             UUID        PRIMARY KEY,
    order_id       UUID        NOT NULL REFERENCES ordering.orders (id),
    status         TEXT        NOT NULL,
    reason_code    TEXT,
    description    TEXT,
    reported_at    TIMESTAMPTZ NOT NULL,
    respond_due_at TIMESTAMPTZ NOT NULL,
    responded_at   TIMESTAMPTZ,
    reject_reason  TEXT,
    closed_at      TIMESTAMPTZ,
    request_id     UUID        NOT NULL,
    refund_amount  BIGINT,
    refund_revoked_at TIMESTAMPTZ,
    refund_accepted_at  TIMESTAMPTZ,
    CONSTRAINT not_received_reports_request_key UNIQUE (order_id, request_id),
    CONSTRAINT not_received_reports_refund_amount_check CHECK (refund_amount IS NULL OR refund_amount >= 0),
    CONSTRAINT not_received_reports_approved_amount_check CHECK (status <> 'APPROVED' OR refund_amount IS NOT NULL),
    CONSTRAINT not_received_reports_status_check CHECK (status IN ('REPORTED', 'APPROVED', 'REJECTED', 'WITHDRAWN')),
    CONSTRAINT not_received_reports_reason_code_check CHECK (reason_code IS NULL OR char_length(reason_code) BETWEEN 1 AND 64),
    CONSTRAINT not_received_reports_description_check CHECK (description IS NULL OR char_length(description) <= 2000),
    CONSTRAINT not_received_reports_reject_reason_check CHECK (reject_reason IS NULL OR char_length(reject_reason) BETWEEN 1 AND 500),
    CONSTRAINT not_received_reports_rejected_reason_check CHECK (status <> 'REJECTED' OR reject_reason IS NOT NULL),
    CONSTRAINT not_received_reports_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, order_id, request_id]))
);
CREATE UNIQUE INDEX not_received_reports_open_order ON ordering.not_received_reports (order_id) WHERE status IN ('REPORTED');
CREATE INDEX not_received_reports_order ON ordering.not_received_reports (order_id, reported_at DESC, id DESC);
CREATE INDEX not_received_reports_respond_due ON ordering.not_received_reports (respond_due_at) WHERE status = 'REPORTED';
CREATE INDEX not_received_reports_refund_unaccepted ON ordering.not_received_reports (order_id) WHERE status = 'APPROVED' AND refund_revoked_at IS NULL AND refund_amount > 0 AND refund_accepted_at IS NULL;

CREATE TABLE ordering.seller_refunds (
    id         UUID        PRIMARY KEY,
    order_id   UUID        NOT NULL REFERENCES ordering.orders (id),
    amount     BIGINT      NOT NULL,
    reason     TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    refund_revoked_at TIMESTAMPTZ,
    refund_accepted_at  TIMESTAMPTZ,
    CONSTRAINT seller_refunds_amount_check CHECK (amount > 0),
    CONSTRAINT seller_refunds_reason_check CHECK (char_length(reason) BETWEEN 1 AND 500),
    CONSTRAINT seller_refunds_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, order_id]))
);
CREATE INDEX seller_refunds_order ON ordering.seller_refunds (order_id, created_at, id);
CREATE INDEX seller_refunds_refund_unaccepted ON ordering.seller_refunds (order_id) WHERE refund_revoked_at IS NULL AND refund_accepted_at IS NULL;

CREATE TABLE ordering.after_sale_evidence (
    id                     UUID PRIMARY KEY,
    return_request_id      UUID REFERENCES ordering.return_requests (id),
    not_received_report_id UUID REFERENCES ordering.not_received_reports (id),
    asset_id               UUID NOT NULL,
    role                   TEXT NOT NULL,
    CONSTRAINT after_sale_evidence_role_check CHECK (role IN ('BUYER_CLAIM', 'SELLER_INSPECTION', 'RETURN_LABEL')),
    CONSTRAINT after_sale_evidence_return_label_check CHECK (role <> 'RETURN_LABEL' OR return_request_id IS NOT NULL),
    CONSTRAINT after_sale_evidence_target_check CHECK (((return_request_id IS NOT NULL)::int + (not_received_report_id IS NOT NULL)::int) = 1),
    CONSTRAINT after_sale_evidence_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, asset_id]))
);
CREATE INDEX after_sale_evidence_return ON ordering.after_sale_evidence (return_request_id) WHERE return_request_id IS NOT NULL;
CREATE UNIQUE INDEX after_sale_evidence_return_label ON ordering.after_sale_evidence (return_request_id) WHERE role = 'RETURN_LABEL';
CREATE INDEX after_sale_evidence_not_received ON ordering.after_sale_evidence (not_received_report_id) WHERE not_received_report_id IS NOT NULL;
CREATE VIEW ordering.order_refunds AS
SELECT o.id, o.order_no, o.buyer_id, o.store_id, o.status, o.currency, o.payable_amount, o.discount_amount,
    o.placed_at, o.paid_at, o.completed_at, o.cancelled_at,
    refunds.amount AS refunded_amount,
    COALESCE(refunds.amount >= o.payable_amount, false)::boolean AS fully_refunded,
    (o.status = 'COMPLETED' AND NOT COALESCE(refunds.amount >= o.payable_amount, false))::boolean AS has_spending,
    GREATEST(o.payable_amount - COALESCE(refunds.amount, 0), 0)::bigint AS net_amount
FROM ordering.orders o
CROSS JOIN LATERAL (
    SELECT SUM(x.amount)::bigint AS amount
    FROM (
        SELECT r.refund_amount AS amount FROM ordering.return_requests r WHERE r.order_id = o.id AND r.status = 'RECEIVED' AND r.refund_revoked_at IS NULL
        UNION ALL
        SELECT n.refund_amount FROM ordering.not_received_reports n WHERE n.order_id = o.id AND n.status = 'APPROVED' AND n.refund_revoked_at IS NULL
        UNION ALL
        SELECT s.amount FROM ordering.seller_refunds s WHERE s.order_id = o.id AND s.refund_revoked_at IS NULL
    ) x
) refunds;

CREATE VIEW ordering.after_sale_cases AS
SELECT r.id, r.order_id, r.requested_at AS created_at, r.status IN ('REQUESTED', 'APPROVED', 'SHIPPED_BACK') AS is_open FROM ordering.return_requests r
UNION ALL
SELECT n.id, n.order_id, n.reported_at, n.status = 'REPORTED' FROM ordering.not_received_reports n;

CREATE TYPE ordering.pub_store_customer AS (buyer_id UUID, net_spent BIGINT, order_count BIGINT, first_completed_at TIMESTAMPTZ, currency TEXT);

CREATE FUNCTION ordering.pub_store_customers(p_store_id UUID) RETURNS SETOF ordering.pub_store_customer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT o.buyer_id, SUM(o.net_amount)::bigint, COUNT(*), MIN(o.completed_at), MIN(o.currency)
    FROM ordering.order_refunds o
    WHERE o.store_id = p_store_id AND o.status = 'COMPLETED'
    GROUP BY o.buyer_id;
END;
