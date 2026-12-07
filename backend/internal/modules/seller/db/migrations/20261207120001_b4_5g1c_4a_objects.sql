CREATE TYPE seller.pub_open_match_review AS (review_id UUID, content_kind TEXT, content_id UUID);

CREATE FUNCTION seller.pub_open_match_reviews() RETURNS SETOF seller.pub_open_match_review
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT r.id, r.content_kind, r.content_id
    FROM seller.match_reviews r
    WHERE r.status = 'OPEN';
END;
