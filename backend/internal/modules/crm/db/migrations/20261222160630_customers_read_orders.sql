ALTER TABLE "crm"."customers" DROP CONSTRAINT "customers_currency_check", DROP CONSTRAINT "customers_order_count_check", DROP CONSTRAINT "customers_total_spent_check", DROP COLUMN "total_spent", DROP COLUMN "order_count", DROP COLUMN "first_order_at", DROP COLUMN "currency";
DROP TABLE "crm"."ledger";
DROP TABLE "crm"."order_nets";
