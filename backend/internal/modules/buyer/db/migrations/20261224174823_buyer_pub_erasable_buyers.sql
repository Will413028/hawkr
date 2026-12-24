CREATE TYPE buyer.pub_erasable_buyer AS (buyer_id BIGINT);

CREATE FUNCTION buyer.pub_erasable_buyers() RETURNS SETOF buyer.pub_erasable_buyer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT b.buyer_id
    FROM buyer.buyers b
    WHERE b.erasable_at IS NOT NULL;
END;
