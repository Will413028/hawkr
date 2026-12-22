CREATE SCHEMA ordering;

CREATE TABLE ordering.pub_store_customer (
    buyer_id BIGINT NOT NULL,
    net_spent BIGINT NOT NULL,
    order_count BIGINT NOT NULL,
    first_completed_at TIMESTAMPTZ NOT NULL,
    currency TEXT NOT NULL
);

CREATE FUNCTION ordering.pub_store_customers(p_store_id BIGINT) RETURNS SETOF ordering.pub_store_customer
LANGUAGE sql STABLE
AS $$ SELECT * FROM ordering.pub_store_customer $$;
