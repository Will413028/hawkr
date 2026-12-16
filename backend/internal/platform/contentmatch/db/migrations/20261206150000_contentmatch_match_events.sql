ALTER TABLE contentmatch.bank_entries
    ADD COLUMN root_measure_id UUID,
    ADD COLUMN applicable_kinds TEXT[];

UPDATE contentmatch.bank_entries
SET root_measure_id = measure_id,
    applicable_kinds = ARRAY[content_kind];

ALTER TABLE contentmatch.bank_entries
    ALTER COLUMN root_measure_id SET NOT NULL,
    ALTER COLUMN applicable_kinds SET NOT NULL,
    ADD CONSTRAINT bank_entries_applicable_kinds_check CHECK (
        cardinality(applicable_kinds) > 0 AND
        array_position(applicable_kinds, NULL) IS NULL AND
        applicable_kinds <@ ARRAY['PRODUCT', 'POST']::text[]
    );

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
