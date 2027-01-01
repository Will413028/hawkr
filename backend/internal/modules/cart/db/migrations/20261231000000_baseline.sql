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

CREATE TABLE cart.cart_lines (
    buyer_id bigint NOT NULL,
    sku_id uuid NOT NULL,
    quantity integer NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT cart_lines_pkey PRIMARY KEY (buyer_id, sku_id),
    CONSTRAINT cart_lines_buyer_fkey FOREIGN KEY (buyer_id) REFERENCES cart.carts (buyer_id) ON DELETE CASCADE,
    CONSTRAINT cart_lines_quantity_check CHECK (quantity BETWEEN 1 AND 99)
);

CREATE TABLE cart.cart_shipping_selections (
    buyer_id   bigint      NOT NULL,
    store_id   bigint      NOT NULL,
    option_id  bigint,
    updated_at timestamptz NOT NULL,
    CONSTRAINT cart_shipping_selections_pkey PRIMARY KEY (buyer_id, store_id),
    CONSTRAINT cart_shipping_selections_buyer_fkey FOREIGN KEY (buyer_id) REFERENCES cart.carts (buyer_id) ON DELETE CASCADE,
    CONSTRAINT cart_shipping_selections_store_check CHECK (store_id > 0),
    CONSTRAINT cart_shipping_selections_option_check CHECK (option_id IS NULL OR option_id > 0)
);
