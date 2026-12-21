DROP INDEX "coupon"."vouchers_order_no_key";
ALTER TABLE "coupon"."coupon_vouchers" RENAME COLUMN "order_no" TO "lock_key";
ALTER TABLE "coupon"."coupon_vouchers" DROP CONSTRAINT "vouchers_order_no_check", ADD CONSTRAINT "vouchers_lock_key_check" CHECK ((char_length(lock_key) >= 1) AND (char_length(lock_key) <= 128));
CREATE UNIQUE INDEX "vouchers_lock_key_key" ON "coupon"."coupon_vouchers" ("lock_key") WHERE (lock_key IS NOT NULL);
CREATE TABLE "coupon"."voucher_orders" (
  "lock_key" text NOT NULL,
  "voucher_id" uuid NOT NULL,
  "order_no" text NOT NULL,
  "store_id" bigint NOT NULL,
  "discount_amount" bigint NOT NULL,
  "status" text NOT NULL,
  PRIMARY KEY ("lock_key", "order_no"),
  CONSTRAINT "voucher_orders_voucher_id_fkey" FOREIGN KEY ("voucher_id") REFERENCES "coupon"."coupon_vouchers" ("id") ON UPDATE NO ACTION ON DELETE NO ACTION,
  CONSTRAINT "voucher_orders_discount_check" CHECK (discount_amount >= 0),
  CONSTRAINT "voucher_orders_lock_key_check" CHECK ((char_length(lock_key) >= 1) AND (char_length(lock_key) <= 128)),
  CONSTRAINT "voucher_orders_order_no_check" CHECK ((char_length(order_no) >= 1) AND (char_length(order_no) <= 128)),
  CONSTRAINT "voucher_orders_status_check" CHECK (status = ANY (ARRAY['LOCKED'::text, 'REDEEMED'::text, 'RELEASED'::text])),
  CONSTRAINT "voucher_orders_store_check" CHECK (store_id > 0)
);
CREATE UNIQUE INDEX "voucher_orders_active_order" ON "coupon"."voucher_orders" ("order_no") WHERE (status = ANY (ARRAY['LOCKED'::text, 'REDEEMED'::text]));
CREATE INDEX "voucher_orders_by_voucher" ON "coupon"."voucher_orders" ("voucher_id", "lock_key");
