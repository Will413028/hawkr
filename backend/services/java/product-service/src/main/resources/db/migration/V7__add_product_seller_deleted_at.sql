ALTER TABLE product ADD COLUMN IF NOT EXISTS seller_deleted_at TIMESTAMPTZ;

COMMENT ON COLUMN product.seller_deleted_at IS
  '賣家帳號刪除時間戳（seller.deleted 消費後由 stampSellerDeletedByMerchant 寫入）；IS NOT NULL = 賣家已刪除，賣家端不顯示；不影響 public（靠 status）/ order';
