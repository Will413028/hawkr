CREATE INDEX "buyer_quote_acceptances_uncleared" ON "procurement"."buyer_quote_acceptances" ("id") WHERE (order_data_cleared_at IS NULL);
