CREATE SCHEMA contentmatch;

CREATE TABLE contentmatch.pub_review_item (
    kind              TEXT NOT NULL,
    item_id           TEXT NOT NULL,
    match_review_id   UUID NOT NULL,
    bank_entry_id     UUID,
    content_kind      TEXT NOT NULL,
    content_id        UUID NOT NULL,
    owner_account_id  BIGINT NOT NULL,
    pdq_distance      SMALLINT NOT NULL,
    title_jaccard     DOUBLE PRECISION NOT NULL,
    start_at          TIMESTAMPTZ NOT NULL,
    due_at            TIMESTAMPTZ NOT NULL
);

CREATE FUNCTION contentmatch.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF contentmatch.pub_review_item
LANGUAGE sql STABLE
AS $$ SELECT * FROM contentmatch.pub_review_item $$;
