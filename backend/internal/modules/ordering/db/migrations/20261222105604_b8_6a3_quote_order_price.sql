ALTER TABLE "ordering"."order_items" ADD CONSTRAINT "order_items_sku_price_check" CHECK ((sku_id IS NULL) = (unit_price IS NULL)), ALTER COLUMN "unit_price" DROP NOT NULL;
