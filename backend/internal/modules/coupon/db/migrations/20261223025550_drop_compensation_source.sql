DELETE FROM "coupon"."voucher_orders" WHERE "voucher_id" IN (SELECT "id" FROM "coupon"."coupon_vouchers" WHERE "origin" = 'COMPENSATION' OR "campaign_id" IN (SELECT "id" FROM "coupon"."coupon_campaigns" WHERE "target_type" = 'COMPENSATION'));
DELETE FROM "coupon"."coupon_redemption_logs" WHERE "campaign_id" IN (SELECT "id" FROM "coupon"."coupon_campaigns" WHERE "target_type" = 'COMPENSATION');
DELETE FROM "coupon"."coupon_vouchers" WHERE "origin" = 'COMPENSATION' OR "campaign_id" IN (SELECT "id" FROM "coupon"."coupon_campaigns" WHERE "target_type" = 'COMPENSATION');
DELETE FROM "coupon"."coupon_target_accounts" WHERE "campaign_id" IN (SELECT "id" FROM "coupon"."coupon_campaigns" WHERE "target_type" = 'COMPENSATION');
DELETE FROM "coupon"."coupon_campaigns" WHERE "target_type" = 'COMPENSATION';
DROP INDEX "coupon"."campaigns_admin_list";
ALTER TABLE "coupon"."coupon_campaigns" DROP CONSTRAINT "campaigns_source_check", DROP CONSTRAINT "campaigns_store_scope_check", ADD CONSTRAINT "campaigns_store_scope_check" CHECK ((target_type <> 'MEMBER'::text) OR (store_id IS NOT NULL)), DROP CONSTRAINT "campaigns_target_type_check", ADD CONSTRAINT "campaigns_target_type_check" CHECK (target_type = ANY (ARRAY['ALL'::text, 'MEMBER'::text, 'DESIGNATED'::text])), DROP COLUMN "source_type", DROP COLUMN "source_id";
CREATE INDEX "campaigns_admin_list" ON "coupon"."coupon_campaigns" ("created_at" DESC, "id" DESC);
ALTER TABLE "coupon"."coupon_vouchers" DROP CONSTRAINT "vouchers_source_check", DROP CONSTRAINT "vouchers_origin_check", ADD CONSTRAINT "vouchers_origin_check" CHECK (origin = ANY (ARRAY['CLAIM'::text, 'GRANT'::text])), DROP COLUMN "source_type", DROP COLUMN "source_id";
