DELETE FROM "idempotency"."store_requests" WHERE "outcome" = 'ERROR';
ALTER TABLE "idempotency"."store_requests" ADD CONSTRAINT "store_requests_error_kind_check" CHECK (((outcome = 'ERROR'::text) = (error_kind IS NOT NULL)) AND ((outcome = 'ERROR'::text) OR (error_reason IS NULL))), ADD COLUMN "error_kind" text NULL, ADD COLUMN "error_reason" text NULL;
