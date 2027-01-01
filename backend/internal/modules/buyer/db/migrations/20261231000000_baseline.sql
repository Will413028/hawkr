CREATE SCHEMA IF NOT EXISTS public;
CREATE SCHEMA buyer;

CREATE TABLE buyer.buyers (
    buyer_id       UUID PRIMARY KEY,
    account_id     UUID NOT NULL,
    status         TEXT NOT NULL DEFAULT 'ACTIVE',
    version        BIGINT NOT NULL DEFAULT 1,
    display_name   TEXT,
    phone          TEXT,
    gender         TEXT,
    avatar         TEXT,
    avatar_asset_id UUID,
    birth_date     DATE,
    city           TEXT,
    job            TEXT,
    created_at     TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    deleted_at     TIMESTAMPTZ,
    erasable_at    TIMESTAMPTZ,
    pii_cleared_at  TIMESTAMPTZ,
    CONSTRAINT buyers_status_check CHECK (status IN ('ACTIVE', 'PENDING_DELETION', 'CLOSED')),
    CONSTRAINT buyers_gender_check CHECK (gender IN ('MALE', 'FEMALE', 'OTHER')),
    CONSTRAINT buyers_deleted_check CHECK ((status = 'CLOSED') = (deleted_at IS NOT NULL)),
    CONSTRAINT buyers_erasable_check CHECK (status = 'CLOSED' OR erasable_at IS NULL),
    CONSTRAINT buyers_pii_cleared_check CHECK (erasable_at IS NOT NULL OR pii_cleared_at IS NULL),
    CONSTRAINT buyers_avatar_asset_check CHECK ((avatar IS NULL) = (avatar_asset_id IS NULL)),
    CONSTRAINT buyers_display_name_check CHECK (
        (pii_cleared_at IS NOT NULL AND display_name IS NULL) OR
        (pii_cleared_at IS NULL AND display_name IS NOT NULL AND char_length(display_name) BETWEEN 1 AND 100)
    ),
    CONSTRAINT buyers_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[buyer_id, account_id]))
);
CREATE UNIQUE INDEX buyers_account ON buyer.buyers (account_id);
CREATE INDEX buyers_erasure_backlog ON buyer.buyers (buyer_id) WHERE erasable_at IS NOT NULL AND pii_cleared_at IS NULL;

CREATE TABLE buyer.evidence_snapshots (
    id              UUID        PRIMARY KEY,
    capture_id      UUID        NOT NULL,
    content_kind    TEXT        NOT NULL,
    content_id      UUID      NOT NULL,
    buyer_id        UUID      NOT NULL,
    captured_at     TIMESTAMPTZ NOT NULL,
    content         JSONB       NOT NULL,
    content_sha256  BYTEA       NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    CONSTRAINT evidence_snapshots_kind_check CHECK (content_kind = 'BUYER'),
    CONSTRAINT evidence_snapshots_buyer_check CHECK (content_id = buyer_id),
    CONSTRAINT evidence_snapshots_content_check CHECK (jsonb_typeof(content) = 'object'),
    CONSTRAINT evidence_snapshots_content_sha256_check CHECK (octet_length(content_sha256) = 32),
    CONSTRAINT evidence_snapshots_capture_id_content_kind_content_id_content_s UNIQUE (capture_id, content_kind, content_id, content_sha256),
    CONSTRAINT evidence_snapshots_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, capture_id, content_id, buyer_id]))
);

CREATE INDEX evidence_snapshots_buyer ON buyer.evidence_snapshots (buyer_id, id);

CREATE TABLE buyer.shipping_addresses (
    address_id     UUID PRIMARY KEY,
    buyer_id       UUID NOT NULL REFERENCES buyer.buyers (buyer_id),
    receiver_name  TEXT NOT NULL,
    receiver_phone TEXT NOT NULL,
    region_code         TEXT NOT NULL,
    postal_code         TEXT NOT NULL,
    administrative_area TEXT NOT NULL,
    locality            TEXT NOT NULL,
    address_line1       TEXT NOT NULL,
    address_line2       TEXT,
    is_default     BOOLEAN NOT NULL,
    version        BIGINT NOT NULL DEFAULT 1,
    created_at     TIMESTAMPTZ NOT NULL,
    updated_at     TIMESTAMPTZ NOT NULL,
    CONSTRAINT shipping_addresses_region_code_check CHECK (region_code ~ '^[A-Z]{2}$'),
    CONSTRAINT shipping_addresses_tw_check CHECK (region_code <> 'TW' OR (administrative_area ~ '^[0-9]{5}$' AND locality ~ '^[0-9]{8}$' AND left(locality, 5) = administrative_area AND postal_code ~ '^[0-9]{3}$')),
    CONSTRAINT shipping_addresses_address_line1_check CHECK (char_length(address_line1) BETWEEN 1 AND 255),
    CONSTRAINT shipping_addresses_address_line2_check CHECK (address_line2 IS NULL OR (char_length(address_line2) BETWEEN 1 AND 255)),
    CONSTRAINT shipping_addresses_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[address_id, buyer_id]))
);
CREATE UNIQUE INDEX addresses_default ON buyer.shipping_addresses (buyer_id) WHERE is_default;

CREATE TABLE buyer.favorites (
    buyer_id   UUID NOT NULL REFERENCES buyer.buyers (buyer_id),
    product_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (buyer_id, product_id),
    CONSTRAINT favorites_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[buyer_id, product_id]))
);

CREATE TABLE buyer.visit_history (
    buyer_id   UUID NOT NULL REFERENCES buyer.buyers (buyer_id),
    product_id UUID NOT NULL,
    visited_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (buyer_id, product_id),
    CONSTRAINT visit_history_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[buyer_id, product_id]))
);

CREATE TABLE buyer.seller_subscriptions (
    buyer_id   UUID NOT NULL REFERENCES buyer.buyers (buyer_id),
    store_id   UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (buyer_id, store_id),
    CONSTRAINT seller_subscriptions_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[buyer_id, store_id]))
);
CREATE INDEX subscriptions_store ON buyer.seller_subscriptions (store_id, buyer_id);

CREATE TABLE buyer.blocked_buyers (
    blocker_buyer_id UUID NOT NULL REFERENCES buyer.buyers (buyer_id),
    blocked_buyer_id UUID NOT NULL REFERENCES buyer.buyers (buyer_id),
    created_at       TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (blocker_buyer_id, blocked_buyer_id),
    CONSTRAINT blocked_buyers_not_self_check CHECK (blocker_buyer_id <> blocked_buyer_id),
    CONSTRAINT blocked_buyers_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[blocker_buyer_id, blocked_buyer_id]))
);
CREATE INDEX blocked_buyers_blocked ON buyer.blocked_buyers (blocked_buyer_id, blocker_buyer_id);

CREATE TABLE buyer.blocked_stores (
    blocker_buyer_id UUID NOT NULL REFERENCES buyer.buyers (buyer_id),
    store_id         UUID NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (blocker_buyer_id, store_id),
    CONSTRAINT blocked_stores_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[blocker_buyer_id, store_id]))
);
CREATE INDEX blocked_stores_store ON buyer.blocked_stores (store_id, blocker_buyer_id);

CREATE TABLE buyer.restrictions (
    measure_id    UUID        PRIMARY KEY,
    buyer_id      UUID      NOT NULL REFERENCES buyer.buyers (buyer_id),
    restricted_at TIMESTAMPTZ NOT NULL,
    ends_at       TIMESTAMPTZ,
    released_at   TIMESTAMPTZ,
    CONSTRAINT restrictions_ends_check CHECK (ends_at IS NULL OR ends_at > restricted_at),
    CONSTRAINT restrictions_release_check CHECK (released_at IS NULL OR released_at >= restricted_at),
    CONSTRAINT restrictions_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[measure_id, buyer_id]))
);

CREATE INDEX restrictions_unreleased ON buyer.restrictions (buyer_id) WHERE released_at IS NULL;

CREATE TYPE buyer.pub_inactive_buyer AS (buyer_id UUID);

CREATE FUNCTION buyer.pub_inactive_buyers() RETURNS SETOF buyer.pub_inactive_buyer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT b.buyer_id
    FROM buyer.buyers b
    WHERE b.status <> 'ACTIVE';
END;

CREATE TYPE buyer.pub_closed_buyer AS (buyer_id UUID);

CREATE FUNCTION buyer.pub_closed_buyers() RETURNS SETOF buyer.pub_closed_buyer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT b.buyer_id
    FROM buyer.buyers b
    WHERE b.status = 'CLOSED';
END;

CREATE TYPE buyer.pub_erasable_buyer AS (buyer_id UUID);

CREATE FUNCTION buyer.pub_erasable_buyers() RETURNS SETOF buyer.pub_erasable_buyer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT b.buyer_id
    FROM buyer.buyers b
    WHERE b.erasable_at IS NOT NULL;
END;

CREATE TYPE buyer.pub_blocked_buyer AS (blocker_buyer_id UUID, blocked_buyer_id UUID);

CREATE FUNCTION buyer.pub_blocked_buyers() RETURNS SETOF buyer.pub_blocked_buyer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT b.blocker_buyer_id, b.blocked_buyer_id
    FROM buyer.blocked_buyers b;
END;

CREATE TYPE buyer.pub_blocked_store AS (blocker_buyer_id UUID, store_id UUID);

CREATE FUNCTION buyer.pub_blocked_stores() RETURNS SETOF buyer.pub_blocked_store
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT b.blocker_buyer_id, b.store_id
    FROM buyer.blocked_stores b;
END;
