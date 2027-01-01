
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA payment;

CREATE TABLE payment.accounts (
    store_id               UUID      PRIMARY KEY,
    owner_account_id       UUID      NOT NULL,
    provider               TEXT        NOT NULL,
    external_account_id    TEXT,
    requirement_collection TEXT        NOT NULL,
    status                 TEXT        NOT NULL DEFAULT 'NOT_CREATED',
    transfers_active       BOOLEAN     NOT NULL DEFAULT false,
    payouts_active         BOOLEAN     NOT NULL DEFAULT false,
    requirements           JSONB       NOT NULL DEFAULT '{}',
    status_reason          TEXT,
    fetched_at             TIMESTAMPTZ,
    create_failed_at       TIMESTAMPTZ,
    create_refused_at      TIMESTAMPTZ,
    create_called_at       TIMESTAMPTZ,
    create_completed_at    TIMESTAMPTZ,
    create_idempotency_key UUID        NOT NULL DEFAULT gen_random_uuid(),
    created_at             TIMESTAMPTZ NOT NULL,
    updated_at             TIMESTAMPTZ NOT NULL,
    seller_read_claimed_at TIMESTAMPTZ,
    purge_pending_at       TIMESTAMPTZ,
    purge_blocked_at       TIMESTAMPTZ,
    purge_blocked_reason   TEXT,
    purge_replay_requested_at TIMESTAMPTZ,
    requirements_deadline  TIMESTAMPTZ,
    first_activated_at     TIMESTAMPTZ,
    purge_deferred_at      TIMESTAMPTZ,
    CONSTRAINT accounts_provider_check CHECK (provider ~ '^[a-z][a-z0-9_]{0,39}$'),
    CONSTRAINT accounts_external_id_check CHECK (external_account_id IS NULL OR char_length(external_account_id) BETWEEN 1 AND 255),
    CONSTRAINT accounts_collection_check CHECK (requirement_collection IN ('PROVIDER', 'PLATFORM')),
    CONSTRAINT accounts_status_check CHECK (status IN ('NOT_CREATED', 'UNDER_REVIEW', 'ACTION_REQUIRED', 'ENABLED', 'DISABLED')),
    CONSTRAINT accounts_created_check CHECK ((status = 'NOT_CREATED') = (create_completed_at IS NULL)),
    CONSTRAINT accounts_enabled_check CHECK ((status = 'ENABLED') = transfers_active),
    CONSTRAINT accounts_snapshot_check CHECK (create_completed_at IS NOT NULL OR (fetched_at IS NULL AND NOT payouts_active AND status_reason IS NULL)),
    CONSTRAINT accounts_requirements_check CHECK (jsonb_typeof(requirements) = 'object'),
    CONSTRAINT accounts_first_activated_check CHECK (NOT transfers_active OR first_activated_at IS NOT NULL),
    CONSTRAINT accounts_deadline_snapshot_check CHECK (create_completed_at IS NOT NULL OR (requirements_deadline IS NULL AND first_activated_at IS NULL)),
    CONSTRAINT accounts_status_reason_check CHECK (status_reason IS NULL OR char_length(status_reason) BETWEEN 1 AND 200),
    CONSTRAINT accounts_create_failed_check CHECK (create_failed_at IS NULL OR create_completed_at IS NULL),
    CONSTRAINT accounts_create_refused_check CHECK (create_refused_at IS NULL OR create_failed_at IS NOT NULL),
    CONSTRAINT accounts_completed_check CHECK (create_completed_at IS NULL OR external_account_id IS NOT NULL),
    CONSTRAINT accounts_called_check CHECK (external_account_id IS NULL OR create_called_at IS NOT NULL),
    CONSTRAINT accounts_purge_blocked_check CHECK ((purge_blocked_at IS NULL) = (purge_blocked_reason IS NULL) AND (purge_blocked_at IS NULL OR purge_pending_at IS NOT NULL)),
    CONSTRAINT accounts_purge_deferred_check CHECK (purge_deferred_at IS NULL OR purge_pending_at IS NULL),
    CONSTRAINT accounts_purge_replay_check CHECK (purge_replay_requested_at IS NULL OR purge_blocked_at IS NOT NULL),
    CONSTRAINT accounts_purge_blocked_reason_check CHECK (purge_blocked_reason IS NULL OR char_length(purge_blocked_reason) BETWEEN 1 AND 200),
    CONSTRAINT accounts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id, owner_account_id, create_idempotency_key]))
);
CREATE UNIQUE INDEX accounts_external ON payment.accounts (provider, external_account_id) WHERE external_account_id IS NOT NULL;
CREATE INDEX accounts_poll ON payment.accounts (store_id) WHERE status IN ('UNDER_REVIEW', 'ACTION_REQUIRED', 'DISABLED');
CREATE INDEX accounts_create_failed ON payment.accounts (create_failed_at) WHERE create_failed_at IS NOT NULL;
CREATE INDEX accounts_purge_pending ON payment.accounts (store_id) WHERE purge_pending_at IS NOT NULL AND purge_blocked_at IS NULL;
CREATE INDEX accounts_purge_deferred ON payment.accounts (store_id) WHERE purge_deferred_at IS NOT NULL;
CREATE INDEX accounts_unresolved ON payment.accounts (store_id) WHERE external_account_id IS NULL AND create_called_at IS NOT NULL AND create_completed_at IS NULL AND purge_pending_at IS NULL AND create_refused_at IS NULL;
CREATE INDEX accounts_purge_blocked ON payment.accounts (purge_blocked_at) WHERE purge_blocked_at IS NOT NULL;

CREATE TABLE payment.payments (
    id                     UUID        PRIMARY KEY,
    buyer_id               UUID      NOT NULL,
    amount                 BIGINT      NOT NULL,
    currency               TEXT        NOT NULL,
    settlement_currency    TEXT,
    settlement_amount      BIGINT,
    settlement_fee         BIGINT,
    exchange_rate          NUMERIC,
    settlement_overdue_at  TIMESTAMPTZ,
    provider               TEXT        NOT NULL,
    description            TEXT        NOT NULL,
    status                 TEXT        NOT NULL DEFAULT 'CREATING',
    external_payment_id    TEXT,
    external_charge_id     TEXT,
    paid_at                TIMESTAMPTZ,
    last_error             TEXT,
    failure_reason         TEXT,
    fetched_at             TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL,
    updated_at             TIMESTAMPTZ NOT NULL,
    CONSTRAINT payments_amount_check CHECK (amount > 0),
    CONSTRAINT payments_currency_check CHECK (currency IN ('TWD')),
    CONSTRAINT payments_settlement_check CHECK ((settlement_currency IS NULL) = (settlement_amount IS NULL) AND (settlement_currency IS NULL) = (settlement_fee IS NULL) AND (settlement_currency IS NULL) = (exchange_rate IS NULL)),
    CONSTRAINT payments_settlement_values_check CHECK (settlement_currency IS NULL OR (settlement_currency IN ('TWD', 'USD') AND settlement_amount >= 0 AND settlement_fee BETWEEN 0 AND settlement_amount AND exchange_rate > 0)),
    CONSTRAINT payments_settlement_paid_check CHECK (settlement_currency IS NULL OR status = 'SUCCEEDED'),
    CONSTRAINT payments_settlement_overdue_check CHECK (settlement_overdue_at IS NULL OR status = 'SUCCEEDED'),
    CONSTRAINT payments_id_currency UNIQUE (id, currency),
    CONSTRAINT payments_id_settlement_currency UNIQUE (id, currency, settlement_currency),
    CONSTRAINT payments_provider_check CHECK (provider ~ '^[a-z][a-z0-9_]{0,39}$'),
    CONSTRAINT payments_description_check CHECK (char_length(description) BETWEEN 1 AND 200),
    CONSTRAINT payments_status_check CHECK (status IN ('CREATING', 'AWAITING_PAYMENT', 'PROCESSING', 'SUCCEEDED', 'CANCELED', 'CREATE_FAILED', 'ANOMALY')),
    CONSTRAINT payments_external_id_check CHECK (external_payment_id IS NULL OR char_length(external_payment_id) BETWEEN 1 AND 255),
    CONSTRAINT payments_charge_id_check CHECK (external_charge_id IS NULL OR char_length(external_charge_id) BETWEEN 1 AND 255),
    CONSTRAINT payments_created_check CHECK (status NOT IN ('AWAITING_PAYMENT', 'PROCESSING', 'SUCCEEDED') OR external_payment_id IS NOT NULL),
    CONSTRAINT payments_creating_check CHECK (status <> 'CREATING' OR external_payment_id IS NULL),
    CONSTRAINT payments_paid_check CHECK ((status = 'SUCCEEDED') = (paid_at IS NOT NULL) AND (status <> 'SUCCEEDED' OR external_charge_id IS NOT NULL)),
    CONSTRAINT payments_charge_only_when_paid_check CHECK (status = 'SUCCEEDED' OR external_charge_id IS NULL),
    CONSTRAINT payments_failure_check CHECK ((status IN ('CREATE_FAILED', 'ANOMALY')) = (failure_reason IS NOT NULL)),
    CONSTRAINT payments_failure_reason_check CHECK (failure_reason IS NULL OR char_length(failure_reason) BETWEEN 1 AND 200),
    CONSTRAINT payments_last_error_check CHECK (last_error IS NULL OR char_length(last_error) BETWEEN 1 AND 200),
    CONSTRAINT payments_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, buyer_id]))
);
CREATE UNIQUE INDEX payments_external ON payment.payments (provider, external_payment_id) WHERE external_payment_id IS NOT NULL;
CREATE INDEX payments_creating ON payment.payments (created_at) WHERE status = 'CREATING';
CREATE INDEX payments_open ON payment.payments (id) WHERE status IN ('AWAITING_PAYMENT', 'PROCESSING');

CREATE TABLE payment.payment_orders (
    id         UUID        PRIMARY KEY,
    payment_id UUID        NOT NULL,
    order_no   TEXT        NOT NULL,
    store_id   UUID      NOT NULL,
    amount     BIGINT      NOT NULL,
    currency   TEXT        NOT NULL,
    settlement_currency   TEXT,
    settlement_amount     BIGINT,
    settlement_net        BIGINT,
    created_at TIMESTAMPTZ NOT NULL,
    released_at           TIMESTAMPTZ,
    settle_blocked_reason TEXT,
    settle_blocked_at     TIMESTAMPTZ,
    settle_retry_at       TIMESTAMPTZ,
    CONSTRAINT payment_orders_order_no_check CHECK (char_length(order_no) BETWEEN 1 AND 64),
    CONSTRAINT payment_orders_amount_check CHECK (amount > 0),
    CONSTRAINT payment_orders_payment_fk FOREIGN KEY (payment_id, currency) REFERENCES payment.payments (id, currency),
    CONSTRAINT payment_orders_payment_settlement_fk FOREIGN KEY (payment_id, currency, settlement_currency) REFERENCES payment.payments (id, currency, settlement_currency),
    CONSTRAINT payment_orders_settlement_check CHECK ((settlement_currency IS NULL) = (settlement_amount IS NULL) AND (settlement_currency IS NULL) = (settlement_net IS NULL) AND (settlement_amount IS NULL OR (settlement_net BETWEEN 0 AND settlement_amount))),
    CONSTRAINT payment_orders_id_currency UNIQUE (id, currency),
    CONSTRAINT payment_orders_id_settlement_currency UNIQUE (id, settlement_currency),
    CONSTRAINT payment_orders_blocked_reason_check CHECK (settle_blocked_reason IS NULL OR settle_blocked_reason IN ('FACTS_PENDING', 'ACCOUNT_INACTIVE', 'PROVIDER_REFUSED', 'PLATFORM_BALANCE', 'PROVIDER_THROTTLED', 'RECONCILE_ERROR', 'SOURCE_CAPACITY')),
    CONSTRAINT payment_orders_blocked_pair_check CHECK ((settle_blocked_reason IS NULL) = (settle_blocked_at IS NULL)),
    CONSTRAINT payment_orders_blocked_released_check CHECK (settle_blocked_reason IS NULL OR released_at IS NOT NULL),
    CONSTRAINT payment_orders_retry_check CHECK (settle_retry_at IS NULL OR (settle_blocked_reason IS NOT NULL AND settle_blocked_reason IN ('PLATFORM_BALANCE', 'PROVIDER_THROTTLED'))),
    CONSTRAINT payment_orders_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, payment_id, store_id]))
);
CREATE UNIQUE INDEX payment_orders_order ON payment.payment_orders (order_no);
CREATE INDEX payment_orders_payment ON payment.payment_orders (payment_id);
CREATE INDEX payment_orders_blocked ON payment.payment_orders (settle_blocked_at, id) WHERE settle_blocked_reason IS NOT NULL;
CREATE INDEX payment_orders_retry ON payment.payment_orders (settle_retry_at) WHERE settle_retry_at IS NOT NULL;
CREATE INDEX payment_orders_store ON payment.payment_orders (store_id);

CREATE TABLE payment.settle_queue (
    payment_order_id UUID        PRIMARY KEY REFERENCES payment.payment_orders (id),
    seq              BIGINT      NOT NULL DEFAULT 1,
    due_at           TIMESTAMPTZ NOT NULL,
    claimed_until    TIMESTAMPTZ,
    claim_token      UUID,
    attempts         INTEGER     NOT NULL DEFAULT 0,
    last_error       TEXT,
    failed_at        TIMESTAMPTZ,
    CONSTRAINT settle_queue_seq_check CHECK (seq >= 1),
    CONSTRAINT settle_queue_attempts_check CHECK (attempts >= 0),
    CONSTRAINT settle_queue_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[payment_order_id]))
);
CREATE INDEX settle_queue_due ON payment.settle_queue (due_at) WHERE failed_at IS NULL;

CREATE TABLE payment.payment_attempts (
    id                  UUID        PRIMARY KEY,
    payment_id          UUID        NOT NULL REFERENCES payment.payments (id),
    provider            TEXT        NOT NULL,
    external_payment_id TEXT,
    called_at           TIMESTAMPTZ,
    lookup_failures     INTEGER     NOT NULL DEFAULT 0,
    state               TEXT,
    fetched_at          TIMESTAMPTZ,
    superseded_at       TIMESTAMPTZ,
    excess_paid_at      TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL,
    CONSTRAINT payment_attempts_provider_check CHECK (provider ~ '^[a-z][a-z0-9_]{0,39}$'),
    CONSTRAINT payment_attempts_external_id_check CHECK (external_payment_id IS NULL OR (char_length(external_payment_id) >= 1 AND char_length(external_payment_id) <= 255)),
    CONSTRAINT payment_attempts_state_check CHECK (state IS NULL OR state IN ('AWAITING_PAYMENT', 'PROCESSING', 'SUCCEEDED', 'CANCELED')),
    CONSTRAINT payment_attempts_lookup_failures_check CHECK (lookup_failures >= 0),
    CONSTRAINT payment_attempts_called_check CHECK (external_payment_id IS NULL OR called_at IS NOT NULL),
    CONSTRAINT payment_attempts_state_external_check CHECK (state IS NULL OR external_payment_id IS NOT NULL),
    CONSTRAINT payment_attempts_excess_check CHECK (excess_paid_at IS NULL OR (state = 'SUCCEEDED' AND superseded_at IS NOT NULL)),
    CONSTRAINT payment_attempts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, payment_id]))
);
CREATE UNIQUE INDEX payment_attempts_effective ON payment.payment_attempts (payment_id) WHERE superseded_at IS NULL;
CREATE UNIQUE INDEX payment_attempts_external ON payment.payment_attempts (provider, external_payment_id) WHERE external_payment_id IS NOT NULL;
CREATE INDEX payment_attempts_payment ON payment.payment_attempts (payment_id);
CREATE INDEX payment_attempts_excess ON payment.payment_attempts (excess_paid_at) WHERE excess_paid_at IS NOT NULL;

CREATE TABLE payment.movements (
    id                     UUID        PRIMARY KEY,
    payment_order_id       UUID        NOT NULL,
    kind                   TEXT        NOT NULL,
    target_movement_id     UUID        REFERENCES payment.movements (id),
    amount                 BIGINT      NOT NULL,
    currency               TEXT        NOT NULL,
    destination_account_id TEXT,
    status                 TEXT        NOT NULL DEFAULT 'CALLING',
    failure_reason         TEXT,
    provider_error_code    TEXT,
    retry_approved_at      TIMESTAMPTZ,
    external_id            TEXT,
    lookup_failures        INTEGER     NOT NULL DEFAULT 0,
    send_count             INTEGER     NOT NULL DEFAULT 0,
    called_at              TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL,
    updated_at             TIMESTAMPTZ NOT NULL,
    CONSTRAINT movements_kind_check CHECK (kind IN ('TRANSFER', 'REVERSAL')),
    CONSTRAINT movements_target_check CHECK ((kind = 'REVERSAL') = (target_movement_id IS NOT NULL)),
    CONSTRAINT movements_amount_check CHECK (amount > 0),
    CONSTRAINT movements_order_fk FOREIGN KEY (payment_order_id, currency) REFERENCES payment.payment_orders (id, settlement_currency),
    CONSTRAINT movements_destination_check CHECK ((kind = 'TRANSFER') = (destination_account_id IS NOT NULL) AND (destination_account_id IS NULL OR char_length(destination_account_id) BETWEEN 1 AND 255)),
    CONSTRAINT movements_status_check CHECK (status IN ('CALLING', 'SUCCEEDED', 'FAILED', 'ANOMALY')),
    CONSTRAINT movements_failure_check CHECK ((status IN ('FAILED', 'ANOMALY')) = (failure_reason IS NOT NULL)),
    CONSTRAINT movements_failed_reason_check CHECK (status <> 'FAILED' OR failure_reason IN ('NOT_FOUND', 'THROTTLED', 'PLATFORM_BALANCE', 'PROVIDER_REFUSED', 'RESOLVED_FAILED', 'EXCEEDS_REMAINING')),
    CONSTRAINT movements_anomaly_reason_check CHECK (status <> 'ANOMALY' OR failure_reason IN ('REPLY_MISMATCH', 'LOOKUP_FAILED')),
    CONSTRAINT movements_error_code_check CHECK (provider_error_code IS NULL OR (status = 'FAILED' AND failure_reason IN ('THROTTLED', 'PLATFORM_BALANCE', 'PROVIDER_REFUSED') AND char_length(provider_error_code) BETWEEN 1 AND 200)),
    CONSTRAINT movements_retry_approved_check CHECK (retry_approved_at IS NULL OR (status = 'FAILED' AND failure_reason IN ('PROVIDER_REFUSED', 'THROTTLED', 'PLATFORM_BALANCE'))),
    CONSTRAINT movements_external_check CHECK ((status = 'SUCCEEDED') = (external_id IS NOT NULL) AND (external_id IS NULL OR char_length(external_id) BETWEEN 1 AND 255)),
    CONSTRAINT movements_lookup_failures_check CHECK (lookup_failures >= 0),
    CONSTRAINT movements_send_count_check CHECK (send_count >= 0),
    CONSTRAINT movements_called_check CHECK ((send_count = 0) = (called_at IS NULL)),
    CONSTRAINT movements_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, payment_order_id]))
);
CREATE UNIQUE INDEX movements_unsettled ON payment.movements (payment_order_id) WHERE status IN ('CALLING', 'ANOMALY');
CREATE UNIQUE INDEX movements_external ON payment.movements (kind, external_id) WHERE external_id IS NOT NULL;
CREATE INDEX movements_calling ON payment.movements (updated_at, id) WHERE status = 'CALLING';
CREATE INDEX movements_order ON payment.movements (payment_order_id, created_at);
CREATE INDEX movements_target ON payment.movements (target_movement_id) WHERE target_movement_id IS NOT NULL;

CREATE TABLE payment.external_payouts (
    id               UUID        PRIMARY KEY,
    payment_order_id UUID        NOT NULL,
    amount           BIGINT      NOT NULL,
    currency         TEXT        NOT NULL,
    transferred_on   DATE        NOT NULL,
    reference        TEXT        NOT NULL,
    admin_id         UUID        NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT external_payouts_amount_check CHECK (amount > 0),
    CONSTRAINT external_payouts_reference_check CHECK (char_length(reference) >= 1 AND char_length(reference) <= 255),
    CONSTRAINT external_payouts_order_fk FOREIGN KEY (payment_order_id, currency) REFERENCES payment.payment_orders (id, settlement_currency),
    CONSTRAINT external_payouts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, payment_order_id, admin_id]))
);

CREATE INDEX external_payouts_order ON payment.external_payouts (payment_order_id);

CREATE TABLE payment.earnings_mismatches (
    payment_order_id UUID        PRIMARY KEY REFERENCES payment.payment_orders (id),
    recorded         BIGINT      NOT NULL,
    expected         BIGINT      NOT NULL,
    found_at         TIMESTAMPTZ NOT NULL,
    CONSTRAINT earnings_mismatches_differ_check CHECK (recorded <> expected),
    CONSTRAINT earnings_mismatches_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[payment_order_id]))
);

CREATE TABLE payment.closed_stores (
    store_id  UUID      PRIMARY KEY,
    closed_at TIMESTAMPTZ NOT NULL,
    CONSTRAINT closed_stores_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id]))
);

CREATE TABLE payment.refunds (
    id                       UUID        PRIMARY KEY,
    payment_order_id         UUID        NOT NULL,
    request_key              TEXT        NOT NULL,
    amount                   BIGINT      NOT NULL,
    currency                 TEXT        NOT NULL,
    auto                     BOOLEAN     NOT NULL DEFAULT false,
    status                   TEXT        NOT NULL DEFAULT 'PENDING',
    created_at               TIMESTAMPTZ NOT NULL,
    updated_at               TIMESTAMPTZ NOT NULL,
    status_changed_at        TIMESTAMPTZ NOT NULL,
    CONSTRAINT refunds_request_key_check CHECK (char_length(request_key) BETWEEN 1 AND 128),
    CONSTRAINT refunds_amount_check CHECK (amount > 0),
    CONSTRAINT refunds_order_fk FOREIGN KEY (payment_order_id, currency) REFERENCES payment.payment_orders (id, currency),
    CONSTRAINT refunds_status_check CHECK (status IN ('PENDING', 'REFUNDING', 'ANOMALY', 'NEEDS_ACTION', 'SUCCEEDED', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE', 'WAIVED')),
    CONSTRAINT refunds_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, payment_order_id]))
);
CREATE UNIQUE INDEX refunds_request ON payment.refunds (payment_order_id, request_key);
CREATE INDEX refunds_order ON payment.refunds (payment_order_id);
CREATE INDEX refunds_request_key ON payment.refunds (request_key);
CREATE INDEX refunds_needs_action ON payment.refunds (id) WHERE status = 'NEEDS_ACTION';

CREATE TABLE payment.refund_attempts (
    id              UUID        PRIMARY KEY,
    refund_id       UUID        NOT NULL REFERENCES payment.refunds (id),
    external_refund_id TEXT,
    called_at       TIMESTAMPTZ,
    lookup_failures INTEGER     NOT NULL DEFAULT 0,
    state           TEXT,
    failure_reason  TEXT,
    closed_at       TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL,
    settlement_amount     BIGINT,
    exchange_rate         NUMERIC,
    settlement_overdue_at TIMESTAMPTZ,
    CONSTRAINT refund_attempts_settlement_check CHECK ((settlement_amount IS NULL) = (exchange_rate IS NULL)),
    CONSTRAINT refund_attempts_settlement_values_check CHECK (settlement_amount IS NULL OR (settlement_amount >= 0 AND exchange_rate > 0)),
    CONSTRAINT refund_attempts_lookup_failures_check CHECK (lookup_failures >= 0),
    CONSTRAINT refund_attempts_external_id_check CHECK (external_refund_id IS NULL OR char_length(external_refund_id) BETWEEN 1 AND 255),
    CONSTRAINT refund_attempts_state_check CHECK (state IS NULL OR state IN ('REFUNDING', 'SUCCEEDED', 'FAILED', 'ANOMALY')),
    CONSTRAINT refund_attempts_called_check CHECK (external_refund_id IS NULL OR called_at IS NOT NULL),
    CONSTRAINT refund_attempts_state_external_check CHECK (COALESCE(state, '') NOT IN ('REFUNDING', 'SUCCEEDED') OR external_refund_id IS NOT NULL),
    CONSTRAINT refund_attempts_failure_check CHECK ((COALESCE(state, '') IN ('FAILED', 'ANOMALY')) = (failure_reason IS NOT NULL)),
    CONSTRAINT refund_attempts_failure_reason_check CHECK (failure_reason IS NULL OR char_length(failure_reason) BETWEEN 1 AND 200),
    CONSTRAINT refund_attempts_terminal_closed_check CHECK (COALESCE(state, '') NOT IN ('FAILED', 'SUCCEEDED') OR closed_at IS NOT NULL),
    CONSTRAINT refund_attempts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, refund_id]))
);
CREATE UNIQUE INDEX refund_attempts_external ON payment.refund_attempts (external_refund_id) WHERE external_refund_id IS NOT NULL;
CREATE UNIQUE INDEX refund_attempts_open ON payment.refund_attempts (refund_id) WHERE closed_at IS NULL;
CREATE INDEX refund_attempts_refund ON payment.refund_attempts (refund_id);
CREATE INDEX refund_attempts_refunding ON payment.refund_attempts (refund_id) WHERE state = 'REFUNDING';

CREATE TABLE payment.disputes (
    id                  UUID        PRIMARY KEY,
    provider            TEXT        NOT NULL,
    external_dispute_id TEXT        NOT NULL,
    payment_id          UUID        NOT NULL REFERENCES payment.payments (id),
    external_payment_id TEXT        NOT NULL,
    status              TEXT        NOT NULL,
    opened_at           TIMESTAMPTZ NOT NULL,
    closed_at           TIMESTAMPTZ,
    fetched_at          TIMESTAMPTZ NOT NULL,
    amount              BIGINT,
    currency            TEXT,
    settlement_currency TEXT,
    settlement_debited  BIGINT,
    platform_absorbed_at TIMESTAMPTZ,
    allocation          TEXT,
    debit_unreadable_since TIMESTAMPTZ,
    allocation_decided_at TIMESTAMPTZ,
    first_closed_at     TIMESTAMPTZ,
    CONSTRAINT disputes_allocation_check CHECK (allocation IS NULL OR allocation IN ('AUTO', 'MANUAL')),
    CONSTRAINT disputes_allocation_decided_check CHECK ((allocation IS NULL) = (allocation_decided_at IS NULL)),
    CONSTRAINT disputes_amount_check CHECK ((amount IS NULL) = (currency IS NULL) AND (amount IS NULL OR amount > 0)),
    CONSTRAINT disputes_debit_check CHECK ((settlement_currency IS NULL) = (settlement_debited IS NULL) AND (settlement_debited IS NULL OR settlement_debited >= 0)),
    CONSTRAINT disputes_provider_check CHECK (provider ~ '^[a-z][a-z0-9_]{0,39}$'),
    CONSTRAINT disputes_external_id_check CHECK (char_length(external_dispute_id) BETWEEN 1 AND 255),
    CONSTRAINT disputes_external_payment_id_check CHECK (char_length(external_payment_id) BETWEEN 1 AND 255),
    CONSTRAINT disputes_status_check CHECK (status ~ '^[a-z][a-z0-9_]{0,63}$'),
    CONSTRAINT disputes_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, payment_id]))
);
CREATE UNIQUE INDEX disputes_external ON payment.disputes (provider, external_dispute_id);
CREATE INDEX disputes_payment ON payment.disputes (payment_id);
CREATE INDEX disputes_unsettled ON payment.disputes (provider, external_dispute_id) WHERE closed_at IS NULL OR (status = 'lost' AND settlement_debited IS NULL) OR debit_unreadable_since IS NOT NULL;

CREATE TABLE payment.refund_closures (
    id             UUID        PRIMARY KEY,
    refund_id      UUID        NOT NULL REFERENCES payment.refunds (id),
    kind           TEXT        NOT NULL,
    admin_id       UUID        NOT NULL,
    reason         TEXT,
    reference      TEXT,
    dispute_id     UUID        REFERENCES payment.disputes (id),
    transferred_on DATE,
    created_at     TIMESTAMPTZ NOT NULL,
    voided_at      TIMESTAMPTZ,
    CONSTRAINT refund_closures_kind_check CHECK (kind IN ('REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE', 'WAIVED')),
    CONSTRAINT refund_closures_reason_check CHECK (reason IS NULL OR char_length(reason) BETWEEN 1 AND 255),
    CONSTRAINT refund_closures_reference_check CHECK (reference IS NULL OR char_length(reference) BETWEEN 1 AND 255),
    CONSTRAINT refund_closures_external_check CHECK ((kind = 'REFUNDED_EXTERNALLY') = (transferred_on IS NOT NULL)),
    CONSTRAINT refund_closures_reference_kind_check CHECK ((kind = 'REFUNDED_EXTERNALLY') = (reference IS NOT NULL)),
    CONSTRAINT refund_closures_dispute_kind_check CHECK ((kind = 'RECOVERED_BY_DISPUTE') = (dispute_id IS NOT NULL)),
    CONSTRAINT refund_closures_reason_kind_check CHECK (kind <> 'WAIVED' OR reason IS NOT NULL),
    CONSTRAINT refund_closures_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, refund_id, admin_id]))
);
CREATE UNIQUE INDEX refund_closures_active ON payment.refund_closures (refund_id) WHERE voided_at IS NULL;
CREATE INDEX refund_closures_dispute ON payment.refund_closures (dispute_id) WHERE voided_at IS NULL;

CREATE TABLE payment.refund_duplicates (
    id          UUID        PRIMARY KEY,
    refund_id   UUID        NOT NULL REFERENCES payment.refunds (id),
    attempt_id  UUID        NOT NULL REFERENCES payment.refund_attempts (id),
    found_at    TIMESTAMPTZ NOT NULL,
    resolution  TEXT,
    resolved_at TIMESTAMPTZ,
    CONSTRAINT refund_duplicates_resolution_check CHECK (resolution IS NULL OR resolution IN ('RECOVERED', 'ABSORBED')),
    CONSTRAINT refund_duplicates_resolved_check CHECK ((resolution IS NULL) = (resolved_at IS NULL)),
    CONSTRAINT refund_duplicates_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, refund_id, attempt_id]))
);
CREATE UNIQUE INDEX refund_duplicates_attempt ON payment.refund_duplicates (attempt_id);
CREATE INDEX refund_duplicates_refund ON payment.refund_duplicates (refund_id);
CREATE INDEX refund_duplicates_open ON payment.refund_duplicates (id) WHERE resolution IS NULL;

CREATE TABLE payment.dispute_orders (
    dispute_id        UUID   NOT NULL REFERENCES payment.disputes (id),
    payment_order_id  UUID   NOT NULL REFERENCES payment.payment_orders (id),
    weight            BIGINT NOT NULL,
    settlement_amount BIGINT,
    assigned_by       UUID,
    PRIMARY KEY (dispute_id, payment_order_id),
    CONSTRAINT dispute_orders_weight_check CHECK (weight >= 0),
    CONSTRAINT dispute_orders_settlement_check CHECK (settlement_amount IS NULL OR settlement_amount >= 0),
    CONSTRAINT dispute_orders_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[dispute_id, payment_order_id]))
);
CREATE INDEX dispute_orders_order ON payment.dispute_orders (payment_order_id);

CREATE TABLE payment.earnings_entries (
    id                  UUID        PRIMARY KEY,
    payment_order_id    UUID        NOT NULL,
    store_id            UUID      NOT NULL,
    source_kind         TEXT        NOT NULL,
    source_id           UUID        NOT NULL,
    seq                 INTEGER     NOT NULL,
    entry_kind          TEXT        NOT NULL,
    currency            TEXT        NOT NULL,
    gross               BIGINT      NOT NULL,
    fee                 BIGINT      NOT NULL,
    net                 BIGINT      NOT NULL,
    occurred_at         TIMESTAMPTZ NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL,
    CONSTRAINT earnings_entries_order_fk FOREIGN KEY (payment_order_id, currency) REFERENCES payment.payment_orders (id, settlement_currency),
    CONSTRAINT earnings_entries_source_kind_check CHECK (source_kind IN ('CAPTURE', 'REFUND', 'DISPUTE', 'PLATFORM')),
    CONSTRAINT earnings_entries_kind_check CHECK (entry_kind IN ('ORIGINAL', 'ADJUSTMENT', 'REVERSAL')),
    CONSTRAINT earnings_entries_seq_check CHECK (seq >= 1 AND (seq = 1) = (entry_kind = 'ORIGINAL')),
    CONSTRAINT earnings_entries_amount_check CHECK (net = gross - fee AND (source_kind = 'CAPTURE' OR fee = 0)),
    CONSTRAINT earnings_entries_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, payment_order_id, store_id, source_id]))
);

CREATE UNIQUE INDEX earnings_entries_source ON payment.earnings_entries (payment_order_id, source_kind, source_id, seq);
CREATE INDEX earnings_entries_store ON payment.earnings_entries (store_id, created_at, id);

CREATE TYPE payment.pub_review_item AS (
    kind TEXT,
    item_id TEXT,
    store_id UUID,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ,
    order_no TEXT
);

CREATE VIEW payment.refund_deductions AS
SELECT r.id, r.payment_order_id, o.payment_id, r.amount, r.status,
    COALESCE(c.settlement_amount, CASE WHEN r.status IN ('NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE') THEN e.amount END) AS settlement_amount,
    (r.status IN ('REFUNDING', 'SUCCEEDED', 'NEEDS_ACTION', 'REFUNDED_EXTERNALLY', 'RECOVERED_BY_DISPUTE'))::boolean AS accepted,
    e.amount AS estimated_amount
FROM payment.refunds r
JOIN payment.payment_orders o ON o.id = r.payment_order_id
CROSS JOIN LATERAL (SELECT round(o.settlement_amount::numeric * r.amount / o.amount)::bigint AS amount) e
LEFT JOIN LATERAL (
    SELECT a.settlement_amount
    FROM payment.refund_attempts a
    WHERE a.refund_id = r.id
      AND CASE r.status
              WHEN 'SUCCEEDED' THEN a.state = 'SUCCEEDED'
              WHEN 'REFUNDING' THEN a.state = 'REFUNDING'
              WHEN 'ANOMALY' THEN a.state = 'ANOMALY'
              WHEN 'PENDING' THEN a.closed_at IS NULL
              ELSE false
          END
    ORDER BY EXISTS (SELECT 1 FROM payment.refund_duplicates d WHERE d.attempt_id = a.id), a.created_at, a.id
    LIMIT 1
) c ON true;

CREATE VIEW payment.dispute_states AS
SELECT d.id AS dispute_id, e.effective, o.outcome,
    (d.status <> 'won' AND (d.debit_unreadable_since IS NOT NULL OR (d.status = 'lost' AND d.settlement_debited IS NULL)))::boolean AS awaiting_record,
    (e.effective
        AND d.platform_absorbed_at IS NULL
        AND o.outcome NOT IN ('WON', 'CLOSED')
        AND COALESCE(d.allocation, '') = 'MANUAL'
        AND NOT EXISTS (SELECT 1 FROM payment.dispute_orders x WHERE x.dispute_id = d.id))::boolean AS needs_assignment,
    (e.effective AND d.platform_absorbed_at IS NULL AND d.status <> 'won' AND d.debit_unreadable_since IS NOT NULL)::boolean AS debit_blocked
FROM payment.disputes d
CROSS JOIN LATERAL (
    SELECT EXISTS (
        SELECT 1 FROM payment.payment_attempts a
        WHERE a.payment_id = d.payment_id AND a.superseded_at IS NULL AND a.external_payment_id = d.external_payment_id
    )::boolean AS effective
) e
CROSS JOIN LATERAL (
    SELECT (CASE
        WHEN d.status = 'won' THEN 'WON'
        WHEN d.status = 'lost' THEN 'LOST'
        WHEN d.status IN ('warning_closed', 'prevented') THEN CASE
            WHEN d.settlement_debited > 0 THEN 'LOST'
            WHEN d.debit_unreadable_since IS NOT NULL THEN 'OPEN'
            ELSE 'CLOSED'
        END
        ELSE 'OPEN'
    END)::text AS outcome
) o;

CREATE VIEW payment.dispute_deductions AS
SELECT d.id AS dispute_id, o.id AS payment_order_id,
    (d.closed_at IS NOT NULL)::boolean AS closed,
    s.awaiting_record,
    CASE WHEN d.status = 'won' THEN 0 ELSE GREATEST(COALESCE(x.settlement_amount, 0) - COALESCE((
        SELECT SUM(r.settlement_amount)
        FROM payment.refund_closures c
        JOIN payment.refund_deductions r ON r.id = c.refund_id
        WHERE c.kind = 'RECOVERED_BY_DISPUTE' AND c.voided_at IS NULL AND c.dispute_id = d.id
          AND (r.payment_order_id = o.id OR (d.allocation = 'MANUAL' AND r.payment_id = d.payment_id))
    ), 0), 0) END::bigint AS amount
FROM payment.disputes d
JOIN payment.dispute_states s ON s.dispute_id = d.id
JOIN payment.payment_orders o ON o.payment_id = d.payment_id
LEFT JOIN payment.dispute_orders x ON x.dispute_id = d.id AND x.payment_order_id = o.id
WHERE d.platform_absorbed_at IS NULL
  AND (x.dispute_id IS NOT NULL OR d.allocation IS NULL)
  AND s.effective;

CREATE VIEW payment.order_entitlements AS
SELECT o.id AS payment_order_id,
    (o.settlement_net IS NOT NULL AND NOT u.refund_unsettled AND NOT d.awaiting_record)::boolean AS facts_known,
    d.awaiting_record::boolean AS awaiting_record,
    GREATEST(COALESCE(o.settlement_net, 0) - r.withheld - d.withheld, 0)::bigint AS conservative,
    GREATEST(COALESCE(o.settlement_net, 0) - r.accepted - d.accepted, 0)::bigint AS confirmed,
    (r.withheld > r.accepted)::boolean AS refunds_unsettled
FROM payment.payment_orders o
CROSS JOIN LATERAL (
    SELECT EXISTS (
        SELECT 1 FROM payment.refund_deductions x WHERE x.payment_id = o.payment_id AND x.status <> 'WAIVED' AND x.settlement_amount IS NULL
    ) AS refund_unsettled
) u
CROSS JOIN LATERAL (
    SELECT COALESCE(SUM(x.settlement_amount), 0) AS withheld,
        COALESCE(SUM(x.settlement_amount) FILTER (WHERE x.accepted), 0) AS accepted
    FROM payment.refund_deductions x
    WHERE x.payment_order_id = o.id
) r
CROSS JOIN LATERAL (
    SELECT COALESCE(SUM(x.amount), 0) AS withheld,
        COALESCE(SUM(x.amount) FILTER (WHERE x.closed), 0) AS accepted,
        COALESCE(bool_or(x.awaiting_record), false) AS awaiting_record
    FROM payment.dispute_deductions x
    WHERE x.payment_order_id = o.id
) d;

CREATE FUNCTION payment.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF payment.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'PAYMENT_ACCOUNT_CREATE_FAILED'::text, a.store_id::text, a.store_id, a.create_failed_at, a.create_failed_at + INTERVAL '24 hours', NULL::text
    FROM payment.accounts a
    WHERE a.create_failed_at IS NOT NULL
    UNION ALL
    SELECT 'PAYMENT_ACCOUNT_PURGE_STUCK'::text, a.store_id::text, a.store_id, a.purge_blocked_at, a.purge_blocked_at + INTERVAL '24 hours', NULL::text
    FROM payment.accounts a
    WHERE a.purge_blocked_at IS NOT NULL
    UNION ALL
    SELECT 'PAYMENT_REFUND_NEEDS_ACTION'::text, r.id::text, o.store_id, r.status_changed_at, r.status_changed_at + INTERVAL '24 hours', o.order_no
    FROM payment.refunds r
    JOIN payment.payment_orders o ON o.id = r.payment_order_id
    WHERE r.status = 'NEEDS_ACTION'
    UNION ALL
    SELECT 'PAYMENT_REFUND_DUPLICATE'::text, d.id::text, o.store_id, d.found_at, d.found_at + INTERVAL '24 hours', o.order_no
    FROM payment.refund_duplicates d
    JOIN payment.refunds r ON r.id = d.refund_id
    JOIN payment.payment_orders o ON o.id = r.payment_order_id
    WHERE d.resolution IS NULL
    UNION ALL
    SELECT 'PAYMENT_DISPUTE_NEEDS_ASSIGNMENT'::text, d.id::text, o.store_id, d.allocation_decided_at, d.allocation_decided_at + INTERVAL '24 hours', o.order_no
    FROM payment.disputes d
    JOIN payment.dispute_states s ON s.dispute_id = d.id
    CROSS JOIN LATERAL (
        SELECT (CASE WHEN COUNT(DISTINCT p.store_id) = 1 THEN (array_agg(p.store_id))[1] END)::uuid AS store_id, MIN(p.order_no)::text AS order_no
        FROM payment.payment_orders p
        WHERE p.payment_id = d.payment_id
    ) o
    WHERE s.needs_assignment
    UNION ALL
    SELECT 'PAYMENT_DISPUTE_DEBIT_UNREADABLE'::text, d.id::text, o.store_id, d.debit_unreadable_since, d.debit_unreadable_since + INTERVAL '24 hours', o.order_no
    FROM payment.disputes d
    JOIN payment.dispute_states s ON s.dispute_id = d.id
    CROSS JOIN LATERAL (
        SELECT (CASE WHEN COUNT(DISTINCT p.store_id) = 1 THEN (array_agg(p.store_id))[1] END)::uuid AS store_id, MIN(p.order_no)::text AS order_no
        FROM payment.payment_orders p
        WHERE p.payment_id = d.payment_id
    ) o
    WHERE s.debit_blocked
    UNION ALL
    SELECT 'PAYMENT_EARNINGS_MISMATCH'::text, m.payment_order_id::text, o.store_id, m.found_at, m.found_at + INTERVAL '24 hours', o.order_no
    FROM payment.earnings_mismatches m
    JOIN payment.payment_orders o ON o.id = m.payment_order_id;
END;

CREATE VIEW payment.refund_current_attempts AS
SELECT DISTINCT ON (a.refund_id) a.refund_id, a.id AS attempt_id, a.external_refund_id, a.failure_reason
FROM payment.refund_attempts a
ORDER BY a.refund_id,
    (COALESCE(a.state, '') = 'ANOMALY') DESC,
    (COALESCE(a.state, '') = 'SUCCEEDED') DESC,
    (COALESCE(a.state, '') = 'REFUNDING') DESC,
    (a.closed_at IS NOT NULL AND a.state IS NULL),
    a.created_at DESC, a.id DESC;

CREATE FUNCTION payment.earnings_entries_append_only() RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'payment.earnings_entries 只能新增，不能改或刪（明細 %）', OLD.id USING ERRCODE = 'check_violation';
END;
$$;

CREATE TRIGGER earnings_entries_append_only BEFORE UPDATE OR DELETE ON payment.earnings_entries
    FOR EACH ROW EXECUTE FUNCTION payment.earnings_entries_append_only();
