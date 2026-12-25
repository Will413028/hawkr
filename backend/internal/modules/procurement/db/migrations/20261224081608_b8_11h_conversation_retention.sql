CREATE INDEX "conversations_expiry" ON "procurement"."conversations" ("updated_at", "id") WHERE (deleted_at IS NULL);
CREATE TABLE "procurement"."deleted_run_keys" (
  "buyer_id" bigint NOT NULL,
  "client_request_id" uuid NOT NULL,
  "deleted_at" timestamptz NOT NULL,
  PRIMARY KEY ("buyer_id", "client_request_id"),
  CONSTRAINT "deleted_run_keys_buyer_check" CHECK (buyer_id > 0)
);
CREATE INDEX "deleted_run_keys_deleted_at" ON "procurement"."deleted_run_keys" ("deleted_at");
