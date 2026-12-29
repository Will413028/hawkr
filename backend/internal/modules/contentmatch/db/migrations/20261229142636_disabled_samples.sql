ALTER TABLE "contentmatch"."bank_entries" ADD CONSTRAINT "bank_entries_disabled_check" CHECK ((disabled_at IS NULL) = (disabled_by_correction_id IS NULL)), ADD COLUMN "disabled_at" timestamptz NULL, ADD COLUMN "disabled_by_correction_id" uuid NULL;
CREATE INDEX "bank_entries_disabled_by" ON "contentmatch"."bank_entries" ("disabled_by_correction_id") WHERE (disabled_by_correction_id IS NOT NULL);
ALTER TABLE "contentmatch"."match_events" ADD CONSTRAINT "match_events_entry_hash_check" CHECK (octet_length(entry_pdq_hash) = 32), ADD COLUMN "entry_pdq_hash" bytea NOT NULL DEFAULT decode(repeat('00', 32), 'hex');
ALTER TABLE "contentmatch"."match_events" ALTER COLUMN "entry_pdq_hash" DROP DEFAULT;
CREATE INDEX "match_events_bank_entry" ON "contentmatch"."match_events" ("bank_entry_id", "content_kind", "content_id");
CREATE TABLE "contentmatch"."image_clearances" (
  "id" uuid NOT NULL,
  "pdq_hash" bytea NOT NULL,
  "account_ids" bigint[] NOT NULL,
  "admin_id" bigint NOT NULL,
  "created_at" timestamptz NOT NULL,
  "withdrawn_at" timestamptz NULL,
  "withdrawn_by_admin_id" bigint NULL,
  PRIMARY KEY ("id"),
  CONSTRAINT "image_clearances_accounts_check" CHECK ((cardinality(account_ids) > 0) AND (array_position(account_ids, NULL::bigint) IS NULL)),
  CONSTRAINT "image_clearances_admin_check" CHECK (admin_id > 0),
  CONSTRAINT "image_clearances_pdq_hash_check" CHECK (octet_length(pdq_hash) = 32),
  CONSTRAINT "image_clearances_withdrawal_check" CHECK ((withdrawn_at IS NULL) = (withdrawn_by_admin_id IS NULL))
);
CREATE INDEX "image_clearances_accounts" ON "contentmatch"."image_clearances" USING GIN ("account_ids") WHERE (withdrawn_at IS NULL);
