ALTER TABLE hashtag DROP CONSTRAINT IF EXISTS chk_hashtag_product_count_nonneg;
DROP INDEX IF EXISTS idx_hashtag_popular;
ALTER TABLE hashtag DROP COLUMN product_count;
