ALTER TABLE product_sku
    ADD COLUMN restricted_category_codes JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE product_sku
    ADD CONSTRAINT chk_product_sku_restricted_category_codes CHECK (
        jsonb_typeof(restricted_category_codes) = 'array'
        AND jsonb_array_length(restricted_category_codes) = 0
    );

COMMENT ON COLUMN product_sku.restricted_category_codes IS
    '禁運品／品類標記，元素為 RestrictedGoodsCategory 的 Value（66 §5.1.9 ②）。'
    '空陣列 = 未標記任何受限品類。'
    '🔴 值域待 UP-4 定案，在那之前 chk_product_sku_restricted_category_codes 只允許空陣列 '
    '——「沒有碼表」必須等於「寫不進去」，不是「什麼都寫得進去」。'
    'UP-4 定案時：同一個 V{N+1} 內建碼表並把該 CHECK 置換成逐值列舉（只 DROP 不 ADD = 拆掉守門），'
    '寫入路徑同時走 CodeMetaValidator。';
