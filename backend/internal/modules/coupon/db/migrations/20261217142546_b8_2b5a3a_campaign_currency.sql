ALTER TABLE "coupon"."coupon_campaigns" ADD COLUMN "currency" text NOT NULL DEFAULT 'TWD', ADD CONSTRAINT "campaigns_currency_check" CHECK (currency = 'TWD'::text);
ALTER TABLE "coupon"."coupon_campaigns" ALTER COLUMN "currency" DROP DEFAULT;
