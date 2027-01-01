
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA identity;

CREATE TABLE identity.accounts (
    id            UUID         PRIMARY KEY,
    email         TEXT,
    self_entered_email TEXT,
    deleted_at    TIMESTAMPTZ,
    deletion_pending_at TIMESTAMPTZ,
    erasable_at   TIMESTAMPTZ,
    preferred_locale TEXT      NOT NULL DEFAULT 'zh-TW',
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT accounts_preferred_locale_check CHECK (preferred_locale IN ('zh-TW', 'en')),
    CONSTRAINT accounts_erasable_check CHECK (erasable_at IS NULL OR (deleted_at IS NOT NULL AND email IS NULL AND self_entered_email IS NULL)),
    CONSTRAINT accounts_self_entered_email_check CHECK (
        self_entered_email = lower(self_entered_email) AND char_length(self_entered_email) <= 254 AND self_entered_email ~ '^[^@[:space:]]+@[^@[:space:]]+$'
    ),
    CONSTRAINT accounts_deletion_pending_check CHECK (deleted_at IS NULL OR deletion_pending_at IS NULL),
    CONSTRAINT accounts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id]))
);

CREATE INDEX idx_accounts_awaiting_erasure ON identity.accounts (id) WHERE deleted_at IS NOT NULL AND erasable_at IS NULL;

CREATE TABLE identity.account_identities (
    provider       TEXT         NOT NULL,
    subject        TEXT         NOT NULL,
    account_id     UUID       NOT NULL REFERENCES identity.accounts (id),
    email          TEXT,
    email_verified BOOLEAN      NOT NULL DEFAULT FALSE,
    auto_link_eligible BOOLEAN  NOT NULL DEFAULT FALSE,
    created_at     TIMESTAMPTZ  NOT NULL,
    updated_at     TIMESTAMPTZ  NOT NULL,
    PRIMARY KEY (provider, subject),
    CONSTRAINT account_identities_provider_check CHECK (provider::text IN ('GOOGLE', 'LINE')),
    CONSTRAINT account_identities_subject_check CHECK (char_length(subject) >= 1),
    CONSTRAINT account_identities_email_check CHECK (email IS NULL OR char_length(email) >= 1),
    CONSTRAINT account_identities_verified_check CHECK (NOT email_verified OR email IS NOT NULL),
    CONSTRAINT account_identities_auto_link_check CHECK (NOT auto_link_eligible OR (provider = 'GOOGLE' AND email_verified)),
    CONSTRAINT account_identities_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[account_id]))
);

CREATE INDEX idx_account_identities_account_id ON identity.account_identities (account_id);

CREATE TABLE identity.sessions (
    id                  UUID         PRIMARY KEY DEFAULT uuidv7(),
    token_hash          BYTEA        NOT NULL,
    account_id          UUID       NOT NULL REFERENCES identity.accounts (id),
    client              TEXT         NOT NULL,
    created_at          TIMESTAMPTZ  NOT NULL,
    last_used_at        TIMESTAMPTZ  NOT NULL,
    absolute_expires_at TIMESTAMPTZ  NOT NULL,
    auth_time           TIMESTAMPTZ  NOT NULL,
    CONSTRAINT sessions_client_check CHECK (client::text IN ('WEB', 'APP')),
    CONSTRAINT sessions_token_hash_check CHECK (octet_length(token_hash) = 32),
    CONSTRAINT sessions_times_check CHECK (last_used_at >= created_at AND absolute_expires_at > created_at AND auth_time >= created_at),
    CONSTRAINT sessions_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, account_id]))
);

CREATE UNIQUE INDEX uidx_sessions_token_hash ON identity.sessions (token_hash);

CREATE INDEX idx_sessions_account_id ON identity.sessions (account_id);

CREATE TABLE identity.login_flows (
    state_hash       BYTEA        PRIMARY KEY,
    provider         TEXT         NOT NULL,
    code_verifier    TEXT         NOT NULL,
    nonce            TEXT         NOT NULL,
    return_path      TEXT         NOT NULL,
    binding_hash     BYTEA        NOT NULL,
    link_account_id  UUID       REFERENCES identity.accounts (id),
    created_at       TIMESTAMPTZ  NOT NULL,
    expires_at       TIMESTAMPTZ  NOT NULL,
    CONSTRAINT login_flows_provider_check CHECK (provider::text IN ('GOOGLE', 'LINE')),
    CONSTRAINT login_flows_state_hash_check CHECK (octet_length(state_hash) = 32),
    CONSTRAINT login_flows_binding_hash_check CHECK (octet_length(binding_hash) = 32),
    CONSTRAINT login_flows_return_path_check CHECK (return_path LIKE '/%' AND return_path NOT LIKE '//%' AND return_path NOT LIKE '/\\%'),
    CONSTRAINT login_flows_expires_check CHECK (expires_at > created_at)
);

CREATE INDEX idx_login_flows_expires_at ON identity.login_flows (expires_at);

CREATE TABLE identity.app_login_nonces (
    nonce_hash  BYTEA        PRIMARY KEY,
    created_at  TIMESTAMPTZ  NOT NULL,
    expires_at  TIMESTAMPTZ  NOT NULL,
    CONSTRAINT app_login_nonces_nonce_hash_check CHECK (octet_length(nonce_hash) = 32),
    CONSTRAINT app_login_nonces_expires_check CHECK (expires_at > created_at)
);

CREATE INDEX idx_app_login_nonces_expires_at ON identity.app_login_nonces (expires_at);

CREATE TABLE identity.account_suspensions (
    measure_id   UUID        PRIMARY KEY,
    account_id   UUID      NOT NULL REFERENCES identity.accounts (id),
    suspended_at TIMESTAMPTZ NOT NULL,
    ends_at      TIMESTAMPTZ,
    released_at  TIMESTAMPTZ,
    CONSTRAINT account_suspensions_ends_check CHECK (ends_at IS NULL OR ends_at > suspended_at),
    CONSTRAINT account_suspensions_release_check CHECK (released_at IS NULL OR released_at >= suspended_at),
    CONSTRAINT account_suspensions_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[measure_id, account_id]))
);

CREATE INDEX account_suspensions_unreleased ON identity.account_suspensions (account_id) WHERE released_at IS NULL;

CREATE TABLE identity.account_roles (
    account_id UUID       NOT NULL REFERENCES identity.accounts (id),
    role       TEXT         NOT NULL,
    granted_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (account_id, role),
    CONSTRAINT account_roles_role_check CHECK (role::text IN ('SELLER')),
    CONSTRAINT account_roles_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[account_id]))
);

CREATE TABLE identity.admins (
    id                 UUID         PRIMARY KEY,
    access_subject     TEXT         NOT NULL,
    email              TEXT         NOT NULL,
    created_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT admins_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id]))
);

CREATE UNIQUE INDEX uidx_admins_access_subject ON identity.admins (access_subject);

CREATE TABLE identity.admin_roles (
    admin_id   UUID         NOT NULL REFERENCES identity.admins (id),
    role       TEXT         NOT NULL,
    granted_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (admin_id, role),
    CONSTRAINT admin_roles_role_check CHECK (role::text IN ('OWNER')),
    CONSTRAINT admin_roles_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[admin_id]))
);

CREATE TABLE identity.admin_role_events (
    id          UUID         PRIMARY KEY DEFAULT uuidv7(),
    admin_id    UUID         NOT NULL REFERENCES identity.admins (id),
    role        TEXT         NOT NULL,
    action      TEXT         NOT NULL,
    reason      TEXT         NOT NULL,
    source      TEXT         NOT NULL,
    db_user     TEXT         NOT NULL,
    os_user     TEXT,
    occurred_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT admin_role_events_role_check CHECK (role::text IN ('OWNER')),
    CONSTRAINT admin_role_events_action_check CHECK (action::text IN ('GRANT', 'REVOKE')),
    CONSTRAINT admin_role_events_reason_check CHECK (char_length(reason) >= 1 AND char_length(reason) <= 1000 AND reason !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$'),
    CONSTRAINT admin_role_events_source_check CHECK (source::text IN ('CLI')),
    CONSTRAINT admin_role_events_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, admin_id]))
);

CREATE INDEX idx_admin_role_events_admin_id_occurred_at ON identity.admin_role_events (admin_id, occurred_at DESC);
