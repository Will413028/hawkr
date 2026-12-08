ALTER TABLE hashtag
    ADD CONSTRAINT chk_hashtag_product_count_nonneg CHECK (product_count >= 0);

ALTER TABLE product
    ADD CONSTRAINT chk_product_sales_count_nonneg CHECK (sales_count >= 0);
