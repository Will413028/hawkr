ALTER TABLE product
    ADD COLUMN IF NOT EXISTS review_count BIGINT NOT NULL DEFAULT 0;

ALTER TABLE product
    ADD CONSTRAINT chk_product_review_count_nonneg CHECK (review_count >= 0);

COMMENT ON COLUMN product.review_count IS
    '評論數反正規化（02 §5.14a，#1156）；ReviewStatsConsumer 消費 review.created / review.hidden 以 review-service 權威重算值 full-recompute 覆寫；業務寫入路徑禁止手動 set';
