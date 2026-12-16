ALTER TABLE order_items DROP COLUMN IF EXISTS review;

ALTER TABLE orders ADD COLUMN review JSONB;

COMMENT ON COLUMN orders.review IS '訂單評論快照 {rating, content, imageUrls, createdAt}（NULL=未評論）。取該訂單最近一筆商品評論，來源 review.created MQ 事件，凍結快照';
