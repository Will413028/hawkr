CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TABLE IF NOT EXISTS cart_items (
    id              BIGINT          PRIMARY KEY,
    account_id      BIGINT,
    guest_id        VARCHAR(64),
    seller_account_id BIGINT        NOT NULL,
    sku_id          BIGINT          NOT NULL,
    quantity        INT             NOT NULL,
    added_unit_price BIGINT         NOT NULL,
    added_list_price BIGINT         NOT NULL,
    max_limit_snapshot INT          NOT NULL,
    sku_name_snapshot VARCHAR(255)  NOT NULL,
    product_id      BIGINT          NOT NULL DEFAULT 0,
    spec_name_snapshot VARCHAR(255) NOT NULL DEFAULT '',
    image_object_key VARCHAR(512)   NOT NULL DEFAULT '',
    status          VARCHAR(4)      NOT NULL DEFAULT '0',
    checkout_id     VARCHAR(64),
    lock_expire_time TIMESTAMPTZ,
    created_at      TIMESTAMPTZ     NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ     NOT NULL DEFAULT NOW(),

    CONSTRAINT chk_quantity_positive CHECK (quantity > 0),

    CONSTRAINT chk_status_valid CHECK (status IN ('0', '1')),

    CONSTRAINT chk_owner_xor CHECK (
        (account_id IS NOT NULL AND guest_id IS NULL) OR
        (account_id IS NULL AND guest_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_cart_account_sku
    ON cart_items (account_id, sku_id) WHERE account_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uk_cart_guest_sku
    ON cart_items (guest_id, sku_id) WHERE guest_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_cart_checkout_id
    ON cart_items (checkout_id) WHERE checkout_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_cart_lock_expire
    ON cart_items (lock_expire_time) WHERE status = '1' AND lock_expire_time IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_cart_guest_updated
    ON cart_items (updated_at) WHERE guest_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_cart_account_seller
    ON cart_items (account_id, seller_account_id) WHERE account_id IS NOT NULL;

DROP TRIGGER IF EXISTS update_cart_items_updated_at ON cart_items;
CREATE TRIGGER update_cart_items_updated_at
    BEFORE UPDATE ON cart_items
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

COMMENT ON TABLE cart_items IS '購物車明細表 - 設計書 §3.1';
COMMENT ON COLUMN cart_items.added_unit_price IS '加入時實際成交單價快照（新台幣元，無特價=list_price，有特價=當時 sale_price）';
COMMENT ON COLUMN cart_items.added_list_price IS '加入時原價快照（新台幣元，永遠 = SKU.price，前端 strike-through 顯示用）';
COMMENT ON COLUMN cart_items.max_limit_snapshot IS '加入時限購上限快照（= product_spec.stock_qty）';
COMMENT ON COLUMN cart_items.status IS '0=NORMAL（可編輯）, 1=LOCKED（結帳鎖定中）';
