CREATE SCHEMA contentmatch;

CREATE TABLE contentmatch.bank_entries (
    id                  UUID PRIMARY KEY,
    measure_id          UUID NOT NULL,
    root_measure_id     UUID NOT NULL,
    applicable_kinds    TEXT[] NOT NULL,
    content_kind        TEXT NOT NULL,
    content_id          UUID NOT NULL,
    owner_account_id    UUID NOT NULL,
    linked_account_ids  UUID[] NOT NULL DEFAULT '{}',
    pdq_hash            BYTEA NOT NULL,
    pdq_quality         SMALLINT NOT NULL,
    title               TEXT NOT NULL,
    ends_at             TIMESTAMPTZ,
    measure_revision    INTEGER NOT NULL DEFAULT 1,
    created_at          TIMESTAMPTZ NOT NULL,
    snapshot_id         UUID NOT NULL,
    asset_id            UUID NOT NULL,
    disabled_at         TIMESTAMPTZ,
    disabled_by_correction_id UUID,
    CONSTRAINT bank_entries_disabled_check CHECK ((disabled_at IS NULL) = (disabled_by_correction_id IS NULL)),
    CONSTRAINT bank_entries_kind_check CHECK (content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT bank_entries_applicable_kinds_check CHECK (
        cardinality(applicable_kinds) > 0 AND
        array_position(applicable_kinds, NULL) IS NULL AND
        applicable_kinds <@ ARRAY['PRODUCT', 'POST']::text[]
    ),
    CONSTRAINT bank_entries_linked_check CHECK (array_position(linked_account_ids, NULL) IS NULL AND NOT (owner_account_id = ANY(linked_account_ids))),
    CONSTRAINT bank_entries_pdq_hash_check CHECK (octet_length(pdq_hash) = 32),
    CONSTRAINT bank_entries_pdq_quality_check CHECK (pdq_quality BETWEEN 50 AND 100),
    CONSTRAINT bank_entries_revision_check CHECK (measure_revision > 0),
    CONSTRAINT bank_entries_content_measure_fingerprint_key UNIQUE (measure_id, content_kind, content_id, pdq_hash),
    CONSTRAINT bank_entries_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, measure_id, root_measure_id, content_id, owner_account_id, snapshot_id, asset_id]))
);
CREATE INDEX bank_entries_root ON contentmatch.bank_entries (root_measure_id);
CREATE INDEX bank_entries_owner ON contentmatch.bank_entries (owner_account_id, id);
CREATE INDEX bank_entries_linked ON contentmatch.bank_entries USING GIN (linked_account_ids);
CREATE INDEX bank_entries_ended ON contentmatch.bank_entries (ends_at, id) WHERE ends_at IS NOT NULL;
CREATE INDEX bank_entries_disabled_by ON contentmatch.bank_entries (disabled_by_correction_id) WHERE disabled_by_correction_id IS NOT NULL;

CREATE TABLE contentmatch.match_events (
    id                  UUID PRIMARY KEY,
    created_at          TIMESTAMPTZ NOT NULL,
    content_kind        TEXT NOT NULL,
    content_id          UUID NOT NULL,
    content_identity    TEXT NOT NULL,
    owner_account_id    UUID NOT NULL,
    bank_entry_id       UUID NOT NULL,
    entry_measure_id    UUID NOT NULL,
    root_measure_id     UUID NOT NULL,
    entry_content_kind  TEXT NOT NULL,
    entry_content_id    UUID NOT NULL,
    pdq_distance        SMALLINT NOT NULL,
    title_jaccard       DOUBLE PRECISION NOT NULL,
    content_asset_id    UUID NOT NULL,
    entry_pdq_hash      BYTEA NOT NULL,
    CONSTRAINT match_events_entry_hash_check CHECK (octet_length(entry_pdq_hash) = 32),
    CONSTRAINT match_events_kind_check CHECK (content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT match_events_entry_kind_check CHECK (entry_content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT match_events_pdq_distance_check CHECK (pdq_distance BETWEEN 0 AND 256),
    CONSTRAINT match_events_title_jaccard_check CHECK (title_jaccard BETWEEN 0 AND 1),
    CONSTRAINT match_events_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, content_id, owner_account_id, bank_entry_id, entry_measure_id, root_measure_id, entry_content_id, content_asset_id]))
);
CREATE INDEX match_events_entry_measure ON contentmatch.match_events (entry_measure_id, created_at, id);
CREATE INDEX match_events_bank_entry ON contentmatch.match_events (bank_entry_id, content_kind, content_id);

CREATE TABLE contentmatch.match_releases (
    content_kind      TEXT NOT NULL,
    content_id        UUID NOT NULL,
    content_identity  TEXT NOT NULL,
    owner_account_id  UUID NOT NULL,
    sample_ids        UUID[] NOT NULL,
    PRIMARY KEY (content_kind, content_id, content_identity),
    CONSTRAINT match_releases_kind_check CHECK (content_kind IN ('PRODUCT', 'POST')),
    CONSTRAINT match_releases_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[content_id, owner_account_id]))
);

CREATE TABLE contentmatch.image_clearances (
    id                     UUID PRIMARY KEY,
    pdq_hash               BYTEA NOT NULL,
    account_ids            UUID[] NOT NULL,
    admin_id               UUID   NOT NULL,
    created_at             TIMESTAMPTZ NOT NULL,
    withdrawn_at           TIMESTAMPTZ,
    withdrawn_by_admin_id  UUID,
    CONSTRAINT image_clearances_pdq_hash_check CHECK (octet_length(pdq_hash) = 32),
    CONSTRAINT image_clearances_accounts_check CHECK (cardinality(account_ids) > 0 AND array_position(account_ids, NULL) IS NULL),
    CONSTRAINT image_clearances_withdrawal_check CHECK ((withdrawn_at IS NULL) = (withdrawn_by_admin_id IS NULL)),
    CONSTRAINT image_clearances_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, admin_id]))
);
CREATE INDEX image_clearances_accounts ON contentmatch.image_clearances USING GIN (account_ids) WHERE withdrawn_at IS NULL;
