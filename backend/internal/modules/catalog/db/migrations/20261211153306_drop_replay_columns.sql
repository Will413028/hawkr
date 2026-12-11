ALTER TABLE "catalog"."products" DROP CONSTRAINT "products_request_check", DROP COLUMN "request_id", DROP COLUMN "request_hash";
DROP INDEX "catalog"."stock_operations_store_key";
ALTER TABLE "catalog"."stock_operations" DROP CONSTRAINT "stock_operations_hash_check", DROP CONSTRAINT "stock_operations_key_check", ALTER COLUMN "idempotency_key" DROP NOT NULL, DROP COLUMN "request_hash";
UPDATE "catalog"."stock_operations" SET "idempotency_key" = NULL WHERE "kind" IN ('ADJUST', 'SET');
ALTER TABLE "catalog"."stock_operations" ADD CONSTRAINT "stock_operations_key_check" CHECK (((kind = ANY (ARRAY['DEDUCT'::text, 'RESTORE'::text])) = (idempotency_key IS NOT NULL)) AND ((idempotency_key IS NULL) OR ((char_length(idempotency_key) >= 1) AND (char_length(idempotency_key) <= 200))));
