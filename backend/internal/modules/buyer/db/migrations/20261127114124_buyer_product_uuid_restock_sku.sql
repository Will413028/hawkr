DELETE FROM "buyer"."favorites";
DELETE FROM "buyer"."visit_history";
DELETE FROM "buyer"."restock_subscriptions";
ALTER TABLE "buyer"."favorites" DROP COLUMN "product_id", ADD COLUMN "product_id" uuid NOT NULL, ADD PRIMARY KEY ("buyer_id", "product_id");
DROP INDEX "buyer"."restock_product";
ALTER TABLE "buyer"."restock_subscriptions" DROP COLUMN "product_id", ADD COLUMN "product_id" uuid NOT NULL, ADD COLUMN "sku_id" uuid NOT NULL, ADD PRIMARY KEY ("buyer_id", "sku_id");
CREATE INDEX "restock_sku" ON "buyer"."restock_subscriptions" ("sku_id", "buyer_id");
ALTER TABLE "buyer"."visit_history" DROP COLUMN "product_id", ADD COLUMN "product_id" uuid NOT NULL, ADD PRIMARY KEY ("buyer_id", "product_id");
