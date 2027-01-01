
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA delegation;

CREATE TABLE delegation.delegated_operation_sessions (
    id                       UUID         PRIMARY KEY,
    display_code             TEXT         NOT NULL,
    actor_admin_id           UUID         NOT NULL,
    actor_display_name       TEXT         NOT NULL,
    target_store_id          UUID       NOT NULL,
    target_seller_account_id UUID       NOT NULL,
    target_store_name        TEXT         NOT NULL,
    reason_code              TEXT         NOT NULL,
    case_reference           TEXT         NOT NULL,
    capabilities             TEXT[]       NOT NULL,
    issued_at                TIMESTAMPTZ  NOT NULL,
    expires_at               TIMESTAMPTZ  NOT NULL,
    last_active_at           TIMESTAMPTZ  NOT NULL,
    ended_at                 TIMESTAMPTZ,
    end_reason               TEXT,
    revoked_at               TIMESTAMPTZ,
    revoked_by_admin_id      UUID,
    revoke_reason            TEXT,
    status                   TEXT         NOT NULL,
    revision                 INTEGER      NOT NULL DEFAULT 0,
    create_request_id        TEXT         NOT NULL,
    create_correlation_id    TEXT         NOT NULL,
    create_user_agent        TEXT,
    created_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT delegated_operation_sessions_status_check CHECK (status::text IN ('ACTIVE', 'REVOKED')),
    CONSTRAINT delegated_operation_sessions_reason_code_check CHECK (
        reason_code::text IN ('SELLER_REQUEST', 'PLATFORM_MAINTENANCE', 'CONTENT_GOVERNANCE')
    ),
    CONSTRAINT delegated_operation_sessions_lifetime_check CHECK (
        expires_at > issued_at AND expires_at <= issued_at + INTERVAL '1800 seconds'
    ),
    CONSTRAINT delegated_operation_sessions_last_active_check CHECK (
        last_active_at >= issued_at AND last_active_at <= expires_at
    ),
    CONSTRAINT delegated_operation_sessions_revision_check CHECK (revision >= 0),
    CONSTRAINT delegated_operation_sessions_end_reason_check CHECK (
        end_reason IS NULL OR end_reason::text IN (
            'ENDED_BY_OPERATOR', 'OPERATOR_SIGNED_OUT', 'STORE_UNAVAILABLE', 'REVOKED',
            'OPERATOR_DEAUTHORIZED', 'STORE_AUTHORIZATION_REVOKED', 'EXPIRED', 'IDLE_EXPIRED'
        )
    ),
    CONSTRAINT delegated_operation_sessions_ended_check CHECK ((ended_at IS NULL) = (end_reason IS NULL)),
    CONSTRAINT delegated_operation_sessions_revoked_check CHECK ((status = 'REVOKED') = (revoked_at IS NOT NULL)),
    CONSTRAINT delegated_operation_sessions_revoke_reason_check CHECK (
        revoke_reason IS NULL OR char_length(revoke_reason) BETWEEN 1 AND 200
    ),
    CONSTRAINT delegated_operation_sessions_case_reference_check CHECK (
        char_length(case_reference) >= 4 AND char_length(case_reference) <= 200 AND case_reference ~ '[0-9]'
    ),
    CONSTRAINT delegated_operation_sessions_display_code_check CHECK (display_code ~ '^OPS-[0-9A-Z]{13}$'),
    CONSTRAINT delegated_operation_sessions_capabilities_check CHECK (
        cardinality(capabilities) >= 1 AND cardinality(capabilities) <= 14
        AND capabilities <@ ARRAY[
              'STOREFRONT_READ', 'STOREFRONT_WRITE',
              'PRODUCTS_READ', 'PRODUCTS_WRITE', 'PRODUCTS_PUBLISH', 'PRODUCTS_DELETE',
              'POSTS_READ', 'POSTS_WRITE', 'POSTS_PUBLISH', 'POSTS_DELETE',
              'ORDERS_READ', 'ORDERS_FULFILL', 'ORDERS_REFUND', 'MEDIA_UPLOAD'
            ]::text[]
        AND cardinality(capabilities) =
              (CASE WHEN 'STOREFRONT_READ'  = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'STOREFRONT_WRITE' = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'PRODUCTS_READ'    = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'PRODUCTS_WRITE'   = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'PRODUCTS_PUBLISH' = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'PRODUCTS_DELETE'  = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'POSTS_READ'       = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'POSTS_WRITE'      = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'POSTS_PUBLISH'    = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'POSTS_DELETE'     = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'ORDERS_READ'      = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'ORDERS_FULFILL'   = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'ORDERS_REFUND'    = ANY (capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'MEDIA_UPLOAD'     = ANY (capabilities) THEN 1 ELSE 0 END)
    ),
    CONSTRAINT delegated_operation_sessions_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, actor_admin_id, target_store_id, target_seller_account_id]))
);

CREATE UNIQUE INDEX uidx_delegated_operation_sessions_display_code
    ON delegation.delegated_operation_sessions (display_code);
CREATE UNIQUE INDEX uidx_delegated_operation_sessions_active_actor
    ON delegation.delegated_operation_sessions (actor_admin_id) WHERE status = 'ACTIVE' AND ended_at IS NULL;
CREATE UNIQUE INDEX uidx_delegated_operation_sessions_active_store
    ON delegation.delegated_operation_sessions (target_store_id) WHERE status = 'ACTIVE' AND ended_at IS NULL;
CREATE INDEX idx_delegated_operation_sessions_actor_created_at
    ON delegation.delegated_operation_sessions (actor_admin_id, created_at DESC);
CREATE INDEX idx_delegated_operation_sessions_store_created_at
    ON delegation.delegated_operation_sessions (target_store_id, created_at DESC);
CREATE INDEX idx_delegated_operation_sessions_unfinished
    ON delegation.delegated_operation_sessions (expires_at) WHERE ended_at IS NULL AND status = 'ACTIVE';

CREATE TABLE delegation.seller_delegation_authorizations (
    id                   UUID         PRIMARY KEY,
    target_store_id      UUID       NOT NULL,
    source               TEXT         NOT NULL,
    source_reference     TEXT         NOT NULL,
    granted_capabilities TEXT[]       NOT NULL,
    effective_from       TIMESTAMPTZ  NOT NULL,
    effective_until      TIMESTAMPTZ,
    approved_by_admin_id UUID         NOT NULL,
    approved_at          TIMESTAMPTZ  NOT NULL,
    revoked_at           TIMESTAMPTZ,
    revoked_by_admin_id  UUID,
    revoke_reason        TEXT,
    created_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT seller_delegation_authorizations_source_check CHECK (
        source::text IN ('CONTRACT', 'TICKET', 'PLATFORM_POLICY')
    ),
    CONSTRAINT seller_delegation_authorizations_source_reference_check CHECK (
        char_length(source_reference) >= 4 AND char_length(source_reference) <= 200 AND source_reference ~ '[0-9]'
    ),
    CONSTRAINT seller_delegation_authorizations_period_check CHECK (
        effective_until IS NULL OR effective_until > effective_from
    ),
    CONSTRAINT seller_delegation_authorizations_revoked_check CHECK (
        (revoked_at IS NULL) = (revoked_by_admin_id IS NULL) AND (revoked_at IS NULL) = (revoke_reason IS NULL)
    ),
    CONSTRAINT seller_delegation_authorizations_revoke_reason_check CHECK (
        revoke_reason IS NULL OR char_length(revoke_reason) BETWEEN 1 AND 200
    ),
    CONSTRAINT seller_delegation_authorizations_capabilities_check CHECK (
        cardinality(granted_capabilities) >= 1 AND cardinality(granted_capabilities) <= 14
        AND granted_capabilities <@ ARRAY[
              'STOREFRONT_READ', 'STOREFRONT_WRITE',
              'PRODUCTS_READ', 'PRODUCTS_WRITE', 'PRODUCTS_PUBLISH', 'PRODUCTS_DELETE',
              'POSTS_READ', 'POSTS_WRITE', 'POSTS_PUBLISH', 'POSTS_DELETE',
              'ORDERS_READ', 'ORDERS_FULFILL', 'ORDERS_REFUND', 'MEDIA_UPLOAD'
            ]::text[]
        AND cardinality(granted_capabilities) =
              (CASE WHEN 'STOREFRONT_READ'  = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'STOREFRONT_WRITE' = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'PRODUCTS_READ'    = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'PRODUCTS_WRITE'   = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'PRODUCTS_PUBLISH' = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'PRODUCTS_DELETE'  = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'POSTS_READ'       = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'POSTS_WRITE'      = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'POSTS_PUBLISH'    = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'POSTS_DELETE'     = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'ORDERS_READ'      = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'ORDERS_FULFILL'   = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'ORDERS_REFUND'    = ANY (granted_capabilities) THEN 1 ELSE 0 END)
            + (CASE WHEN 'MEDIA_UPLOAD'     = ANY (granted_capabilities) THEN 1 ELSE 0 END)
    ),
    CONSTRAINT seller_delegation_authorizations_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, target_store_id, approved_by_admin_id]))
);

CREATE UNIQUE INDEX uidx_seller_delegation_authorizations_store
    ON delegation.seller_delegation_authorizations (target_store_id);

CREATE TABLE delegation.admin_operation_audit_logs (
    id                       UUID         PRIMARY KEY,
    session_id               UUID         NOT NULL REFERENCES delegation.delegated_operation_sessions (id),
    actor_admin_id           UUID         NOT NULL,
    actor_display_name       TEXT         NOT NULL,
    target_store_id          UUID       NOT NULL,
    target_seller_account_id UUID       NOT NULL,
    target_store_name        TEXT         NOT NULL,
    origin                   TEXT         NOT NULL,
    capability               TEXT         NOT NULL,
    action                   TEXT         NOT NULL,
    resource_type            TEXT         NOT NULL,
    resource_id              TEXT,
    resource_name            TEXT,
    result                   TEXT         NOT NULL,
    failure_reason           TEXT,
    request_id               TEXT         NOT NULL,
    correlation_id           TEXT         NOT NULL,
    changed_fields           JSONB,
    resource_version_before  BIGINT,
    resource_version_after   BIGINT,
    user_agent               TEXT,
    risk_level               TEXT         NOT NULL,
    created_at               TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT admin_operation_audit_logs_result_check CHECK (result::text IN ('SUCCEEDED', 'FAILED', 'REPLAYED')),
    CONSTRAINT admin_operation_audit_logs_failure_reason_check CHECK (
        (result = 'FAILED') = (failure_reason IS NOT NULL)
        AND (failure_reason IS NULL OR (failure_reason ~ '^[A-Z][A-Z0-9]*(_[A-Z0-9]+)*$' AND failure_reason <> 'UNSPECIFIED'))
    ),
    CONSTRAINT admin_operation_audit_logs_risk_level_check CHECK (risk_level::text IN ('LOW', 'MEDIUM', 'HIGH')),
    CONSTRAINT admin_operation_audit_logs_resource_type_check CHECK (
        resource_type::text IN ('STOREFRONT', 'PRODUCT', 'POST', 'ORDER', 'MEDIA')
    ),
    CONSTRAINT admin_operation_audit_logs_origin_check CHECK (origin::text IN ('INTERACTIVE', 'SCHEDULED')),
    CONSTRAINT admin_operation_audit_logs_action_check CHECK (
        action::text IN (
            'STOREFRONT_UPDATE',
            'PRODUCT_CREATE', 'PRODUCT_UPDATE', 'PRODUCT_PUBLISH', 'PRODUCT_UNPUBLISH', 'PRODUCT_BATCH_UNPUBLISH',
            'PRODUCT_DELETE', 'PRODUCT_STOCK_ADJUST', 'PRODUCT_STOCK_SET', 'PRODUCT_DRAFT',
            'POST_CREATE', 'POST_UPDATE', 'POST_PUBLISH', 'POST_UNPUBLISH', 'POST_SCHEDULE', 'POST_SCHEDULE_CANCEL', 'POST_DELETE',
            'ORDER_PII_REVEAL', 'ORDER_SHIP', 'ORDER_CANCEL', 'ORDER_REFUND', 'STOREFRONT_READ', 'PRODUCT_READ', 'POST_READ', 'ORDER_READ', 'MEDIA_UPLOAD'
        )
    ),
    CONSTRAINT admin_operation_audit_logs_capability_check CHECK (
        capability::text IN (
            'STOREFRONT_READ', 'STOREFRONT_WRITE',
            'PRODUCTS_READ', 'PRODUCTS_WRITE', 'PRODUCTS_PUBLISH', 'PRODUCTS_DELETE',
            'POSTS_READ', 'POSTS_WRITE', 'POSTS_PUBLISH', 'POSTS_DELETE',
            'ORDERS_READ', 'ORDERS_FULFILL', 'ORDERS_REFUND', 'MEDIA_UPLOAD'
        )
    ),
    CONSTRAINT admin_operation_audit_logs_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, session_id, actor_admin_id, target_store_id, target_seller_account_id]))
);

CREATE INDEX idx_admin_operation_audit_logs_session_created_at
    ON delegation.admin_operation_audit_logs (session_id, created_at DESC);
CREATE INDEX idx_admin_operation_audit_logs_store_created_at
    ON delegation.admin_operation_audit_logs (target_store_id, created_at DESC);
CREATE INDEX idx_admin_operation_audit_logs_actor_created_at
    ON delegation.admin_operation_audit_logs (actor_admin_id, created_at DESC);
CREATE INDEX idx_admin_operation_audit_logs_created_at
    ON delegation.admin_operation_audit_logs (created_at);

CREATE TABLE delegation.admin_operation_audit_log_items (
    audit_log_id            UUID   NOT NULL REFERENCES delegation.admin_operation_audit_logs (id),
    resource_id             TEXT   NOT NULL,
    resource_name           TEXT,
    resource_version_before BIGINT,
    resource_version_after  BIGINT,
    PRIMARY KEY (audit_log_id, resource_id),
    CONSTRAINT admin_operation_audit_log_items_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[audit_log_id]))
);

CREATE TABLE delegation.delegation_authorization_audit_logs (
    id                     UUID         PRIMARY KEY,
    authorization_id       UUID         NOT NULL REFERENCES delegation.seller_delegation_authorizations (id),
    target_store_id        UUID       NOT NULL,
    action                 TEXT         NOT NULL,
    actor_admin_id         UUID         NOT NULL,
    actor_display_name     TEXT         NOT NULL,
    operation_reason       TEXT         NOT NULL,
    source                 TEXT,
    source_reference       TEXT,
    capabilities_before    TEXT[],
    capabilities_after     TEXT[],
    effective_until_before TIMESTAMPTZ,
    effective_until_after  TIMESTAMPTZ,
    request_id             TEXT,
    correlation_id         TEXT,
    created_at             TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT delegation_authorization_audit_logs_action_check CHECK (
        action::text IN ('GRANT', 'REINSTATE', 'UPDATE', 'REVOKE')
    ),
    CONSTRAINT delegation_authorization_audit_logs_reason_check CHECK (
        char_length(operation_reason) BETWEEN 1 AND 200
    ),
    CONSTRAINT delegation_authorization_audit_logs_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, authorization_id, target_store_id, actor_admin_id]))
);

CREATE INDEX idx_delegation_authorization_audit_logs_store_created_at
    ON delegation.delegation_authorization_audit_logs (target_store_id, created_at DESC);
