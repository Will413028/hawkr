CREATE INDEX "campaigns_by_end_at" ON "coupon"."coupon_campaigns" ("end_at");
CREATE TABLE "coupon"."voucher_expiry_reminders" (
  "voucher_id" uuid NOT NULL,
  "reminded_at" timestamptz NOT NULL,
  PRIMARY KEY ("voucher_id")
);
