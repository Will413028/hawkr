CREATE SCHEMA contentmatch;

CREATE TABLE contentmatch.bank_entries (
    id                  UUID PRIMARY KEY,
    measure_id          UUID NOT NULL,
    root_measure_id     UUID NOT NULL,
    applicable_kinds    TEXT[] NOT NULL,
    content_kind        TEXT NOT NULL,
    content_id          UUID NOT NULL,
    owner_account_id    BIGINT NOT NULL,
    linked_account_ids  BIGINT[] NOT NULL DEFAULT '{}',
    pdq_hash            BYTEA NOT NULL,
    pdq_quality         SMALLINT NOT NULL,
    title               TEXT NOT NULL,
    ends_at             TIMESTAMPTZ,
    measure_revision    INTEGER NOT NULL DEFAULT 1,
    created_at          TIMESTAMPTZ NOT NULL,
    CONSTRAINT bank_entries_kind_check CHECK (content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT bank_entries_applicable_kinds_check CHECK (
        cardinality(applicable_kinds) > 0 AND
        array_position(applicable_kinds, NULL) IS NULL AND
        applicable_kinds <@ ARRAY['PRODUCT', 'POST']::text[]
    ),
    CONSTRAINT bank_entries_owner_check CHECK (owner_account_id > 0),
    CONSTRAINT bank_entries_linked_check CHECK (array_position(linked_account_ids, NULL) IS NULL AND NOT (owner_account_id = ANY(linked_account_ids))),
    CONSTRAINT bank_entries_pdq_hash_check CHECK (octet_length(pdq_hash) = 32),
    CONSTRAINT bank_entries_pdq_quality_check CHECK (pdq_quality BETWEEN 50 AND 100),
    CONSTRAINT bank_entries_revision_check CHECK (measure_revision > 0),
    CONSTRAINT bank_entries_content_measure_fingerprint_key UNIQUE (measure_id, content_kind, content_id, pdq_hash)
);
CREATE INDEX bank_entries_owner ON contentmatch.bank_entries (owner_account_id, id);
CREATE INDEX bank_entries_linked ON contentmatch.bank_entries USING GIN (linked_account_ids);
CREATE INDEX bank_entries_ended ON contentmatch.bank_entries (ends_at, id) WHERE ends_at IS NOT NULL;

CREATE TABLE contentmatch.match_events (
    id                  UUID PRIMARY KEY,
    created_at          TIMESTAMPTZ NOT NULL,
    content_kind        TEXT NOT NULL,
    content_id          UUID NOT NULL,
    owner_account_id    BIGINT NOT NULL,
    bank_entry_id       UUID NOT NULL,
    entry_measure_id    UUID NOT NULL,
    root_measure_id     UUID NOT NULL,
    entry_content_kind  TEXT NOT NULL,
    entry_content_id    UUID NOT NULL,
    pdq_distance        SMALLINT NOT NULL,
    title_jaccard       DOUBLE PRECISION NOT NULL,
    CONSTRAINT match_events_kind_check CHECK (content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT match_events_owner_check CHECK (owner_account_id > 0),
    CONSTRAINT match_events_entry_kind_check CHECK (entry_content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT match_events_pdq_distance_check CHECK (pdq_distance BETWEEN 0 AND 256),
    CONSTRAINT match_events_title_jaccard_check CHECK (title_jaccard BETWEEN 0 AND 1)
);
CREATE INDEX match_events_entry_measure ON contentmatch.match_events (entry_measure_id, created_at, id);

CREATE TABLE contentmatch.match_reviews (
    match_review_id    UUID PRIMARY KEY,
    bank_entry_id      UUID REFERENCES contentmatch.bank_entries (id) ON DELETE SET NULL,
    content_kind       TEXT NOT NULL,
    content_id         UUID NOT NULL,
    owner_account_id   BIGINT NOT NULL,
    pdq_distance       SMALLINT NOT NULL,
    title_jaccard      DOUBLE PRECISION NOT NULL,
    due_at             TIMESTAMPTZ NOT NULL,
    status             TEXT NOT NULL DEFAULT 'OPEN',
    resolution_cause   TEXT,
    created_at         TIMESTAMPTZ NOT NULL,
    closed_at          TIMESTAMPTZ,
    closed_by_admin_id BIGINT,
    CONSTRAINT match_reviews_kind_check CHECK (content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT match_reviews_owner_check CHECK (owner_account_id > 0),
    CONSTRAINT match_reviews_pdq_distance_check CHECK (pdq_distance BETWEEN 0 AND 256),
    CONSTRAINT match_reviews_title_jaccard_check CHECK (title_jaccard BETWEEN 0 AND 1),
    CONSTRAINT match_reviews_status_check CHECK (status IN ('OPEN', 'RELEASED', 'CONFIRMED')),
    CONSTRAINT match_reviews_resolution_cause_check CHECK (resolution_cause IS NULL OR resolution_cause = 'BANK_ENTRY_REVOKED'),
    CONSTRAINT match_reviews_closed_check CHECK ((status = 'OPEN') = (closed_at IS NULL)),
    CONSTRAINT match_reviews_resolution_check CHECK (
        (status = 'OPEN' AND resolution_cause IS NULL AND closed_by_admin_id IS NULL)
        OR (status = 'RELEASED' AND resolution_cause IS NOT NULL AND resolution_cause = 'BANK_ENTRY_REVOKED' AND closed_by_admin_id IS NULL)
        OR (status IN ('RELEASED', 'CONFIRMED') AND resolution_cause IS NULL AND closed_by_admin_id IS NOT NULL AND closed_by_admin_id > 0)
    )
);
CREATE INDEX match_reviews_open_due ON contentmatch.match_reviews (due_at, created_at, match_review_id) WHERE status = 'OPEN';
