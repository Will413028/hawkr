
CREATE SCHEMA moderation;

CREATE TABLE moderation.pub_review_item (
    kind               TEXT NOT NULL,
    item_id            TEXT NOT NULL,
    report_id          UUID,
    case_id            UUID,
    inquiry_id         UUID,
    authority_order_id UUID,
    target_position    SMALLINT,
    account_id         BIGINT,
    measure_id         UUID,
    request_id         UUID,
    match_review_id    UUID,
    store_id           BIGINT,
    start_at           TIMESTAMPTZ NOT NULL,
    due_at             TIMESTAMPTZ NOT NULL
);

CREATE FUNCTION moderation.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF moderation.pub_review_item
LANGUAGE sql STABLE
AS $$ SELECT * FROM moderation.pub_review_item $$;

CREATE TABLE moderation.pub_pending_linked_account (
    measure_id UUID NOT NULL,
    account_id BIGINT NOT NULL,
    start_at   TIMESTAMPTZ NOT NULL,
    due_at     TIMESTAMPTZ NOT NULL
);

CREATE FUNCTION moderation.pub_pending_linked_accounts(source_measure_id UUID, hit_account_id BIGINT, hit_restricted BOOLEAN, hit_first_at TIMESTAMPTZ)
RETURNS SETOF moderation.pub_pending_linked_account
LANGUAGE sql STABLE
AS $$ SELECT * FROM moderation.pub_pending_linked_account $$;
