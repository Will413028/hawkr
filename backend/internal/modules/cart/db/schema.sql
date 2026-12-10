CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA cart;

CREATE TABLE cart.carts (
    buyer_id bigint NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT carts_pkey PRIMARY KEY (buyer_id),
    CONSTRAINT carts_buyer_id_check CHECK (buyer_id > 0),
    CONSTRAINT carts_updated_after_created CHECK (updated_at >= created_at)
);

CREATE INDEX carts_updated_at_idx ON cart.carts (updated_at);

CREATE TABLE cart.cart_lines (
    buyer_id bigint NOT NULL,
    sku_id uuid NOT NULL,
    quantity integer NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT cart_lines_pkey PRIMARY KEY (buyer_id, sku_id),
    CONSTRAINT cart_lines_buyer_fkey FOREIGN KEY (buyer_id) REFERENCES cart.carts (buyer_id) ON DELETE CASCADE,
    CONSTRAINT cart_lines_quantity_check CHECK (quantity BETWEEN 1 AND 99)
);
