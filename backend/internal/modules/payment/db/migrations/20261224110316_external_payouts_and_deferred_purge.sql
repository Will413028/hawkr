ALTER TABLE "payment"."accounts" ADD CONSTRAINT "accounts_purge_deferred_check" CHECK ((purge_deferred_at IS NULL) OR (purge_pending_at IS NULL)), ADD COLUMN "purge_deferred_at" timestamptz NULL;
CREATE INDEX "accounts_purge_deferred" ON "payment"."accounts" ("store_id") WHERE (purge_deferred_at IS NOT NULL);
CREATE TABLE "payment"."external_payouts" (
  "id" uuid NOT NULL,
  "payment_order_id" uuid NOT NULL,
  "amount" bigint NOT NULL,
  "currency" text NOT NULL,
  "transferred_on" date NOT NULL,
  "reference" text NOT NULL,
  "admin_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "external_payouts_order_fk" FOREIGN KEY ("payment_order_id", "currency") REFERENCES "payment"."payment_orders" ("id", "settlement_currency") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "external_payouts_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "external_payouts_amount_check" CHECK (amount > 0),
  CONSTRAINT "external_payouts_reference_check" CHECK ((char_length(reference) >= 1) AND (char_length(reference) <= 255))
);
CREATE INDEX "external_payouts_order" ON "payment"."external_payouts" ("payment_order_id");
