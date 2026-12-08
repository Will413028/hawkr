CREATE TYPE buyer.pub_closed_buyer AS (buyer_id BIGINT);

CREATE FUNCTION buyer.pub_closed_buyers() RETURNS SETOF buyer.pub_closed_buyer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT b.buyer_id
    FROM buyer.buyers b
    WHERE b.status = 'CLOSED';
END;
