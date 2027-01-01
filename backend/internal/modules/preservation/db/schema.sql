CREATE SCHEMA preservation;

CREATE TABLE preservation.holds (
    subject_kind TEXT NOT NULL,
    owner_module TEXT NOT NULL,
    subject_id TEXT NOT NULL,
    holder_kind TEXT NOT NULL,
    holder_id UUID NOT NULL,
    until TIMESTAMPTZ,
    placed_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (subject_kind, owner_module, subject_id, holder_kind, holder_id),
    CONSTRAINT holds_subject_owner_check CHECK (
        (subject_kind = 'EVIDENCE_SNAPSHOT' AND owner_module IN ('social', 'im', 'review', 'buyer', 'catalog', 'seller'))
        OR (subject_kind = 'STORE' AND owner_module = 'seller')
        OR (subject_kind = 'ACCOUNT' AND owner_module = 'identity')
    ),
    CONSTRAINT holds_subject_id_check CHECK (subject_id <> ''),
    CONSTRAINT holds_holder_kind_check CHECK (holder_kind IN ('MEASURE', 'REPORT_CASE', 'AUTHORITY_ORDER', 'MATCH_REVIEW', 'APPEAL')),
    CONSTRAINT holds_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[holder_id]))
);

CREATE INDEX holds_by_holder ON preservation.holds (owner_module, holder_kind, holder_id);
