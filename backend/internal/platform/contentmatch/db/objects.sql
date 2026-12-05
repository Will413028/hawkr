CREATE TYPE contentmatch.pub_review_item AS (
    kind TEXT,
    item_id TEXT,
    match_review_id UUID,
    bank_entry_id UUID,
    content_kind TEXT,
    content_id UUID,
    owner_account_id BIGINT,
    pdq_distance SMALLINT,
    title_jaccard DOUBLE PRECISION,
    start_at TIMESTAMPTZ,
    due_at TIMESTAMPTZ
);

CREATE FUNCTION contentmatch.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF contentmatch.pub_review_item
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT 'CONTENT_MATCH'::text,
           r.match_review_id::text,
           r.match_review_id,
           r.bank_entry_id,
           r.content_kind,
           r.content_id,
           r.owner_account_id,
           r.pdq_distance,
           r.title_jaccard,
           r.created_at,
           r.due_at
    FROM contentmatch.match_reviews r
    WHERE r.status = 'OPEN' AND r.created_at <= at;
END;
