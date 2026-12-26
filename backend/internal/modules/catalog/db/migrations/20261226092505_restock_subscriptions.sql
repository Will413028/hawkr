CREATE TABLE "catalog"."restock_subscriptions" (
  "buyer_id" bigint NOT NULL,
  "sku_id" uuid NOT NULL,
  "product_id" uuid NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("buyer_id", "sku_id"),
  CONSTRAINT "restock_subscriptions_sku_id_fkey" FOREIGN KEY ("sku_id") REFERENCES "catalog"."product_skus" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION
);
CREATE INDEX "restock_subscriptions_sku" ON "catalog"."restock_subscriptions" ("sku_id", "buyer_id");
