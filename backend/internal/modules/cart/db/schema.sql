CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA cart;

CREATE TABLE cart.cart_lines (
    buyer_id bigint NOT NULL,
    sku_id uuid NOT NULL,
    quantity integer NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT cart_lines_pkey PRIMARY KEY (buyer_id, sku_id),
    CONSTRAINT cart_lines_buyer_id_check CHECK (buyer_id > 0),
    CONSTRAINT cart_lines_quantity_check CHECK (quantity BETWEEN 1 AND 99),
    CONSTRAINT cart_lines_updated_after_created CHECK (updated_at >= created_at)
);

CREATE INDEX cart_lines_buyer_updated_idx ON cart.cart_lines (buyer_id, updated_at);
