NOT EXISTS (SELECT 1 FROM review.content_takedowns AS h WHERE h.review_id = r.id AND h.content_kind = 'REVIEW')
  AND NOT EXISTS (SELECT 1 FROM buyer.pub_inactive_buyers() AS ib WHERE ib.buyer_id = r.buyer_id)
