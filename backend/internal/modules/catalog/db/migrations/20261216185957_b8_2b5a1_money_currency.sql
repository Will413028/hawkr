ALTER TABLE "catalog"."product_collections" ADD COLUMN "currency" text NULL;
UPDATE "catalog"."product_collections" SET "currency" = 'TWD' WHERE "price_min" IS NOT NULL OR "price_max" IS NOT NULL;
ALTER TABLE "catalog"."product_collections" ADD CONSTRAINT "product_collections_currency_check" CHECK (currency = 'TWD'::text), ADD CONSTRAINT "product_collections_currency_price_check" CHECK ((currency IS NOT NULL) = ((price_min IS NOT NULL) OR (price_max IS NOT NULL)));
ALTER TABLE "catalog"."products" ADD COLUMN "currency" text NOT NULL DEFAULT 'TWD', ADD CONSTRAINT "products_currency_check" CHECK (currency = 'TWD'::text), ADD CONSTRAINT "products_id_currency_key" UNIQUE ("id", "currency");
ALTER TABLE "catalog"."products" ALTER COLUMN "currency" DROP DEFAULT;
ALTER TABLE "catalog"."product_skus" ADD COLUMN "currency" text NOT NULL DEFAULT 'TWD', ADD CONSTRAINT "skus_currency_check" CHECK (currency = 'TWD'::text), ADD CONSTRAINT "skus_product_currency_fkey" FOREIGN KEY ("product_id", "currency") REFERENCES "catalog"."products" ("id", "currency") ON UPDATE NO ACTION ON DELETE NO ACTION;
ALTER TABLE "catalog"."product_skus" ALTER COLUMN "currency" DROP DEFAULT;
