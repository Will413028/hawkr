ALTER TABLE "catalog"."restock_queue" ADD CONSTRAINT "restock_queue_seq_check" CHECK (seq >= 1), DROP COLUMN "requested_at", ADD COLUMN "seq" bigint NOT NULL DEFAULT 1, ADD COLUMN "claim_token" uuid NULL;
DROP TABLE "catalog"."restock_purge_queue";
