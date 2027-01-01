
CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA review;

CREATE TABLE review.reviews (
    id             UUID        PRIMARY KEY,
    order_no       TEXT        NOT NULL,
    order_item_id  UUID        NOT NULL,
    buyer_id       UUID      NOT NULL,
    store_id       UUID      NOT NULL,
    product_id     UUID        NOT NULL,
    rating         SMALLINT    NOT NULL,
    content        TEXT,
    sku_name       TEXT        NOT NULL,
    price          BIGINT      NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL,
    reply_content  TEXT,
    replied_at     TIMESTAMPTZ,
    currency       TEXT        NOT NULL,
    CONSTRAINT reviews_order_item_key UNIQUE (order_item_id),
    CONSTRAINT reviews_order_no_check CHECK (char_length(order_no) BETWEEN 1 AND 64),
    CONSTRAINT reviews_rating_check CHECK (rating BETWEEN 1 AND 5),
    CONSTRAINT reviews_content_check CHECK (content IS NULL OR (char_length(content) >= 1 AND char_length(content) <= 1000 AND content !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$')),
    CONSTRAINT reviews_sku_name_check CHECK (char_length(sku_name) <= 255),
    CONSTRAINT reviews_price_check CHECK (price >= 0),
    CONSTRAINT reviews_currency_check CHECK (currency IN ('TWD')),
    CONSTRAINT reviews_reply_content_check CHECK (reply_content IS NULL OR (char_length(reply_content) >= 1 AND char_length(reply_content) <= 1000 AND reply_content !~ '^[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]|[\u0009\u000a\u000b\u000c\u000d\u0020\u0085\u00a0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000]$')),
    CONSTRAINT reviews_reply_pair_check CHECK ((reply_content IS NULL) = (replied_at IS NULL)),
    CONSTRAINT reviews_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, order_item_id, buyer_id, store_id, product_id]))
);
CREATE INDEX reviews_product ON review.reviews (product_id, created_at DESC, id DESC);
CREATE INDEX reviews_store ON review.reviews (store_id, created_at DESC, id DESC);
CREATE INDEX reviews_buyer ON review.reviews (buyer_id, created_at DESC, id DESC);

CREATE TABLE review.review_images (
    review_id  UUID     NOT NULL REFERENCES review.reviews (id) ON DELETE CASCADE,
    position   SMALLINT NOT NULL,
    asset_id   UUID     NOT NULL,
    object_key TEXT     NOT NULL,
    public_withdrawn BOOLEAN NOT NULL DEFAULT FALSE,
    PRIMARY KEY (review_id, position),
    CONSTRAINT review_images_asset_key UNIQUE (review_id, asset_id),
    CONSTRAINT review_images_position_check CHECK (position BETWEEN 0 AND 3),
    CONSTRAINT review_images_key_check CHECK (object_key <> ''),
    CONSTRAINT review_images_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[review_id, asset_id]))
);

CREATE TABLE review.rating_recompute_queue (
    product_id    UUID        PRIMARY KEY,
    seq           BIGINT      NOT NULL DEFAULT 1,
    due_at        TIMESTAMPTZ NOT NULL,
    claimed_until TIMESTAMPTZ,
    attempts      INTEGER     NOT NULL DEFAULT 0,
    last_error    TEXT,
    failed_at     TIMESTAMPTZ,
    priority      SMALLINT    NOT NULL DEFAULT 0,
    claim_token   UUID,
    CONSTRAINT rating_recompute_queue_priority_check CHECK (priority IN (0, 1)),
    CONSTRAINT rating_recompute_queue_seq_check CHECK (seq >= 1),
    CONSTRAINT rating_recompute_queue_attempts_check CHECK (attempts >= 0),
    CONSTRAINT rating_recompute_queue_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[product_id]))
);
CREATE INDEX rating_recompute_queue_due ON review.rating_recompute_queue (priority, due_at) WHERE failed_at IS NULL;

CREATE TABLE review.evidence_snapshots (
    id              UUID        PRIMARY KEY,
    capture_id      UUID        NOT NULL,
    content_kind    TEXT        NOT NULL,
    content_id      UUID        NOT NULL,
    store_id        UUID      NOT NULL,
    author_kind     TEXT        NOT NULL,
    author_id       UUID      NOT NULL,
    captured_at     TIMESTAMPTZ NOT NULL,
    content         JSONB       NOT NULL,
    content_sha256  BYTEA       NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL,
    CONSTRAINT evidence_snapshots_kind_check CHECK (content_kind IN ('REVIEW', 'REVIEW_REPLY')),
    CONSTRAINT evidence_snapshots_author_check CHECK (author_kind IN ('BUYER', 'STORE')),
    CONSTRAINT evidence_snapshots_content_check CHECK (jsonb_typeof(content) = 'object'),
    CONSTRAINT evidence_snapshots_content_sha256_check CHECK (octet_length(content_sha256) = 32),
    UNIQUE (capture_id, content_kind, content_id, content_sha256),
    CONSTRAINT evidence_snapshots_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[id, capture_id, content_id, store_id, author_id]))
);

CREATE INDEX evidence_snapshots_author ON review.evidence_snapshots (author_kind, author_id);

CREATE TABLE review.content_takedowns (
    measure_id UUID NOT NULL,
    review_id UUID NOT NULL REFERENCES review.reviews (id) ON DELETE CASCADE,
    content_kind TEXT NOT NULL,
    CONSTRAINT content_takedowns_kind_check CHECK (content_kind IN ('REVIEW', 'REVIEW_REPLY')),
    CONSTRAINT content_takedowns_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[measure_id, review_id]))
);
CREATE UNIQUE INDEX content_takedowns_measure_review ON review.content_takedowns (measure_id, review_id, content_kind);
CREATE UNIQUE INDEX content_takedowns_review ON review.content_takedowns (review_id, content_kind);
