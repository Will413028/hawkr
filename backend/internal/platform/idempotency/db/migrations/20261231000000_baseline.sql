CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA idempotency;

CREATE TABLE idempotency.store_requests (
    store_id     UUID      NOT NULL,
    method       TEXT        NOT NULL,
    request_id   UUID        NOT NULL,
    request_hash BYTEA       NOT NULL,
    outcome      TEXT        NOT NULL,
    response     BYTEA,
    error        BYTEA,
    error_kind   TEXT,
    error_reason TEXT,
    created_at   TIMESTAMPTZ NOT NULL,
    expires_at   TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (store_id, method, request_id),
    CONSTRAINT store_requests_method_check CHECK (char_length(method) >= 1 AND char_length(method) <= 255),
    CONSTRAINT store_requests_request_hash_check CHECK (octet_length(request_hash) = 32),
    CONSTRAINT store_requests_outcome_check CHECK (outcome IN ('OK', 'ERROR')),
    CONSTRAINT store_requests_payload_check CHECK ((outcome = 'OK' AND response IS NOT NULL AND error IS NULL) OR (outcome = 'ERROR' AND response IS NULL AND error IS NOT NULL)),
    CONSTRAINT store_requests_error_kind_check CHECK ((outcome = 'ERROR') = (error_kind IS NOT NULL) AND (outcome = 'ERROR' OR error_reason IS NULL)),
    CONSTRAINT store_requests_expires_at_check CHECK (expires_at > created_at),
    CONSTRAINT store_requests_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[store_id, request_id]))
);
CREATE INDEX store_requests_expires_at ON idempotency.store_requests (expires_at);
