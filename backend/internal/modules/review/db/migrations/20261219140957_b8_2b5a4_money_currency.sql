ALTER TABLE "review"."reviews" ADD CONSTRAINT "reviews_currency_check" CHECK (currency = 'TWD'::text), ADD COLUMN "currency" text NOT NULL;
