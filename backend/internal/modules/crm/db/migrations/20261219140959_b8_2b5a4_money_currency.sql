ALTER TABLE "crm"."customers" ADD CONSTRAINT "customers_currency_check" CHECK (currency = 'TWD'::text), ADD COLUMN "currency" text NOT NULL;
