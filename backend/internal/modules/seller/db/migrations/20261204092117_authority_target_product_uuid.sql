-- Modify "authority_order_targets" table
UPDATE "seller"."authority_order_targets" SET "product_ids" = ARRAY(SELECT x FROM unnest("product_ids") x WHERE x ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$') WHERE cardinality("product_ids") > 0;
ALTER TABLE "seller"."authority_order_targets" ALTER COLUMN "product_ids" DROP DEFAULT, ALTER COLUMN "product_ids" TYPE uuid[] USING "product_ids"::uuid[], ALTER COLUMN "product_ids" SET DEFAULT '{}';
