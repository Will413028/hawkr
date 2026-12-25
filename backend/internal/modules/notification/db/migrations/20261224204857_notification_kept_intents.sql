ALTER TABLE "notification"."intents" ADD CONSTRAINT "intents_kept_account_check" CHECK (kept_account_id > 0), ADD CONSTRAINT "intents_kept_store_check" CHECK (kept_store_id > 0), ADD COLUMN "kept_account_id" bigint NULL, ADD COLUMN "kept_store_id" bigint NULL;
CREATE INDEX "intents_kept_account" ON "notification"."intents" ("kept_account_id", "id") WHERE (kept_account_id IS NOT NULL);
