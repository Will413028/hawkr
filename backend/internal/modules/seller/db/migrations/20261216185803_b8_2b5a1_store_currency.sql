ALTER TABLE "seller"."stores" ADD COLUMN "currency" text NOT NULL DEFAULT 'TWD', ADD CONSTRAINT "stores_currency_check" CHECK (currency = 'TWD'::text);
ALTER TABLE "seller"."stores" ALTER COLUMN "currency" DROP DEFAULT;
