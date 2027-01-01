
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA adminaudit;

CREATE TABLE adminaudit.records (
    id          UUID        PRIMARY KEY DEFAULT uuidv7(),
    occurred_at TIMESTAMPTZ NOT NULL,
    admin_id    UUID        NOT NULL,
    action      TEXT        NOT NULL,
    target_type TEXT        NOT NULL,
    target_id   TEXT        NOT NULL,
    detail      JSONB       NOT NULL DEFAULT '{}',
    CONSTRAINT records_action_check CHECK (char_length(action) BETWEEN 1 AND 200),
    CONSTRAINT records_target_type_check CHECK (target_type ~ '^[a-z][a-z0-9_]{0,39}$'),
    CONSTRAINT records_target_id_check CHECK (char_length(target_id) BETWEEN 1 AND 255),
    CONSTRAINT records_detail_check CHECK (jsonb_typeof(detail) = 'object' AND octet_length(detail::text) <= 2048),
    CONSTRAINT records_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, admin_id]))
);
CREATE INDEX records_by_admin ON adminaudit.records (admin_id, occurred_at);
CREATE INDEX records_by_action ON adminaudit.records (action, occurred_at);
CREATE INDEX records_by_target ON adminaudit.records (target_type, target_id, occurred_at);
CREATE INDEX records_by_time ON adminaudit.records (occurred_at);
