ALTER TABLE "coupon"."coupon_campaigns" DROP CONSTRAINT "campaigns_source_check", DROP COLUMN "source_type", DROP COLUMN "source_id";
ALTER TABLE "coupon"."coupon_vouchers" DROP CONSTRAINT "vouchers_source_check", DROP COLUMN "source_type", DROP COLUMN "source_id";
