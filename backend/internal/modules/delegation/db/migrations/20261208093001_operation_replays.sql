CREATE TABLE "delegation"."operation_replays" (
  "audit_log_id" uuid NOT NULL,
  "response" jsonb NOT NULL,
  "created_at" timestamptz NOT NULL,
  PRIMARY KEY ("audit_log_id"),
  CONSTRAINT "operation_replays_audit_log_id_fkey" FOREIGN KEY ("audit_log_id") REFERENCES "delegation"."admin_operation_audit_logs" ("id") ON UPDATE NO ACTION ON DELETE CASCADE
);
