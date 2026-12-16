DROP INDEX "buyer"."subscriptions_store";
CREATE INDEX "subscriptions_store" ON "buyer"."seller_subscriptions" ("store_id", "buyer_id");
