
CREATE SCHEMA seller;

CREATE TABLE seller.pub_exposable_store (
    store_id BIGINT NOT NULL
);

CREATE FUNCTION seller.pub_exposable_stores(at TIMESTAMPTZ) RETURNS SETOF seller.pub_exposable_store
LANGUAGE sql STABLE
AS $$ SELECT * FROM seller.pub_exposable_store $$;

CREATE TABLE seller.pub_review_item (
    kind TEXT NOT NULL,
    item_id TEXT NOT NULL,
    report_id UUID,
    case_id UUID,
    inquiry_id UUID,
    authority_order_id UUID,
    target_position SMALLINT,
    account_id BIGINT,
    measure_id UUID,
    request_id UUID,
    kyc_application_id UUID,
    match_review_id UUID,
    store_id BIGINT,
    store_name TEXT,
    start_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ NOT NULL
);

CREATE FUNCTION seller.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF seller.pub_review_item
LANGUAGE sql STABLE
AS $$ SELECT * FROM seller.pub_review_item $$;

CREATE TABLE seller.pub_retired_store (
    store_id BIGINT NOT NULL
);

CREATE FUNCTION seller.pub_retired_stores() RETURNS SETOF seller.pub_retired_store
LANGUAGE sql STABLE
AS $$ SELECT * FROM seller.pub_retired_store $$;

CREATE TABLE seller.pub_store_standing (
    store_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    store_name TEXT,
    closed BOOLEAN NOT NULL,
    pii_purged_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE FUNCTION seller.pub_store_standings() RETURNS SETOF seller.pub_store_standing
LANGUAGE sql STABLE
AS $$ SELECT * FROM seller.pub_store_standing $$;

CREATE TABLE seller.pub_bank_account_hit (
    source_id UUID NOT NULL,
    account_id BIGINT NOT NULL,
    first_hit_at TIMESTAMPTZ NOT NULL,
    store_id BIGINT NOT NULL,
    restricted BOOLEAN NOT NULL
);

CREATE FUNCTION seller.pub_bank_account_hits(at TIMESTAMPTZ) RETURNS SETOF seller.pub_bank_account_hit
LANGUAGE sql STABLE
AS $$ SELECT * FROM seller.pub_bank_account_hit $$;
