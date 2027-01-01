CREATE SCHEMA IF NOT EXISTS public;

CREATE SCHEMA cart;

CREATE TABLE cart.carts (
    buyer_id uuid NOT NULL,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT carts_pkey PRIMARY KEY (buyer_id),
    CONSTRAINT carts_updated_after_created CHECK (updated_at >= created_at),
    CONSTRAINT carts_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[buyer_id]))
);

CREATE TABLE cart.cart_lines (
    buyer_id uuid NOT NULL,
    sku_id uuid NOT NULL,
    quantity integer NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT cart_lines_pkey PRIMARY KEY (buyer_id, sku_id),
    CONSTRAINT cart_lines_buyer_fkey FOREIGN KEY (buyer_id) REFERENCES cart.carts (buyer_id) ON DELETE CASCADE,
    CONSTRAINT cart_lines_quantity_check CHECK (quantity BETWEEN 1 AND 99),
    CONSTRAINT cart_lines_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[buyer_id, sku_id]))
);

CREATE TABLE cart.cart_shipping_selections (
    buyer_id   uuid      NOT NULL,
    store_id   uuid      NOT NULL,
    option_id  uuid,
    updated_at timestamptz NOT NULL,
    CONSTRAINT cart_shipping_selections_pkey PRIMARY KEY (buyer_id, store_id),
    CONSTRAINT cart_shipping_selections_buyer_fkey FOREIGN KEY (buyer_id) REFERENCES cart.carts (buyer_id) ON DELETE CASCADE,
    CONSTRAINT cart_shipping_selections_ids_present CHECK ('00000000-0000-0000-0000-000000000000' <> ALL (ARRAY[buyer_id, store_id]))
);
