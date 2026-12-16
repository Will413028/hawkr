CREATE TYPE seller.pub_retired_store AS (store_id BIGINT);

CREATE FUNCTION seller.pub_retired_stores() RETURNS SETOF seller.pub_retired_store
LANGUAGE sql STABLE
BEGIN ATOMIC
    SELECT s.store_id
    FROM seller.stores s
    WHERE s.retired_at IS NOT NULL;
END;
