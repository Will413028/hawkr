CREATE SCHEMA preservation;

CREATE TABLE preservation.holds (
    owner_module TEXT NOT NULL,
    snapshot_id UUID NOT NULL,
    holder_kind TEXT NOT NULL,
    holder_id UUID NOT NULL,
    until TIMESTAMPTZ,
    placed_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (owner_module, snapshot_id, holder_kind, holder_id),
    CONSTRAINT holds_owner_module_check CHECK (owner_module IN ('social', 'im', 'review', 'buyer', 'catalog')),
    CONSTRAINT holds_holder_kind_check CHECK (holder_kind IN ('MEASURE', 'REPORT_CASE', 'AUTHORITY_ORDER', 'MATCH_REVIEW'))
);

CREATE INDEX holds_by_holder ON preservation.holds (owner_module, holder_kind, holder_id);
