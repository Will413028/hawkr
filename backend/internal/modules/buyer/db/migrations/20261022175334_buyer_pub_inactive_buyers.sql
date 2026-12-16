CREATE TYPE buyer.pub_inactive_buyer AS (buyer_id BIGINT);

CREATE FUNCTION buyer.pub_inactive_buyers() RETURNS SETOF buyer.pub_inactive_buyer
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT b.buyer_id
    FROM buyer.buyers b
    WHERE b.status <> 'ACTIVE';
END;
