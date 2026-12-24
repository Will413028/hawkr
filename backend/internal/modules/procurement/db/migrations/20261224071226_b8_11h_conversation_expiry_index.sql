CREATE INDEX "conversations_expiry" ON "procurement"."conversations" ("updated_at", "id") WHERE (deleted_at IS NULL);
