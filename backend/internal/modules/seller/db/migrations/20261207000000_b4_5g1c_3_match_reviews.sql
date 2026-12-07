ALTER TABLE seller.measures DROP CONSTRAINT measures_contract_check;
ALTER TABLE seller.measures ADD CONSTRAINT measures_contract_check CHECK (
    basis <> 'CONTRACT' OR kind = 'TERMINATION' OR (kind = 'CONTENT_TAKEDOWN' AND derivation IS NOT DISTINCT FROM 'CONTENT_MATCH')
);
ALTER TABLE seller.measures DROP CONSTRAINT measures_takedown_check;
ALTER TABLE seller.measures ADD CONSTRAINT measures_takedown_check CHECK (
    kind <> 'CONTENT_TAKEDOWN' OR ((basis = 'VIOLATION' OR (basis = 'CONTRACT' AND derivation IS NOT DISTINCT FROM 'CONTENT_MATCH')) AND starts_at = created_at AND ends_at IS NULL)
);
ALTER TABLE seller.measure_requests DROP CONSTRAINT measure_requests_measure_basis_fkey;
ALTER TABLE seller.measure_requests ADD CONSTRAINT measure_requests_measure_basis_fkey
    FOREIGN KEY (measure_id, basis) REFERENCES seller.measures (id, basis) ON UPDATE CASCADE;

CREATE TABLE seller.match_reviews (
    id                     UUID PRIMARY KEY,
    match_event_id         UUID NOT NULL UNIQUE,
    store_id               BIGINT NOT NULL,
    account_id             BIGINT NOT NULL,
    source_measure_id      UUID NOT NULL REFERENCES seller.measures (id),
    content_kind           TEXT NOT NULL,
    content_id             UUID NOT NULL,
    measure_id             UUID REFERENCES seller.measures (id),
    status                 TEXT NOT NULL DEFAULT 'OPEN',
    version                BIGINT NOT NULL DEFAULT 1,
    opened_at              TIMESTAMPTZ NOT NULL,
    due_at                 TIMESTAMPTZ NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL,
    updated_at             TIMESTAMPTZ NOT NULL,
    closed_at              TIMESTAMPTZ,
    closed_by_admin_id     BIGINT,
    closed_by_system_cause TEXT,
    CONSTRAINT match_reviews_store_account_fkey FOREIGN KEY (store_id, account_id) REFERENCES seller.stores (store_id, account_id),
    CONSTRAINT match_reviews_kind_check CHECK (content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT match_reviews_status_check CHECK (status IN ('OPEN', 'RELEASED', 'CONFIRMED', 'VOIDED')),
    CONSTRAINT match_reviews_version_check CHECK (version >= 1),
    CONSTRAINT match_reviews_opened_check CHECK (opened_at >= created_at AND due_at > opened_at),
    CONSTRAINT match_reviews_closed_check CHECK ((status = 'OPEN') = (closed_at IS NULL) AND (closed_at IS NULL OR closed_at >= opened_at)),
    CONSTRAINT match_reviews_actor_check CHECK (
        (status = 'OPEN' AND closed_by_admin_id IS NULL AND closed_by_system_cause IS NULL) OR
        (status IN ('RELEASED', 'CONFIRMED') AND closed_by_admin_id IS NOT NULL AND closed_by_system_cause IS NULL) OR
        (status = 'VOIDED' AND num_nonnulls(closed_by_admin_id, closed_by_system_cause) = 1)
    ),
    CONSTRAINT match_reviews_admin_check CHECK (
        (closed_by_admin_id IS NULL OR closed_by_admin_id > 0) AND
        closed_by_system_cause IN ('STORE_CLOSED', 'CONTENT_MATCH', 'MEASURE_ENDED')
    ),
    CONSTRAINT match_reviews_confirmed_measure_check CHECK (status <> 'CONFIRMED' OR measure_id IS NOT NULL)
);
CREATE UNIQUE INDEX match_reviews_measure ON seller.match_reviews (measure_id) WHERE measure_id IS NOT NULL;
CREATE INDEX match_reviews_open_due ON seller.match_reviews (due_at, opened_at, id) WHERE status = 'OPEN';
CREATE INDEX match_reviews_open_content ON seller.match_reviews (content_kind, content_id) WHERE status = 'OPEN';
CREATE INDEX match_reviews_source_measure ON seller.match_reviews (source_measure_id) WHERE status = 'OPEN';
