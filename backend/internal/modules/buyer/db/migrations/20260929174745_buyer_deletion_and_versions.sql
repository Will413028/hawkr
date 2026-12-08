ALTER TABLE "buyer"."buyers" ADD COLUMN "version" bigint NOT NULL DEFAULT 1;
ALTER TABLE "buyer"."membership_plans" ALTER COLUMN "monthly_price_twd" TYPE bigint, ADD COLUMN "version" bigint NOT NULL DEFAULT 1;
ALTER TABLE "buyer"."shipping_addresses" ADD COLUMN "version" bigint NOT NULL DEFAULT 1;
DROP TABLE "buyer"."deletion_audits";
