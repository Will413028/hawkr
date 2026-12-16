ALTER TABLE orders RENAME COLUMN shipment_photo_urls TO shipment_photo_keys;
ALTER TABLE orders RENAME COLUMN receipt_photo_urls TO receipt_photo_keys;

UPDATE orders
SET review = (review - 'imageUrls') || jsonb_build_object('imageKeys', review -> 'imageUrls')
WHERE review IS NOT NULL AND review ? 'imageUrls';
