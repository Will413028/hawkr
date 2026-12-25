CREATE TABLE "payment"."earnings_mismatches" (
  "payment_order_id" uuid NOT NULL,
  "recorded" bigint NOT NULL,
  "expected" bigint NOT NULL,
  "found_at" timestamptz NOT NULL,
  PRIMARY KEY ("payment_order_id"),
  CONSTRAINT "earnings_mismatches_payment_order_id_fkey" FOREIGN KEY ("payment_order_id") REFERENCES "payment"."payment_orders" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "earnings_mismatches_differ_check" CHECK (recorded <> expected)
);
