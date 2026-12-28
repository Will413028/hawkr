DROP INDEX "moderation"."cases_by_due";
DROP INDEX "moderation"."cases_due";
DROP INDEX "moderation"."cases_open_by_time";
CREATE INDEX "cases_due" ON "moderation"."cases" ("due_at", "id") WHERE (closed_at IS NULL);
