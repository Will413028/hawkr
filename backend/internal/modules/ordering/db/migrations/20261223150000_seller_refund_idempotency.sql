ALTER TABLE "ordering"."seller_refunds" DROP COLUMN "request_id";
CREATE INDEX "seller_refunds_order" ON "ordering"."seller_refunds" ("order_id", "created_at", "id");
