ALTER TABLE "ordering"."orders" ADD COLUMN "recipient_hidden_at" timestamptz NULL;
CREATE INDEX "orders_deactivated_buyer" ON "ordering"."orders" ("id") WHERE ((buyer_deleted_at IS NOT NULL) AND (personal_data_cleared_at IS NULL) AND (status = ANY (ARRAY['COMPLETED'::text, 'CANCELLED'::text])));
