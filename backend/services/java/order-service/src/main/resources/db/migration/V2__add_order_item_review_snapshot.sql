ALTER TABLE order_items
    ADD COLUMN review JSONB;

COMMENT ON COLUMN order_items.review IS '該品項評論快照 {rating, content, imageUrls, createdAt}（NULL=未評論）。來源 review.created MQ 事件，評論不可改/刪 → 凍結快照';
