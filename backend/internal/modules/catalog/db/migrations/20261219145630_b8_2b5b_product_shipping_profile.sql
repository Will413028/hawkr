ALTER TABLE "catalog"."products" ADD CONSTRAINT "products_shipping_profile_check" CHECK ((shipping_profile_id IS NULL) OR (shipping_profile_id > 0)), ADD COLUMN "shipping_profile_id" bigint NULL;
CREATE INDEX "products_shipping_profile_idx" ON "catalog"."products" ("store_id", "shipping_profile_id") WHERE (shipping_profile_id IS NOT NULL);
