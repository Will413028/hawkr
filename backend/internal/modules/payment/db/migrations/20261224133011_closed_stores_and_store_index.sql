DROP INDEX "payment"."payment_orders_store_released";
CREATE INDEX "payment_orders_store" ON "payment"."payment_orders" ("store_id");
CREATE TABLE "payment"."closed_stores" (
  "store_id" bigint NOT NULL,
  "closed_at" timestamptz NOT NULL,
  PRIMARY KEY ("store_id"),
  CONSTRAINT "closed_stores_store_check" CHECK (store_id > 0)
);
